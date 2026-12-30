// Package scheduler installs the OS entry that runs the sync script.
package scheduler

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/EMMD474/lithos/internal/config"
	"github.com/EMMD474/lithos/scripts"
)

// ErrUnavailable means this machine has no scheduler lithos can use.
var ErrUnavailable = errors.New("no supported scheduler found (needs crontab or a systemd user session; Windows is not supported yet)")

type job struct {
	script   string
	xdg      string // XDG_CONFIG_HOME to pass on, if not the default
	interval int
}

type backend struct {
	name      string
	available func() bool
	install   func(job) error
	remove    func() (bool, error)
}

// In order of preference.
var backends = []backend{
	{"cron", cronAvailable, cronInstall, cronRemove},
	{"systemd user timer", systemdAvailable, systemdInstall, systemdRemove},
}

// Install writes the sync script next to the config and schedules it, replacing
// any earlier lithos entry. It returns the name of the scheduler used.
func Install(interval int) (string, error) {
	if err := config.ValidateInterval(interval); err != nil {
		return "", err
	}
	chosen := -1
	for i, b := range backends {
		if b.available() {
			chosen = i
			break
		}
	}
	if chosen < 0 {
		return "", ErrUnavailable
	}
	j, err := prepare(interval)
	if err != nil {
		return "", err
	}
	if err := backends[chosen].install(j); err != nil {
		return "", err
	}
	for i, b := range backends { // never leave two schedulers running
		if i != chosen && b.available() {
			if _, err := b.remove(); err != nil {
				return "", err
			}
		}
	}
	return backends[chosen].name, nil
}

// Remove deletes the lithos entry from every scheduler and reports whether
// there was one.
func Remove() (bool, error) {
	removed := false
	for _, b := range backends {
		if !b.available() {
			continue
		}
		ok, err := b.remove()
		if err != nil {
			return removed, err
		}
		removed = removed || ok
	}
	return removed, nil
}

func prepare(interval int) (job, error) {
	j := job{interval: interval}
	dir, err := config.Dir()
	if err != nil {
		return j, err
	}
	if dir, err = filepath.Abs(dir); err != nil {
		return j, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return j, err
	}
	if base := filepath.Dir(dir); base != filepath.Join(home, ".config") {
		j.xdg = base
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return j, err
	}
	j.script = filepath.Join(dir, "sync.sh")
	// Rename into place: bash reads a running script incrementally.
	tmp := j.script + ".tmp"
	if err := os.WriteFile(tmp, scripts.SyncSh, 0o755); err != nil {
		return j, err
	}
	return j, os.Rename(tmp, j.script)
}

// cron

const cronMarker = "# lithos-sync"

func cronAvailable() bool {
	_, err := exec.LookPath("crontab")
	return err == nil && runtime.GOOS != "windows"
}

func cronInstall(j job) error {
	current, err := readCrontab()
	if err != nil {
		return err
	}
	kept, _ := stripCron(current)
	return writeCrontab(kept + cronLine(j) + "\n")
}

func cronRemove() (bool, error) {
	current, err := readCrontab()
	if err != nil {
		return false, err
	}
	kept, found := stripCron(current)
	if !found {
		return false, nil
	}
	return true, writeCrontab(kept)
}

func cronLine(j job) string {
	schedule := fmt.Sprintf("*/%d * * * *", j.interval)
	if h := j.interval / 60; h == 24 {
		schedule = "0 0 * * *"
	} else if h > 0 {
		schedule = fmt.Sprintf("0 */%d * * *", h)
	}
	cmd := shellQuote(j.script)
	if j.xdg != "" {
		cmd = "XDG_CONFIG_HOME=" + shellQuote(j.xdg) + " " + cmd
	}
	// cron turns an unescaped % into a newline
	return schedule + " " + strings.ReplaceAll(cmd, "%", `\%`) + " " + cronMarker
}

// stripCron drops only lines lithos added, leaving all others byte for byte.
func stripCron(tab string) (string, bool) {
	var kept strings.Builder
	found := false
	for line := range strings.Lines(tab) {
		if strings.HasSuffix(strings.TrimSpace(line), cronMarker) {
			found = true
			continue
		}
		kept.WriteString(line)
	}
	out := kept.String()
	if out != "" && !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	return out, found
}

func readCrontab() (string, error) {
	cmd := exec.Command("crontab", "-l")
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		// Only this message means "empty". Treating any other failure as empty
		// would overwrite the user's jobs.
		if strings.Contains(stderr.String(), "no crontab for") {
			return "", nil
		}
		return "", fmt.Errorf("crontab -l: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

func writeCrontab(content string) error {
	cmd := exec.Command("crontab", "-")
	cmd.Stdin = strings.NewReader(content)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("crontab: %w: %s", err, bytes.TrimSpace(out))
	}
	return nil
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// systemd

const unit = "lithos-sync"

func systemdAvailable() bool {
	return runtime.GOOS == "linux" && systemctl("show-environment") == nil
}

func systemctl(args ...string) error {
	out, err := exec.Command("systemctl", append([]string{"--user"}, args...)...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemctl %s: %w: %s", args[0], err, bytes.TrimSpace(out))
	}
	return nil
}

func systemdDir() (string, error) {
	dir, err := config.Dir()
	return filepath.Join(filepath.Dir(dir), "systemd", "user"), err
}

func systemdInstall(j job) error {
	dir, err := systemdDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	service, timer := systemdUnits(j)
	if err := os.WriteFile(filepath.Join(dir, unit+".service"), []byte(service), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, unit+".timer"), []byte(timer), 0o644); err != nil {
		return err
	}
	if err := systemctl("daemon-reload"); err != nil {
		return err
	}
	if err := systemctl("enable", unit+".timer"); err != nil {
		return err
	}
	return systemctl("restart", unit+".timer") // applies a changed interval
}

func systemdRemove() (bool, error) {
	dir, err := systemdDir()
	if err != nil {
		return false, err
	}
	timer := filepath.Join(dir, unit+".timer")
	if _, err := os.Stat(timer); errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err := systemctl("disable", "--now", unit+".timer"); err != nil {
		return false, err
	}
	if err := errors.Join(os.Remove(timer), os.Remove(filepath.Join(dir, unit+".service"))); err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	return true, systemctl("daemon-reload")
}

func systemdUnits(j job) (service, timer string) {
	env := ""
	if j.xdg != "" {
		env = "Environment=" + systemdQuote("XDG_CONFIG_HOME="+j.xdg) + "\n"
	}
	service = "[Unit]\nDescription=Sync Obsidian vaults (lithos)\n\n[Service]\nType=oneshot\n" + env +
		"ExecStart=/usr/bin/env bash " + strings.ReplaceAll(systemdQuote(j.script), "$", "$$") + "\n"
	timer = fmt.Sprintf(`[Unit]
Description=Sync Obsidian vaults every %d min (lithos)

[Timer]
OnStartupSec=1min
OnUnitInactiveSec=%dmin
AccuracySec=15s

[Install]
WantedBy=timers.target
`, j.interval, j.interval)
	return service, timer
}

func systemdQuote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "%", "%%").Replace(s) + `"`
}
