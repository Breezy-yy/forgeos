#!/bin/sh
# First-run setup, idempotent. Creates the dashboard password on first boot and
# prepares the state directory. Runs as root before the dashboard and session.
set -u

PW_FILE=/etc/macro/dashboard.pw
INITIAL_FILE=/var/lib/macro/dashboard-initial-password
STATE_DIR=/var/lib/macro

install -d -m 0755 /etc/macro
install -d -m 0750 "$STATE_DIR"

if id macro >/dev/null 2>&1; then
    chown macro:macro "$STATE_DIR"
fi

if [ -s "$PW_FILE" ]; then
    exit 0
fi

# Generate an initial password, persist its hash, and leave the plaintext once
# for the operator to read (over SSH/console). The operator should change it
# with `macro-dashboard-set-password` afterwards.
PW="$(head -c 12 /dev/urandom | base64 | tr -d '/+=' | cut -c1-12)"
HASH="$(printf '%s' "$PW" | /usr/local/bin/macro-dashboard hash-password)"
if [ -z "$HASH" ]; then
    echo "macro-setup: failed to hash dashboard password" >&2
    exit 1
fi

printf '%s\n' "$HASH" > "$PW_FILE"
chmod 0640 "$PW_FILE"
if id macro >/dev/null 2>&1; then
    chown root:macro "$PW_FILE"
fi

if [ -n "$INITIAL_FILE" ]; then
    printf '%s\n' "$PW" > "$INITIAL_FILE"
    chmod 0600 "$INITIAL_FILE"
    if id macro >/dev/null 2>&1; then
        chown macro:macro "$INITIAL_FILE"
    fi
fi

logger -t macro-setup "Initial dashboard password written to $INITIAL_FILE"
exit 0
