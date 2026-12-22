#!/bin/sh
# Host-side contract test: mock OpenWrt UCI/procd, exercise actual init script.
set -eu
root="$(CDPATH='' cd -- "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
MOCK_ENABLED=0
MOCK_ADMIN_IPV6=0
MOCK_DATA_DIR="$tmp/data with spaces"
MOCK_LISTEN='127.0.0.1:16893'
config_load() { [ "$1" = fonu ]; }
config_get_bool() { case "$3" in enabled) eval "$1=\$MOCK_ENABLED" ;; admin_ipv6) eval "$1=\$MOCK_ADMIN_IPV6" ;; *) return 1 ;; esac; }
config_get() {
	case "$3" in
		listen) eval "$1=\$MOCK_LISTEN" ;;
		data_dir) eval "$1=\$MOCK_DATA_DIR" ;;
		*) return 1 ;;
	esac
}
procd_open_instance() { printf 'open\n' >> "$tmp/calls"; }
procd_close_instance() { printf 'close\n' >> "$tmp/calls"; }
procd_set_param() { printf '%s\n' "$@" >> "$tmp/calls"; }
procd_add_reload_trigger() { printf 'trigger %s\n' "$1" >> "$tmp/calls"; }
logger() { :; }
. "$root/files/fonu.init"
start_service
[ ! -e "$tmp/calls" ]
MOCK_ENABLED=1
start_service
test -d "$MOCK_DATA_DIR"
grep -Fx 'FONU_LISTEN=127.0.0.1:16893' "$tmp/calls"
grep -Fx 'FONU_ADMIN_IPV6=0' "$tmp/calls"
MOCK_ADMIN_IPV6=1
start_service
grep -Fx 'FONU_ADMIN_IPV6=1' "$tmp/calls"
grep -Fx "FONU_DATA_DIR=$MOCK_DATA_DIR" "$tmp/calls"
grep -Fx 'FONU_MIGRATIONS_DIR=/usr/share/fonu/migrations' "$tmp/calls"
grep -Fx 'FONU_FRPC_BIN=/usr/lib/fonu/frpc' "$tmp/calls"
grep -Fx 'term_timeout' "$tmp/calls"
grep -Fx '30' "$tmp/calls"
service_triggers
grep -Fx 'trigger fonu' "$tmp/calls"
MOCK_DATA_DIR=relative
if start_service; then
	echo 'relative directory was accepted' >&2
	exit 1
fi
restart() { printf 'restart\n' >> "$tmp/calls"; }
reload_service
grep -Fx restart "$tmp/calls"
grep -F "option enabled '1'" "$root/files/fonu.config"
echo 'OpenWrt service contract passed'
