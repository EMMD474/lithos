# Obsidian Sync — Design Document

## Overview

This project is a **public** tooling repository. It contains scripts and documentation for setting up a Git-based Obsidian sync workflow. Your actual vault data lives in a **separate private repository**, created and configured by `setup.sh` at first run.

This separation means:
- Anyone can clone this repo and use the tooling without touching your notes.
- Your vault history stays in a private repo that only you control.

---

## Two-Repo Architecture

```
[Public repo]  obsidian-sync         — scripts, docs (this repo, shareable)
[Private repo] <user-chosen path>    — actual Obsidian vault data
```

A local config file (`~/.obsidian-sync.conf`) is written by `setup.sh` and stores the path to the private vaults repo. `sync.sh` reads this file at runtime — no hardcoded paths, no vault data ever touches the public repo.

---

## Goals

- Access the same Obsidian vault(s) on any device.
- Keep vault data in a user-controlled private repository.
- Public tooling repo is safe to share — contains zero personal data.
- Automatic, periodic sync with no manual intervention after setup.
- Conflict resolution that favors recency via Git rebase.
- Minimal dependencies: Git, Bash, cron.

---

## Repository Structure (Public Repo)

```
obsidian-sync/
├── README.md       # Setup instructions for new devices
├── design.md       # This file
├── setup.sh        # One-time setup script (run after cloning)
├── sync.sh         # Sync script invoked by cron
└── .gitignore
```

No `vaults/` directory exists here. All vault data is external.

---

## setup.sh — Design

Run once after cloning the public repo. Idempotent — safe to re-run.

### Steps

1. **Ask for a vaults directory.** Prompt the user for the path where the vaults repo should live (e.g. `~/obsidian-vaults`). Default suggested if they press Enter.
2. **Create the directory** if it does not exist.
3. **Initialise a Git repo** inside it (`git init`), unless one already exists.
4. **Create initial structure.** Add a `README.md` and a `.gitignore` tailored for Obsidian inside the vaults repo and make an initial commit.
5. **Ask for a remote URL.** The user provides the URL of their private remote repo (GitHub, Gitea, etc.). If left blank, a warning is printed and they can add it later via `git remote add origin <url>`.
6. **Set the remote** if provided (`git remote add origin <url>`).
7. **Write config.** Save the vaults path to `~/.obsidian-sync.conf`.
8. **Register the cron job.** Ask the user for a sync interval (default: 5 minutes) and install the cron entry for `sync.sh` automatically.
9. **Print next steps.** Tell the user which directory to open in Obsidian.

### Script Skeleton

```bash
#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CONF="$HOME/.obsidian-sync.conf"

echo "=== Obsidian Sync Setup ==="
echo ""

# Step 1 — choose vaults location
read -rp "Where should your vaults repo live? [$HOME/obsidian-vaults]: " VAULTS_DIR
VAULTS_DIR="${VAULTS_DIR:-$HOME/obsidian-vaults}"
VAULTS_DIR="${VAULTS_DIR/#\~/$HOME}"   # expand leading ~

# Step 2 — create directory
mkdir -p "$VAULTS_DIR"
echo "Using: $VAULTS_DIR"

# Step 3 — git init
cd "$VAULTS_DIR"
if [ ! -d ".git" ]; then
    git init
    echo "Initialised new Git repository."
else
    echo "Git repository already exists, skipping init."
fi

# Step 4 — initial structure
if [ ! -f "README.md" ]; then
    cat > README.md <<'EOF'
# My Obsidian Vaults

Private vault data managed by obsidian-sync.
Each subdirectory is a vault — open it in Obsidian.
EOF

    cat > .gitignore <<'EOF'
# Obsidian workspace state (device-specific, do not sync)
**/.obsidian/workspace.json
**/.obsidian/workspace-mobile.json

# OS artifacts
.DS_Store
Thumbs.db
desktop.ini
EOF

    git add -A
    git commit -m "init: initial vault repo structure"
    echo "Created initial structure."
fi

# Step 5 & 6 — remote
read -rp "Private remote URL (leave blank to configure later): " REMOTE_URL
if [ -n "$REMOTE_URL" ]; then
    if git remote get-url origin &>/dev/null; then
        git remote set-url origin "$REMOTE_URL"
    else
        git remote add origin "$REMOTE_URL"
    fi
    echo "Remote set to: $REMOTE_URL"
    git push -u origin main 2>/dev/null || git push -u origin master 2>/dev/null || \
        echo "WARNING: push failed — check remote access and try: git -C $VAULTS_DIR push -u origin main"
else
    echo "WARNING: No remote set. Sync will fail until you run:"
    echo "  git -C $VAULTS_DIR remote add origin <url>"
fi

# Step 7 — write config
cat > "$CONF" <<EOF
VAULTS_DIR=$VAULTS_DIR
EOF
echo "Config written to $CONF"

# Step 8 — cron
read -rp "Sync interval in minutes? [5]: " INTERVAL
INTERVAL="${INTERVAL:-5}"
CRON_LINE="*/$INTERVAL * * * * $SCRIPT_DIR/sync.sh >> \$HOME/.obsidian-sync.log 2>&1"
( crontab -l 2>/dev/null | grep -v "sync.sh"; echo "$CRON_LINE" ) | crontab -
echo "Cron job installed (every $INTERVAL minutes)."

# Step 9 — next steps
echo ""
echo "=== Setup complete ==="
echo ""
echo "Open Obsidian and add a vault pointing to a subdirectory of:"
echo "  $VAULTS_DIR"
echo ""
echo "For example, create $VAULTS_DIR/my-notes/ and open that in Obsidian."
echo "Check sync activity with: tail -f ~/.obsidian-sync.log"
```

