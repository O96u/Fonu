# shellcheck shell=bash
# Sourced by uninstall_init / uninstall_callback when the user chooses to delete all data.

# Only exact system-provisioned var/etc roots may be purged. Shared files
# are never recursively removed, even when the user selects delete data.
owned_package_dir() {
  local candidate="$1" expected="$2" old="$3" actual canonical legacy
  [[ -n "$candidate" && "$candidate" = /* && -d "$candidate" ]] || return 1
  actual="$(readlink -f -- "$candidate")" || return 1
  canonical="$(readlink -f -- "$expected")" || return 1
  [[ "$actual" == "$canonical" && "$actual" != / && "$actual" != /var && "$actual" != /etc ]] || return 1
  [[ "$actual" == */com.muxui.fonu || "$actual" == */com.muxui.fonu/var || "$actual" == */com.muxui.fonu/etc ]] || return 1
  legacy="$(readlink -f -- "$old" 2>/dev/null || true)"
  [[ -z "$legacy" || "$actual" != "$legacy" ]] || return 1
  printf '%s\n' "$actual"
}

purge_fonu_user_data() {
  local log="${TRIM_TEMP_LOGFILE:-/tmp/fonu-uninstall.log}"
  local app_name="${TRIM_APPNAME:-com.muxui.fonu}"
  [[ "$app_name" == com.muxui.fonu ]] || return 1
  local app_root="/var/apps/${app_name}"

  log_msg() {
    printf '%s - %s\n' "$(date '+%Y-%m-%d %H:%M:%S')" "$1" >>"$log"
  }

  log_msg "purge: start (wizard_delete_data=${wizard_delete_data:-})"

  local kind candidate dir
  for kind in var etc; do
    if [ "$kind" = var ]; then candidate="${TRIM_PKGVAR:-}"; else candidate="${TRIM_PKGETC:-}"; fi
    if ! dir="$(owned_package_dir "$candidate" "$app_root/$kind" "/var/apps/fonu/$kind")"; then
      log_msg "purge: refused unrecognized $kind directory"
      continue
    fi
    # Refuse nested mountpoints, including bind mounts, before deleting data.
    if ! python3 - "$dir" <<'PY'
import re, sys
from pathlib import Path
root=Path(sys.argv[1])
for line in Path("/proc/self/mountinfo").read_text().splitlines():
    path=Path(re.sub(r"\\([0-7]{3})",lambda m: chr(int(m.group(1),8)),line.split()[4]))
    if root in path.parents:
        raise SystemExit(1)
PY
    then log_msg "purge: refused nested mount or unreadable mount information"; return 1; fi
    # Retain the system-created directory itself; do not follow child links.
    if find "$dir" -mindepth 1 -maxdepth 1 -exec rm -rf -- {} + 2>>"$log"; then
      log_msg "purge: removed package $kind contents"
    else
      log_msg "purge: failed package $kind contents"
      return 1
    fi
  done

  # User files in shared folders are deliberately retained. fnOS manages
  # declared shares; never recursively delete user-authorized directories.
  log_msg "purge: done"
}

should_purge_fonu_data() {
  case "${wizard_delete_data:-no}" in
    yes|true|1|on|Yes|YES) return 0 ;;
    *) return 1 ;;
  esac
}
