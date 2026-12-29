#!/bin/sh
# Headless Plasma X11 session on a TigerVNC Xvnc virtual display.
# Runs as the `macro` user inside a systemd PAM session (see
# /etc/systemd/system/macro-session.service and /etc/pam.d/macro-session).
set -u

. /usr/local/libexec/macro/common.sh

[ -f /etc/macro/env ] && . /etc/macro/env

: "${MACRO_RESOLUTION:=1920x1080}"
: "${MACRO_DISPLAY:=:1}"
export HOME="${HOME:-/home/macro}"
export XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}"
export DBUS_SESSION_BUS_ADDRESS="${DBUS_SESSION_BUS_ADDRESS:-unix:path=$XDG_RUNTIME_DIR/bus}"

# Wait briefly for the user D-Bus bus (pam_systemd starts the user manager).
i=0
while [ ! -S "$XDG_RUNTIME_DIR/bus" ]; do
    i=$((i + 1))
    [ "$i" -gt 100 ] && { echo "session.sh: no D-Bus user bus at $XDG_RUNTIME_DIR/bus" >&2; exit 1; }
    sleep 0.2
done

# Pick the patched Xvnc (camera/GPU support) when present, else the distro one.
XVNC=/usr/local/lib/macro/vnc/Xvnc
[ -x "$XVNC" ] || XVNC=/usr/bin/Xvnc

XA="$HOME/.Xauthority"
rm -f "$XA"
touch "$XA" && chmod 0600 "$XA"
xauth -f "$XA" add "$MACRO_DISPLAY" . "$(mcookie)"

# Known-good base Xvnc flags. Wait for the Intel/AMD/NVIDIA render node before
# starting Xvnc: at boot the service can race i915 (Xvnc then comes up without
# DRI3, and Roblox crashes at first present after login). Passing -rendernode
# explicitly guarantees hardware DRI3/GBM for the virtual display.
RN=""
i=0
while [ "$i" -lt 100 ]; do
    RN="$(detect_render_node)"
    [ -n "$RN" ] && break
    i=$((i + 1))
    sleep 0.2
done

set -- "$MACRO_DISPLAY" -geometry "$MACRO_RESOLUTION" -depth 24 -auth "$XA" \
       -SecurityTypes None -localhost -rfbport 5900 -AcceptPointerEvents
if [ -n "$RN" ] && "$XVNC" -help 2>&1 | grep -q -- '-rendernode'; then
    set -- "$@" -rendernode "$RN"
fi

"$XVNC" "$@" &
XVNC_PID=$!
trap 'kill "$XVNC_PID" 2>/dev/null || true' EXIT

# Wait for the X server to be ready.
i=0
while ! DISPLAY="$MACRO_DISPLAY" XAUTHORITY="$XA" xdpyinfo >/dev/null 2>&1; do
    i=$((i + 1))
    if [ "$i" -gt 200 ]; then
        echo "session.sh: Xvnc did not start" >&2
        exit 1
    fi
    kill -0 "$XVNC_PID" 2>/dev/null || exit 1
    sleep 0.2
done

export DISPLAY="$MACRO_DISPLAY"
export XAUTHORITY="$XA"
export XDG_SESSION_TYPE=x11
export XDG_SESSION_CLASS=user
export XDG_SESSION_DESKTOP=KDE
export XDG_CURRENT_DESKTOP=KDE

dbus-update-activation-environment --systemd \
    DISPLAY XAUTHORITY XDG_SESSION_TYPE XDG_SESSION_CLASS XDG_SESSION_DESKTOP XDG_CURRENT_DESKTOP \
    2>/dev/null || true
systemctl --user import-environment \
    DISPLAY XAUTHORITY XDG_SESSION_TYPE XDG_SESSION_CLASS XDG_SESSION_DESKTOP XDG_CURRENT_DESKTOP \
    2>/dev/null || true

# Never blank or DPMS-sleep the virtual display.
xset s off -dpms 2>/dev/null || true
xset s noblank 2>/dev/null || true
setxkbmap us 2>/dev/null || true

# Kill any leftover Plasma from a previous run. On a service restart KillMode
# does not reach Plasma's systemd user units (kwin_x11/plasmashell/ksmserver run
# in the user manager's cgroup), so startplasma-x11 would otherwise pop up
# "Plasma seems to be already running on this display."
pkill -u "$(id -u)" -f 'ksmserver|kwin_x11|plasmashell|startplasma-x11|xmessage' 2>/dev/null || true
sleep 1

exec startplasma-x11
