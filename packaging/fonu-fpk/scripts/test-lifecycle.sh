#!/usr/bin/env bash
# Run only against isolated fixtures, never a real fnOS installation.
set -euo pipefail
root="$(mktemp -d)"
trap 'rm -rf "$root"' EXIT
export TRIM_PKGVAR="$root/var" TRIM_PKGETC="$root/etc" TRIM_APPDEST="$root/target"
export TRIM_APPNAME="fonu-ci-test-$$" TRIM_TEMP_LOGFILE="$root/install.log"
export wizard_admin_username="test-admin" wizard_admin_password="test-password-123" wizard_admin_password_confirm="test-password-123"
export wizard_admin_port=16893
unset wizard_admin_allow_public wizard_http_port wizard_https_port wizard_admin_ipv6
mkdir -p "$TRIM_APPDEST/ui"
printf '%s\n' '{".url":{"fonu.Application":{"port":"6893"}}}' > "$TRIM_APPDEST/ui/config"
cmd="$(cd "$(dirname "${BASH_SOURCE[0]}")/../cmd" && pwd)"
# No default shared folders may be provisioned by an FPK.
python3 - "$cmd/../config/resource" <<'PYRESOURCE'
import json, sys
with open(sys.argv[1], encoding="utf-8") as f:
    assert json.load(f) == {}, "unused FPK resource declarations"
PYRESOURCE
if wizard_admin_allow_public=invalid bash "$cmd/install_callback"; then echo "invalid access option accepted" >&2; exit 1; fi
TRIM_PKGVAR="$root/public-var" TRIM_PKGETC="$root/public-etc" wizard_admin_allow_public=true wizard_desktop_mode=url bash "$cmd/install_callback"
grep -q '^FONU_DESKTOP_MODE=url$' "$root/public-etc/fonu.env"
grep -q '"type": "url"' "$TRIM_APPDEST/ui/config"
bash "$cmd/install_callback"
python3 - "$root/public-var/admin.bootstrap" "$TRIM_PKGVAR/admin.bootstrap" <<'PY'
import json, sys
for path, expected in zip(sys.argv[1:], (True, False)):
    with open(path, encoding="utf-8") as f:
        assert json.load(f)["allow_public"] is expected
PY
test -d "$TRIM_PKGVAR/gateway"
test ! -e "$TRIM_PKGVAR/nginx"
test ! -e "$TRIM_PKGVAR/cache"
test "$(stat -c %a "$TRIM_PKGETC/fonu.env")" = 600
test "$(stat -c %a "$TRIM_PKGVAR/admin.bootstrap")" = 600
grep -q '^FONU_ADMIN_IPV6=false$' "$TRIM_PKGETC/fonu.env"
grep -q '^FONU_ADMIN_PORT=16893$' "$TRIM_PKGETC/fonu.env"
if grep -q '^FONU_PROXY_.*PORT=' "$TRIM_PKGETC/fonu.env"; then echo 'obsolete port options in new install' >&2; exit 1; fi
if grep -q '^FONU_NGINX_.*PORT=' "$TRIM_PKGETC/fonu.env"; then echo 'legacy port key in new install' >&2; exit 1; fi
python3 - "$TRIM_PKGVAR/admin.bootstrap" "$TRIM_APPDEST/ui/config" <<'PY'
import json,sys
assert json.load(open(sys.argv[1])) == {"allow_public":False,"username":"test-admin","password":"test-password-123"}
assert json.load(open(sys.argv[2]))[".url"]["fonu.Application"]["type"] == "iframe"
PY
printf 'database fixture' > "$TRIM_PKGVAR/fonu.db"
printf 'secret fixture' > "$TRIM_PKGETC/session_secret"
printf 'cert fixture' > "$TRIM_PKGVAR/certs/test.crt"
before="$(sha256sum "$TRIM_PKGVAR/fonu.db" "$TRIM_PKGETC/session_secret" "$TRIM_PKGETC/fonu.env" "$TRIM_PKGVAR/certs/test.crt")"
bash "$cmd/upgrade_init"
cp "$cmd/../app/ui/config" "$TRIM_APPDEST/ui/config"
bash "$cmd/upgrade_callback"
python3 - "$TRIM_APPDEST/ui/config" <<'PY'
import json, sys
with open(sys.argv[1], encoding="utf-8") as f:
    entry = json.load(f)[".url"]["fonu.Application"]
assert entry["type"] == "iframe" and entry["protocol"] == "" and "port" not in entry
assert entry["gatewaySocket"] == "app.sock" and entry["gatewayPrefix"] == "/app/fonu" and entry["url"] == "/app/fonu/"
PY
test "$before" = "$(sha256sum "$TRIM_PKGVAR/fonu.db" "$TRIM_PKGETC/session_secret" "$TRIM_PKGETC/fonu.env" "$TRIM_PKGVAR/certs/test.crt")"
# Reinstall with retained data must preserve administrator and key.
rm -f "$TRIM_PKGVAR/admin.bootstrap"
export wizard_admin_port=16999
bash "$cmd/install_callback"
test ! -e "$TRIM_PKGVAR/admin.bootstrap"
test "$before" = "$(sha256sum "$TRIM_PKGVAR/fonu.db" "$TRIM_PKGETC/session_secret" "$TRIM_PKGETC/fonu.env" "$TRIM_PKGVAR/certs/test.crt")"
# Invalid admin ports must not change any persisted configuration.
export wizard_admin_port=70000
if bash "$cmd/install_callback"; then echo "invalid admin port accepted" >&2; exit 1; fi
if bash "$cmd/config_callback"; then echo "invalid admin config port accepted" >&2; exit 1; fi
test "$before" = "$(sha256sum "$TRIM_PKGVAR/fonu.db" "$TRIM_PKGETC/session_secret" "$TRIM_PKGETC/fonu.env" "$TRIM_PKGVAR/certs/test.crt")"

