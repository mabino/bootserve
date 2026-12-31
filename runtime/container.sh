#!/usr/bin/env bash
# Sourced by bootserve. Bind only the inputs each operation needs.
set -euo pipefail
image=bootserve:local
tool=(docker run --rm --user "$(id -u):$(id -g)" --cap-drop ALL --security-opt no-new-privileges)
container_media() {
  local args=() input
  mkdir -p "$BOOTSERVE_MEDIA"
  case "${1:-}" in
    fetch) ;;
    import)
      [[ $# == 4 && -f $3 ]] || return 2
      input=$(cd "$(dirname "$3")" && pwd -P)/$(basename "$3")
      args+=(--network none --mount "type=bind,src=$input,dst=/input,readonly")
      set -- import "$2" /input "$4" ;;
    *) return 2 ;;
  esac
  "${tool[@]}" ${args[@]+"${args[@]}"} --mount "type=bind,src=$BOOTSERVE_MEDIA,dst=/media" \
    -e BOOTSERVE_MEDIA=/media --entrypoint media.sh "$image" "$@"
}
container_control() {
  local root args=() extra=()
  root=$(cd "$(dirname "$2")" && pwd -P)
  if [[ $1 == stage ]]; then
    args+=(-e BOOTSERVE_CONFIRM --mount "type=bind,src=$3,dst=/session" --mount "type=bind,src=$4,dst=/media,readonly")
    extra=(/session /media)
  fi
  "${tool[@]}" --network none --mount "type=bind,src=$root,dst=/profile,readonly" ${args[@]+"${args[@]}"} \
    --entrypoint bootserved "$image" "$1" "/profile/$(basename "$2")" ${extra[@]+"${extra[@]}"}
}
