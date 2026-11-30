#!/usr/bin/env bash
# Run only against isolated fixtures, never a real fnOS installation.
set -euo pipefail
root="$(mktemp -d)"
trap 'rm -rf "$root"' EXIT
export TRIM_PKGVAR="$root/var" TRIM_PKGETC="$root/etc" TRIM_APPDEST="$root/target"
export TRIM_APPNAME="fonu-ci-test-$$" TRIM_TEMP_LOGFILE="$root/install.log"
export wizard_admin_username="test-admin" wizard_admin_password="test-password-123" wizard_admin_password_confirm="test-password-123"
export wizard_admin_port=16893
unset wizard_http_port wizard_https_port
mkdir -p "$TRIM_APPDEST/ui"
printf '%s\n' '{".url":{"fonu.Application":{"port":"6893"}}}' > "$TRIM_APPDEST/ui/config"
cmd="$(cd "$(dirname "${BASH_SOURCE[0]}")/../cmd" && pwd)"
bash "$cmd/install_callback"
test -d "$TRIM_PKGVAR/gateway"
test ! -e "$TRIM_PKGVAR/nginx"
test ! -e "$TRIM_PKGVAR/cache"
test "$(stat -c %a "$TRIM_PKGETC/fonu.env")" = 600
test "$(stat -c %a "$TRIM_PKGVAR/admin.bootstrap")" = 600
grep -q '^FONU_ADMIN_PORT=16893$' "$TRIM_PKGETC/fonu.env"
grep -q '^FONU_PROXY_HTTP_PORT=18080$' "$TRIM_PKGETC/fonu.env"
grep -q '^FONU_PROXY_HTTPS_PORT=9443$' "$TRIM_PKGETC/fonu.env"
if grep -q '^FONU_NGINX_.*PORT=' "$TRIM_PKGETC/fonu.env"; then echo 'legacy port key in new install' >&2; exit 1; fi
python3 - "$TRIM_PKGVAR/admin.bootstrap" "$TRIM_APPDEST/ui/config" <<'PY'
import json,sys
assert json.load(open(sys.argv[1])) == {"username":"test-admin","password":"test-password-123"}
assert json.load(open(sys.argv[2]))[".url"]["fonu.Application"]["port"] == "16893"
PY
printf 'database fixture' > "$TRIM_PKGVAR/fonu.db"
printf 'secret fixture' > "$TRIM_PKGETC/session_secret"
printf 'cert fixture' > "$TRIM_PKGVAR/certs/test.crt"
before="$(sha256sum "$TRIM_PKGVAR/fonu.db" "$TRIM_PKGETC/session_secret" "$TRIM_PKGETC/fonu.env" "$TRIM_PKGVAR/certs/test.crt")"
bash "$cmd/upgrade_init"
bash "$cmd/upgrade_callback"
test "$before" = "$(sha256sum "$TRIM_PKGVAR/fonu.db" "$TRIM_PKGETC/session_secret" "$TRIM_PKGETC/fonu.env" "$TRIM_PKGVAR/certs/test.crt")"
export wizard_http_port="$wizard_admin_port"
if bash "$cmd/install_callback"; then echo "duplicate port accepted" >&2; exit 1; fi
test "$before" = "$(sha256sum "$TRIM_PKGVAR/fonu.db" "$TRIM_PKGETC/session_secret" "$TRIM_PKGETC/fonu.env" "$TRIM_PKGVAR/certs/test.crt")"
unset wizard_http_port
export wizard_http_port=19080 wizard_https_port=19443
bash "$cmd/config_callback"
grep -q '^FONU_PROXY_HTTP_PORT=19080$' "$TRIM_PKGETC/fonu.env"
grep -q '^FONU_PROXY_HTTPS_PORT=19443$' "$TRIM_PKGETC/fonu.env"
# Legacy environment is converted once, without modifying existing DB/certs.
cp "$TRIM_PKGETC/fonu.env" "$root/native.env"
printf '%s\n' 'FONU_ADMIN_PORT=16893' 'FONU_NGINX_HTTP_PORT=19080' 'FONU_NGINX_HTTPS_PORT=19443' 'FONU_NGINX_BIN=/obsolete' 'FONU_SESSION_SECRET=keep-me' > "$TRIM_PKGETC/fonu.env"
bash "$cmd/upgrade_callback"
grep -q '^FONU_PROXY_HTTP_PORT=19080

# A stale PID must never cause a foreign process to be stopped.
sleep 60 &
foreign=$!
trap 'kill "$foreign" 2>/dev/null || true; rm -rf "$root"' EXIT
printf '%s\n' "$foreign" > "$TRIM_PKGVAR/fonu.pid"
mkdir -p "$TRIM_PKGVAR/nginx"
printf '%s\n' "$foreign" > "$TRIM_PKGVAR/nginx/nginx.pid"
printf '%s\n' "$foreign" > "$TRIM_PKGVAR/frp/frpc.pid"
if bash "$cmd/main" status; then echo "foreign PID accepted" >&2; exit 1; fi
bash "$cmd/main" stop
kill -0 "$foreign"
bash "$cmd/upgrade_callback"
test ! -e "$TRIM_PKGVAR/nginx/nginx.pid"
kill -0 "$foreign"
kill "$foreign"
wait "$foreign" || true
echo "FPK stale PID checks passed"

