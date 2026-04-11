# obsidian-sync

A cross-platform, self-hosted Obsidian vault sync tool powered by Git.

**Your vault data stays in a separate private repository** — this repo is safe to fork, share, and modify.

---

## How It Works

```
[This repo — public]          CLI tool source + sync scripts + docs
[Your vaults repo — private]  your Obsidian notes, synced via Git
```

A Go CLI (`obsync`) handles interactive setup and config. Lightweight Bash/Batch scripts handle automatic background sync via the OS scheduler (cron on Linux/macOS, Task Scheduler on Windows).

---

## Stack

| Component | Technology |
|-----------|-----------|
| Setup CLI | Go + [Cobra](https://github.com/spf13/cobra) |
| Linux/macOS sync | Bash (`scripts/sync.sh`) |
| Windows sync | Batch (`scripts/sync.bat`) |
| Scheduler | cron (Linux/macOS) · Task Scheduler (Windows) |
| Vault storage | Your own private Git repo |

---

## Install

**Option A — via Go toolchain (recommended)**
```bash
go install github.com/<user>/obsidian-sync/cmd/obsync@latest
```

**Option B — build from source**
```bash
git clone <this-repo-url>
cd obsidian-sync
go build -o obsync ./cmd/obsync
```

---

## Quick Start

```bash
obsync init
```

The interactive setup will:
1. Ask where to store your vaults (default: `~/obsidian-vaults`)
2. Ask for the URL of your private vaults Git repo
3. Scaffold the vaults repo and push an initial commit
4. Check for an SSH key (required for unattended sync)
5. Install a cron job (Linux/macOS) or Task Scheduler task (Windows)

Then open Obsidian and add a vault pointing to any subdirectory inside your vaults directory.

---

## Commands

| Command | Description |
|---------|-------------|
| `obsync init` | One-time interactive setup |
| `obsync sync` | Manually trigger a sync now |
| `obsync status` | Show config, scheduler, last sync, pending changes |
| `obsync vault add <name>` | Create a new vault subdirectory |
| `obsync vault list` | List all vaults |
| `obsync config show` | Print current config |
| `obsync config set <key> <value>` | Update a config value |
| `obsync scheduler install` | (Re-)install the OS scheduler entry |
| `obsync scheduler remove` | Remove the OS scheduler entry |

---

## Adding a New Device

```bash
# install obsync (see Install above), then:
obsync init
# enter the same private vaults repo URL — your notes will be pulled automatically
```

---

## SSH Authentication

Cron and Task Scheduler run without a terminal — SSH key auth is required:

```bash
ssh-keygen -t ed25519 -C "obsidian-sync-$(hostname)"
cat ~/.ssh/id_ed25519.pub   # add this to your Git host's SSH key settings
ssh -T git@github.com       # verify before relying on the scheduler
```

`obsync init` will warn you if no SSH key is detected.

---

## More Details

See [design.md](design.md) for the full architecture, script internals, conflict resolution, and security notes.
