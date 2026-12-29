#!/bin/sh
# Launch a Flatpak app only if it is installed. Used by Plasma autostart so a
# first boot before provisioning completes does not error.
set -u
case "${1:-}" in
    sober)      ID=org.vinegarhq.Sober ;;
    revolution) ID=com.revolutionmacro.RevolutionMacro ;;
    *) echo "unknown app ${1:-}" >&2; exit 1 ;;
esac
if ! flatpak info "$ID" >/dev/null 2>&1; then
    exit 0
fi
exec flatpak run "$ID"
