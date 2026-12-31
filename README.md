# Bootserve

Start a temporary network installer for one wired UEFI x64 computer. An existing DHCP server keeps assigning addresses. Bootserve supplies PXE instructions through dnsmasq ProxyDHCP, serves signed iPXE over TFTP and delivers installer files over HTTP. The local dashboard shows requests and session expiry.

Use a Mac with a bridged Lima VM or a Linux host with Docker Compose. An ARM64 Mac can serve an x86-64 target. Installers and private profiles stay local.

## Container quick start

From a clean checkout on Linux, install Docker Engine and Compose v2, Bash and curl. The Docker build compiles the server. Media tools including 7-Zip run inside the image. No host Go installation or Make is needed. Use a local Docker context. Supply the verified checksum as described below and edit the sample MAC before starting.

```sh
./bootserve --container build
./bootserve --container media fetch
./bootserve --container media import debian ~/Downloads/netboot.tar.gz "$DEBIAN_SHA256"
cp examples/menu.yaml target.local.yaml
# Edit target.local.yaml and substitute your controller's wired interface for enp3s0.
./bootserve --container preview target.local.yaml
./bootserve --container up target.local.yaml enp3s0 --dry-run
./bootserve --container up target.local.yaml enp3s0
./bootserve --container status
# After installation
./bootserve --container down
```

Use the same prefix for Windows and Ubuntu imports. Rebuild after updates. Keep answers under the profile directory and reference them by relative path. The tools mount that directory read-only. Only the serving container uses host networking and NET_ADMIN. No Docker socket is passed into the containers.

On macOS, Docker can run the same build and preparation commands. Use the default Linux architecture matching the Mac. The launcher copies the executable into a disposable bridged Lima VM for serving because ordinary Docker Desktop networking does not carry the LAN PXE broadcasts. For an entirely container-based runtime, run these commands inside a bridged Linux host or VM. Read [network setup](docs/network.md) first.

## Native tools and first menu

1. Install Go 1.27.3, Bash, Make, curl, shasum, bsdtar and OpenSSL. Install ShellCheck for tests. See [network setup](docs/network.md) for Lima and Linux prerequisites.
2. Run these commands from the checkout. Substitute the SHA-256 of a verified **amd64 Debian 13 netboot archive** from the [Debian installer distribution](https://deb.debian.org/debian/dists/trixie/main/installer-amd64/current/images/). Check the distribution signatures independently.

```sh
make build
./bootserve media fetch
./bootserve media import debian ~/Downloads/netboot.tar.gz "$DEBIAN_SHA256"
cp examples/menu.yaml target.local.yaml
```

3. Edit the MAC address in `target.local.yaml` to match the target's wired adapter. Select a LAN adapter on the **controller**. Use the one configured in Lima on macOS, or the physical interface name on Linux.

```sh
./bootserve preview target.local.yaml
./bootserve up target.local.yaml en2 --dry-run
./bootserve up target.local.yaml en2
./bootserve status
```

4. Open [the dashboard](http://127.0.0.1:8787/), then use the target's one-time UEFI IPv4 network boot option. The menu defaults to exiting to firmware after 30 seconds. Keep the controller awake until the installer no longer needs the media.
5. Run `./bootserve down` to delete the disposable VM or Compose service and staged answer file. Media stays in `media/` or the absolute directory named by `BOOTSERVE_MEDIA`. Use a dedicated cache. Session expiry stops the server. Run down even after expiry to release the runtime.

## Media

| Menu key | Verified local input | Handoff |
| --- | --- | --- |
| debian | Debian 13 amd64 netboot.tar.gz | Linux installer and optional preseed.cfg |
| ubuntu | Ubuntu Server 24.04 live-server amd64 ISO | Casper over HTTP and optional NoCloud user-data |
| windows | Standard x64 Windows installation ISO with WinPE | wimboot, then Setup from an authenticated read-only SMB share |

```sh
./bootserve media import ubuntu "$UBUNTU_ISO" "$UBUNTU_SHA256"
./bootserve media import windows "$WINDOWS_ISO" "$WINDOWS_SHA256"
```

Use 7-Zip (7zz or 7z) for UDF Windows media. Supply your own licensed media. Import one version per menu key and list imported systems in `menu: [ubuntu, debian, windows]`. The fetch command checks pinned releases of [signed iPXE](https://ipxe.org/secboot) and [wimboot](https://ipxe.org/wimboot). Upstream licenses apply. No vendor images are bundled. Some firmware trust stores or WinPE network drivers may require additional preparation.

## Unattended mode

Add this block to a **private** profile with one menu entry. Use a trusted installer-native answer file relative to that profile.

```yaml
install:
  disk_serial: "EXAMPLE0001"
  answer: "private/user-data"
```

Run preview and review the actual partitioning instructions before passing the displayed token via `--confirm` to up. The first matching boot script request consumes authorization. Repeated requests fail until teardown and fresh authorization. The answer remains retrievable by the target during the session for installer retries.

**The installer controls disk writes.** Bootserve verifies the serial occurs in the answer, but cannot interpret arbitrary installer scripts or prove that they target the right disk. Enforce device matching in the answer itself. For Windows, verify the disk mapping in WinPE before any destructive setup step. Test with expendable media first.

Use only on a trusted, isolated installation network. MAC and neighbor filtering help prevent accidents. They cannot authenticate clients. TFTP and HTTP are unencrypted. Never include long-lived passwords, API tokens, private keys or product keys in answers. The SMB password is temporary and delivered in the WinPE startup script. The dashboard reports requests, not proof of completed installations.

## Development

Run `make check` for builds, formatting, vet, Go tests, ShellCheck and CLI tests. Run `make smoke` on a disposable Linux host with sudo, iproute2, util-linux, dnsmasq-base and curl with TFTP. It uses two isolated network namespaces. CI builds the Linux image and runs `sudo bash tests/container.sh` on a disposable runner with a dummy interface. The physical Secure Boot chain and unattended partitioning require separate hardware validation.
