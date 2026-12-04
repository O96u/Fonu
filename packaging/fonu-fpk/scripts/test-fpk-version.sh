#!/usr/bin/env bash
set -euo pipefail
script="$(cd "$(dirname "$0")" && pwd)/fpk-version.sh"
for pair in '3.0.0-beta.21 3.0.0-21' '3.0.0-beta.22 3.0.0-22' '3.12.45-beta.123 3.12.45-123' '3.0.0-beta.31 3.0.0-31' '3.0.0-beta.999 3.0.0-999' '3.0.0-rc.1 3.0.0-1001' '3.12.45-rc.999 3.12.45-1999' '3.0.0 3.0.0' '3.0.1 3.0.1' 'dev 0.0.0-1'; do
  read -r input want <<< "$pair"
  [[ "$(bash "$script" "$input")" == "$want" ]] || { echo "Version mapping mismatch: $input" >&2; exit 1; }
done
for input in 3.0.0-beta.0 3.0.0-beta.01 3.0.0-beta.1000 3.0.0-rc.0 3.0.0-rc.01 3.0.0-rc.1000 3.0.0-21 3.0.0-beta.foo v3.0.0; do
  if bash "$script" "$input" >/dev/null 2>&1; then echo "Unexpected accepted version: $input" >&2; exit 1; fi
done
echo 'FPK version mapping fixtures pass'
