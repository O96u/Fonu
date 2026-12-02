#!/usr/bin/env bash
# fnpack 1.3.3 accepts only x.y.z[-r] (all integers).
# Keep the application version and release filename separate from manifest.
set -euo pipefail
v="${1:?usage: fpk-version.sh VERSION}"
numeric='(0|[1-9][0-9]*)'
if [[ "$v" =~ ^$numeric\.$numeric\.$numeric$ ]]; then
  printf '%s\n' "$v"
elif [[ "$v" =~ ^($numeric\.$numeric\.$numeric)-beta\.([1-9][0-9]*)$ ]]; then
  printf '%s-%s\n' "${BASH_REMATCH[1]}" "${BASH_REMATCH[5]}"
elif [[ "$v" == dev ]]; then
  printf '0.0.0-1\n'
else
  echo "Unsupported FPK version: $v (RC/revision ordering requires a separate verified mapping)" >&2
  exit 1
fi
