#!/bin/sh
# Apply low-end/performance Sober settings for the macro user. Run as `macro`.
# Uses only Roblox's allowlisted local FastFlags (see Sober docs / sober-fastflags):
#   - Sober native graphics optimization mode: performance
#   - lowest texture quality, lowest fixed graphics/render-distance level,
#     no MSAA, no grass, paused voxel lighting, Vulkan preferred
# Close Sober before running; changes take effect on the next Sober launch.
set -eu

export HOME="${HOME:-/home/macro}"
CFG_DIR="$HOME/.var/app/org.vinegarhq.Sober/config/sober"
CFG="$CFG_DIR/config.json"

mkdir -p "$CFG_DIR"

python3 - "$CFG" <<'PY'
import json, os, re, shutil, sys

path = sys.argv[1]

cfg = {
    "allow_gamepad_permission": False,
    "close_on_leave": False,
    "discord_rpc_enabled": False,
    "discord_rpc_show_join_button": False,
    "enable_gamemode": True,
    "enable_hidpi": False,
    "enable_mobile_home_screen": False,
    "fflags": {},
    "graphics_optimization_mode": "performance",
    "server_location_indicator_enabled": False,
    "touch_mode": "off",
    "use_console_experience": False,
    "use_libsecret": False,
    "use_opengl": False,
}

if os.path.exists(path):
    shutil.copy2(path, path + ".bak-low")
    with open(path, "r", encoding="utf-8") as f:
        raw = f.read()
    # Sober writes // comment lines at the top of config.json; strip them for JSON.
    lines = [ln for ln in raw.splitlines() if not re.match(r"^\s*//", ln)]
    cfg = json.loads("\n".join(lines))

cfg["graphics_optimization_mode"] = "performance"
cfg["enable_hidpi"] = False
cfg["enable_gamemode"] = True

ff = cfg.setdefault("fflags", {})
ff.update({
    "DFFlagTextureQualityOverrideEnabled": True,
    "DFIntTextureQualityOverride": 0,
    # 0 disables the override; 1 is the lowest real FRM quality level. Without
    # this, Roblox's "Auto" quality picks 17+ on this GPU and pins it at 100%.
    "DFIntDebugFRMQualityLevelOverride": 1,
    "FIntDebugForceMSAASamples": 1,
    "DFIntCSGLevelOfDetailSwitchingDistance": 1,
    "DFIntCSGLevelOfDetailSwitchingDistanceL12": 0,
    "DFIntCSGLevelOfDetailSwitchingDistanceL23": 0,
    "DFIntCSGLevelOfDetailSwitchingDistanceL34": 0,
    "FIntFRMMaxGrassDistance": 0,
    "FIntGrassMovementReducedMotionFactor": 0,
    "DFFlagDebugPauseVoxelizer": True,
    "FFlagHandleAltEnterFullscreenManually": False,
})

tmp = path + ".tmp"
with open(tmp, "w", encoding="utf-8") as f:
    json.dump(cfg, f, indent=4)
    f.write("\n")
os.replace(tmp, path)
print("Applied low-end FFlags and graphics_optimization_mode=performance")
PY
