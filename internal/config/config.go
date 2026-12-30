// Package config owns the user's config.json.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

type Config struct {
	VaultsDir           string `json:"vaults_dir"`
	RemoteURL           string `json:"remote_url"`
	Branch              string `json:"branch"`
	SyncIntervalMinutes int    `json:"sync_interval_minutes"`
	LogFile             string `json:"log_file"`
}

// ErrNotFound means setup has not been run.
var ErrNotFound = errors.New("config not found, run: lithos init")

// Dir is the config directory. The obsidian-sync name predates lithos and is
// shared with the sync scripts.
func Dir() (string, error) {
	if runtime.GOOS == "windows" {
		base, err := os.UserConfigDir()
		return filepath.Join(base, "obsidian-sync"), err
	}
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "obsidian-sync"), nil
	}
	home, err := os.UserHomeDir()
	return filepath.Join(home, ".config", "obsidian-sync"), err
}

func Path() (string, error) {
	dir, err := Dir()
	return filepath.Join(dir, "config.json"), err
}

func Default() (Config, error) {
	home, err := os.UserHomeDir()
	return Config{
		VaultsDir:           filepath.Join(home, "obsidian-vaults"),
		Branch:              "main",
		SyncIntervalMinutes: 5,
		LogFile:             filepath.Join(home, ".obsidian-sync.log"),
	}, err
}

// Load reads the config without validating it.
func Load() (Config, error) {
	var c Config
	path, err := Path()
	if err != nil {
		return c, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return c, ErrNotFound
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

// Save validates c and atomically replaces the config file with mode 600.
func (c Config) Save() error {
	if err := c.Validate(); err != nil {
		return err
	}
	path, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target // keep a symlinked config a symlink
	}
	// One key per line with no HTML escaping: sync.sh's fallback parser needs it.
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(c); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*") // created with 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(buf.Bytes())
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Set updates one field from its CLI name. The names are not the JSON keys.
func (c *Config) Set(key, value string) error {
	next := *c
	switch key {
	case "vaults-dir":
		p, err := ExpandPath(value)
		if err != nil {
			return err
		}
		next.VaultsDir = p
	case "remote-url":
		next.RemoteURL = value
	case "branch":
		next.Branch = value
	case "sync-interval":
		n, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("sync-interval must be a number of minutes, got %q", value)
		}
		next.SyncIntervalMinutes = n
	case "log-file":
		p, err := ExpandPath(value)
		if err != nil {
			return err
		}
		next.LogFile = p
	default:
		return fmt.Errorf("unknown key %q (use vaults-dir, remote-url, branch, sync-interval or log-file)", key)
	}
	if err := next.Validate(); err != nil {
		return err
	}
	*c = next
	return nil
}

// ExpandPath resolves a leading ~ and makes the path absolute.
func ExpandPath(p string) (string, error) {
	if p == "" {
		return "", errors.New("path is empty")
	}
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		p = filepath.Join(home, p[1:])
	}
	return filepath.Abs(p)
}

// Validate accepts an empty remote URL: setup may finish without one, but
// syncing requires it.
func (c Config) Validate() error {
	for name, p := range map[string]string{"vaults directory": c.VaultsDir, "log file": c.LogFile} {
		if !filepath.IsAbs(p) {
			return fmt.Errorf("%s must be an absolute path, got %q", name, p)
		}
		if hasControl(p) {
			return fmt.Errorf("%s contains control characters", name)
		}
	}
	if rel, err := filepath.Rel(c.VaultsDir, c.LogFile); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return errors.New("log file must be outside the vaults directory, or every sync would commit it")
	}
	if c.RemoteURL != "" {
		if err := ValidateRemote(c.RemoteURL); err != nil {
			return err
		}
	}
	if err := ValidateBranch(c.Branch); err != nil {
		return err
	}
	return ValidateInterval(c.SyncIntervalMinutes)
}

func ValidateBranch(b string) error {
	if !branchRE.MatchString(b) || strings.Contains(b, "..") || strings.HasSuffix(b, "/") {
		return fmt.Errorf("invalid branch name %q", b)
	}
	return nil
}

var (
	branchRE     = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._/-]*$`)
	scpRE        = regexp.MustCompile(`^([A-Za-z0-9._-]+@)?[A-Za-z0-9._-]+:[^:].*$`)
	credentialRE = regexp.MustCompile(`^(https?://[^/]*@|[a-z+]+://[^/@]*:[^/@]*@)`)
)

func ValidateRemote(u string) error {
	switch {
	case hasControl(u) || strings.HasPrefix(u, "-"):
		return errors.New("invalid remote URL")
	case credentialRE.MatchString(u):
		return errors.New("remote URL contains credentials, which must not be stored; use an SSH URL")
	case strings.HasPrefix(u, "ssh://"), strings.HasPrefix(u, "https://"),
		strings.HasPrefix(u, "file://"), filepath.IsAbs(u):
		return nil
	case !strings.Contains(u, "://") && scpRE.MatchString(u):
		return nil
	}
	return fmt.Errorf("%q does not look like a git URL (expected e.g. git@github.com:user/vaults.git)", u)
}

// ValidateInterval allows only intervals that cron can express.
func ValidateInterval(n int) error {
	if (n >= 1 && n <= 59) || (n >= 60 && n <= 1440 && n%60 == 0) {
		return nil
	}
	return fmt.Errorf("sync interval must be 1-59 minutes, or whole hours up to 1440, got %d", n)
}

func hasControl(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r < 32 || r == 127 })
}
