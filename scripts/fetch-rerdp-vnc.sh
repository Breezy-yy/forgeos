#!/bin/sh
# Fetch the ReRDP V1.3.5 patched TigerVNC Xvnc/vncviewer for Debian 13 and the
# source patch, and stage them for the image build.
#
# The binaries are built from TigerVNC (GPL-2.0+) with ReRDP's relative-pointer
# and GBM/DRI3 camera patches. ReRDP itself is PolyForm Noncommercial 1.0.0;
# for a personal appliance this is fine, but do not redistribute the result
# commercially without checking the licenses. The patch is kept for provenance.
set -euo pipefail

URL="https://github.com/mikikraw/ReRDP/releases/download/V1.3.5/ReRDP-Release-1.3.5.tar.gz"
SHA="ad56d1732fb5bc1f091c54db2fadc34f4590ad25ec897c7342c2af243c4f32f8"

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DEST="$ROOT/image/private/vnc"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

mkdir -p "$DEST"

echo "Downloading ReRDP V1.3.5 ..."
curl -fsSL "$URL" -o "$TMP/rerdp.tar.gz"

echo "Verifying checksum ..."
echo "$SHA  $TMP/rerdp.tar.gz" | sha256sum -c - >/dev/null

tar -xzf "$TMP/rerdp.tar.gz" -C "$TMP"
SRC="$TMP/ReRDP-Release-1.3.5/src/rerdp/data/camera/debian-13"

install -m 0755 "$SRC/Xvnc" "$DEST/Xvnc"
install -m 0755 "$SRC/vncviewer" "$DEST/vncviewer"
install -m 0644 "$TMP/ReRDP-Release-1.3.5/src/rerdp/data/camera/tigervnc-1.16.2-rerdp.patch" \
    "$DEST/tigervnc-1.16.2-rerdp.patch"

if ! strings "$DEST/Xvnc" | grep -F RelativePointer >/dev/null; then
    echo "error: staged Xvnc does not advertise RelativePointer" >&2
    exit 1
fi

echo "Staged patched Xvnc/vncviewer + patch into: $DEST"
