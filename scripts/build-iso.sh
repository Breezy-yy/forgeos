#!/bin/sh
# Build the ForgeOS hybrid ISO. Requires Docker and network access.
#
# Prereqs:
#   scripts/fetch-rerdp-vnc.sh                       (patched Xvnc/vncviewer)
#   scripts/fetch-voidstrap.sh                       (Voidstrap 2.0 local package)
#   MACRO_REVO=... scripts/prepare-private.sh        (optional Revolution bundle)
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
IMAGE="$ROOT/image"
INCLUDES="$IMAGE/config/includes.chroot"
PKGCHROOT="$IMAGE/config/packages.chroot"

# 1. Build the dashboard binary.
"$ROOT/scripts/build-dashboard.sh"

# Take ownership back from the previous build (live-build runs as root and
# leaves source directories root owned, which would make staging fail).
sudo chown -R "$(id -u):$(id -g)" "$INCLUDES" "$IMAGE/config/includes.installer" \
    "$IMAGE/config/package-lists" "$IMAGE/auto" "$IMAGE/private" "$PKGCHROOT" 2>/dev/null || true

# 2. Make sure the Voidstrap local package is staged.
"$ROOT/scripts/fetch-voidstrap.sh"

# 3. Stage private assets into the includes tree.
# Public ISOs must not embed Revolution Macro (closed source, not
# redistributable). First boot provisioning downloads the pinned official
# release from GitHub instead. For a private ISO, set FORGEOS_INCLUDE_REVO=1
# and stage the bundle with scripts/prepare-private.sh.
install -d -m 0755 "$INCLUDES/usr/local/lib/macro/private"
rm -f "$INCLUDES/usr/local/lib/macro/private/RevolutionMacro.flatpak"
if [ "${FORGEOS_INCLUDE_REVO:-${MACRO_INCLUDE_REVO:-0}}" = "1" ] && [ -f "$IMAGE/private/RevolutionMacro.flatpak" ]; then
    install -m 0644 "$IMAGE/private/RevolutionMacro.flatpak" \
        "$INCLUDES/usr/local/lib/macro/private/RevolutionMacro.flatpak"
    echo "Private build: embedded Revolution Macro Flatpak"
else
    echo "Public build: Revolution Macro will be downloaded at first boot (not embedded)"
fi

install -d -m 0755 "$INCLUDES/usr/local/lib/macro/vnc"
if [ -f "$IMAGE/private/vnc/Xvnc" ]; then
    install -m 0755 "$IMAGE/private/vnc/Xvnc" "$INCLUDES/usr/local/lib/macro/vnc/Xvnc"
    install -m 0755 "$IMAGE/private/vnc/vncviewer" "$INCLUDES/usr/local/lib/macro/vnc/vncviewer" 2>/dev/null || true
    install -m 0644 "$IMAGE/private/vnc/tigervnc-1.16.2-rerdp.patch" "$INCLUDES/usr/local/lib/macro/vnc/tigervnc-1.16.2-rerdp.patch" 2>/dev/null || true
else
    echo "warning: no patched Xvnc staged (run scripts/fetch-rerdp-vnc.sh); falling back to distro Xvnc" >&2
fi

# 3. Ensure executable bits survive the includes copy.
chmod +x "$ROOT/image/auto/config"
chmod +x "$INCLUDES/usr/local/bin/macro-dashboard" 2>/dev/null || true
chmod +x "$INCLUDES/usr/local/libexec/macro/session.sh" \
         "$INCLUDES/usr/local/libexec/macro/setup.sh" \
         "$INCLUDES/usr/local/libexec/macro/provision.sh" \
         "$INCLUDES/usr/local/libexec/macro/performance.sh" \
         "$INCLUDES/usr/local/libexec/macro/autotimezone.sh" \
         "$INCLUDES/usr/local/libexec/macro/apply-sober-low.sh" \
         "$INCLUDES/usr/local/libexec/macro/setup-nvidia.sh" \
         "$INCLUDES/usr/local/libexec/macro/launch-app.sh" \
         "$INCLUDES/usr/local/libexec/macro/common.sh"
chmod +x "$INCLUDES/usr/local/bin/macro-dashboard-set-password"

# 4. Build inside a Debian 13 container (live-build needs a Debian host).
# Ensure includes are root owned: live-build copies them into the image
# preserving ownership, and systemd ignores unit files not owned by root.
sudo chown -R root:root "$INCLUDES" "$IMAGE/config/includes.installer" \
    "$IMAGE/config/package-lists" "$PKGCHROOT"

docker run --rm --privileged \
    --cpus 6 \
    -v "$IMAGE":/build \
    -w /build \
    debian:13 \
    bash -c '
        set -euo pipefail
        export DEBIAN_FRONTEND=noninteractive
        # Cap compilation and squashfs/compression parallelism.
        export MAKEFLAGS=-j6
        export DEB_BUILD_OPTIONS=parallel=6
        export MKSQUASHFS_OPTIONS="${MKSQUASHFS_OPTIONS:--processors 6}"
        apt-get update -qq
        apt-get install -y -qq --no-install-recommends live-build xorriso >/dev/null
        lb clean >/dev/null 2>&1 || true
        lb config
        lb build 2>&1 | tee build.log
    '

# Restore user ownership of the source tree so it stays editable.
sudo chown -R "$(id -u):$(id -g)" "$INCLUDES" "$IMAGE/config/includes.installer" \
    "$IMAGE/config/package-lists" "$PKGCHROOT"

echo "Build complete. ISO: $IMAGE/forgeos-amd64.hybrid.iso"
