#!/bin/sh
# First-boot NVIDIA support: if an NVIDIA GPU is present and the proprietary
# driver is not installed yet, install it from Debian non-free (DKMS), enable
# nvidia-drm modeset, and install the matching Flathub GL extension so Sober
# uses the GPU. Requires Secure Boot disabled (unsigned DKMS module).
# A reboot is needed after installation; the macro session keeps working
# (software/other GPU) until then.
set -u

. /usr/local/libexec/macro/common.sh

MARK=/var/lib/macro/nvidia-setup

# Only act on NVIDIA hardware.
if ! lspci -nn 2>/dev/null | grep -qi 'NVIDIA'; then
    exit 0
fi
# Already installed and module loaded?
if command -v nvidia-smi >/dev/null 2>&1 && nvidia-smi >/dev/null 2>&1; then
    log "nvidia: driver already active"
    exit 0
fi
[ -f "$MARK" ] && exit 0

export DEBIAN_FRONTEND=noninteractive
log "nvidia: GPU detected, installing proprietary driver (this takes a few minutes)"
apt-get update -qq 2>&1 | logger -t macro-nvidia
if ! apt-get install -y -qq --no-install-recommends \
        nvidia-driver nvidia-vulkan-icd nvidia-egl-icd \
        linux-headers-amd64 dkms 2>&1 | logger -t macro-nvidia; then
    log "nvidia: driver installation failed (Secure Boot disabled? network?)"
    exit 1
fi

printf '%s\n' 'options nvidia_drm modeset=1' > /etc/modprobe.d/macro-nvidia.conf

# Install the matching Flatpak NVIDIA GL extension(s). The branch is the driver
# version with dots replaced by dashes, e.g. 550.163.01 -> nvidia-550-163-01.
VER="$(dpkg-query -W -f='${Version}' nvidia-driver 2>/dev/null | sed 's/-.*//')"
BRANCH="$(printf '%s' "$VER" | tr '.' '-')"
for REF in "org.freedesktop.Platform.GL.nvidia-${BRANCH}"; do
    if flatpak install --system --noninteractive --assumeyes flathub "$REF" 2>&1 | logger -t macro-nvidia; then
        log "nvidia: installed Flatpak GL extension $REF"
    else
        log "nvidia: Flatpak extension $REF unavailable; Sober may need manual GL setup"
    fi
done

install -d -m 0755 /var/lib/macro
printf '%s %s\n' "$VER" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" > "$MARK"
log "nvidia: driver $VER installed; reboot required"
exit 0
