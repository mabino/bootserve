#!/usr/bin/env bash
set -euo pipefail
cache=${BOOTSERVE_MEDIA:?}
mkdir -p "$cache"
tmp=$(mktemp -d "$cache/.import.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT

verify() {
  [[ $2 =~ ^[a-f0-9]{64}$ ]] || { echo "Expected lowercase SHA-256" >&2; exit 2; }
  local hash
  hash=$(shasum -a 256 < "$1")
  [[ ${hash%% *} == "$2" ]] || { echo "Checksum mismatch" >&2; exit 1; }
}
download() {
  curl --fail --silent --show-error --location --proto '=https' --proto-redir '=https' --max-time 300 "$1" -o "$2"
  verify "$2" "$3"
}
extract() {
  bsdtar -xOf "$archive" "$1" > "$tmp/data/$2"
  test -s "$tmp/data/$2"
}
mkdir "$tmp/data"
case "${1:-}" in
  fetch)
    kind=boot
    download https://github.com/ipxe/ipxe/releases/download/v2.0.0/ipxeboot.tar.gz "$tmp/boot.tar.gz" 01a526d4cc791fc30362259c609d6c506cc64a7bdff51b9a5eb788354e17eee1
    archive=$tmp/boot.tar.gz
    # The release uses a symlink for ipxe-shim.efi. Serve actual bytes over TFTP.
    extract ipxeboot/x86_64-sb/shimx64.efi ipxe-shim.efi
    extract ipxeboot/x86_64-sb/ipxe.efi ipxe.efi
    download https://github.com/ipxe/wimboot/releases/download/v2.9.0/wimboot "$tmp/data/wimboot" 5f067ccdc4d084d5bf77b6c853bd0f8402dfc2b4cd1b103d358993ae97fae8e3
    ;;
  import)
    [[ $# == 4 && -f $3 ]] || { echo 'media import debian|ubuntu|windows FILE SHA256' >&2; exit 2; }
    kind=$2
    # Work from a private copy so a changing source cannot bypass verification.
    cp -- "$3" "$tmp/archive"
    archive=$tmp/archive
    verify "$archive" "$4"
    case "$kind" in
      debian)
        for file in linux initrd.gz bootnetx64.efi; do extract "./debian-installer/amd64/$file" "$file"; done
        ;;
      ubuntu)
        extract casper/vmlinuz vmlinuz
        extract casper/initrd initrd
        extract EFI/BOOT/BOOTX64.EFI shim.efi
        mv "$archive" "$tmp/data/server.iso"
        ;;
      windows)
        # Extract locally from an operator-verified Microsoft ISO, including UDF.
        tool=$(command -v 7zz || command -v 7z) || { echo 'Install 7-Zip to import Windows media' >&2; exit 1; }
        "$tool" x -tUdf -y "-o$tmp/data/share" "$archive" >/dev/null
        share=$tmp/data/share
        [[ -z $(find "$share" ! -type f ! -type d -print -quit) ]] || exit 1
        for pair in 'sources/boot.wim boot.wim' 'boot/bcd BCD' 'boot/boot.sdi boot.sdi'; do
          src=$(find "$share" -ipath "$share/${pair% *}" -type f)
          test -s "$src"
          cp "$src" "$tmp/data/${pair#* }"
        done
        test -s "$share/setup.exe"
        chmod -R a+rX "$share"
        ;;
      *) echo 'Unsupported installer' >&2; exit 2 ;;
    esac
    ;;
  *) echo 'Use media fetch or media import' >&2; exit 2 ;;
esac
# Commit only a complete import, preserving the previous copy if the move fails.
if [[ -e $cache/$kind ]]; then mv "$cache/$kind" "$tmp/previous"; fi
if ! mv "$tmp/data" "$cache/$kind"; then
  if [[ -d $tmp/previous ]]; then mv "$tmp/previous" "$cache/$kind"; fi
  exit 1
fi
echo "Ready: $kind"
