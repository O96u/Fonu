#!/usr/bin/env bash
# Explicit, offline administrator migration. Never run from FPK lifecycle.
set -euo pipefail
umask 077
[[ "${1:-}" == --apply && $# == 2 ]] || { echo "Usage: sudo bash migrate-package-id.sh --apply /absolute/existing/backup-directory"; exit 2; }
[[ "$(id -u)" == 0 ]] || { echo "Administrator required only for this one-time migration"; exit 1; }
for cmd in rsync python3 flock readlink; do command -v "$cmd" >/dev/null || { echo "Missing $cmd"; exit 1; }; done
old=/var/apps/com.muxui.fonu
new=/var/apps/fonu
[[ -d "$old/var" && -d "$old/etc" && -d "$new/var" && -d "$new/etc" ]] || { echo "Install both package identities first; stop both in app center"; exit 1; }
id fonu >/dev/null
backup_parent="$(readlink -f -- "$2")"
[[ -d "$backup_parent" && "$2" == /* ]] || exit 1
declare -A roots
for app in old new; do
  for kind in var etc; do
    path="$(readlink -f -- "${!app}/$kind")"
    name=com.muxui.fonu; [[ "$app" == old ]] || name=fonu
    [[ "$path" == */"$name" || "$path" == */"$name"/"$kind" ]] || { echo "Unrecognized $app $kind location; use manual backup/restore"; exit 1; }
    roots["$app-$kind"]="$path"
  done
done
# Reject nested mounts (including bind mounts) rather than copying/deleting
# data outside the declared package directory.
python3 - "${roots[@]}" <<'PY'
import re, sys
from pathlib import Path
roots=[Path(p) for p in sys.argv[1:]]
for line in Path('/proc/self/mountinfo').read_text().splitlines():
    raw=line.split()[4]
    path=Path(re.sub(r'\\([0-7]{3})',lambda m: chr(int(m.group(1),8)),raw))
    if any(root in path.parents for root in roots):
        raise SystemExit("Nested mount in package data; use manual migration")
PY
# No overlapping data roots, no backups inside either application.
keys=(old-var old-etc new-var new-etc)
for k in "${keys[@]}"; do
  for j in "${keys[@]}"; do
    [[ "$k" == "$j" ]] && continue
    [[ "${roots[$k]}/" != "${roots[$j]}/"* ]] || { echo "Overlapping roots refused"; exit 1; }
  done
  [[ "$backup_parent/" != "${roots[$k]}/"* ]] || { echo "Backup must be external to both apps"; exit 1; }
  # Reject links, device files, sockets and special files; no traversal/copy.
  [[ -z "$(find "${roots[$k]}" -mindepth 1 ! -type d ! -type f -print -quit)" ]] || { echo "Unsupported special file in $k; use manual migration"; exit 1; }
done
[[ -s "${roots[old-var]}/fonu.db" ]] || { echo "Legacy database missing"; exit 1; }
for k in old-etc new-etc; do
  envfile="${roots[$k]}/fonu.env"
  if [[ -f "$envfile" ]] && grep -Eq '^[[:space:]]*(export[[:space:]]+)?FONU_DATA_DIR=' "$envfile"; then
    echo "Custom FONU_DATA_DIR needs manual migration"; exit 1
  fi
done
for k in old-var new-var; do
  [[ ! -e "${roots[$k]}/restore-pending" && ! -e "${roots[$k]}/admin.bootstrap" ]] || { echo "Pending restore/bootstrap; finish it first"; exit 1; }
done
# Lifecycle locks prevent a concurrent start/stop during migration. Preserve ownership.
lock_one() {
  local dir="$1" lock="$1/.lifecycle.lock"
  if [[ ! -e "$lock" ]]; then (set -o noclobber; : > "$lock") || return 1; chown --reference="$dir" "$lock"; fi
  [[ -f "$lock" && ! -L "$lock" ]]
}
# Directory locks also survive deletion of a historical lock file.
exec 6<"${roots[old-var]}"; flock -n 6 || { echo "Source lifecycle busy"; exit 1; }
exec 7<"${roots[new-var]}"; flock -n 7 || { echo "Destination lifecycle busy"; exit 1; }
lock_one "${roots[old-var]}"; lock_one "${roots[new-var]}"
exec 8<>"${roots[old-var]}/.lifecycle.lock"; flock -n 8 || { echo "Legacy lifecycle busy"; exit 1; }
exec 9<>"${roots[new-var]}/.lifecycle.lock"; flock -n 9 || { echo "New lifecycle busy"; exit 1; }
# Root can inspect all processes; never stop/kill arbitrary PIDs.
for app in "$old" "$new"; do
  for bin in fonu frpc Nginx nginx; do
    [[ -e "$app/target/$bin" ]] || continue
    expected="$(readlink -f -- "$app/target/$bin")"
    for proc in /proc/[0-9]*/exe; do
      actual="$(readlink "$proc" 2>/dev/null || true)"
      [[ "${actual% (deleted)}" != "$expected" ]] || { echo "Stop both apps and child processes in app center"; exit 1; }
    done
  done
done
backup="$(mktemp -d "$backup_parent/fonu-id-migration.XXXXXXXX")"
chmod 700 "$backup"
copy=(rsync -a --one-file-system --no-links --no-devices --no-specials --exclude=/.lifecycle.lock)
# Do not trust size/mtime: distinct SQLite files can have identical metadata.
verify_copy() {
  local differences
  differences="$(rsync -rnc --one-file-system --delete --exclude=/.lifecycle.lock --itemize-changes -- "$1" "$2")" || return 1
  if [[ -n "$differences" ]]; then
    echo "Migration copy verification failed" >&2
    return 1
  fi
}
for k in "${keys[@]}"; do
  mkdir "$backup/$k"
  "${copy[@]}" "${roots[$k]}/" "$backup/$k/"
  verify_copy "${roots[$k]}/" "$backup/$k/"
done
python3 - "$backup/old-var/fonu.db" <<'PY'
import sqlite3, sys
from pathlib import Path
uri=Path(sys.argv[1]).resolve().as_uri()+"?mode=ro"
with sqlite3.connect(uri, uri=True) as db:
    if db.execute("PRAGMA quick_check").fetchall() != [("ok",)]:
        raise SystemExit("Legacy database failed integrity check; no data replaced")
PY
printf '%s\n' "$backup" > "$backup/SNAPSHOT_READY"
echo "Both original snapshots saved: $backup"
echo "Replacing only new package var/etc. Old package and shares remain untouched."
rollback() {
  echo "Migration interrupted/failed; restoring original new-package snapshot" >&2
  local rc=0
  rm -f -- "$backup/MIGRATION_COMPLETE" || rc=1
  for kind in var etc; do
    "${copy[@]}" --ignore-times --delete "$backup/new-$kind/" "${roots[new-$kind]}/" || rc=1
    verify_copy "$backup/new-$kind/" "${roots[new-$kind]}/" || rc=1
  done
  if ((rc)); then echo "Rollback verification failed; restore manually from the preserved snapshot" >&2; fi
  echo "Backup retained: $backup" >&2
  return "$rc"
}
trap 'rollback || true' ERR
trap 'rollback || true; exit 1' HUP INT TERM
for kind in var etc; do
  "${copy[@]}" --ignore-times --delete --chown=fonu:fonu "$backup/old-$kind/" "${roots[new-$kind]}/"
  verify_copy "$backup/old-$kind/" "${roots[new-$kind]}/"
done
# Runtime PID files do not belong to the migrated package.
rm -f -- "${roots[new-var]}/fonu.pid" "${roots[new-var]}/frp/frpc.pid" "${roots[new-var]}/nginx/nginx.pid"
# Do not rewrite arbitrary user-configured paths. Operator reviews before start.
printf '%s\n' completed > "$backup/MIGRATION_COMPLETE"
trap - ERR HUP INT TERM
echo "Migration copied. Keep both apps stopped until old absolute paths, port and shared-folder permissions have been reviewed."
echo "Backup: $backup. Do not uninstall the legacy app until validation succeeds."
