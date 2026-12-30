package git

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/EMMD474/lithos/internal/config"
)

// Every scenario runs against the Go code and sync.sh, which must agree.
type syncer func(t *testing.T, cfg config.Config) (output string, ok bool)

func goSync(t *testing.T, cfg config.Config) (string, bool) {
	var out bytes.Buffer
	err := Sync(cfg, &out, false)
	if err != nil {
		out.WriteString(err.Error())
	}
	return out.String(), err == nil
}

func scriptSync(path string) syncer {
	return func(t *testing.T, cfg config.Config) (string, bool) {
		t.Helper()
		xdg := t.TempDir()
		t.Setenv("XDG_CONFIG_HOME", xdg)
		if err := cfg.Save(); err != nil {
			t.Fatal(err)
		}
		script, _ := filepath.Abs("../../scripts/sync.sh")
		bash, err := exec.LookPath("bash")
		if err != nil {
			t.Skip("bash not found")
		}
		cmd := exec.Command(bash, script)
		cmd.Env = append(os.Environ(), "PATH="+path)
		out, err := cmd.CombinedOutput()
		return string(out), err == nil
	}
}

// pathWithoutJq links the tools sync.sh needs, forcing its sed fallback.
func pathWithoutJq(t *testing.T) string {
	dir := t.TempDir()
	for _, tool := range []string{"git", "sed", "date", "uname", "mkdir", "rm", "cat", "find"} {
		p, err := exec.LookPath(tool)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(p, filepath.Join(dir, tool)); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

type fixture struct {
	t      *testing.T
	a, b   config.Config
	remote string
}

func (f fixture) git(dir string, args ...string) string {
	f.t.Helper()
	out, err := Repo{Dir: dir}.Run(args...)
	if err != nil {
		f.t.Fatal(err)
	}
	return out
}

func (f fixture) write(c config.Config, name, content string) {
	f.t.Helper()
	if err := os.WriteFile(filepath.Join(c.VaultsDir, name), []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func read(c config.Config, name string) string {
	data, _ := os.ReadFile(filepath.Join(c.VaultsDir, name))
	return string(data)
}

func setup(t *testing.T) fixture {
	for k, v := range map[string]string{"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1", "GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t"} {
		t.Setenv(k, v)
	}
	// Spaces, quotes and $ in paths must survive config parsing and the shell.
	root := filepath.Join(t.TempDir(), `my "no$tes" & 'x'`)
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	f := fixture{t: t, remote: filepath.Join(root, "remote.git")}
	conf := func(name string) config.Config {
		return config.Config{VaultsDir: filepath.Join(root, name), RemoteURL: f.remote, Branch: "main", SyncIntervalMinutes: 5, LogFile: filepath.Join(root, name+".log")}
	}
	f.a, f.b = conf("a"), conf("b")
	f.git(root, "init", "--bare", f.remote)
	f.git(f.remote, "symbolic-ref", "HEAD", "refs/heads/main")
	f.git(root, "clone", f.remote, f.a.VaultsDir)
	f.git(f.a.VaultsDir, "symbolic-ref", "HEAD", "refs/heads/main")
	f.write(f.a, "n.md", "1\n")
	f.write(f.a, "m.md", "1\n")
	f.git(f.a.VaultsDir, "add", "-A")
	f.git(f.a.VaultsDir, "commit", "-m", "init")
	f.git(f.a.VaultsDir, "push", "origin", "main")
	f.git(root, "clone", f.remote, f.b.VaultsDir)
	return f
}

func TestSync(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses bash")
	}
	impls := map[string]syncer{
		"go":             goSync,
		"script-default": scriptSync(os.Getenv("PATH")),
		"script-no-jq":   scriptSync(pathWithoutJq(t)),
	}
	scenarios := map[string]func(t *testing.T, f fixture, sync syncer){
		"edits propagate": func(t *testing.T, f fixture, sync syncer) {
			f.write(f.a, "n.md", "from a\n")
			f.write(f.a, "new.md", "new\n")
			mustSync(t, sync, f.a)
			f.write(f.b, "m.md", "from b\n")
			mustSync(t, sync, f.b)
			mustSync(t, sync, f.a)
			for _, c := range []config.Config{f.a, f.b} {
				if read(c, "n.md") != "from a\n" || read(c, "m.md") != "from b\n" || read(c, "new.md") != "new\n" {
					t.Errorf("%s did not converge", c.VaultsDir)
				}
			}
			os.Remove(filepath.Join(f.b.VaultsDir, "new.md"))
			mustSync(t, sync, f.b)
			mustSync(t, sync, f.a)
			if read(f.a, "new.md") != "" {
				t.Error("deletion did not propagate")
			}
			host, _ := os.Hostname()
			if msg := f.git(f.a.VaultsDir, "log", "-1", "--format=%s"); !strings.HasPrefix(msg, "sync: 20") || !strings.HasSuffix(msg, "["+host+"]") {
				t.Errorf("commit message %q", msg)
			}
		},
		"clean makes no commit": func(t *testing.T, f fixture, sync syncer) {
			before := f.git(f.a.VaultsDir, "rev-parse", "HEAD")
			mustSync(t, sync, f.a)
			if f.git(f.a.VaultsDir, "rev-parse", "HEAD") != before {
				t.Error("created a commit")
			}
		},
		"conflict keeps local edit": func(t *testing.T, f fixture, sync syncer) {
			f.write(f.a, "n.md", "from a\n")
			mustSync(t, sync, f.a)
			f.write(f.b, "n.md", "from b\n")
			mustFail(t, sync, f.b, "conflict")
			if read(f.b, "n.md") != "from b\n" || f.git(f.b.VaultsDir, "status", "--porcelain") != "" {
				t.Error("local edit lost or tree left dirty")
			}
			if f.git(f.b.VaultsDir, "symbolic-ref", "--short", "HEAD") != "main" {
				t.Error("rebase not aborted")
			}
			if exists(filepath.Join(f.b.VaultsDir, ".git", "lithos-sync.lock")) {
				t.Error("lock left behind")
			}
		},
		"half-finished merge is never committed": func(t *testing.T, f fixture, sync syncer) {
			f.write(f.a, "n.md", "from a\n")
			mustSync(t, sync, f.a)
			f.write(f.b, "n.md", "from b\n")
			mustFail(t, sync, f.b, "conflict")
			_, _ = Repo{Dir: f.b.VaultsDir}.Run("pull", "--no-rebase", "origin", "main")
			head := f.git(f.b.VaultsDir, "rev-parse", "HEAD")
			mustFail(t, sync, f.b, "in progress")
			if f.git(f.b.VaultsDir, "rev-parse", "HEAD") != head {
				t.Error("committed conflict markers")
			}
		},
		"resolved conflict syncs": func(t *testing.T, f fixture, sync syncer) {
			f.write(f.a, "n.md", "from a\n")
			mustSync(t, sync, f.a)
			f.write(f.b, "n.md", "from b\n")
			mustFail(t, sync, f.b, "conflict")
			_, _ = Repo{Dir: f.b.VaultsDir}.Run("pull", "--no-rebase", "origin", "main")
			f.write(f.b, "n.md", "both\n")
			f.git(f.b.VaultsDir, "commit", "-am", "resolve")
			f.write(f.a, "m.md", "meanwhile\n") // the remote moves on before b syncs
			mustSync(t, sync, f.a)
			mustSync(t, sync, f.b)
			mustSync(t, sync, f.a)
			for _, c := range []config.Config{f.a, f.b} {
				if read(c, "n.md") != "both\n" || read(c, "m.md") != "meanwhile\n" {
					t.Errorf("%s did not converge", c.VaultsDir)
				}
			}
		},
		"conflict on top of an unpushed merge": func(t *testing.T, f fixture, sync syncer) {
			f.write(f.a, "n.md", "from a\n")
			mustSync(t, sync, f.a)
			f.write(f.b, "n.md", "from b\n")
			mustFail(t, sync, f.b, "conflict")
			_, _ = Repo{Dir: f.b.VaultsDir}.Run("pull", "--no-rebase", "origin", "main")
			f.write(f.b, "n.md", "both\n")
			f.git(f.b.VaultsDir, "commit", "-am", "resolve")
			f.write(f.a, "n.md", "a again\n")
			mustSync(t, sync, f.a)
			mustFail(t, sync, f.b, "conflict")
			if read(f.b, "n.md") != "both\n" || exists(filepath.Join(f.b.VaultsDir, ".git", "MERGE_HEAD")) {
				t.Error("merge not aborted cleanly")
			}
		},
		"wrong branch": func(t *testing.T, f fixture, sync syncer) {
			f.git(f.a.VaultsDir, "checkout", "-b", "other")
			f.write(f.a, "n.md", "x\n")
			mustFail(t, sync, f.a, "expected 'main'")
		},
		"subdirectory of a repo": func(t *testing.T, f fixture, sync syncer) {
			f.a.VaultsDir = filepath.Join(f.a.VaultsDir, "sub")
			os.Mkdir(f.a.VaultsDir, 0o755)
			mustFail(t, sync, f.a, "not the root")
		},
		"missing directory": func(t *testing.T, f fixture, sync syncer) {
			f.a.VaultsDir += "-gone"
			mustFail(t, sync, f.a, "cannot open vaults directory")
		},
		"unreachable remote keeps commit": func(t *testing.T, f fixture, sync syncer) {
			os.Rename(f.remote, f.remote+".off")
			f.write(f.a, "n.md", "offline\n")
			mustFail(t, sync, f.a, "pull")
			os.Rename(f.remote+".off", f.remote)
			mustSync(t, sync, f.a)
			if f.git(f.remote, "show", "main:n.md") != "offline" {
				t.Error("offline edit not pushed after reconnecting")
			}
		},
		"locks": func(t *testing.T, f fixture, sync syncer) {
			lock := filepath.Join(f.a.VaultsDir, ".git", "lithos-sync.lock")
			hold := func(pid string) {
				os.Mkdir(lock, 0o755)
				os.WriteFile(filepath.Join(lock, "pid"), []byte(pid), 0o644)
			}
			f.write(f.a, "n.md", "x\n")
			hold(strconv.Itoa(os.Getpid()))
			if out, ok := sync(t, f.a); !ok || f.git(f.a.VaultsDir, "status", "--porcelain") == "" {
				t.Errorf("ran despite live lock: %s", out)
			}
			os.RemoveAll(lock)
			dead := exec.Command("true")
			dead.Run()
			hold(strconv.Itoa(dead.Process.Pid))
			mustSync(t, sync, f.a)
			if f.git(f.remote, "show", "main:n.md") != "x" {
				t.Error("stale lock blocked sync")
			}
		},
	}
	for name, run := range scenarios {
		for impl, sync := range impls {
			t.Run(name+"/"+impl, func(t *testing.T) { run(t, setup(t), sync) })
		}
	}
}

func mustSync(t *testing.T, sync syncer, c config.Config) {
	t.Helper()
	if out, ok := sync(t, c); !ok {
		log, _ := os.ReadFile(c.LogFile)
		t.Fatalf("sync failed: %s\n%s", out, log)
	}
}

func mustFail(t *testing.T, sync syncer, c config.Config, want string) {
	t.Helper()
	out, ok := sync(t, c)
	if ok || !strings.Contains(out, want) {
		t.Fatalf("ok=%v, want failure containing %q, got: %s", ok, want, out)
	}
	log, _ := os.ReadFile(c.LogFile)
	if !strings.Contains(string(log), "ERROR: ") {
		t.Errorf("failure not logged: %s", log)
	}
}
