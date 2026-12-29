#!/bin/sh
# Flatpak provisioning: installs Sober (Flathub) and the private Revolution
# Macro bundle, then applies X11-only overrides for the macro user.
# Runs as root; systemd restarts it on failure until it converges.
set -u

. /usr/local/libexec/macro/common.sh

MARK=/var/lib/macro/provisioned
[ -f "$MARK" ] && exit 0

command -v flatpak >/dev/null 2>&1 || { log "provision: flatpak not installed yet"; exit 1; }

# Wait (bounded) for DNS/reachability.
ok=0
i=0
while [ "$i" -lt 60 ]; do
    if getent hosts flathub.org >/dev/null 2>&1; then ok=1; break; fi
    i=$((i + 1))
    sleep 2
done
[ "$ok" = 1 ] || { log "provision: no network yet"; exit 1; }

flatpak remote-add --system --if-not-exists flathub \
    https://flathub.org/repo/flathub.flatpakrepo 2>&1 | logger -t macro-provision

# Revolution runtime first so the private/public bundle can be installed.
flatpak install --system --noninteractive --assumeyes flathub \
    org.gnome.Platform/x86_64/49 2>&1 | logger -t macro-provision

flatpak install --system --noninteractive --assumeyes flathub \
    org.vinegarhq.Sober 2>&1 | logger -t macro-provision

# Revolution Macro is closed-source and not redistributable inside a public
# ISO. Private builds may embed the bundle at
# /usr/local/lib/macro/private/RevolutionMacro.flatpak; public images download
# the pinned official release from GitHub at first boot and verify its SHA-256.
REVO_URL="https://github.com/nosyliam/revolution-macro/releases/download/v0.9d-hotfix7/RevolutionMacro.flatpak"
REVO_SHA="03b3c16bf93f73b501087037c28b02e18d31796e0995b5f1db544dcfcf2ce49c"
REVO=/usr/local/lib/macro/private/RevolutionMacro.flatpak
if [ ! -f "$REVO" ]; then
    REVO=/var/lib/macro/RevolutionMacro.flatpak
    if [ ! -f "$REVO" ]; then
        if curl -fsSL --retry 5 --connect-timeout 20 -o "$REVO.part" "$REVO_URL" 2>&1 | logger -t macro-provision \
           && echo "$REVO_SHA  $REVO.part" | sha256sum -c - >/dev/null 2>&1 \
           && mv "$REVO.part" "$REVO"; then
            log "provision: downloaded official Revolution Macro release"
        else
            rm -f "$REVO.part"
            log "provision: Revolution Macro download failed; will retry"
            exit 1
        fi
    fi
fi
flatpak install --system --noninteractive --assumeyes --bundle "$REVO" 2>&1 | logger -t macro-provision

if id macro >/dev/null 2>&1; then
    export HOME=/home/macro
    runuser -u macro -- env HOME=/home/macro XDG_DATA_HOME=/home/macro/.local/share \
        flatpak override --user --socket=x11 --nosocket=wayland \
        --unset-env=WAYLAND_DISPLAY --env=GDK_BACKEND=x11 --env=XDG_SESSION_TYPE=x11 \
        com.revolutionmacro.RevolutionMacro 2>&1 | logger -t macro-provision

    runuser -u macro -- env HOME=/home/macro XDG_DATA_HOME=/home/macro/.local/share \
        flatpak override --user --socket=x11 --nosocket=wayland \
        --unset-env=WAYLAND_DISPLAY --env=SDL_VIDEODRIVER=x11 --env=GDK_BACKEND=x11 \
        org.vinegarhq.Sober 2>&1 | logger -t macro-provision

    # Headless session has no audio daemon; Sober would abort mid-game without a
    # dummy driver when Revolution re-launches it with --clear-env.
    runuser -u macro -- env HOME=/home/macro XDG_DATA_HOME=/home/macro/.local/share \
        flatpak override --user --env=SDL_AUDIODRIVER=dummy --env=SDL_AUDIO_DRIVER=dummy \
        org.vinegarhq.Sober 2>&1 | logger -t macro-provision

    # Low-end/performance Sober settings + allowlisted FastFlags.
    runuser -u macro -- env HOME=/home/macro \
        /usr/local/libexec/macro/apply-sober-low.sh 2>&1 | logger -t macro-provision || true
fi

# Optional first-boot NVIDIA support (see setup-nvidia.sh).
/usr/local/libexec/macro/setup-nvidia.sh 2>&1 | logger -t macro-provision || true

touch "$MARK"
log "provision: complete"
exit 0
