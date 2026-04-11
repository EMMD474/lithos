# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project

`lithos` — a cross-platform CLI tool (Go + Cobra) for syncing Obsidian vaults across devices via Git. Vault data lives in a **separate private repository** chosen by the user at setup time; this repo contains only tooling.

## Build & Run

```bash
# initialise module (first time only)
go mod init github.com/EMMD474/lithos

# build binary
go build -o lithos ./cmd/lithos

# install to $GOPATH/bin
go install ./cmd/lithos

# run directly
go run ./cmd/lithos <command>

# tests
go test ./...

# single package test
go test ./internal/config/
```

## Architecture

Two-layer design:

**Go CLI (`cmd/lithos/main.go` → `internal/`)**
- `internal/config/` — read/write `~/.config/obsidian-sync/config.json`; this file is the bridge between the public tooling repo and the user's private vaults repo
- `internal/git/` — wrapper around `git` shell commands (pull --rebase, add, commit, push)
- `internal/scheduler/` — installs/removes OS scheduler entries; cron on Linux/macOS via `crontab`, Task Scheduler on Windows via `schtasks`
- `internal/vault/` — creates and lists vault subdirectories inside the user's vaults repo

**Sync scripts (`scripts/`)**
- `sync.sh` — Bash; invoked by cron; reads config JSON with `jq`, runs git pull/commit/push
- `sync.bat` — Batch; invoked by Windows Task Scheduler; parses config JSON via PowerShell `ConvertFrom-Json`
- Scripts are intentionally thin — no logic that duplicates the Go CLI

**Config file** (`~/.config/obsidian-sync/config.json`, never committed):
```json
{
  "vaults_dir": "/home/user/obsidian-vaults",
  "remote_url": "git@github.com:user/private-vaults.git",
  "branch": "main",
  "sync_interval_minutes": 5,
  "log_file": "/home/user/.obsidian-sync.log"
}
```

## CLI Subcommands (Cobra)

| Command | Description |
|---------|-------------|
| `lithos init` | Interactive one-time setup — scaffolds vaults repo, writes config, installs scheduler |
| `lithos sync` | Manual sync trigger (same logic as the cron scripts) |
| `lithos status` | Shows config validity, scheduler state, last sync time, pending changes |
| `lithos vault add <name>` | Creates a subdirectory in the vaults repo |
| `lithos vault list` | Lists vault subdirectories |
| `lithos config show/set` | Reads or updates config values |
| `lithos scheduler install/remove` | Manages the OS scheduler entry independently of init |

## Key Design Constraints

- `lithos init` is idempotent — re-running it must detect existing state and skip completed steps.
- Sync logic (pull → stage → commit → push) must be identical between `lithos sync` and the Bash/Batch scripts.
- No credentials are ever stored in config — authentication is entirely via SSH keys.
- The config file must be created with `chmod 600` on Unix.
- `sync.sh` and `sync.bat` must function without the Go binary present at runtime (they are installed separately by `lithos init`).
