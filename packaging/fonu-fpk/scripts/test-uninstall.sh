#!/usr/bin/env bash
# Test real deletion only inside isolated fixtures. Never touch host app roots.
set -euo pipefail
root="$(mktemp -d)"
trap 'rm -rf -- "$root"' EXIT
cmd="$(cd "$(dirname "$0")/../cmd" && pwd)"
mkdir -p "$root/cmd" "$root/fonu/var" "$root/fonu/etc" "$root/fonu/target" "$root/com.muxui.fonu/var" "$root/external"
cp "$cmd/uninstall_init" "$cmd/uninstall_callback" "$root/cmd/"
python3 - "$cmd/uninstall_purge_data.sh" "$root" <<'PY'
from pathlib import Path
import sys
src = Path(sys.argv[1]).read_text()
root = Path(sys.argv[2])
# Replace only compile-time path constants in a temporary copy.
for old, new in [
    ('APP_ROOT = Path("/var/apps/fonu")', f'APP_ROOT = Path({str(root / "fonu")!r})'),
    ('LEGACY_ROOT = Path("/var/apps/com.muxui.fonu")', f'LEGACY_ROOT = Path({str(root / "com.muxui.fonu")!r})'),
    ('MOUNTINFO = Path("/proc/self/mountinfo")', f'MOUNTINFO = Path({str(root / "mountinfo")!r})'),
]:
    assert src.count(old) == 1
    src = src.replace(old, new)
(root / "cmd/uninstall_purge_data.sh").write_text(src)
(root / "mountinfo").write_text("1 0 0:1 / / rw - tmpfs tmpfs rw\n")
PY
export TRIM_APPNAME=fonu TRIM_PKGVAR="$root/fonu/var" TRIM_PKGETC="$root/fonu/etc" TRIM_APPDEST="$root/fonu/target"
export TRIM_TEMP_LOGFILE="$root/uninstall.log"
export wizard_delete_data=no
init="$root/cmd/uninstall_init"
callback="$root/cmd/uninstall_callback"
seed() {
  mkdir -p "$TRIM_PKGVAR"/{certs,logs,frp,geo,backups/local,gateway} "$TRIM_PKGETC"
  for f in fonu.db fonu.db-wal fonu.db-shm .secret_key certs/privkey.pem logs/app.log frp/frpc.toml geo/ip2region.xdb backups/local/fonu-manual-fixture.tar.gz gateway/config.json; do
    printf '%s\n' fixture >"$TRIM_PKGVAR/$f"
  done
  printf '%s\n' fixture >"$TRIM_PKGETC/fonu.env"
  printf '%s\n' fixture >"$TRIM_PKGETC/session_secret"
}
expect_fail() {
  if bash "$init"; then echo "unsafe uninstall unexpectedly succeeded" >&2; exit 1; fi
  test -s "$TRIM_PKGVAR/fonu.db"
}
seed
printf 'external\n' >"$root/external/keep.pem"
printf 'legacy\n' >"$root/com.muxui.fonu/var/fonu.db"
ln -s "$root/external" "$TRIM_PKGVAR/external-link"
ln -s "$root/external/keep.pem" "$TRIM_PKGETC/file-link"

# Keep is a true no-op, and the post-uninstall callback never deletes.
bash "$init"
test -s "$TRIM_PKGVAR/.secret_key"
test -s "$TRIM_PKGETC/session_secret"
export wizard_delete_data=yes
bash "$callback"
test -s "$TRIM_PKGVAR/fonu.db"

# Bad second root and other package roots must not remove even the first root.
saved_etc="$TRIM_PKGETC"
export TRIM_PKGETC="$root/external"
expect_fail
export TRIM_PKGETC="$saved_etc"
mv "$TRIM_PKGETC" "$root/real-etc"
ln -s "$root/external" "$TRIM_PKGETC"
expect_fail
rm "$TRIM_PKGETC"
mv "$root/real-etc" "$TRIM_PKGETC"
export TRIM_APPNAME=com.muxui.fonu
expect_fail
export TRIM_APPNAME=fonu

