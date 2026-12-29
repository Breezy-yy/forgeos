#!/bin/sh
# Performance settings for the macro appliance: pin CPU governor + energy
# performance preference to "performance" and keep the Intel iGPU at its boost
# clock. Applied at boot before the session and by macro-performance.service.
set -u

for f in /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor; do
    echo performance > "$f" 2>/dev/null || true
done

for f in /sys/devices/system/cpu/cpu*/cpufreq/energy_performance_preference; do
    echo performance > "$f" 2>/dev/null || true
done

# Make sure Turbo Boost is allowed.
echo 0 > /sys/devices/system/cpu/intel_pstate/no_turbo 2>/dev/null || true

# Pin the iGPU to its boost clock. UHD 630 otherwise spends a lot of time at
# the 350 MHz idle clock when Roblox is rendering at 1080p. Wait for the DRM
# device to appear: at boot this service can run before i915 creates card0.
i=0
while [ "$i" -lt 75 ]; do
    found=0
    for b in /sys/class/drm/card*/gt_boost_freq_mhz; do
        [ -r "$b" ] || continue
        found=1
        dir="$(dirname "$b")"
        boost="$(cat "$b" 2>/dev/null)" || continue
        echo "$boost" > "$dir/gt_min_freq_mhz" 2>/dev/null || true
        echo "$boost" > "$dir/gt_max_freq_mhz" 2>/dev/null || true
    done
    [ "$found" = 1 ] && break
    i=$((i + 1))
    sleep 0.2
done

exit 0
