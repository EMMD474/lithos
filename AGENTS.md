# AGENTS.md

`lithos` is a public, cross-platform Go + Cobra CLI for syncing Obsidian vaults via Git. Users' notes live in a **separate private repository**; this repo contains only tooling. Never commit vault data, the user config, or credentials here.

## Current state

Working on Linux (and macOS, untested there): `init`, `sync`, `scheduler install/remove`, `scripts/sync.sh`.

Not written yet: `status`, `vault add/list`, `config show/set` (the key mapping exists as `config.Set`), and everything Windows (`scripts/sync.bat` is a stub, no `schtasks` backend). No CI or linter config.

`design.md` is the authoritative spec for CLI surface, config schema, and sync behavior. `README.md` is user-facing documentation of the intended product. `CLAUDE.md` imports this file. Verify claims against code/config, not prose.

## Setup, build, verify

```bash
go build -o lithos ./cmd/lithos
go install ./cmd/lithos
go run ./cmd/lithos <command>
```

```bash
gofmt -l .
go vet ./...
go test ./...

go test ./internal/config/                  # single package
go test ./internal/config -run TestName     # single test

# Windows scheduler/batch paths cannot execute here; at least verify they compile.
GOOS=windows go build ./cmd/lithos
```

There is no task runner; use the `go` commands directly.

## Wiring

- `cmd/lithos` — Cobra command tree; delegates all work to `internal/`.
- `internal/config` — sole owner of config JSON.
- `internal/git` — shell wrapper for the sync sequence (`add -A` → conditional commit → `pull --rebase` → push; committing first is required because git refuses to rebase with modified tracked files).
- `internal/scheduler` — cron when `crontab` exists, otherwise a systemd user timer (`lithos-sync.timer`; Arch/Omarchy ship no cron). Writes `sync.sh` next to the config. Windows (`schtasks` task `ObsidianSync`) is planned.
- `internal/vault` — `Setup` clones a populated remote or creates the repo and pushes to an empty one.
- `scripts/` — a Go package that embeds the scripts, so `go install` binaries carry them; installed as standalone files. Cron and Task Scheduler invoke them directly, so they **must work without the Go binary installed**.

## Non-obvious constraints

- The sync sequence exists in three implementations: Go (`internal/git`), `scripts/sync.sh`, and `scripts/sync.bat`. Keep them behaviorally identical and change all three together. A failed pull must abort the rebase, log, and exit non-zero — never auto-resolve conflicts.
- Script dependency rule: `sync.sh` parses JSON with `jq` (with a `sed` fallback that needs one key per line, as `config.Save` writes it); `sync.bat` uses PowerShell `ConvertFrom-Json`. Do not add Go or `jq` requirements to the Windows path.
- Config keys are snake_case: `vaults_dir`, `remote_url`, `branch`, `sync_interval_minutes`, `log_file`.
- Config lives at the legacy path `obsidian-sync/config.json` (`~/.config/...`, honoring `XDG_CONFIG_HOME`; `%APPDATA%` on Windows) even though the project is now `lithos`. Keep this path consistent across Go, both scripts, and docs; don't rename it without a migration.
- Config is written with `chmod 600` on Unix and never contains credentials — auth is SSH-only.
- `lithos init` must be idempotent: detect completed steps and skip them on re-run.
- Cron entries end in the marker `# lithos-sync`; only marked lines may be replaced or removed. A failing `crontab -l` counts as empty only for "no crontab for", otherwise the user's jobs would be overwritten.
- Go and `sync.sh` share a lock, `<git dir>/lithos-sync.lock` (a directory with a `pid` file; stale when the pid is dead or after an hour).
- Sync rebases, except when an unpushed merge commit exists: then it merges, because a rebase would drop the user's conflict resolution and conflict forever.
- Sync refuses to run during a merge or rebase (it would commit conflict markers), on the wrong branch, or when `vaults_dir` is not the repo root.
- The vault repo's generated `.gitignore` ignores `**/.obsidian/workspace*.json` and OS junk, but commits the rest of `.obsidian/` so plugins/config sync between devices.

## Testing cautions

- `internal/git/sync_test.go` runs each scenario against the Go code and `sync.sh` (with and without `jq`); add new sync behaviour there. Scheduler and CLI tests put fake `crontab`/`systemctl` first in `PATH` and use a temporary `HOME`.
- Never run `lithos init`, `sync`, or `scheduler install` against the developer's real environment: they write `~/.config`, edit the real `crontab`, and touch the real vaults repo. Exercise them with a temporary `HOME`/`XDG_CONFIG_HOME`/`APPDATA`, or assert on constructed commands instead of executing.
