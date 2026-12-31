# Network setup

The controller and client must share a trusted IPv4 broadcast domain. Use a dedicated wired adapter with a single private IPv4 address. Check that no competing PXE server responds. Existing DHCP supplies the lease, router and DNS. Plan separate DNS if the target normally runs the resolver.

## macOS

Install Lima 2.2.1 and its [privileged socket_vmnet helper](https://lima-vm.io/docs/config/network/vmnet/) following Lima's secure installation and sudoers guidance. Use the root-owned binary at `/opt/socket_vmnet/bin/socket_vmnet`. Bootserve does not edit sudoers, install privileged helpers or modify router settings.

```sh
networksetup -listallhardwareports
limactl network list
limactl validate runtime/lima.yaml
```

Set the interface on the network named `bridged` in `~/.lima/_config/networks.yaml` to the wired controller adapter. Preserve unrelated settings. Review and regenerate the Lima sudoers policy for that configuration. The launcher checks the supplied interface name against Lima's network list. Use the same name when starting Bootserve.

Lima creates a Debian 13 VM with two vCPUs, 2 GiB RAM and a 12 GiB temporary disk. The session and cache mounts are read-only. The second NIC is named pxe0. It needs a LAN lease. Lima forwards the loopback dashboard to the Mac. The VM needs internet access for first-boot package installation.

## Linux

Use a local Linux Docker Engine and Compose v2. Install libarchive-tools and libdigest-sha-perl for media preparation. The container uses host networking and NET_ADMIN for dnsmasq. Review the Compose file before starting. Avoid Docker Desktop NAT and remote contexts. Use a dedicated host or VM. Never use the public internet interface.

## Ports and recovery

- The selected NIC serves UDP 67/4011 for ProxyDHCP, UDP 69 and negotiated TFTP transfers, and TCP 8088 for installer payloads. Windows also uses TCP 445.
- The dashboard listens on loopback TCP 8787. The services need no DNS port or DHCP address pool.
- If the VM fails to start, inspect Lima networking, port conflicts, DHCP leases and available storage. Use `./bootserve down` before retrying. An interrupted startup may leave a VM whose name is stored in `.session/instance`.
- Use a one-time firmware boot entry. Leave the OS disk first in normal boot order. Never enable repeated network boot for an unattended installer.
