#!/bin/sh
# Fetch the official Voidstrap 2.0.0.0 amd64 package and stage it as a local
# package for the ISO build (image/config/packages.chroot). Voidstrap is
# GPL-3.0 software from https://github.com/KloBraticc/Voidstrap.
set -euo pipefail

URL="https://github.com/KloBraticc/Voidstrap/releases/download/v2.0.0.0/Voidstrap_2.0.0.0_amd64.deb"
SHA="5e40e59003e3927051062334e350d6f0ce26f87f37fd84933b23ea825ad8f962"

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DEST="$ROOT/image/config/packages.chroot"
DEB="$DEST/voidstrap_2.0.0.0_amd64.deb"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

mkdir -p "$DEST"

if [ -f "$DEB" ] && echo "$SHA  $DEB" | sha256sum -c - >/dev/null 2>&1; then
    echo "Voidstrap 2.0.0.0 already staged: $DEB"
    exit 0
fi

echo "Downloading Voidstrap 2.0.0.0 ..."
curl -fsSL --retry 3 -o "$TMP/voidstrap.deb" "$URL"

echo "Verifying checksum ..."
echo "$SHA  $TMP/voidstrap.deb" | sha256sum -c - >/dev/null

install -m 0644 "$TMP/voidstrap.deb" "$DEB"
echo "Staged Voidstrap package: $DEB"