export wizard_admin_port=18080
wizard_desktop_mode=url bash "$cmd/config_callback"
cp "$cmd/../app/ui/config" "$TRIM_APPDEST/ui/config"
bash "$cmd/upgrade_callback"
grep -q '^FONU_ADMIN_PORT=18080$' "$TRIM_PKGETC/fonu.env"
grep -q '^FONU_LISTEN=:18080$' "$TRIM_PKGETC/fonu.env"
if grep -q '^FONU_PROXY_.*PORT=' "$TRIM_PKGETC/fonu.env"; then echo 'obsolete port options in config' >&2; exit 1; fi
python3 - "$TRIM_APPDEST/ui/config" <<'PY'
import json,sys
entry = json.load(open(sys.argv[1]))[".url"]["fonu.Application"]
assert entry["port"] == "18080" and entry["type"] == "url" and "gatewaySocket" not in entry
PY

if wizard_desktop_mode=invalid bash "$cmd/config_callback"; then exit 1; fi
wizard_desktop_mode=iframe bash "$cmd/config_callback"
grep -q '"type": "iframe"' "$TRIM_APPDEST/ui/config"
! grep -q 'FONU_DESKTOP_MODE=url' "$TRIM_PKGETC/fonu.env"
# Admin-only changes preserve explicitly configured legacy proxy ports.
printf '%s\n' 'FONU_PROXY_HTTP_PORT=19080' 'FONU_PROXY_HTTPS_PORT=19443' 'export FONU_FRPC_BIN=/custom/frpc' '# retained comment' >> "$TRIM_PKGETC/fonu.env"
export wizard_admin_port=16893
bash "$cmd/config_callback"
grep -q '^FONU_ADMIN_PORT=16893$' "$TRIM_PKGETC/fonu.env"
grep -q '^FONU_PROXY_HTTP_PORT=19080$' "$TRIM_PKGETC/fonu.env"
grep -q '^FONU_PROXY_HTTPS_PORT=19443$' "$TRIM_PKGETC/fonu.env"
grep -q '^export FONU_FRPC_BIN=/custom/frpc$' "$TRIM_PKGETC/fonu.env"
grep -q '^# retained comment$' "$TRIM_PKGETC/fonu.env"
# Explicit IPv6 opt-in is preserved on unrelated edits, and can be revoked.
wizard_admin_ipv6=true bash "$cmd/config_callback"
grep -q '^FONU_ADMIN_IPV6=true$' "$TRIM_PKGETC/fonu.env"
wizard_admin_ipv6=keep bash "$cmd/config_callback"
grep -q '^FONU_ADMIN_IPV6=true$' "$TRIM_PKGETC/fonu.env"
wizard_admin_ipv6=false bash "$cmd/config_callback"
grep -q '^FONU_ADMIN_IPV6=false$' "$TRIM_PKGETC/fonu.env"
test "$(grep -c '^FONU_ADMIN_IPV6=' "$TRIM_PKGETC/fonu.env")" = 1
before_ipv6="$(sha256sum "$TRIM_PKGETC/fonu.env")"
if wizard_admin_ipv6=invalid bash "$cmd/config_callback"; then echo "invalid IPv6 selection accepted" >&2; exit 1; fi
test "$before_ipv6" = "$(sha256sum "$TRIM_PKGETC/fonu.env")"
# Verify one-time environment migration and preserve unrelated secrets.
cp "$TRIM_PKGETC/fonu.env" "$root/native.env"
printf '%s\n' 'FONU_ADMIN_PORT=16893' 'FONU_NGINX_HTTP_PORT=19080' 'FONU_NGINX_HTTPS_PORT=19443' 'FONU_NGINX_BIN=/obsolete' 'FONU_SESSION_SECRET=keep-me' > "$TRIM_PKGETC/fonu.env"
bash "$cmd/upgrade_callback"
grep -q '^FONU_PROXY_HTTP_PORT=19080$' "$TRIM_PKGETC/fonu.env"
grep -q '^FONU_PROXY_HTTPS_PORT=19443$' "$TRIM_PKGETC/fonu.env"
grep -q '^FONU_SESSION_SECRET=keep-me$' "$TRIM_PKGETC/fonu.env"
if grep -q '^FONU_NGINX_' "$TRIM_PKGETC/fonu.env"; then echo 'old environment retained' >&2; exit 1; fi
converted="$(sha256sum "$TRIM_PKGETC/fonu.env")"
bash "$cmd/upgrade_callback"
test "$converted" = "$(sha256sum "$TRIM_PKGETC/fonu.env")"
mv "$root/native.env" "$TRIM_PKGETC/fonu.env"
echo "FPK install, admin configuration and upgrade callback checks passed"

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

bash "$(dirname "$cmd")/scripts/test-uninstall.sh"
