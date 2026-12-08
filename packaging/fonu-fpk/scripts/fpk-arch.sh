#!/usr/bin/env bash
# Public architecture names are separate from Go, OCI, and upstream tool names.
fpk_arch() {
  case "$1" in
    x86_64|amd64) printf '%s\n' x86_64 ;;
    arm64) printf '%s\n' arm64 ;;
    *) printf 'unsupported FPK architecture: %s\n' "$1" >&2; return 1 ;;
  esac
}

fpk_filename() {
  local arch
  arch="$(fpk_arch "$2")" || return 1
  printf 'fonu_%s_%s%s.fpk\n' "$1" "$arch" "${3:-}"
}
