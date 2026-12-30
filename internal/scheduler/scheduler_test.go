package scheduler

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeBin makes PATH hold only the given fake commands, so no test can reach
// the real crontab or systemctl.
func fakeBin(t *testing.T, cmds map[string]string) (home string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	home = t.TempDir()
	bin := filepath.Join(home, "bin")
	os.Mkdir(bin, 0o755)
	for name, body := range cmds {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nPATH=/usr/bin:/bin\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("STATE", home)
	return home
}

const fakeCrontab = `if [ "$1" = -l ]; then
  [ -f "$STATE/tab" ] || { echo "no crontab for me" >&2; exit 1; }
  cat "$STATE/tab"
else cat > "$STATE/tab"; fi
`

func TestCron(t *testing.T) {
	home := fakeBin(t, map[string]string{"crontab": fakeCrontab})
	tab := func() string { b, _ := os.ReadFile(filepath.Join(home, "tab")); return string(b) }

	if name, err := Install(5); err != nil || name != "cron" {
		t.Fatal(name, err)
	}
	script := filepath.Join(home, ".config/obsidian-sync/sync.sh")
	if want := "*/5 * * * * '" + script + "' # lithos-sync\n"; tab() != want {
		t.Errorf("got %q want %q", tab(), want)
	}
	if info, err := os.Stat(script); err != nil || info.Mode()&0o100 == 0 {
		t.Error("script not executable", err)
	}

	other := "# mine\n0 1 * * * /opt/other/sync.sh\n5 5 * * * /home/me/lithos-notes/backup"
	os.WriteFile(filepath.Join(home, "tab"), []byte(other), 0o600) // no final newline
	for _, n := range []int{5, 10} {
		if _, err := Install(n); err != nil {
			t.Fatal(err)
		}
	}
	if !strings.HasPrefix(tab(), other+"\n") || strings.Count(tab(), cronMarker) != 1 || !strings.Contains(tab(), "*/10 ") {
		t.Errorf("after reinstall: %q", tab())
	}
	if ok, err := Remove(); !ok || err != nil || tab() != other+"\n" {
		t.Errorf("remove: %v %v %q", ok, err, tab())
	}
	if ok, err := Remove(); ok || err != nil {
		t.Errorf("second remove: %v %v", ok, err)
	}
}

func TestCronReadErrorDoesNotOverwrite(t *testing.T) {
	home := fakeBin(t, map[string]string{"crontab": `[ "$1" = -l ] && { echo "permission denied" >&2; exit 1; }
touch "$STATE/written"`})
	if _, err := Install(5); err == nil {
		t.Error("expected an error")
	}
	if _, err := os.Stat(filepath.Join(home, "written")); err == nil {
		t.Error("crontab was overwritten")
	}
}

func TestCronLine(t *testing.T) {
	for n, want := range map[int]string{1: "*/1 * * * *", 60: "0 */1 * * *", 120: "0 */2 * * *", 1440: "0 0 * * *"} {
		if got := cronLine(job{script: "/s", interval: n}); !strings.HasPrefix(got, want+" ") {
			t.Errorf("%d: %s", n, got)
		}
	}
	got := cronLine(job{script: "/a b/50%/it's", xdg: "/x y", interval: 5})
	if want := `*/5 * * * * XDG_CONFIG_HOME='/x y' '/a b/50\%/it'\''s' # lithos-sync`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestSystemd(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("linux only")
	}
	home := fakeBin(t, map[string]string{"systemctl": `echo "$*" >> "$STATE/calls"`})
	name, err := Install(7)
	if err != nil || name != "systemd user timer" {
		t.Fatal(name, err)
	}
	dir := filepath.Join(home, ".config/systemd/user")
	timer, _ := os.ReadFile(filepath.Join(dir, "lithos-sync.timer"))
	if !strings.Contains(string(timer), "OnUnitInactiveSec=7min") {
		t.Errorf("timer: %s", timer)
	}
	calls, _ := os.ReadFile(filepath.Join(home, "calls"))
	if !strings.Contains(string(calls), "--user enable lithos-sync.timer\n--user restart lithos-sync.timer") {
		t.Errorf("calls: %s", calls)
	}
	if ok, err := Remove(); !ok || err != nil {
		t.Error(ok, err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("units left: %v", left)
	}
}

func TestSystemdUnitsAreValid(t *testing.T) {
	analyze, err := exec.LookPath("systemd-analyze")
	if err != nil {
		t.Skip("no systemd-analyze")
	}
	dir := filepath.Join(t.TempDir(), "a b 50% $x")
	os.Mkdir(dir, 0o755)
	script := filepath.Join(dir, "sync.sh")
	service, timer := systemdUnits(job{script: script, xdg: dir, interval: 5})
	units := t.TempDir()
	s, tm := filepath.Join(units, "lithos-sync.service"), filepath.Join(units, "lithos-sync.timer")
	os.WriteFile(s, []byte(service), 0o644)
	os.WriteFile(tm, []byte(timer), 0o644)
	if out, err := exec.Command(analyze, "--user", "--man=no", "--recursive-errors=no", "verify", s, tm).CombinedOutput(); err != nil || strings.Contains(string(out), "lithos-sync") {
		t.Errorf("%v: %s\n%s", err, out, service)
	}
}

func TestNoScheduler(t *testing.T) {
	fakeBin(t, nil)
	if _, err := Install(5); err != ErrUnavailable {
		t.Error(err)
	}
}
