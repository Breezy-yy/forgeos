#!/bin/sh
# Build the dashboard binary and place it into the image includes tree.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="$ROOT/image/config/includes.chroot/usr/local/bin/macro-dashboard"

cd "$ROOT/dashboard"
export GOMAXPROCS=6
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o "$OUT" .
echo "Built $OUT"
