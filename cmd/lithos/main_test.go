package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// device points HOME at a fresh directory, simulating a separate machine. A fake
// crontab comes first in PATH so the real one is never touched, and a failing
// systemctl keeps the real user session out of reach.
func device(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	home := t.TempDir()
	bin := filepath.Join(home, "bin")
	os.Mkdir(bin, 0o755)
	os.WriteFile(filepath.Join(bin, "crontab"), []byte("#!/bin/sh\nif [ \"$1\" = -l ]; then cat \"$HOME/tab\" 2>/dev/null || { echo 'no crontab for me' >&2; exit 1; }; else cat > \"$HOME/tab\"; fi\n"), 0o755)
	os.WriteFile(filepath.Join(bin, "systemctl"), []byte("#!/bin/sh\nexit 1\n"), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	for k, v := range map[string]string{"HOME": home, "XDG_CONFIG_HOME": "", "GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t"} {
		t.Setenv(k, v)
	}
	return home
}

func lithos(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	cmd := newRootCmd()
	cmd.SetArgs(args)
	cmd.SetIn(strings.NewReader(stdin))
	cmd.SetOut(&out)
	err := cmd.Execute()
	return out.String(), err
}

func must(t *testing.T, stdin string, args ...string) string {
	t.Helper()
	out, err := lithos(t, stdin, args...)
	if err != nil {
		t.Fatalf("lithos %v: %v\n%s", args, err, out)
	}
	return out
}

func bare(t *testing.T) string {
	remote := filepath.Join(t.TempDir(), "remote.git")
	if out, err := exec.Command("git", "init", "--bare", remote).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	return remote
}

func TestTwoDevices(t *testing.T) {
	remote := bare(t)

	laptop := device(t)
	notes := filepath.Join(laptop, "obsidian-vaults")
	os.MkdirAll(filepath.Join(notes, "work"), 0o755) // notes that predate lithos
	os.WriteFile(filepath.Join(notes, "work", "n.md"), []byte("hello\n"), 0o644)
	// The invalid URL is asked for again.
	out := must(t, "\nnot-a-url\n"+remote+"\n\n10\n", "init")
	if !strings.Contains(out, "does not look like a git URL") || !strings.Contains(out, "every 10 min via cron") {
		t.Errorf("init output: %s", out)
	}
	tab, _ := os.ReadFile(filepath.Join(laptop, "tab"))

	out = must(t, "", "init") // re-run asks nothing and changes nothing
	if tab2, _ := os.ReadFile(filepath.Join(laptop, "tab")); !bytes.Equal(tab, tab2) || strings.Contains(out, "initial commit") {
		t.Errorf("re-run was not idempotent: %s", out)
	}

	desktop := device(t)
	must(t, "~/vaults\n"+remote+"\n\n\n", "init")
	cloned := filepath.Join(desktop, "vaults", "work", "n.md")
	if data, _ := os.ReadFile(cloned); string(data) != "hello\n" {
		t.Fatalf("second device got %q", data)
	}
	os.WriteFile(cloned, []byte("edited\n"), 0o644)
	must(t, "", "sync")

	t.Setenv("HOME", laptop)
	// Run what cron would run, with cron's sparse environment.
	line := string(tab)
	command := strings.TrimSpace(strings.SplitN(line, " ", 6)[5])
	cron := exec.Command("/bin/sh", "-c", command)
	cron.Env = []string{"HOME=" + laptop, "PATH=/usr/bin:/bin", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t"}
	if out, err := cron.CombinedOutput(); err != nil {
		t.Fatalf("cron command %q: %v %s", command, err, out)
	}
	if data, _ := os.ReadFile(filepath.Join(notes, "work", "n.md")); string(data) != "edited\n" {
		t.Errorf("laptop has %q", data)
	}
}

func TestInitRefusals(t *testing.T) {
	remote := bare(t)
	device(t)
	must(t, "\n"+remote+"\n\n\n", "init", "--no-scheduler")

	t.Run("local and remote both have notes", func(t *testing.T) {
		home := device(t)
		os.MkdirAll(filepath.Join(home, "obsidian-vaults"), 0o755)
		os.WriteFile(filepath.Join(home, "obsidian-vaults", "n.md"), []byte("x"), 0o644)
		if _, err := lithos(t, "\n"+remote+"\n\n\n", "init"); err == nil || !strings.Contains(err.Error(), "already has files") {
			t.Error(err)
		}
	})
	t.Run("vault is its own repo", func(t *testing.T) {
		home := device(t)
		exec.Command("git", "init", filepath.Join(home, "obsidian-vaults", "v")).Run()
		if _, err := lithos(t, "\n"+bare(t)+"\n\n\n", "init"); err == nil || !strings.Contains(err.Error(), "own git repository") {
			t.Error(err)
		}
	})
	t.Run("wrong branch", func(t *testing.T) {
		device(t)
		if _, err := lithos(t, "\n"+remote+"\nother\n\n", "init"); err == nil || !strings.Contains(err.Error(), "no branch") {
			t.Error(err)
		}
	})
	t.Run("end of input", func(t *testing.T) {
		home := device(t)
		if _, err := lithos(t, "", "init"); err == nil {
			t.Error("accepted")
		}
		if _, err := os.Stat(filepath.Join(home, ".config")); err == nil {
			t.Error("wrote config")
		}
	})
	t.Run("sync before init", func(t *testing.T) {
		device(t)
		if _, err := lithos(t, "", "sync"); err == nil || !strings.Contains(err.Error(), "lithos init") {
			t.Error(err)
		}
	})
}

func TestInitWithoutRemoteThenAddOne(t *testing.T) {
	home := device(t)
	if out := must(t, "\n\n\n\n", "init"); !strings.Contains(out, "no remote set") {
		t.Error(out)
	}
	if _, err := os.Stat(filepath.Join(home, "tab")); err == nil {
		t.Error("scheduled without a remote")
	}
	must(t, "\n"+bare(t)+"\n\n\n", "init", "--reconfigure")
	must(t, "", "sync")
}
