package git

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/EMMD474/lithos/internal/config"
)

const (
	timeFormat   = "2006-01-02 15:04:05"
	staleLockAge = time.Hour
)

// Sync commits local changes, rebases onto the remote and pushes. Keep its
// behaviour identical to scripts/sync.sh. Progress goes to out; git's own
// output goes there too when verbose is set, and always to the log file.
func Sync(cfg config.Config, out io.Writer, verbose bool) (err error) {
	if err := cfg.Validate(); err != nil {
		return err
	}
	if cfg.RemoteURL == "" {
		return errors.New("no remote configured, run: lithos init --reconfigure")
	}
	logFile, err := os.OpenFile(cfg.LogFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer logFile.Close()
	log := func(msg string) {
		fmt.Fprintf(logFile, "[%s] %s\n", time.Now().Format(timeFormat), msg)
	}
	say := func(msg string) {
		log(msg)
		fmt.Fprintln(out, msg)
	}
	defer func() {
		if err != nil {
			log("ERROR: " + err.Error())
		}
	}()

	if _, err := os.ReadDir(cfg.VaultsDir); err != nil {
		return fmt.Errorf("cannot open vaults directory: %w", err)
	}
	quiet := Repo{Dir: cfg.VaultsDir}
	repo := Repo{Dir: cfg.VaultsDir, Out: logFile}
	if verbose {
		repo.Out = io.MultiWriter(logFile, out)
	}

	// `git add -A` in a subdirectory would stage the whole enclosing repository.
	prefix, err := quiet.Run("rev-parse", "--show-prefix")
	if err != nil {
		return fmt.Errorf("%s is not a git repository: %w", cfg.VaultsDir, err)
	}
	if prefix != "" {
		return fmt.Errorf("%s is not the root of its git repository", cfg.VaultsDir)
	}
	gitDir, err := quiet.Run("rev-parse", "--absolute-git-dir")
	if err != nil {
		return err
	}

	unlock, ok, err := lock(filepath.Join(gitDir, "lithos-sync.lock"))
	if err != nil {
		return err
	}
	if !ok {
		say("Another sync is running, skipped.")
		return nil
	}
	defer unlock()

	log("--- Sync start ---")

	// Committing now would publish conflict markers from a half-finished merge.
	for _, state := range []string{"rebase-merge", "rebase-apply", "MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD"} {
		if exists(filepath.Join(gitDir, state)) {
			return fmt.Errorf("a merge or rebase is in progress in %s, finish or abort it first", cfg.VaultsDir)
		}
	}
	current, _ := quiet.Run("symbolic-ref", "--quiet", "--short", "HEAD")
	if current != cfg.Branch {
		if current == "" {
			current = "a detached HEAD"
		}
		return fmt.Errorf("%s is on '%s', expected '%s'", cfg.VaultsDir, current, cfg.Branch)
	}

	if _, err := repo.Run("add", "-A"); err != nil {
		return err
	}
	switch _, err := quiet.Run("diff", "--cached", "--quiet"); {
	case err == nil:
		say("No local changes.")
	case ExitCode(err) == 1:
		host, _ := os.Hostname()
		msg := fmt.Sprintf("sync: %s [%s]", time.Now().Format(timeFormat), host)
		if _, err := repo.Run("commit", "-m", msg); err != nil {
			return err
		}
		say("Committed local changes.")
	default:
		return err
	}

	// Rebasing would drop an unpushed merge commit, and with it the user's
	// manual conflict resolution, so merge in that case.
	merges, err := quiet.Run("rev-list", "--merges", "--max-count=1", "HEAD", "--not", "--remotes=origin")
	if err != nil {
		return err
	}
	pull := []string{"pull", "--rebase", "origin", cfg.Branch}
	if merges != "" {
		pull = []string{"pull", "--no-rebase", "--ff", "--no-edit", "origin", cfg.Branch}
	}
	if _, err := repo.Run(pull...); err != nil {
		abort := ""
		if exists(filepath.Join(gitDir, "rebase-merge")) || exists(filepath.Join(gitDir, "rebase-apply")) {
			abort = "rebase"
		} else if exists(filepath.Join(gitDir, "MERGE_HEAD")) {
			abort = "merge"
		}
		if abort != "" {
			_, abortErr := repo.Run(abort, "--abort")
			return errors.Join(fmt.Errorf("remote changes conflict with local ones, resolve manually in %s", cfg.VaultsDir), abortErr)
		}
		return err
	}
	if _, err := repo.Run("push", "origin", cfg.Branch); err != nil {
		return err
	}
	log("--- Sync complete ---")
	fmt.Fprintln(out, "Sync complete.")
	return nil
}

// lock takes the lock shared with sync.sh: a directory holding the owner's pid.
func lock(dir string) (unlock func(), ok bool, err error) {
	err = os.Mkdir(dir, 0o755)
	if errors.Is(err, os.ErrExist) {
		if !stale(dir) {
			return nil, false, nil
		}
		if err := os.RemoveAll(dir); err != nil {
			return nil, false, err
		}
		if err = os.Mkdir(dir, 0o755); errors.Is(err, os.ErrExist) {
			return nil, false, nil
		}
	}
	if err != nil {
		return nil, false, err
	}
	unlock = func() { os.RemoveAll(dir) }
	if err := os.WriteFile(filepath.Join(dir, "pid"), []byte(strconv.Itoa(os.Getpid())+"\n"), 0o644); err != nil {
		unlock()
		return nil, false, err
	}
	return unlock, true, nil
}

func stale(dir string) bool {
	if info, err := os.Stat(dir); err == nil && time.Since(info.ModTime()) > staleLockAge {
		return true
	}
	if runtime.GOOS == "windows" { // no signal 0 there; rely on age
		return false
	}
	data, err := os.ReadFile(filepath.Join(dir, "pid"))
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		return false
	}
	p, err := os.FindProcess(pid)
	return err != nil || p.Signal(syscall.Signal(0)) != nil
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}
