# ForgeOS

A minimal Debian 13 appliance for running **Bee Swarm Simulator** through
Roblox (Sober) and Revolution Macro, headless, with a debloated KDE Plasma
desktop and a small local web dashboard on port **4444**.

## Generative AI disclosure

Generative AI was used in the process of making this project. The code,
configuration, documentation and image build tooling were created with AI
assistance and should be reviewed before you rely on them.

This is an unofficial community project. It is not affiliated with Roblox,
VinegarHQ, Revolution Macro, Voidstrap or KDE.

## Download

The prebuilt ISO and `SHA256SUMS` are published under
[Releases](https://github.com/Breezy-yy/forgeos/releases/latest).

## What it does

```text
Hybrid ISO -> Debian installer -> first boot provisioning
|
+-- macro-session.service (headless Plasma X11 on Xvnc, 1600x900)
|   +-- Xvnc :1 (loopback only, patched GBM/DRI3 + relative pointer)
|   +-- startplasma-x11
|       +-- Sober Flatpak -> Roblox / Bee Swarm
|       +-- Revolution Macro Flatpak
|
+-- macro-dashboard.service (Go, 0.0.0.0:4444, single password)
    +-- left sidebar: CPU, GPU, RAM, CPU temp, GPU temp, keys
    +-- main area: embedded noVNC live view of the Plasma desktop
```

The ISO is intentionally minimal. It does not embed Sober or Revolution Macro.
Sober's license forbids redistribution, and Revolution Macro is closed source.
Both are installed from their official sources on first boot. Voidstrap
2.0.0.0 is GPL-3.0 software and is included as a local package together with
the prepared settings.

## Current image defaults

* Debian 13 trixie, amd64, BIOS and UEFI boot, Secure Boot disabled
* KDE Plasma 6 on X11 with Breeze Dark, a solid black wallpaper, one minimal
  panel with only the application launcher, and no screen locking
* Virtual display set to 1600x900 through `/etc/macro/env`
* Xvnc waits for `/dev/dri/renderD*` and starts with the detected render node,
  giving working DRI3 on Intel, AMD and NVIDIA
* Intel iGPU pinned to its boost clock, CPU governor and EPP set to performance
* NetworkManager for Ethernet and Wi-Fi with the Plasma network applet
* Automatic timezone from the network, with `UTC` as the fallback
* NVIDIA helper installs the Debian driver and matching Flathub GL extension on
  first boot when an NVIDIA GPU is detected
* zram swap sized to half of RAM up to 4 GB
* Firewall allows only SSH (22) and the dashboard (4444); VNC binds to loopback
* GRUB menu hidden with timeout 0
* Dashboard is a single static Go binary with embedded HTML, CSS, JS and noVNC
* Catppuccin Mocha, flat and minimal, with no gradients or extra cards
* Quick keys send Shift and Shift+F5 through the dashboard RFB link
* Closing the dashboard tab destroys the noVNC iframe so the viewer connection
  is dropped immediately
* Voidstrap 2.0.0.0 package plus `AppSettings.json` and the low end
  `ClientAppSettings.json` FastFlags in `/etc/skel`
* Sober low end FFlags and performance mode applied by provisioning
* Revolution Macro pinned to v0.9d-hotfix7 with SHA-256 verification
* First boot downloads Revolution Macro because its license does not allow
  embedding it in a public ISO

## Repository layout

```text
dashboard/                 Go dashboard server and embedded web UI
image/auto/config          live-build options
image/config/package-lists/forgeos.list.chroot
image/config/includes.chroot/    systemd units, scripts, KDE and Voidstrap configs
image/config/includes.installer/ installer preseed
image/config/packages.chroot/    local Voidstrap package (staged, gitignored)
image/private/             gitignored patched Xvnc and optional Revolution bundle
image/test/                systemd container test files
scripts/                   build, fetch and test helpers
docs/                      architecture and testing notes
```

## Requirements

* x86_64 machine with 8 GB RAM minimum, 16 GB recommended
* Intel or AMD integrated graphics, or a dedicated AMD or NVIDIA GPU
* Ethernet or supported Wi-Fi adapter
* A build machine with Docker, network access and sudo
* Secure Boot disabled in BIOS, required for unsigned boot files and NVIDIA DKMS

## Build the ISO

```sh
# 1. Test and build the dashboard, and stage Voidstrap 2.0.0.0.
(cd dashboard && go test ./...)
scripts/fetch-voidstrap.sh

# 2. Stage the patched TigerVNC Xvnc and viewer.
scripts/fetch-rerdp-vnc.sh

# Optional private ISO with Revolution Macro embedded. Only do this if you
# have permission to redistribute the bundle.
# MACRO_REVO=$HOME/Downloads/RevolutionMacro.flatpak scripts/prepare-private.sh
# FORGEOS_INCLUDE_REVO=1 scripts/build-iso.sh

# 3. Build the hybrid ISO in a Debian 13 container.
scripts/build-iso.sh
# Result: image/forgeos-amd64.hybrid.iso
```

The build script also runs `scripts/fetch-voidstrap.sh` automatically when the
package is missing. The Voidstrap `.deb` is verified against its pinned SHA-256
before it is placed in `image/config/packages.chroot/`.

## Install

1. Write `image/forgeos-amd64.hybrid.iso` to a USB stick or attach it to a VM.
2. Boot in UEFI or BIOS mode and start the Debian installer.
3. Use guided partitioning and create the `macro` user.
4. Reboot. The machine comes up headless. The dashboard listens on
   `http://<ip>:4444`.

An automated QEMU install check is available in `scripts/qemu-auto-install.sh`.

## First boot behavior

* **Setup:** generates a random dashboard password hash and stores the initial
  plaintext once in `/var/lib/macro/dashboard-initial-password`.
* **Display:** `/etc/macro/env` sets `MACRO_RESOLUTION=1600x900`. The virtual
  display is started by Xvnc on `:1`.
* **Network:** NetworkManager manages Ethernet and Wi-Fi. Connect Wi-Fi from the
  Plasma network applet or with
  `nmcli device wifi connect "<SSID>" password "<password>"`.
* **Timezone:** `macro-timezone.service` looks up the timezone from the public
  IP once. Override it by writing an IANA zone name to `/etc/macro/timezone`.
* **Provisioning:** `macro-provision.service` installs the Flathub runtime,
  Sober and the pinned Revolution Macro release, applies the X11 only Flatpak
  overrides, writes the low end Sober configuration and runs the NVIDIA helper.
* **Voidstrap:** already installed from the ISO, with its prepared settings
  copied into the new user's home directory from `/etc/skel`.
* **Desktop:** Breeze Dark, solid black wallpaper, one panel with only Kickoff,
  no lock screen, and Revolution Macro autostarts.
* **Performance:** CPU governor and EPP are set to performance, Turbo is
  allowed, and the Intel iGPU is pinned to its boost clock.

## Dashboard

Open `http://<ip>:4444` and enter the dashboard password.

* **Sidebar:** plain text rows for CPU, GPU, RAM, CPU temperature and GPU
  temperature, followed by Shift and Shift+F5 keys and Sign out. No stat cards.
* **Main area:** live noVNC view of the Plasma desktop. Sign in to Roblox,
  configure Revolution Macro, and start the macro there.
* **Quick keys:** the browser normally swallows Shift and Shift+F5. The two
  sidebar buttons inject RFB key events through the dashboard keepalive.
* **VNC cleanup:** pagehide and beforeunload handlers replace the iframe with
  `about:blank`, so the noVNC WebSocket closes when the tab closes.
* **Security:** plain HTTP on the LAN as requested, with a single password
  gate, CSRF protection and rate limiting. Do not expose port 4444 to the
  internet. VNC is loopback only. SSH is key only.
* **Password change:** `sudo macro-dashboard-set-password`.

The dashboard keeps one tiny localhost RFB connection open to Xvnc so the
virtual display continues rendering while no browser is connected. This is not
a viewer session and no screen data leaves the machine.

## Runtime notes

* Sober and Revolution Macro are installed on first boot and need internet.
  Provisioning retries until it converges.
* Both Flatpaks are forced to X11. Sober uses a dummy SDL audio driver because
  the appliance is headless.
* Revolution Macro starts from Plasma autostart. Sober is normally launched by
  Revolution Macro or from the Voidstrap launcher.
* The low end FastFlags set FRM quality override to 1, texture quality to 0,
  lowest CSG distances, no grass motion, MSAA 1 and paused voxel lighting.
  This fixes the earlier issue where Roblox Auto quality picked level 17+ and
  pinned the GPU.
* `macro-session.service` restarts Xvnc and Plasma as one unit. It cleans up
  stale Plasma processes before starting a new session.
* If an NVIDIA GPU is present, the first boot installs the driver through
  apt, enables `nvidia_drm.modeset=1`, installs the matching Flatpak GL
  extension and requires one reboot.

## Verification

```sh
(cd dashboard && GOMAXPROCS=6 go test ./...)
scripts/test-container.sh
```

See `docs/TESTING.md` for the hardware checklist and
`docs/ARCHITECTURE.md` for the service layout.

## Licensing and third party software

* ForgeOS code and configuration: MIT, see `LICENSE`.
* noVNC: MPL-2.0, vendored under `dashboard/web/novnc`.
* Voidstrap: GPL-3.0, downloaded from the official GitHub release and bundled
  in the ISO with its own license and notices intact. Source is available at
  https://github.com/KloBraticc/Voidstrap.
* Sober: proprietary license from VinegarHQ. It is not bundled. The ISO
  installs it from Flathub on first boot. Its notice forbids redistribution and
  repackaging. Roblox itself is never bundled.
* Revolution Macro: closed source. It is not bundled in public builds. The ISO
  downloads the official pinned release from GitHub on first boot.
* Patched TigerVNC Xvnc and viewer: TigerVNC is GPL-2.0+ with the ReRDP patch.
  ReRDP is PolyForm Noncommercial 1.0.0. Review those terms before distributing
  an ISO publicly or using it commercially. Binaries are gitignored.
* KDE Plasma and Debian packages come from Debian 13 repositories under their
  respective licenses.

**Account risk:** automation may violate Roblox or Bee Swarm Simulator rules.
Use accounts you are willing to risk. Sober's license also restricts automated
gameplay and use on remote servers, so review it before deploying.
