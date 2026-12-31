#!/usr/bin/env bash
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/fpk-arch.sh"
version=3.0.2-beta.4
for arch in amd64 x86_64; do
  [[ "$(fpk_arch "$arch")" == x86_64 ]]
  [[ "$(fpk_filename "$version" "$arch")" == "fonu_${version}_x86_64.fpk" ]]
  for suffix in _unsigned _signed-test _root_unsigned _store_unsigned _store_signed-test; do
    [[ "$(fpk_filename "$version" "$arch" "$suffix")" == "fonu_${version}_x86_64${suffix}.fpk" ]]
  done
done
[[ "$(fpk_filename "$version" arm64)" == "fonu_${version}_arm64.fpk" ]]
[[ "$(fpk_filename "$version" arm64 _root_unsigned)" == "fonu_${version}_arm64_root_unsigned.fpk" ]]
if fpk_filename "$version" riscv64 >/dev/null 2>&1; then
  echo 'Unexpected unsupported architecture accepted' >&2
  exit 1
fi
echo 'FPK architecture and filename tests passed'
