# obsidian-sync

A public, self-hosted tooling kit for syncing Obsidian vaults across devices using Git.

**Your vault data stays in a separate private repository** — this repo contains only scripts and documentation, so it is safe to fork and share.

---

## How It Works

```
[This repo — public]      scripts + docs only, zero personal data
[Your vaults repo — private]  your actual Obsidian notes, synced via Git
```

`setup.sh` (run once after cloning) creates your private vaults repo wherever you choose, links the two repos via a local config file, and installs a cron job. After that, `sync.sh` runs automatically on a schedule to push and pull changes.

---

## Quick Start

### 1. Clone this repo

```bash
git clone <this-repo-url> ~/obsidian-sync
```

### 2. Make scripts executable

```bash
chmod +x ~/obsidian-sync/setup.sh ~/obsidian-sync/sync.sh
```

### 3. Run setup

```bash
~/obsidian-sync/setup.sh
```

Setup will:
- Ask where you want your vaults stored (e.g. `~/obsidian-vaults`)
- Initialise a Git repo there with an Obsidian-appropriate `.gitignore`
- Ask for the URL of your **private** remote repo and push the initial commit
- Write a local config to `~/.obsidian-sync.conf`
- Install a cron job to sync automatically

### 4. Open Obsidian

Add a vault pointing to a subdirectory inside your vaults directory:

```
~/obsidian-vaults/<vault-name>/
```

### 5. Monitor sync activity

```bash
tail -f ~/.obsidian-sync.log
```

---

## Adding a New Device

1. Install Git and Obsidian.
2. Clone this public repo and repeat steps 2–4 above.
3. When prompted for the remote URL during setup, use the same private vaults repo URL — setup will pull your existing vault data down automatically.

---

## SSH Authentication

Cron runs without a terminal so password auth will not work. Set up an SSH key and register it with your Git host:

```bash
ssh-keygen -t ed25519 -C "obsidian-sync"
cat ~/.ssh/id_ed25519.pub   # add to GitHub/Gitea SSH key settings
ssh -T git@github.com       # verify before relying on cron
```

---

## Files

| File | Purpose |
|------|---------|
| `setup.sh` | One-time setup: creates vaults repo, installs cron |
| `sync.sh` | Periodic sync: pull → commit → push (run by cron) |
| `design.md` | Full design document and architecture details |
| `~/.obsidian-sync.conf` | Local config (path to your vaults repo, not in this repo) |

---

## More Details

See [design.md](design.md) for the full architecture, conflict resolution guide, security notes, and future ideas.
