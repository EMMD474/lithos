# Obsidian Sync — Design Document

## Overview

This project is a **public** tooling repository for syncing Obsidian vaults across devices using Git. It is split into two layers:

| Layer | Technology | Purpose |
|-------|-----------|---------|
| CLI setup tool (`lithos`) | Go + Cobra | Interactive setup, config management, vault management |
| Sync scripts | Bash (Linux/macOS), Batch (Windows) | Lightweight sync execution invoked by the OS scheduler |

Your actual vault data lives in a **separate private Git repository** — this repo contains zero personal data and is safe to publish.

---

## Two-Repo Architecture

```
[Public repo]   obsidian-sync        — CLI tool source, sync scripts, docs
[Private repo]  <user-chosen path>   — actual Obsidian vault data only
```

The Go CLI (`lithos`) writes a local config file on first run. The sync scripts read this config. Neither the config nor the vault data ever touches the public repo.

---

## Goals

- Cross-platform: Linux, macOS, Windows.
- Friendly interactive setup via a real CLI (no hand-editing config files).
- Vault data isolated in a user-controlled private repo.
- Automatic background sync via OS-native schedulers (cron / Task Scheduler).
- Manual sync available on all platforms via a single command.
- Minimal runtime dependencies: Git must be installed; Go only needed to build.

---

## Repository Structure

```
obsidian-sync/
├── cmd/
│   └── lithos/
│       └── main.go              # CLI entry point
├── internal/
│   ├── config/                  # Config read/write (JSON)
│   ├── git/                     # Git operations wrapper
│   ├── scheduler/               # Cron (Linux) / Task Scheduler (Windows) install
│   └── vault/                   # Vault directory management
├── scripts/
│   ├── sync.sh                  # Linux/macOS cron sync script
│   └── sync.bat                 # Windows Task Scheduler sync script
├── go.mod
├── go.sum
├── README.md
└── design.md
```

---

## Tech Stack

### Go + Cobra (CLI Tool)

**Why Go:**
- Single compiled binary — no runtime dependency after build.
- Cross-platform (compile for Linux, macOS, Windows from one codebase).
- Strong standard library: file I/O, OS detection, exec, JSON.
- Cobra gives professional CLI structure: subcommands, flags, `--help` auto-generation.