---

## sync.sh — Design

Invoked by cron on every device. Reads `~/.obsidian-sync.conf` to locate the private vaults repo, then syncs it.

### Steps

1. Load `~/.obsidian-sync.conf`. Exit with an error if it is missing (setup not run).
2. `git pull --rebase origin main` — integrate remote changes first.
3. `git add -A` — stage all local edits.
4. `git commit` with a timestamp + hostname — only if there are staged changes.
5. `git push origin main` — publish local commits.

### Behaviour

- Fully unattended — no interactive prompts.
- All output appended to `~/.obsidian-sync.log` with timestamps.
- On rebase conflict: aborts the rebase, logs the error, exits non-zero. The user must resolve manually (see Conflict Handling below).

### Script Skeleton

```bash
#!/usr/bin/env bash
set -euo pipefail

CONF="$HOME/.obsidian-sync.conf"
LOG="$HOME/.obsidian-sync.log"
TIMESTAMP=$(date '+%Y-%m-%d %H:%M:%S')

log() { echo "[$TIMESTAMP] $*" >> "$LOG"; }

# Load config
if [ ! -f "$CONF" ]; then
    log "ERROR: $CONF not found. Run setup.sh first."
    exit 1
fi
source "$CONF"

cd "$VAULTS_DIR"

log "--- Sync start ---"

# Pull
if ! git pull --rebase origin main >> "$LOG" 2>&1; then
    log "ERROR: pull/rebase failed. Run: git -C $VAULTS_DIR rebase --abort"
    git rebase --abort 2>/dev/null || true
    exit 1
fi

# Commit local changes
git add -A
if git diff --cached --quiet; then
    log "No local changes."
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

`setup.sh` installs the cron job automatically. If you need to edit it manually:

```bash
crontab -e
```

Example entry (every 5 minutes):

```
*/5 * * * * /path/to/obsidian-sync/sync.sh >> $HOME/.obsidian-sync.log 2>&1
```

---

## Setting Up a New Device

1. Install Git and Obsidian.
2. Clone the **public** tooling repo:
   ```bash
   git clone <public-repo-url> ~/obsidian-sync
   ```
3. Make scripts executable:
   ```bash
   chmod +x ~/obsidian-sync/setup.sh ~/obsidian-sync/sync.sh
   ```
4. Run setup:
   ```bash
   ~/obsidian-sync/setup.sh
   ```
   When prompted for the remote URL, enter the URL of your **private** vaults repo. Setup will clone/pull it and install the cron job.
5. Open Obsidian and add a vault pointing to a subdirectory inside your vaults directory.

---

## Config File (`~/.obsidian-sync.conf`)

Written by `setup.sh`. Never committed to either repository.

```bash
VAULTS_DIR=/home/<user>/obsidian-vaults
```

This file is the bridge between the public tooling repo and the private vaults repo. It is machine-local — each device has its own copy pointing to wherever that device stores the vaults.

---

## .gitignore (Vaults Repo)

Created by `setup.sh` inside the vaults repo:

```
# Obsidian workspace state (device-specific)
**/.obsidian/workspace.json
**/.obsidian/workspace-mobile.json

# OS artifacts
.DS_Store
Thumbs.db
desktop.ini
```

`.obsidian/` plugin configs and theme settings **are** committed so all devices share the same Obsidian setup. Only per-device workspace layout files are excluded.

---

## Conflict Handling

Conflicts arise when two devices edit the same file between syncs. The sync script logs the error and aborts. To resolve:

```bash
cd ~/obsidian-vaults          # your vaults dir
git rebase --abort            # clear the failed rebase
git pull --no-rebase          # fall back to a merge commit
# open the conflicted file(s), resolve the markers, then:
git add <conflicted-files>
git commit
git push origin main
```

Keeping the sync interval short (5 min) minimises conflict likelihood.

---

## SSH Authentication

Cron has no terminal, so password-based Git auth will not work. Use SSH keys:

```bash
ssh-keygen -t ed25519 -C "obsidian-sync"
cat ~/.ssh/id_ed25519.pub   # paste this into your remote's SSH key settings
```

Test before relying on cron:

```bash
ssh -T git@github.com
```

---

## Security Considerations

- The public tooling repo contains zero personal data — safe to publish.
- Keep the vaults repo **private** on your Git host.
- Use SSH keys for authentication (no plaintext credentials).
- Vault notes are stored as plaintext in Git history. For highly sensitive content, consider `git-crypt` to encrypt files at rest in the repo.

---

## Future Ideas

- Per-vault `.gitignore` to exclude large media attachments (auto-skip files over a size threshold).
- Desktop notification on sync failure via `notify-send` (Linux) or `osascript` (macOS).
- Mobile sync via Termux + cron on Android, or via Working Copy on iOS.
- A `status.sh` helper to show last sync time, pending changes, and remote health at a glance.
