#!/usr/bin/env bash
# Exercise Docker-only usage without a native build or LAN clients.
set -euo pipefail
t=$(mktemp -d)
iface="bs$$"
cleanup() {
  "$t/bootserve" --container down
  ip link delete "$iface"
  rm -rf "$t"
}
ip link add "$iface" type dummy
trap cleanup EXIT
ip addr add 192.168.48.1/24 dev "$iface"
ip link set "$iface" up
cp -R bootserve runtime compose.yaml examples/menu.yaml "$t/"
cd "$t"
unset BOOTSERVE_MEDIA
./bootserve --container up menu.yaml "$iface" --dry-run
test ! -e .session
mkdir -p src/debian-installer/amd64 media/boot
for file in bootnetx64.efi linux initrd.gz; do echo payload > "src/debian-installer/amd64/$file"; done
for file in ipxe-shim.efi ipxe.efi; do echo payload > "media/boot/$file"; done
tar -czf sample.tar.gz -C src .
hash=$(sha256sum sample.tar.gz)
./bootserve --container media import debian sample.tar.gz "${hash%% *}"
grep -qx payload media/debian/linux
printf 'install:\n  disk_serial: SAMPLE123\n  answer: private\n' >>menu.yaml
echo SAMPLE123 >private
if ./bootserve --container up menu.yaml "$iface" --confirm invalid; then exit 1; fi
test ! -e .session
./bootserve --container up menu.yaml "$iface" --confirm install:02:00:00:00:00:42:debian:SAMPLE123
cmp private .session/answer
./bootserve --container status
./bootserve --container down
test ! -e .session
test -s media/debian/linux
