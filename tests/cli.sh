#!/usr/bin/env bash
# Work in a separate directory so the dry run and cleanup cannot touch a real session.
set -euo pipefail
t=$(mktemp -d)
trap 'rm -rf "$t"' EXIT
mkdir "$t/build"
cp build/control "$t/build/"
cp bootserve examples/menu.yaml "$t"
cp -R runtime "$t/"
cd "$t"
export BOOTSERVE_MEDIA="$t/cache"
./bootserve up menu.yaml en5 --dry-run | grep -q 'No services started'
test ! -e .session
test ! -e cache
if ./bootserve up menu.yaml en5 --bad 2>/dev/null; then exit 1; fi
if ./bootserve up menu.yaml en5 2>/dev/null; then exit 1; fi
test ! -e .session
./bootserve down
./bootserve down
mkdir -p src/debian-installer/amd64
for file in bootnetx64.efi linux initrd.gz; do echo payload > "src/debian-installer/amd64/$file"; done
bsdtar -czf sample.tar.gz -C src .
hash=$(shasum -a 256 <sample.tar.gz)
for _ in 1 2; do ./bootserve media import debian sample.tar.gz "${hash%% *}"; done
if ./bootserve media import debian sample.tar.gz "$(printf '%064d' 0)" 2>/dev/null; then exit 1; fi
grep -qx payload cache/debian/linux
