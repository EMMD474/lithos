# lithos

A cross-platform, self-hosted Obsidian vault sync tool powered by Git.

**Your vault data stays in a separate private repository** — this repo is safe to fork, share, and modify.

---

> **Status:** `init`, `sync` and `scheduler` work on Linux. macOS is untested. `status`, `vault`, `config` and Windows support are not implemented yet.

## How It Works

```
[This repo — public]          CLI tool source + sync scripts + docs
[Your vaults repo — private]  your Obsidian notes, synced via Git
```

A Go CLI (`lithos`) handles interactive setup and config. Lightweight Bash/Batch scripts handle automatic background sync via the OS scheduler (cron or systemd on Linux/macOS, Task Scheduler on Windows).

---

## Stack

| Component | Technology |
|-----------|-----------|
| Setup CLI | Go + [Cobra](https://github.com/spf13/cobra) |
| Linux/macOS sync | Bash (`scripts/sync.sh`) |
| Windows sync | Batch (`scripts/sync.bat`) |
| Scheduler | cron or systemd user timer (Linux/macOS) · Task Scheduler (Windows) |
| Vault storage | Your own private Git repo |

---

## Structure

```
lithos/
├── cmd/lithos/main.go         CLI entry point
├── internal/
│   ├── config/                config read/write (JSON)
│   ├── git/                   git operations wrapper
│   ├── scheduler/             cron (Linux) / Task Scheduler (Windows)
│   └── vault/                 vault directory management
├── scripts/
│   ├── sync.sh                Linux/macOS cron sync script
│   └── sync.bat               Windows Task Scheduler sync script
├── design.md                  full design document
└── README.md
```

`~/.config/obsidian-sync/config.json` — written by `lithos init`, never committed to this repo.

---

## Install

**Option A — via Go toolchain (recommended)**
```bash
go install github.com/EMMD474/lithos/cmd/lithos@latest
```

**Option B — build from source**
```bash
git clone https://github.com/EMMD474/lithos.git
cd lithos
go build -o lithos ./cmd/lithos
```

---

## Quick Start

```bash
lithos init
```

The interactive setup will:
1. Ask where to store your vaults (default: `~/obsidian-vaults`)
2. Ask for the URL of your private vaults Git repo
3. Scaffold the vaults repo and push an initial commit
4. Check for an SSH key (required for unattended sync)
5. Install a cron job or systemd user timer (Linux/macOS) or Task Scheduler task (Windows)

Then open Obsidian and add a vault pointing to any subdirectory inside your vaults directory.

---

## Commands

| Command | Description |
|---------|-------------|
| `lithos init` | One-time interactive setup |
| `lithos sync` | Manually trigger a sync now |
| `lithos status` | Show config, scheduler, last sync, pending changes |
| `lithos vault add <name>` | Create a new vault subdirectory |
| `lithos vault list` | List all vaults |
| `lithos config show` | Print current config |
| `lithos config set <key> <value>` | Update a config value |
| `lithos scheduler install` | (Re-)install the OS scheduler entry |
| `lithos scheduler remove` | Remove the OS scheduler entry |

---

## Adding a New Device

```bash
# install lithos (see Install above), then:
lithos init
# enter the same private vaults repo URL — your notes will be pulled automatically
```

---

## SSH Authentication

Cron and Task Scheduler run without a terminal — SSH key auth is required:

```bash
ssh-keygen -t ed25519 -C "lithos-$(hostname)"
cat ~/.ssh/id_ed25519.pub   # add this to your Git host's SSH key settings
ssh -T git@github.com       # verify before relying on the scheduler
```

`lithos init` will warn you if no SSH key is detected.

---

## More Details

See [design.md](design.md) for the full architecture, script internals, conflict resolution, and security notes.