# Mount checks cover both roots before deletion.
mkdir -p "$TRIM_PKGETC/mounted"
printf '32 23 0:9 / %s rw - tmpfs tmpfs rw\n' "$TRIM_PKGETC/mounted" >"$root/mountinfo"
expect_fail
printf '1 0 0:1 / / rw - tmpfs tmpfs rw\n' >"$root/mountinfo"
# Refuse competing lifecycle operations.
exec 8<"$TRIM_PKGVAR"
flock -n 8
expect_fail
flock -u 8
exec 8<&-
# A malicious lock symlink must not be followed.
rm -f "$TRIM_PKGVAR/.lifecycle.lock"
ln -s "$root/external/keep.pem" "$TRIM_PKGVAR/.lifecycle.lock"
expect_fail
test "$(cat "$root/external/keep.pem")" = external
rm "$TRIM_PKGVAR/.lifecycle.lock"

# Running package process without PID file is still detected.
cp "$(command -v sleep)" "$TRIM_APPDEST/fonu"
"$TRIM_APPDEST/fonu" 60 &
child=$!
trap 'kill "$child" 2>/dev/null || true; rm -rf -- "$root"' EXIT
# Wait until exec, not just the background shell.
for _ in {1..50}; do
  [[ "$(readlink "/proc/$child/exe" 2>/dev/null || true)" == "$TRIM_APPDEST/fonu" ]] && break
  sleep .02
done
test "$(readlink "/proc/$child/exe")" = "$TRIM_APPDEST/fonu"
expect_fail
kill -0 "$child"
kill "$child"
wait "$child" || true
trap 'rm -rf -- "$root"' EXIT
# An unrelated live PID is never killed; ambiguous PID records block deletion.
sleep 60 &
child=$!
trap 'kill "$child" 2>/dev/null || true; rm -rf -- "$root"' EXIT
printf '%s\n' "$child" >"$TRIM_PKGVAR/frp/frpc.pid"
expect_fail
kill -0 "$child"
kill "$child"
wait "$child" || true
trap 'rm -rf -- "$root"' EXIT
rm "$TRIM_PKGVAR/frp/frpc.pid"

# Unwritable second root must fail before any data is removed (non-root CI).
if [[ "$(id -u)" != 0 ]]; then
  chmod 500 "$TRIM_PKGETC"
  expect_fail
  chmod 700 "$TRIM_PKGETC"
fi

# Complete cleanup includes hidden keys, WAL, archives and symlinks themselves.
bash "$init"
test -z "$(find "$TRIM_PKGVAR" "$TRIM_PKGETC" -mindepth 1 -print -quit)"
test "$(cat "$root/external/keep.pem")" = external
test "$(cat "$root/com.muxui.fonu/var/fonu.db")" = legacy
bash "$init"
test -z "$(find "$TRIM_PKGVAR" "$TRIM_PKGETC" -mindepth 1 -print -quit)"
bash "$callback"
# Reinstall after successful cleanup can initialize a new account.
export wizard_admin_port=16893 wizard_admin_username=new-admin wizard_admin_password=new-password-123 wizard_admin_password_confirm=new-password-123
bash "$cmd/install_callback"
test -s "$TRIM_PKGVAR/admin.bootstrap"
test -s "$TRIM_PKGETC/fonu.env"
test ! -e "$TRIM_PKGVAR/fonu.db"
grep -q 'new-admin' "$TRIM_PKGVAR/admin.bootstrap"
# Inject a surviving file to exercise the post-delete verification, not success.
seed
python3 - "$root/cmd/uninstall_purge_data.sh" <<'PY'
from pathlib import Path
import sys
p = Path(sys.argv[1])
s = p.read_text()
needle = '            if child == lock:'
assert s.count(needle) == 1
p.write_text(s.replace(needle, '            if child == lock or child.name == "fonu.db":'))
PY
expect_fail
grep -q '仍有应用数据残留' "$TRIM_TEMP_LOGFILE"
echo "FPK uninstall: retain, full purge, unsafe roots, mount, lock, running processes, reinstall and residual checks passed"
