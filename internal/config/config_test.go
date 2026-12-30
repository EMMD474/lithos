package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func valid(t *testing.T) Config {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "conf"))
	c, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	c.RemoteURL = "git@github.com:u/v.git"
	return c
}

func TestSaveLoad(t *testing.T) {
	c := valid(t)
	if _, err := Load(); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Load before Save: %v", err)
	}
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil || got != c {
		t.Fatalf("got %+v, %v; want %+v", got, err, c)
	}
	path, _ := Path()
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v", info.Mode())
	}
}

func TestSet(t *testing.T) {
	c := valid(t)
	for k, v := range map[string]string{"vaults-dir": "~/notes", "sync-interval": "10", "branch": "trunk", "remote-url": "ssh://git@h/v.git", "log-file": "~/l.log"} {
		if err := c.Set(k, v); err != nil {
			t.Errorf("Set(%s): %v", k, err)
		}
	}
	home := os.Getenv("HOME")
	want := Config{filepath.Join(home, "notes"), "ssh://git@h/v.git", "trunk", 10, filepath.Join(home, "l.log")}
	if c != want {
		t.Errorf("got %+v, want %+v", c, want)
	}
	for k, v := range map[string]string{"sync_interval_minutes": "5", "sync-interval": "0", "branch": "-x", "log-file": "~/notes/x.log"} {
		if c.Set(k, v) == nil {
			t.Errorf("Set(%s, %s) succeeded", k, v)
		}
	}
	if c != want {
		t.Errorf("failed Set changed config: %+v", c)
	}
}

func TestValidateRemote(t *testing.T) {
	for u, ok := range map[string]bool{
		"git@github.com:u/v.git": true, "host:v.git": true, "ssh://git@h:22/v.git": true, "https://h/v.git": true, "/srv/v.git": true,
		"": false, "notes": false, "--upload-pack=x": false, "https://u:tok@h/v.git": false, "https://tok@h/v.git": false, "ssh://u:pw@h/v": false, "ext::sh -c x": false,
	} {
		if err := ValidateRemote(u); (err == nil) != ok {
			t.Errorf("%q: %v", u, err)
		}
	}
}

func TestValidateInterval(t *testing.T) {
	for n, ok := range map[int]bool{1: true, 59: true, 60: true, 120: true, 1440: true, 0: false, -5: false, 90: false, 1500: false} {
		if err := ValidateInterval(n); (err == nil) != ok {
			t.Errorf("%d: %v", n, err)
		}
	}
}
