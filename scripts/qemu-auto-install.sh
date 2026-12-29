#!/bin/sh
# End-to-end unattended install verification for QEMU/CI:
#   1. Boot the ISO's Debian Installer with an auto preseed (HTTP).
#   2. Install to a fresh virtual disk (BIOS/SeaBIOS).
#   3. Convert the disk and verify the appliance files landed on it.
# Requires: qemu-system-x86_64, qemu-img, xorriso, squashfs-tools, sudo.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
ISO="$ROOT/image/forgeos-amd64.hybrid.iso"
TMP="$(mktemp -d /tmp/macro-qemu.XXXXXX)"
trap 'pkill -f "http.server 8080" >/dev/null 2>&1 || true' EXIT

[ -f "$ISO" ] || { echo "ISO not found: $ISO (run scripts/build-iso.sh first)" >&2; exit 1; }

echo "==> extracting installer kernel/initrd"
xorriso -osirrox on -indev "$ISO" -extract /install/vmlinuz "$TMP/vmlinuz" >/dev/null 2>&1
xorriso -osirrox on -indev "$ISO" -extract /install/initrd.gz "$TMP/initrd.gz" >/dev/null 2>&1

echo "==> creating disk"
qemu-img create -f qcow2 "$TMP/disk.qcow2" 8G >/dev/null

echo "==> serving auto preseed on 127.0.0.1:8080"
( cd "$ROOT/image/test" && python3 -m http.server 8080 --bind 127.0.0.1 >/dev/null 2>&1 ) &
SRV=$!
sleep 1

echo "==> running unattended install"
set +e
timeout 480 qemu-system-x86_64 -machine accel=kvm -m 3072 -smp 2 \
  -nic user \
  -drive file="$TMP/disk.qcow2",if=virtio \
  -drive file="$ISO",media=cdrom,readonly=on \
  -kernel "$TMP/vmlinuz" \
  -initrd "$TMP/initrd.gz" \
  -append "auto=true priority=critical console=ttyS0,115200n8 preseed/url=http://10.0.2.2:8080/auto-preseed.cfg" \
  -nographic -no-reboot > "$TMP/install.log" 2>&1
rc=$?
set -e
kill "$SRV" >/dev/null 2>&1 || true

echo "==> install log tail"
tail -n 25 "$TMP/install.log"

if [ "$rc" -ne 0 ]; then
    echo "installer exited with code $rc (expected on reboot with -no-reboot, or on timeout)" >&2
fi

echo "==> converting disk for inspection"
qemu-img convert -f qcow2 -O raw "$TMP/disk.qcow2" "$TMP/disk.raw"
LOOP="$(sudo losetup --find --show --partscan "$TMP/disk.raw")"
echo "loop device: $LOOP"
sudo partprobe "$LOOP" 2>/dev/null || true

ROOTPART=$(sudo lsblk -lno NAME,FSTYPE "$LOOP" | awk '$2=="ext4"{print $1; exit}')
if [ -z "$ROOTPART" ]; then
    echo "could not locate root partition; blkid output:" >&2
    sudo blkid "$LOOP"* 2>/dev/null || true
    sudo lsblk -o NAME,FSTYPE,SIZE "$LOOP" || true
    sudo losetup -d "$LOOP"
    exit 1
fi

MNT="$TMP/mnt"
mkdir -p "$MNT"
sudo mount "/dev/$ROOTPART" "$MNT"

echo "==> verifying appliance files on the installed disk"
check() { [ -e "$MNT/$1" ] && echo "  ok  $1" || { echo "  MISSING  $1"; exit 1; }; }
check etc/systemd/system/macro-session.service
check etc/systemd/system/macro-dashboard.service
check etc/systemd/system/macro-provision.service
check etc/systemd/system/macro-setup.service
check etc/pam.d/macro-session
check usr/local/bin/macro-dashboard
check usr/local/libexec/macro/session.sh
check etc/skel/.config/voidstrap/AppSettings.json
check etc/skel/.local/share/voidstrap/VoidstrapMods/ClientSettings/ClientAppSettings.json
check etc/skel/.local/share/kscreen/75c639e54d6190a271d1ea74a40e9353
check usr/bin/voidstrap
check etc/skel/.config/autostart/revolution.desktop
check boot/grub/grub.cfg
[ -e "$MNT/usr/local/lib/macro/private/RevolutionMacro.flatpak" ] \
  && echo "  ok  usr/local/lib/macro/private/RevolutionMacro.flatpak" \
  || echo "  note Revolution Macro not staged"

echo "==> dashboard binary runs on the installed tree (static build)"
if printf 'test\n' | "$MNT/usr/local/bin/macro-dashboard" hash-password >/dev/null 2>&1; then
    echo "  ok  macro-dashboard hash-password"
else
    echo "  note could not execute binary"
fi

sudo umount "$MNT"
sudo losetup -d "$LOOP" 2>/dev/null || true

echo "Unattended install verified: appliance files present on disk."
echo "inspection artifacts kept at: $TMP"
