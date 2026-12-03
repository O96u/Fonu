#!/usr/bin/env bash
# fnpack 1.3.3 accepts only x.y.z[-r] (all integers).
# Keep the application version and release filename separate from manifest.
set -euo pipefail
v="${1:?usage: fpk-version.sh VERSION}"
numeric='(0|[1-9][0-9]*)'
if [[ "$v" =~ ^$numeric\.$numeric\.$numeric$ ]]; then
  printf '%s\n' "$v"
elif [[ "$v" =~ ^($numeric\.$numeric\.$numeric)-(beta|rc)\.([1-9][0-9]{0,2})$ ]]; then
  core="${BASH_REMATCH[1]}"
  channel="${BASH_REMATCH[5]}"
  serial="${BASH_REMATCH[6]}"
  # Reserve disjoint numeric revisions so RC can upgrade from every supported Beta.
  if [[ "$channel" == rc ]]; then serial=$((1000 + serial)); fi
  printf '%s-%s\n' "$core" "$serial"
elif [[ "$v" == dev ]]; then
  printf '0.0.0-1\n'
else
  echo "Unsupported FPK version: $v (use x.y.z, beta.1–999 or rc.1–999)" >&2
  exit 1
fi
