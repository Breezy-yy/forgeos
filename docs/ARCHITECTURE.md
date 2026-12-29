# Architecture

ForgeOS is an unofficial minimal Debian 13 appliance. Generative AI was used
in the process of making this project.

## Boot and session

```text
kernel -> systemd (multi-user.target)
  +-- macro-setup.service      (oneshot, generates dashboard password hash)
  +-- macro-provision.service  (oneshot, network; installs Flatpaks, retries)
  +-- macro-timezone.service   (oneshot, network; sets timezone once)
  +-- macro-dashboard.service  (Go, 0.0.0.0:4444, stats + noVNC + RFB keepalive)
  +-- macro-session.service    (PAM session as macro)
        +-- session.sh
             +-- Xvnc :1 -geometry 1600x900 -depth 24 -localhost -rfbport 5900
             |     patched build, -rendernode /dev/dri/renderD*
             +-- startplasma-x11
                  +-- autostart: Revolution Macro (X11)
                  +-- KWin X11, plasmashell, KDE services
```

There is no display manager. The systemd service opens a logind session for
`macro` through `PAMName=macro-session`, so `pam_systemd` starts the user
manager and `/run/user/1000/bus`. Plasma runs on the normal user D-Bus, which
Flatpak and portals expect.

The technical account name `macro`, unit prefix `macro-`, and `/etc/macro`
paths are kept for compatibility with existing installs. The project and image
name is ForgeOS.

## Virtual display

The virtual monitor is a TigerVNC Xvnc server, not a kernel vkms device and
not a nested compositor:

* Xvnc provides a 1600x900, 24 bit X11 display without a physical monitor.
* The ReRDP patched build adds GBM/DRI3 through `-rendernode`, so GL and Vulkan
  clients render on the real GPU, and adds relative pointer support.
* Xvnc binds only to `127.0.0.1:5900`.
* `session.sh` waits for an accessible render node before launching Xvnc. It
  prefers NVIDIA, then AMD, then Intel, then any available render node.
* Xvnc throttles when no client requests updates. The dashboard keeps a small
  shared RFB client connected so the desktop keeps rendering while no browser
  is open.
* The KDE screen configuration in `/etc/skel/.local/share/kscreen` pins the
  virtual output to 1600x900.

Plasma X11 on Xvnc keeps Sober and Revolution Macro on native X11.

## Dashboard

One static Go binary (`macro-dashboard`) embeds HTML, CSS, JS and noVNC:

* `GET /login` returns the minimal password page with an always visible eye
  toggle for showing or hiding the password.
* `POST /login` verifies Argon2id, applies rate limiting and sets an HttpOnly
  session cookie with CSRF protection.
* `GET /api/stats` returns CPU percent, CPU and GPU temperatures, GPU percent
  from `intel_gpu_top`, GPU frequency, RAM, swap and uptime.
* `POST /api/key` injects the Shift or Shift+F5 combo through the keepalive
  RFB connection.
* `GET /screen/*` serves embedded noVNC assets after authentication.
* `GET /websockify` bridges authenticated WebSocket connections to
  `127.0.0.1:5900`.
* `GET /healthz` is an unauthenticated liveness probe.

The UI uses the Catppuccin Mocha palette with flat colors and no gradients.
The sidebar contains plain text stat rows, quick keys and Sign out. The main
area is the live desktop panel. The iframe is replaced with `about:blank` on
`pagehide` and `beforeunload` so the viewer connection closes when the tab
closes.

Password hash format:
`argon2id$v=19$m=65536,t=3,p=2$<salt>$<key>`.
`macro-dashboard hash-password` reads a password from stdin and prints the
hash. `macro-dashboard-set-password` wraps it interactively.

## Provisioning

`macro-provision.service` runs as root, is idempotent and retries on failure:

1. Wait for network.
2. Add the Flathub system remote.
3. Install `org.gnome.Platform/x86_64/49` and `org.vinegarhq.Sober`.
4. Download Revolution Macro v0.9d-hotfix7 from GitHub, verify SHA-256 and
   install the bundle. A private build can provide the bundle in the image
   instead. Public images never embed it.
5. Apply per user Flatpak overrides for `macro`:
   * Revolution Macro gets X11 only and GDK/session X11 variables.
   * Sober gets X11 only, `SDL_VIDEODRIVER=x11`, dummy SDL audio and GDK X11.
6. Apply low end Sober settings with `apply-sober-low.sh`.
7. Run `setup-nvidia.sh` when an NVIDIA GPU is present.
8. Mark `/var/lib/macro/provisioned`.

Voidstrap 2.0.0.0 is installed from the local package in the ISO during image
build, not by provisioning. Its prepared configuration files are copied from
`/etc/skel` when the `macro` user is created:

* `/etc/skel/.config/voidstrap/AppSettings.json`
* `/etc/skel/.local/share/voidstrap/VoidstrapMods/ClientSettings/ClientAppSettings.json`

## KDE desktop configuration

The `/etc/skel` overlay contains the same settings as the live appliance:

* `kdeglobals`: Breeze Dark color scheme and look and feel.
* `plasma-org.kde.plasma.desktop-appletsrc`: solid black wallpaper through the
  color plugin, one bottom panel containing only Kickoff.
* `kwinrc`: compositing and effects disabled for lower GPU overhead.
* `kscreenlockerrc`: no automatic lock.
* `baloofilerc`: file indexing disabled.
* `kscreen`: 1600x900 output configuration.

## Networking and security

* NetworkManager manages Ethernet and Wi-Fi. `10-macro.conf` points DNS at
  systemd-resolved.
* `chrony` provides time sync, needed before Flatpak TLS.
* `nftables` allows loopback, established and related traffic, ICMP, TCP 22 and
  TCP 4444, then drops the rest. VNC is loopback only and never forwarded.
* SSH allows key authentication only, disables root login and limits forwarding
  to local forwards.
* zram swap uses `systemd-zram-generator`.
* Idle, suspend and lid actions are ignored.
* `kernel.perf_event_paranoid = 1` lets `intel_gpu_top` read i915 PMU counters.

## Package philosophy

`--apt-recommends false` and a hand written package list keep the image lean:
Plasma workspace, desktop, KWin X11, Dolphin, Konsole, System Settings and the
Plasma network applet, without PIM, Discover, Baloo, KDE Connect, Bluetooth or
printing. Firefox ESR, Voidstrap and its runtime dependencies are included.
Sober and Revolution Macro are deliberately absent from the image.

See `image/config/package-lists/forgeos.list.chroot`.
