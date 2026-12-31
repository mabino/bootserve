#!/usr/bin/env bash
# Create two isolated network namespaces. Never bind a service to a real NIC.
set -euo pipefail
server="bs-server-$$"
client="bs-client-$$"
dir=$(mktemp -d)
cleanup(){
  if [[ -n ${pid:-} ]]; then kill "$pid" 2>/dev/null || true; wait "$pid" || true; fi
  ip netns del "$client" || true
  ip netns del "$server" || true
  rm -rf "$dir"
}
trap cleanup EXIT
ip netns add "$server"
ip netns add "$client"
ip -n "$server" link add lan0 type veth peer name client0 netns "$client"
ip -n "$server" link set lo up
ip -n "$server" addr add 192.168.45.1/24 dev lan0
ip -n "$server" link set lan0 up
ip -n "$client" link set client0 address 02:00:00:00:00:42
ip -n "$client" addr add 192.168.45.42/24 dev client0
ip -n "$client" link set client0 up
mkdir "$dir"/{boot,debian}
for f in boot/ipxe.efi boot/ipxe-shim.efi debian/linux debian/initrd.gz debian/bootnetx64.efi; do echo fixture > "$dir/$f"; done
# Private mount namespace also isolates /run and the TFTP root.
# shellcheck disable=SC2016
ip netns exec "$server" unshare -m bash -ec 'mount -t tmpfs tmpfs /run; exec build/bootserved serve examples/menu.yaml "$1" lan0' _ "$dir" &
pid=$!
ip netns exec "$server" curl --retry 6 --retry-connrefused --retry-delay 1 -fsS http://127.0.0.1:8787/ready
ip netns exec "$client" curl -fsS --max-time 6 tftp://192.168.45.1/autoexec.ipxe | grep -q boot.ipxe
ip netns exec "$client" curl -fsS 'http://192.168.45.1:8088/boot.ipxe?mac=02:00:00:00:00:42' | grep -q 'Debian 13'
if ip netns exec "$client" curl -fsS 'http://192.168.45.1:8088/boot.ipxe?mac=02:00:00:00:00:44' 2>/dev/null; then exit 1; fi
echo 'Network smoke passed'
