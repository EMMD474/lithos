# Obsidian Sync — Design Document

## Overview

This project provides a self-hosted, Git-based sync solution for Obsidian vaults. Any device with Git and Obsidian installed can clone this repository and stay in sync by running a periodic sync script (`sync.sh`). There is no third-party sync service — the Git remote (e.g. GitHub, Gitea, a self-hosted server) is the single source of truth.

---

## Goals

- Access the same Obsidian vault(s) on any device.
- Automatic, periodic sync with no manual intervention.
- Conflict resolution that favors recency (last-write wins per file via Git merge).
- Minimal dependencies: Git, Bash, cron.

---

## Repository Structure

```
obsidian-storage/
├── README.md          # Setup instructions for new devices
├── design.md          # This file
├── sync.sh            # Sync script run by cron
├── .gitignore         # Exclude OS/Obsidian workspace state files
└── vaults/            # One sub-directory per vault
    └── <vault-name>/  # Vault root (open this folder in Obsidian)
        └── ...
```

> Each vault lives under `vaults/`. When adding Obsidian, point it at `vaults/<vault-name>` as the vault folder.

---

## sync.sh — Design

### Responsibilities

1. Pull remote changes (rebase to keep history linear).
2. Stage all local changes.
3. Commit with a timestamped message.
4. Push to remote.

### Behaviour

- Runs unattended — no interactive prompts.
- Uses `git pull --rebase` to avoid merge commits cluttering history.
- If a rebase conflict occurs, the script aborts the rebase, logs the error, and exits non-zero so cron can capture the failure. The user must resolve conflicts manually.
- All output is appended to a log file (`~/.obsidian-sync.log`) with timestamps.

### Script Skeleton

```bash
#!/usr/bin/env bash
set -euo pipefail

REPO_DIR="$HOME/Workstation/projects/obsidian-storage"
LOG="$HOME/.obsidian-sync.log"
TIMESTAMP=$(date '+%Y-%m-%d %H:%M:%S')

log() { echo "[$TIMESTAMP] $*" >> "$LOG"; }

cd "$REPO_DIR"

log "--- Sync start ---"

# Pull remote changes
if ! git pull --rebase origin main >> "$LOG" 2>&1; then
    log "ERROR: pull/rebase failed. Aborting rebase."
    git rebase --abort 2>/dev/null || true
    exit 1
fi

# Stage everything
git add -A

# Commit only if there are changes
if git diff --cached --quiet; then
    log "No local changes to commit."
else
    git commit -m "sync: $TIMESTAMP [$(hostname)]" >> "$LOG" 2>&1
    log "Committed local changes."
fi

# Push
if ! git push origin main >> "$LOG" 2>&1; then
    log "ERROR: push failed."
    exit 1
fi

log "--- Sync complete ---"
```

---

## Cron Job

Run `crontab -e` and add:

```
*/5 * * * * /home/<user>/Workstation/projects/obsidian-storage/sync.sh
```

This syncs every 5 minutes. Adjust the interval to taste.

To verify the job is running, check `~/.obsidian-sync.log`.

---

## Setting Up a New Device

1. Install Git and Obsidian.
2. Clone the repository:
   ```bash
   git clone <remote-url> ~/Workstation/projects/obsidian-storage
   ```
3. Make the sync script executable:
   ```bash
   chmod +x ~/Workstation/projects/obsidian-storage/sync.sh
   ```
4. Open Obsidian and add a vault, pointing to `vaults/<vault-name>` inside the cloned directory.
5. Add the cron job (see above).

---

## .gitignore Recommendations

```
# Obsidian workspace state (device-specific)
.obsidian/workspace.json
.obsidian/workspace-mobile.json

# OS artifacts
.DS_Store
Thumbs.db
desktop.ini

# Sync log (local only)
~/.obsidian-sync.log
```

> `.obsidian/` plugin configs and settings should be committed so all devices share the same plugin setup. Only the workspace layout files are excluded.

---

## Conflict Handling

Git conflicts arise when two devices edit the same file between syncs. The sync script aborts on conflict and logs the error. To resolve:

```bash
cd ~/Workstation/projects/obsidian-storage
git rebase --abort        # if rebase is in progress
git pull --no-rebase      # fall back to a merge
# resolve conflicts in the affected files
git add <conflicted-files>
git rebase --continue     # or git commit for merge
git push origin main
```

Keeping the sync interval short (5 min) minimises the chance of conflicts.

---

## Security Considerations

- Use SSH keys (not passwords) for the Git remote so cron can authenticate without interaction.
- If the remote is public, avoid storing sensitive data (passwords, API keys) in vault notes. Use a private repository.
- File content is stored in plaintext in Git history. For sensitive vaults, consider a private remote or Git-crypt.

---

## Future Ideas

- Per-vault `.gitignore` to exclude large attachments.
- A simple desktop notification on sync failure (e.g. via `notify-send`).
- Mobile sync via Termux + cron on Android.
