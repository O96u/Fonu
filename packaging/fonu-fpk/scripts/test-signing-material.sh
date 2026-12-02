#!/usr/bin/env bash
set -euo pipefail
umask 077
dir="$(mktemp -d)"
trap 'rm -rf "$dir"' EXIT
script="$(cd "$(dirname "$0")" && pwd)/check-signing-material.sh"
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=Fonu-Test-Only -keyout "$dir/key" -out "$dir/cert" >/dev/null 2>&1
bash "$script" "$dir/key" "$dir/cert"
openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out "$dir/other" >/dev/null 2>&1
if bash "$script" "$dir/other" "$dir/cert"; then echo "Mismatch accepted" >&2; exit 1; fi
chmod 644 "$dir/key"
if bash "$script" "$dir/key" "$dir/cert"; then echo "Insecure permissions accepted" >&2; exit 1; fi
echo "Signing-material preflight fixtures pass"
