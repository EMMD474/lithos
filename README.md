# obsidian-storage

A self-hosted, Git-based sync solution for Obsidian vaults. Clone this repo on any device, open the vault in Obsidian, and let `sync.sh` keep everything in sync automatically via cron.

No third-party sync service required — your Git remote is the single source of truth.

---

## Quick Start

### 1. Clone the repository

```bash
git clone <remote-url> ~/Workstation/projects/obsidian-storage
```

### 2. Make the sync script executable

```bash
chmod +x ~/Workstation/projects/obsidian-storage/sync.sh
```

### 3. Open your vault in Obsidian

In Obsidian, choose **Open folder as vault** and select:

```
~/Workstation/projects/obsidian-storage/vaults/<vault-name>
```

### 4. Set up the cron job

```bash
crontab -e
```

Add this line (syncs every 5 minutes):

```
*/5 * * * * /home/<user>/Workstation/projects/obsidian-storage/sync.sh
```

### 5. Check the log

```bash
tail -f ~/.obsidian-sync.log
```

---

## How It Works

`sync.sh` runs on a cron schedule and:

1. Pulls remote changes (`git pull --rebase`).
2. Stages all local changes (`git add -A`).
3. Commits with a timestamped message including the hostname.
4. Pushes to the remote.

If a conflict occurs, the script aborts and logs the error. See [design.md](design.md) for conflict resolution steps.

---

## Repository Layout

```
obsidian-storage/
├── README.md           # This file
├── design.md           # Full design document
├── sync.sh             # Sync script (run by cron)
├── .gitignore
└── vaults/
    └── <vault-name>/   # Open this folder in Obsidian
```

---

## SSH Authentication

Cron runs without a terminal, so password-based Git auth will fail. Set up an SSH key and add it to your remote (GitHub, Gitea, etc.):

```bash
ssh-keygen -t ed25519 -C "obsidian-sync"
cat ~/.ssh/id_ed25519.pub   # add this to your remote's SSH keys
```

---

## More Details

See [design.md](design.md) for the full design, conflict handling, security notes, and future ideas.