**Distribution options (user's choice):**
```bash
# Option A — install via Go toolchain (recommended)
go install github.com/<user>/lithos/cmd/lithos@latest

# Option B — clone and build
git clone <repo-url>
cd obsidian-sync
go build -o lithos ./cmd/lithos
```

After either option, `lithos` is available as a system command.

### Bash (`sync.sh`) — Linux / macOS

- Invoked by cron every N minutes.
- Reads config, pulls, commits, pushes.
- Logs to `~/.obsidian-sync.log`.
- Thin — all heavy logic lives in the Go CLI, which the script can also call.

### Batch (`sync.bat`) — Windows

- Invoked by Windows Task Scheduler.
- Same pull → commit → push logic, written for `cmd.exe`.
- Logs to `%USERPROFILE%\.obsidian-sync.log`.
- Manual sync: double-click or run from terminal.

---

## `lithos` CLI — Subcommands

### `lithos init`

One-time interactive setup. Guides the user through:

1. **Vaults directory** — prompts with a sensible default (`~/obsidian-vaults` on Linux/macOS, `%USERPROFILE%\obsidian-vaults` on Windows). Validates the path is writable.
2. **Private remote URL** — prompts for the Git remote of the private vaults repo. Validates it looks like a Git URL. Warns if blank (sync will not work without it).
3. **Branch name** — default `main`, configurable.
4. **Sync interval** — how often to sync in minutes (default: 5). Used when installing the scheduler.
5. **SSH key check** — detects whether an SSH key exists. If not, prints instructions to generate one and warns that cron/Task Scheduler auth will fail without it.
6. **Scaffold vaults repo** — creates the directory, `git init`, adds `.gitignore`, makes an initial commit, sets the remote, pushes.
7. **Install scheduler** — detects the OS and installs cron (Linux/macOS) or a Task Scheduler task (Windows) automatically.
8. **Write config** — saves everything to `~/.config/obsidian-sync/config.json`.

Re-running `lithos init` is safe — it detects existing state and skips steps already done.

---

### `lithos sync`

Manually trigger a sync. Identical logic to the cron/Task Scheduler scripts but invoked on demand. Useful for Windows users who want an immediate sync, or for testing.

```
lithos sync
lithos sync --verbose     # print each git operation
```

---

### `lithos status`

Show the current state of the sync setup at a glance:

```
lithos status
```

Output example:
```
Config:   ~/.config/obsidian-sync/config.json  ✓
Vaults:   ~/obsidian-vaults                    ✓  (3 vaults)
Remote:   git@github.com:user/vaults.git       ✓  reachable
Branch:   main
Scheduler: cron — every 5 min                  ✓  installed
Last sync: 2026-04-11 14:32:01 [laptop]        ✓
Pending:   2 uncommitted files
```

---

### `lithos vault add <name>`

Create a new vault subdirectory inside the vaults repo:

```
lithos vault add work-notes
```

- Creates `<vaults-dir>/work-notes/`
- Creates `<vaults-dir>/work-notes/.obsidian/` skeleton (optional, for plugin portability)
- Prints the path to open in Obsidian

---

### `lithos vault list`

List all vaults (subdirectories) in the vaults repo.

---

### `lithos config`

View or edit the current config:

```
lithos config show
lithos config set sync-interval 10
lithos config set vaults-dir /new/path
```

---

### `lithos scheduler install` / `lithos scheduler remove`

Explicitly install or remove the OS scheduler entry without re-running full init.

```
lithos scheduler install --interval 10
lithos scheduler remove
```

---

## Config File

Location: `~/.config/obsidian-sync/config.json` (Linux/macOS) / `%APPDATA%\obsidian-sync\config.json` (Windows)

```json
{
  "vaults_dir": "/home/user/obsidian-vaults",
  "remote_url": "git@github.com:user/private-vaults.git",
  "branch": "main",
  "sync_interval_minutes": 5,
  "log_file": "/home/user/.obsidian-sync.log"
}
```

- Never committed to either repo.
- No credentials stored — auth is handled entirely by SSH keys + the system SSH agent.

---

## Sync Logic (shared between `lithos sync`, `sync.sh`, `sync.bat`)

```
1. Load config — exit with clear error if missing (setup not run)
2. cd <vaults_dir>
3. git pull --rebase origin <branch>
     → on conflict: abort rebase, log error, exit non-zero
4. git add -A
5. if staged changes exist:
       git commit -m "sync: <timestamp> [<hostname>]"
6. git push origin <branch>
7. log success with timestamp
```

The Bash and Batch scripts implement this directly (no Go dependency at runtime). The `lithos sync` command runs the same logic through Go. This means:
- Linux/macOS: cron calls `sync.sh` (no Go required after setup)
- Windows: Task Scheduler calls `sync.bat` (no Go required after setup)
- Both platforms: `lithos sync` works anywhere for manual runs

---

## `sync.sh` — Linux / macOS

```bash
#!/usr/bin/env bash
set -euo pipefail

CONF="${XDG_CONFIG_HOME:-$HOME/.config}/obsidian-sync/config.json"
LOG=$(jq -r '.log_file' "$CONF")
VAULTS_DIR=$(jq -r '.vaults_dir' "$CONF")
BRANCH=$(jq -r '.branch' "$CONF")
TIMESTAMP=$(date '+%Y-%m-%d %H:%M:%S')

log() { echo "[$TIMESTAMP] $*" >> "$LOG"; }

[ -f "$CONF" ] || { echo "Config not found. Run: lithos init" >&2; exit 1; }

cd "$VAULTS_DIR"
log "--- Sync start ---"

if ! git pull --rebase origin "$BRANCH" >> "$LOG" 2>&1; then
    log "ERROR: rebase failed. Run: git -C $VAULTS_DIR rebase --abort"
    git rebase --abort 2>/dev/null || true
    exit 1
fi

git add -A
if git diff --cached --quiet; then
    log "No local changes."
else
    git commit -m "sync: $TIMESTAMP [$(hostname)]" >> "$LOG" 2>&1
    log "Committed local changes."
fi

git push origin "$BRANCH" >> "$LOG" 2>&1 && log "--- Sync complete ---" || { log "ERROR: push failed."; exit 1; }
```

> **Note:** `jq` is used to parse the JSON config. It is a common system tool. If unavailable, the script falls back to a simple `grep`-based parser.

---

## `sync.bat` — Windows

```batch
@echo off
setlocal

set CONF=%APPDATA%\obsidian-sync\config.json

:: Parse config with PowerShell (available on all modern Windows)
for /f "delims=" %%i in ('powershell -NoProfile -Command ^
    "(Get-Content '%CONF%' | ConvertFrom-Json).vaults_dir"') do set VAULTS_DIR=%%i

for /f "delims=" %%i in ('powershell -NoProfile -Command ^
    "(Get-Content '%CONF%' | ConvertFrom-Json).branch"') do set BRANCH=%%i

for /f "delims=" %%i in ('powershell -NoProfile -Command ^
    "(Get-Content '%CONF%' | ConvertFrom-Json).log_file"') do set LOG=%%i

for /f "delims=" %%i in ('powershell -NoProfile -Command ^
    "Get-Date -Format 'yyyy-MM-dd HH:mm:ss'"') do set TIMESTAMP=%%i

for /f "delims=" %%i in ('hostname') do set HOST=%%i

echo [%TIMESTAMP%] --- Sync start --- >> "%LOG%"

cd /d "%VAULTS_DIR%"

git pull --rebase origin %BRANCH% >> "%LOG%" 2>&1
if errorlevel 1 (
    echo [%TIMESTAMP%] ERROR: rebase failed. >> "%LOG%"
    git rebase --abort >nul 2>&1
    exit /b 1
)

git add -A

git diff --cached --quiet >nul 2>&1
if errorlevel 1 (
    git commit -m "sync: %TIMESTAMP% [%HOST%]" >> "%LOG%" 2>&1
    echo [%TIMESTAMP%] Committed local changes. >> "%LOG%"
) else (
    echo [%TIMESTAMP%] No local changes. >> "%LOG%"
)

git push origin %BRANCH% >> "%LOG%" 2>&1
if errorlevel 1 (
    echo [%TIMESTAMP%] ERROR: push failed. >> "%LOG%"
    exit /b 1
)

echo [%TIMESTAMP%] --- Sync complete --- >> "%LOG%"
```

---

## Scheduler Integration

### Linux / macOS — cron

`lithos scheduler install` runs:

```bash
( crontab -l 2>/dev/null | grep -v "lithos\|sync.sh"
  echo "*/<interval> * * * * /path/to/scripts/sync.sh"
) | crontab -
```

### Windows — Task Scheduler

`lithos scheduler install` runs (via Go `exec`):

```
schtasks /Create /TN "ObsidianSync" /TR "C:\path\to\sync.bat" /SC MINUTE /MO <interval> /F
```

To remove:
```
schtasks /Delete /TN "ObsidianSync" /F
```

---

## Setting Up a New Device

### First time (creating the vaults repo)

```bash
go install github.com/<user>/lithos/cmd/lithos@latest
lithos init
# follow the prompts
```

### Additional device (joining existing vaults repo)

```bash
go install github.com/<user>/lithos/cmd/lithos@latest
lithos init
# enter the same private remote URL — init will pull existing vaults
```

---

## `.gitignore` for the Vaults Repo

Created automatically by `lithos init`:

```gitignore
# Obsidian workspace state (device-specific — do not sync)
**/.obsidian/workspace.json
**/.obsidian/workspace-mobile.json

# OS artifacts
.DS_Store
Thumbs.db
desktop.ini
```

Plugin configs and theme settings inside `.obsidian/` **are** committed so all devices share the same Obsidian configuration.

---

## Conflict Handling

When two devices edit the same file between syncs:

1. The sync script/command logs an error and exits non-zero.
2. The OS scheduler will attempt again at the next interval.
3. If conflicts persist, the user resolves manually:

```bash
cd ~/obsidian-vaults
git rebase --abort
git pull --no-rebase          # merge instead of rebase
# resolve conflict markers in affected files
git add <files>
git commit
git push origin main
```

`lithos status` will show rebase-in-progress state and print the resolution steps.

---

## SSH Authentication

Required for unattended cron/Task Scheduler sync.

```bash
ssh-keygen -t ed25519 -C "obsidian-sync-<hostname>"
# add ~/.ssh/id_ed25519.pub to your Git host's SSH key settings
ssh -T git@github.com   # verify before relying on the scheduler
```

`lithos init` checks for an existing key and warns if none is found.

---

## Security

| Concern | Mitigation |
|---------|-----------|
| Vault data in public repo | Two-repo split — vault repo is always private |
| Credentials in config | None stored — auth via SSH keys only |
| Config file permissions | `lithos init` sets `chmod 600` on the config file |
| Plaintext notes in Git history | Use a private repo; optionally add `git-crypt` for at-rest encryption |
| Sync script injection | Config is JSON parsed by the Go binary, not `eval`'d by shell |

---

## Tool Name Candidates

| Name | Notes |
|------|-------|
| `lithos` | Short for "obsidian sync", already used throughout this doc — check pkg.go.dev for conflicts |
| `lithos` | Greek for stone (obsidian is volcanic glass) — unique, unlikely to conflict, reads well as a CLI command |
| `vaultsync` | Most self-documenting — anyone reading a crontab immediately knows what it does |
| `obsctl` | Follows the `*ctl` convention (kubectl, systemctl) — signals a control/management tool |

> Verify the chosen name is not already taken on [pkg.go.dev](https://pkg.go.dev) and GitHub before finalising.

---

## Future Ideas

- `lithos vault remove <name>` — safely archive and remove a vault.
- `lithos log` — pretty-print the sync log with filtering.
- Desktop notifications on sync failure (`notify-send` / `osascript` / Windows toast).
- Mobile sync: Termux + cron (Android), Working Copy (iOS).
- Pre-sync hook: run a user-defined script before committing (e.g. export Dataview queries).
- Large file handling: auto-add files over a size threshold to `.gitignore` or use Git LFS.
