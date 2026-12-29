#!/bin/sh
# Shared helpers for ForgeOS scripts.

log() { printf '%s\n' "$*" | logger -t macro -s 2>/dev/null; }

# detect_render_node prints the best accessible DRM render node for Xvnc:
# explicit MACRO_RENDER_NODE override, then NVIDIA (0x10de), AMD (0x1002),
# Intel (0x8086), then any other accessible render node.
detect_render_node() {
    if [ -n "${MACRO_RENDER_NODE:-}" ] && [ -r "$MACRO_RENDER_NODE" ] && [ -w "$MACRO_RENDER_NODE" ]; then
        echo "$MACRO_RENDER_NODE"
        return 0
    fi

    first=""
    for d in /dev/dri/renderD*; do
        [ -r "$d" ] && [ -w "$d" ] || continue
        [ -n "$first" ] || first="$d"
        vendor="$(cat "/sys/class/drm/$(basename "$d")/device/vendor" 2>/dev/null || true)"
        case "$vendor" in
            0x10de) echo "$d"; return 0 ;;  # NVIDIA
        esac
    done
    for d in /dev/dri/renderD*; do
        [ -r "$d" ] && [ -w "$d" ] || continue
        vendor="$(cat "/sys/class/drm/$(basename "$d")/device/vendor" 2>/dev/null || true)"
        case "$vendor" in
            0x1002) echo "$d"; return 0 ;;  # AMD
        esac
    done
    for d in /dev/dri/renderD*; do
        [ -r "$d" ] && [ -w "$d" ] || continue
        vendor="$(cat "/sys/class/drm/$(basename "$d")/device/vendor" 2>/dev/null || true)"
        case "$vendor" in
            0x8086) echo "$d"; return 0 ;;  # Intel
        esac
    done
    [ -n "$first" ] && echo "$first"
    return 0
}
