#!/bin/sh
set -e

__() { printf "\n\033[1;32m* %s [%s]\033[0m\n" "$1" "$(date -u +"%Y-%m-%dT%H:%M:%SZ")"; }

ROOTFS_DEST=$(mktemp -d)

__ "Checking for local secrets"

missing=$(grep '^/root/' /mnt/.gitignore | while read -r path; do
    [ -e "/mnt$path" ] || echo "  $path"; done)
[ -n "$missing" ] && printf 'Missing files:\n%s\n' "$missing" >&2 && exit 1

__ "Fetching alpine-make-rootfs"

wget https://raw.githubusercontent.com/alpinelinux/alpine-make-rootfs/v0.7.0/alpine-make-rootfs \
    && echo '91ceb95b020260832417b01e45ce02c3a250c4527835d1bdf486bf44f80287dc  alpine-make-rootfs' \
    | sha256sum -c || exit 1 && chmod +x alpine-make-rootfs

__ "Building Go binaries"

export GOTOOLCHAIN=auto
go build -C /mnt -o "$ROOTFS_DEST/usr/local/bin/" ./cmd/...

__ "Building rootfs"

mkdir -p "$ROOTFS_DEST/etc"
basename "$1" > "$ROOTFS_DEST/etc/frood-release"

# Stop mkinitfs from running during apk install.
mkdir -p "$ROOTFS_DEST/etc/mkinitfs"
echo "disable_trigger=yes" > "$ROOTFS_DEST/etc/mkinitfs/mkinitfs.conf"

export REPOS_FILE=/mnt/repositories
export SCRIPT_CHROOT=yes
export FS_SKEL_DIR=/mnt/root
export FS_SKEL_CHOWN=root:root
PACKAGES="$(grep -v -e '^#' -e '^$' /mnt/packages)"
export PACKAGES
./alpine-make-rootfs "$ROOTFS_DEST" /mnt/setup.sh

__ "Testing rootfs"

FROOD_ROOTFS="$ROOTFS_DEST" go test -C /mnt -count=1 -v -run '^TestRootfs' ./tests

__ "Building initramfs"

cd "$ROOTFS_DEST"
find . -path "./boot" -prune -o -print | cpio -o -H newc | gzip > "$ROOTFS_DEST/boot/initramfs-lts"

__ "Building UKI image"

apk add --no-cache systemd-efistub ukify

# The default rdinit is /init, while the default init is /sbin/init.
CMDLINE="rdinit=/sbin/init console=tty1 console=ttyAMA0"

ukify build --output "$1" --cmdline "$CMDLINE" \
    --uname "$(ls "$ROOTFS_DEST/lib/modules")" \
    --linux "$ROOTFS_DEST/boot/vmlinuz-lts" \
    --initrd "$ROOTFS_DEST/boot/initramfs-lts" \
    --os-release "@$ROOTFS_DEST/etc/frood-release"

__ "Created image!"

ls -lh "$1"
