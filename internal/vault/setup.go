// Package vault manages the user's private vaults repository.
package vault

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/EMMD474/lithos/internal/config"
	"github.com/EMMD474/lithos/internal/git"
)

const gitignore = `# Obsidian workspace state (device-specific, do not sync)
**/.obsidian/workspace.json
**/.obsidian/workspace-mobile.json

# OS artifacts
.DS_Store
Thumbs.db
desktop.ini
`

// Setup makes cfg.VaultsDir a repository on cfg.Branch that is connected to the
// remote: it clones a populated remote, or creates the repository and pushes it
// to an empty one. Completed steps are skipped, so it is safe to re-run.
func Setup(cfg config.Config, say func(format string, args ...any)) error {
	dir := cfg.VaultsDir
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	probe, err := os.CreateTemp(dir, ".lithos-*")
	if err != nil {
		return fmt.Errorf("vaults directory is not writable: %w", err)
	}
	probe.Close()
	if err := os.Remove(probe.Name()); err != nil {
		return err
	}

	repo := git.Repo{Dir: dir}
	remoteHasBranch, remoteEmpty := false, true
	if cfg.RemoteURL != "" {
		heads, err := repo.Run("ls-remote", "--heads", cfg.RemoteURL)
		if err != nil {
			return fmt.Errorf("cannot reach the remote: %w", err)
		}
		remoteEmpty = heads == ""
		_, err = repo.Run("ls-remote", "--exit-code", "--heads", cfg.RemoteURL, "refs/heads/"+cfg.Branch)
		if err != nil && git.ExitCode(err) != 2 {
			return fmt.Errorf("cannot reach the remote: %w", err)
		}
		remoteHasBranch = err == nil
		if !remoteEmpty && !remoteHasBranch {
			return fmt.Errorf("the remote has content but no branch %q; set the right branch with: lithos init --reconfigure", cfg.Branch)
		}
	}

	if _, err := os.Lstat(filepath.Join(dir, ".git")); errors.Is(err, fs.ErrNotExist) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		if remoteHasBranch {
			if len(entries) > 0 {
				return fmt.Errorf("%s already has files and so does the remote; move the local files away, re-run lithos init, then copy them back in", dir)
			}
			if _, err := repo.Run("clone", "--branch", cfg.Branch, "--", cfg.RemoteURL, dir); err != nil {
				return err
			}
			say("Cloned existing vaults into %s", dir)
			return nil
		}
		if err := rejectNestedRepos(dir); err != nil {
			return err
		}
		if _, err := repo.Run("init"); err != nil {
			return err
		}
		if _, err := repo.Run("symbolic-ref", "HEAD", "refs/heads/"+cfg.Branch); err != nil {
			return err
		}
		say("Created vaults repository in %s", dir)
	} else if err != nil {
		return err
	} else {
		say("Vaults repository already exists in %s", dir)
	}

	branch, err := repo.Run("symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil || branch != cfg.Branch {
		return fmt.Errorf("%s is not on branch %q; switch to it and re-run", dir, cfg.Branch)
	}

	if cfg.RemoteURL != "" {
		origin, err := repo.Run("config", "--get", "remote.origin.url")
		switch {
		case err != nil && git.ExitCode(err) != 1:
			return err
		case origin == "":
			if _, err := repo.Run("remote", "add", "origin", cfg.RemoteURL); err != nil {
				return err
			}
		case origin != cfg.RemoteURL:
			return fmt.Errorf("origin in %s is %s, not %s; if the change is intended run: git -C '%s' remote set-url origin '%s'",
				dir, origin, cfg.RemoteURL, dir, cfg.RemoteURL)
		}
	}

	if _, err := repo.Run("rev-parse", "--verify", "--quiet", "HEAD"); err != nil {
		if remoteHasBranch {
			return fmt.Errorf("%s is a repository without commits but the remote has content; move it away and re-run", dir)
		}
		ignore := filepath.Join(dir, ".gitignore")
		if _, err := os.Lstat(ignore); errors.Is(err, fs.ErrNotExist) {
			if err := os.WriteFile(ignore, []byte(gitignore), 0o644); err != nil {
				return err
			}
		}
		if _, err := repo.Run("add", "-A"); err != nil {
			return err
		}
		if _, err := repo.Run("commit", "-m", "Initial commit"); err != nil {
			return err
		}
		say("Made the initial commit")
	}

	if cfg.RemoteURL != "" && remoteEmpty {
		if _, err := repo.Run("push", "-u", "origin", cfg.Branch); err != nil {
			return err
		}
		say("Pushed to %s", cfg.RemoteURL)
	}
	return nil
}

// rejectNestedRepos stops git from recording a vault that is itself a
// repository as a bare link, which would silently leave its notes unsynced.
func rejectNestedRepos(dir string) error {
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Name() == ".git" {
			return fmt.Errorf("%s is its own git repository, so its notes would not sync; remove its .git first", filepath.Dir(p))
		}
		return nil
	})
}
