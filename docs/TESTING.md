# Testing

Generative AI was used in the process of making this project.

## Automated checks

```sh
(cd dashboard && GOMAXPROCS=6 go test ./...)
scripts/test-container.sh
```

`go test` covers password hashing and verification, the login flow with CSRF,
session cookies and rate limiting, unauthenticated redirects and 401 responses,
the stats JSON shape, the `intel_gpu_top` stream parser, the RFB keepalive
handshake, the WebSocket to VNC bridge, closing the VNC connection when the
WebSocket closes, the Shift and Shift+F5 key combos, and the minimal UI markup.

`test-container.sh` boots a Debian 13 systemd container with the appliance
services and checks:

* `macro-setup`, `macro-dashboard` and `macro-session` are active
* Xvnc listens on `127.0.0.1:5900`
* `kwin_x11` and `plasmashell` are running
* dashboard `/healthz`, login and `/api/stats` work
* the initial dashboard password is generated and readable

The container uses software rendering, so it validates service wiring and not
GPU acceleration.

## Image checks

After `scripts/build-iso.sh` completes, verify the ISO contains the expected
settings before publishing:

```sh
# List the ISO volume and files.
xorriso -indev image/forgeos-amd64.hybrid.iso -find / -maxdepth 2

# Mount the squashfs or use unsquashfs to confirm the overlay files.
# Key checks:
#   /etc/macro/env has MACRO_RESOLUTION=1600x900
#   /etc/skel/.config/voidstrap/AppSettings.json exists
#   /etc/skel/.local/share/voidstrap/VoidstrapMods/ClientSettings/ClientAppSettings.json exists
#   /etc/skel/.local/share/kscreen/ contains the 1600x900 output config
#   /usr/bin/voidstrap exists
#   /usr/local/bin/macro-dashboard exists
#   /usr/local/lib/macro/private/RevolutionMacro.flatpak is absent in a public build
```

## Hardware checks

These checks must be run on the real target machine.

1. **GPU:** `glxinfo -B` inside the session reports the hardware Mesa driver,
   not llvmpipe. Sober renders through the patched Xvnc `-rendernode`.
2. **Display:** `xrandr` or KScreen reports 1600x900.
3. **Sober:** sign in to Roblox and enter Bee Swarm. Confirm fullscreen and the
   `sober` WM class. Check that `DFIntDebugFRMQualityLevelOverride` is 1.
4. **Voidstrap:** the launcher opens with the prepared `AppSettings.json`, and
   its FastFlag editor shows the prepared `ClientAppSettings.json`.
5. **Revolution Macro:** configure a field, movement speed and private server.
   Verify it detects and captures Sober and completes two gather and convert
   cycles.
6. **Unattended:** close the dashboard tab and confirm the macro keeps running.
   Check that only the single localhost RFB keepalive connection remains.
7. **VNC cleanup:** open the dashboard, confirm a viewer connection exists, then
   close the tab and confirm the viewer connection disappears.
8. **Soak:** farm for six hours while sampling FPS, RAM, swap, CPU and GPU
   temperatures. Confirm no OOM, freezes or runaway memory.
9. **Recovery:** restart `macro-session.service`, kill Xvnc, `kwin_x11` and
   `plasmashell`, and cold boot without a monitor. Confirm everything recovers
   and the dashboard reconnects.

## Fallbacks

* If Plasma X11 on Xvnc misbehaves, try a nested compositor route such as
  sway + wayvnc + `startplasma-wayland`.
* If the patched Xvnc GPU path fails, remove
  `/usr/local/lib/macro/vnc/Xvnc` so `session.sh` uses `/usr/bin/Xvnc`.
* If VNC input or pointer capture is a blocker, use the bundled patched
  `vncviewer` over an SSH tunnel.
