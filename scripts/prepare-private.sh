#!/bin/sh
# Stage the user-supplied Revolution Macro Linux Flatpak into the private build
# input. This file must not be committed to version control.
#
#   MACRO_REVO=/path/to/RevolutionMacro.flatpak scripts/prepare-private.sh
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DEST="$ROOT/image/private"
SRC="${MACRO_REVO:-$HOME/Downloads/RevolutionMacro.flatpak}"
EXPECTED_SHA="${MACRO_REVO_SHA:-2e9b582f0a97f6d177038cc177019999d9b7dc3fa998151cf5d5691a35da358b}"

mkdir -p "$DEST"

if [ ! -f "$SRC" ]; then
    echo "error: Revolution Macro Flatpak not found at $SRC" >&2
    echo "Set MACRO_REVO=/path/to/RevolutionMacro.flatpak" >&2
    exit 1
fi

echo "Verifying checksum of $SRC ..."
echo "$EXPECTED_SHA  $SRC" | sha256sum -c - >/dev/null

install -m 0644 "$SRC" "$DEST/RevolutionMacro.flatpak"
echo "Staged Revolution Macro Flatpak into: $DEST"
