#!/bin/sh
# Build and run the systemd integration-test container, then exercise the
# dashboard + Xvnc + Plasma session. Requires Docker.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
CTX="$ROOT/image/config"
NAME="forgeos-test"

docker build -q -t "$NAME" -f "$ROOT/image/test/Dockerfile" "$CTX"

CID="$(docker run -d --rm --privileged --cgroupns=host \
    --tmpfs /run --tmpfs /run/lock --tmpfs /tmp \
    -v /sys/fs/cgroup:/sys/fs/cgroup:rw \
    --name "$NAME" "$NAME")"

cleanup() { docker rm -f "$NAME" >/dev/null 2>&1 || true; }
trap cleanup EXIT

echo "container $CID started; waiting for systemd ..."
i=0
while [ "$i" -lt 90 ]; do
    if docker exec "$NAME" systemctl is-system-running >/dev/null 2>&1; then break; fi
    i=$((i + 1))
    sleep 2
done

echo "--- boot summary ---"
docker exec "$NAME" systemctl is-system-running || true
docker exec "$NAME" systemctl --no-pager --failed --no-legend || true

echo "--- units ---"
docker exec "$NAME" systemctl is-active macro-setup.service macro-dashboard.service macro-session.service 2>&1 || true

echo "--- processes ---"
docker exec "$NAME" sh -c 'pgrep -a -f "Xvnc|kwin_x11|plasmashell|macro-dashboard" | sed -n "1,20p"' || true

echo "--- ports ---"
docker exec "$NAME" sh -c 'ss -ltnp 2>/dev/null | grep -E ":5900|:4444" || true'

echo "--- dashboard health ---"
docker exec "$NAME" curl -fsS http://127.0.0.1:4444/healthz || true

echo "--- dashboard password (initial) ---"
docker exec "$NAME" sh -c 'cat /var/lib/macro/dashboard-initial-password 2>/dev/null || echo "(none)"'

echo "--- dashboard login + stats ---"
PW="$(docker exec "$NAME" cat /var/lib/macro/dashboard-initial-password 2>/dev/null)"
if [ -n "$PW" ]; then
  docker exec "$NAME" sh -c "
    curl -fsS -c /tmp/cj http://127.0.0.1:4444/login -o /tmp/login.html
    csrf=\$(grep -o 'name=\"_csrf\" value=\"[^\"]*\"' /tmp/login.html | sed 's/.*value=\"//;s/\"//')
    curl -fsS -b /tmp/cj -c /tmp/cj -d \"_csrf=\$csrf&password=$PW\" http://127.0.0.1:4444/login -o /dev/null
    curl -fsS -b /tmp/cj http://127.0.0.1:4444/api/stats
  "
fi