# Validate purge candidates without executing destructive callbacks.
. "$cmd/uninstall_purge_data.sh"
is_fonu_share_path "$root/fonu/certs"
for bad in / /etc /volume1 /volume1/fonu /volume1/fonu/../fonu/certs /volume1/fonu/other; do
  if is_fonu_share_path "$bad"; then echo "unsafe share accepted: $bad" >&2; exit 1; fi
done
echo "FPK purge path checks passed"
 "$TRIM_PKGETC/fonu.env"
grep -q '^FONU_PROXY_HTTPS_PORT=19443

# A stale PID must never cause a foreign process to be stopped.
sleep 60 &
foreign=$!
trap 'kill "$foreign" 2>/dev/null || true; rm -rf "$root"' EXIT
printf '%s\n' "$foreign" > "$TRIM_PKGVAR/fonu.pid"
mkdir -p "$TRIM_PKGVAR/nginx"
printf '%s\n' "$foreign" > "$TRIM_PKGVAR/nginx/nginx.pid"
printf '%s\n' "$foreign" > "$TRIM_PKGVAR/frp/frpc.pid"
if bash "$cmd/main" status; then echo "foreign PID accepted" >&2; exit 1; fi
bash "$cmd/main" stop
kill -0 "$foreign"
kill "$foreign"
wait "$foreign" || true
echo "FPK stale PID checks passed"

# Validate purge candidates without executing destructive callbacks.
. "$cmd/uninstall_purge_data.sh"
is_fonu_share_path "$root/fonu/certs"
for bad in / /etc /volume1 /volume1/fonu /volume1/fonu/../fonu/certs /volume1/fonu/other; do
  if is_fonu_share_path "$bad"; then echo "unsafe share accepted: $bad" >&2; exit 1; fi
done
echo "FPK purge path checks passed"
 "$TRIM_PKGETC/fonu.env"
grep -q '^FONU_SESSION_SECRET=keep-me

# A stale PID must never cause a foreign process to be stopped.
sleep 60 &
foreign=$!
trap 'kill "$foreign" 2>/dev/null || true; rm -rf "$root"' EXIT
printf '%s\n' "$foreign" > "$TRIM_PKGVAR/fonu.pid"
mkdir -p "$TRIM_PKGVAR/nginx"
printf '%s\n' "$foreign" > "$TRIM_PKGVAR/nginx/nginx.pid"
printf '%s\n' "$foreign" > "$TRIM_PKGVAR/frp/frpc.pid"
if bash "$cmd/main" status; then echo "foreign PID accepted" >&2; exit 1; fi
bash "$cmd/main" stop
kill -0 "$foreign"
kill "$foreign"
wait "$foreign" || true
echo "FPK stale PID checks passed"

# Validate purge candidates without executing destructive callbacks.
. "$cmd/uninstall_purge_data.sh"
is_fonu_share_path "$root/fonu/certs"
for bad in / /etc /volume1 /volume1/fonu /volume1/fonu/../fonu/certs /volume1/fonu/other; do
  if is_fonu_share_path "$bad"; then echo "unsafe share accepted: $bad" >&2; exit 1; fi
done
echo "FPK purge path checks passed"
 "$TRIM_PKGETC/fonu.env"
if grep -q '^FONU_NGINX_' "$TRIM_PKGETC/fonu.env"; then echo 'old environment retained' >&2; exit 1; fi
converted="$(sha256sum "$TRIM_PKGETC/fonu.env")"
bash "$cmd/upgrade_callback"
test "$converted" = "$(sha256sum "$TRIM_PKGETC/fonu.env")"
mv "$root/native.env" "$TRIM_PKGETC/fonu.env"
echo "FPK install, default port configuration and upgrade callback checks passed"

# A stale PID must never cause a foreign process to be stopped.
sleep 60 &
foreign=$!
trap 'kill "$foreign" 2>/dev/null || true; rm -rf "$root"' EXIT
printf '%s\n' "$foreign" > "$TRIM_PKGVAR/fonu.pid"
mkdir -p "$TRIM_PKGVAR/nginx"
printf '%s\n' "$foreign" > "$TRIM_PKGVAR/nginx/nginx.pid"
printf '%s\n' "$foreign" > "$TRIM_PKGVAR/frp/frpc.pid"
if bash "$cmd/main" status; then echo "foreign PID accepted" >&2; exit 1; fi
bash "$cmd/main" stop
kill -0 "$foreign"
kill "$foreign"
wait "$foreign" || true
echo "FPK stale PID checks passed"

# Validate purge candidates without executing destructive callbacks.
. "$cmd/uninstall_purge_data.sh"
is_fonu_share_path "$root/fonu/certs"
for bad in / /etc /volume1 /volume1/fonu /volume1/fonu/../fonu/certs /volume1/fonu/other; do
  if is_fonu_share_path "$bad"; then echo "unsafe share accepted: $bad" >&2; exit 1; fi
done
echo "FPK purge path checks passed"
