# AGENTS.md

`lithos` is a public, cross-platform Go + Cobra CLI for syncing Obsidian vaults via Git. Users' notes live in a **separate private repository**; this repo contains only tooling. Never commit vault data, the user config, or credentials here.

## Current state: scaffolding, not a working tool

- `cmd/lithos/main.go` is an empty `func main() {}`.
- `internal/{config,git,scheduler,vault}/` contain only `.gitkeep`.
- `scripts/sync.sh` and `scripts/sync.bat` are comment-only stubs.
- There is no `go.mod`/`go.sum`, no tests, no CI, Makefile, or linter config.

`design.md` is the authoritative spec for CLI surface, config schema, and sync behavior. `README.md` is user-facing documentation of the intended product. `CLAUDE.md` is an older project summary that can drift. Verify claims against code/config, not prose.

## Setup, build, verify

```bash
# Required once before any build/test: the repo ships without a module.
go mod init github.com/EMMD474/lithos   # path is fixed by README install instructions
go get github.com/spf13/cobra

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
- `internal/git` — shell wrapper for the sync sequence (`pull --rebase` → `add -A` → conditional commit → push).
- `internal/scheduler` — cron via `crontab` on Linux/macOS; `schtasks` task named `ObsidianSync` on Windows.
- `internal/vault` — creates/lists subdirectories under `vaults_dir`.
- `scripts/` — installed as standalone files. Cron and Task Scheduler invoke them directly, so they **must work without the Go binary installed**.

## Non-obvious constraints

- The sync sequence exists in three implementations: Go (`internal/git`), `scripts/sync.sh`, and `scripts/sync.bat`. Keep them behaviorally identical and change all three together. A failed pull must abort the rebase, log, and exit non-zero — never auto-resolve conflicts.
- Script dependency rule: `sync.sh` parses JSON with `jq` (design specifies a `grep` fallback); `sync.bat` uses PowerShell `ConvertFrom-Json`. Do not add Go or `jq` requirements to the Windows path.
- Config keys are snake_case: `vaults_dir`, `remote_url`, `branch`, `sync_interval_minutes`, `log_file`.
- Config lives at the legacy path `obsidian-sync/config.json` (`~/.config/...`, honoring `XDG_CONFIG_HOME`; `%APPDATA%` on Windows) even though the project is now `lithos`. Keep this path consistent across Go, both scripts, and docs; don't rename it without a migration.
- Config is written with `chmod 600` on Unix and never contains credentials — auth is SSH-only.
- `lithos init` must be idempotent: detect completed steps and skip them on re-run.
- Cron install must remove existing `lithos`/`sync.sh` entries before adding one, to avoid duplicate jobs.
- The vault repo's generated `.gitignore` ignores `**/.obsidian/workspace*.json` and OS junk, but commits the rest of `.obsidian/` so plugins/config sync between devices.

## Testing cautions

- No test harness exists yet. Add table-driven tests next to each package; for git/scheduler code use temp dirs, `t.TempDir()`, and local bare remotes.
- Never run `lithos init`, `sync`, or `scheduler install` against the developer's real environment: they write `~/.config`, edit the real `crontab`, and touch the real vaults repo. Exercise them with a temporary `HOME`/`XDG_CONFIG_HOME`/`APPDATA`, or assert on constructed commands instead of executing.
