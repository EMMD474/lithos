#!/usr/bin/env bash
# lithos sync script: invoked by cron or a systemd user timer on Linux/macOS.
# Installed by `lithos init`. Must work without the lithos binary.
# Keep behaviour identical to internal/git/sync.go.
set -euo pipefail

# Schedulers provide a minimal PATH; include the usual Homebrew/local locations.
export PATH="$PATH:/usr/local/bin:/opt/homebrew/bin"
export LC_ALL=C GIT_TERMINAL_PROMPT=0

CONF="${XDG_CONFIG_HOME:-$HOME/.config}/obsidian-sync/config.json"
[ -f "$CONF" ] || { echo "Config not found at $CONF. Run: lithos init" >&2; exit 1; }

# Prints a string value from the config. The sed fallback expects one key per
# line, which is how lithos writes the file.
conf() {
    if command -v jq >/dev/null 2>&1; then
        jq -r --arg k "$1" '.[$k] // ""' "$CONF"
    else
        sed -n 's/^[[:space:]]*"'"$1"'"[[:space:]]*:[[:space:]]*"\(.*\)"[[:space:]]*,\{0,1\}[[:space:]]*$/\1/p' "$CONF" |
            sed 's/\\\(["\\/]\)/\1/g'
    fi
}

VAULTS_DIR=$(conf vaults_dir)
REMOTE_URL=$(conf remote_url)
BRANCH=$(conf branch)
LOG=$(conf log_file)

for value in "$VAULTS_DIR" "$REMOTE_URL" "$BRANCH" "$LOG"; do
    [ -n "$value" ] || { echo "Config $CONF needs vaults_dir, remote_url, branch and log_file. Run: lithos init --reconfigure" >&2; exit 1; }
done

log() { echo "[$(date '+%Y-%m-%d %H:%M:%S')] $*" >> "$LOG"; }
fail() { log "ERROR: $*"; echo "lithos: $*" >&2; exit 1; }

cd "$VAULTS_DIR" 2>/dev/null || fail "cannot open vaults directory $VAULTS_DIR"

# `git add -A` in a subdirectory would stage the whole enclosing repository.
PREFIX=$(git rev-parse --show-prefix 2>>"$LOG") || fail "$VAULTS_DIR is not a git repository"
[ -z "$PREFIX" ] || fail "$VAULTS_DIR is not the root of its git repository"
GIT_DIR_PATH=$(git rev-parse --absolute-git-dir)

# Lock shared with `lithos sync`: a directory holding the owner's pid. It is
# stale if the owner is gone or it is over an hour old.
LOCK="$GIT_DIR_PATH/lithos-sync.lock"
if ! mkdir "$LOCK" 2>/dev/null; then
    OWNER=$(cat "$LOCK/pid" 2>/dev/null || true)
    if { [ -n "$OWNER" ] && ! kill -0 "$OWNER" 2>/dev/null; } ||
        [ -n "$(find "$LOCK" -maxdepth 0 -mmin +60 2>/dev/null)" ]; then
        rm -rf "$LOCK"
    fi
    if ! mkdir "$LOCK" 2>/dev/null; then
        log "Another sync is running, skipped."
        exit 0
    fi
fi
trap 'rm -rf "$LOCK"' EXIT
echo $$ > "$LOCK/pid"

log "--- Sync start ---"

# Committing now would publish conflict markers from a half-finished merge.
for state in rebase-merge rebase-apply MERGE_HEAD CHERRY_PICK_HEAD REVERT_HEAD; do
    [ ! -e "$GIT_DIR_PATH/$state" ] || fail "a merge or rebase is in progress in $VAULTS_DIR, finish or abort it first"
done
CURRENT=$(git symbolic-ref --quiet --short HEAD || true)
[ "$CURRENT" = "$BRANCH" ] || fail "$VAULTS_DIR is on '${CURRENT:-a detached HEAD}', expected '$BRANCH'"

git add -A >> "$LOG" 2>&1 || fail "git add failed"
if git diff --cached --quiet; then
    log "No local changes."
else
    git commit -m "sync: $(date '+%Y-%m-%d %H:%M:%S') [$(uname -n)]" >> "$LOG" 2>&1 || fail "commit failed"
    log "Committed local changes."
fi

# Rebasing would drop an unpushed merge commit, and with it the user's manual
# conflict resolution, so merge in that case.
MERGES=$(git rev-list --merges --max-count=1 HEAD --not --remotes=origin 2>>"$LOG") || fail "cannot read history"
if [ -n "$MERGES" ]; then
    PULL=(--no-rebase --ff --no-edit)
else
    PULL=(--rebase)
fi
if ! git pull "${PULL[@]}" origin "$BRANCH" >> "$LOG" 2>&1; then
    ABORT=""
    if [ -e "$GIT_DIR_PATH/rebase-merge" ] || [ -e "$GIT_DIR_PATH/rebase-apply" ]; then
        ABORT=rebase
    elif [ -e "$GIT_DIR_PATH/MERGE_HEAD" ]; then
        ABORT=merge
    fi
    if [ -n "$ABORT" ]; then
        git "$ABORT" --abort >> "$LOG" 2>&1 || true
        fail "remote changes conflict with local ones, resolve manually in $VAULTS_DIR"
    fi
    fail "pull failed, see $LOG"
fi

git push origin "$BRANCH" >> "$LOG" 2>&1 || fail "push failed, see $LOG"
log "--- Sync complete ---"
