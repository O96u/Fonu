#!/usr/bin/env bash
# Prebuilt static ELF payloads do not need a target SDK or cross linker.
set -euo pipefail
export LC_ALL=C
pkg="$(cd "$(dirname "$0")/.." && pwd)"
[[ $# == 5 ]] || { echo 'usage: build-package.sh ipk|apk PACKAGE_ARCH VERSION PAYLOAD_DIR OUT_DIR' >&2; exit 2; }
format="$1"; arch="$2"; version="$3"; payload="$(cd "$4" && pwd)"
mkdir -p "$5"; out="$(cd "$5" && pwd)"
[[ "$version" =~ ^[0-9]+(\.[0-9]+){2,3}(-(beta|rc)\.[0-9]+)?$ ]] || { echo 'Invalid version' >&2; exit 2; }
case "$format" in ipk|apk) ;; *) exit 2 ;; esac
case "$arch" in
  x86_64) machine='Advanced Micro Devices X86-64' ;;
  aarch64_generic|aarch64_cortex-a53) machine='AArch64' ;;
  *) exit 2 ;;
esac
pkg_version="$(sed -E 's/-(beta|rc)\./_\1/' <<< "$version")"
(cd "$payload"; sha256sum -c SHA256SUMS)
for bin in fonu frpc; do
  readelf -h "$payload/$bin" | grep -F "$machine" >/dev/null
  if readelf -l "$payload/$bin" | grep INTERP >/dev/null; then
    echo "Unexpected dynamically linked binary: $bin" >&2; exit 1
  fi
done
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
data="$tmp/data"; control="$tmp/control"; scripts="$tmp/scripts"; inspect="$tmp/inspect"
mkdir -p "$data/usr/bin" "$data/usr/lib/fonu" "$data/usr/share/fonu/migrations" \
  "$data/usr/share/fonu/licenses" "$data/etc/init.d" "$data/etc/config" \
  "$control" "$scripts" "$inspect"
install -m 755 "$payload/fonu" "$data/usr/bin/fonu"
install -m 755 "$payload/frpc" "$data/usr/lib/fonu/frpc"
install -m 644 "$payload"/migrations/*.sql "$data/usr/share/fonu/migrations/"
install -m 644 "$payload/LICENSE" "$data/usr/share/fonu/licenses/Fonu.txt"
install -m 644 "$payload/FRP-LICENSE" "$data/usr/share/fonu/licenses/FRP.txt"
install -m 755 "$pkg/files/fonu.init" "$data/etc/init.d/fonu"
install -m 600 "$pkg/files/fonu.config" "$data/etc/config/fonu"
cp -a "$pkg/files/luci/." "$data/"
chmod 755 "$data/usr/libexec/rpcd/luci.fonu"
chmod 644 "$data/usr/share/luci/menu.d/luci-app-fonu.json" "$data/usr/share/rpcd/acl.d/luci-app-fonu.json" "$data/www/luci-static/resources/view/fonu/overview.js"
description='Fonu native reverse proxy, DDNS, ACME, WAF and FRP'
url='https://github.com/O96u/Fonu'
filename="fonu_${version}_${arch}.$format"

# Same OpenWrt lifecycle entry points used by package-pack.mk. Never run
# init scripts on the CI host or explicitly remove persistent app data.
cat > "$control/postinst" <<'EOF'
#!/bin/sh
[ "${IPKG_NO_SCRIPT:-}" = 1 ] && exit 0
[ -s "${IPKG_INSTROOT:-}/lib/functions.sh" ] || exit 0
. "${IPKG_INSTROOT:-}/lib/functions.sh"
default_postinst "$0" "$@"
ret=$?
if [ -z "${IPKG_INSTROOT:-}" ]; then
  rm -f /tmp/luci-indexcache /tmp/luci-indexcache.*
  [ ! -x /etc/init.d/rpcd ] || /etc/init.d/rpcd reload >/dev/null 2>&1 || true
fi
exit "$ret"
EOF
cat > "$control/prerm" <<'EOF'
#!/bin/sh
[ -s "${IPKG_INSTROOT:-}/lib/functions.sh" ] || exit 0
. "${IPKG_INSTROOT:-}/lib/functions.sh"
default_prerm "$0" "$@"
EOF
chmod 755 "$control/postinst" "$control/prerm"
printf '/etc/config/fonu\n' > "$control/conffiles"

archive() {
  local dir="$1" dest="$2"; shift 2
  tar --format=gnu --sort=name --numeric-owner --owner=0 --group=0 \
    -C "$dir" -cf - "$@" | gzip -n > "$dest"
}
verify_data() {
  local extracted="$1"
  # Compare every installed file including scripts, SQL and licenses.
  diff -qr "$data" "$extracted"
  for f in usr/bin/fonu usr/lib/fonu/frpc etc/init.d/fonu usr/libexec/rpcd/luci.fonu; do
    test -x "$extracted/$f"
  done
  test "$(stat -c %a "$extracted/etc/config/fonu")" = 600
}
if [[ "$format" == ipk ]]; then
  # OpenWrt 24.10 uses a gzip-compressed tar container (not Debian ar).
  archive "$data" "$tmp/data.tar.gz" .
  bytes="$(gzip -dc "$tmp/data.tar.gz" | wc -c)"
  cat > "$control/control" <<EOF
Package: fonu
Version: $pkg_version-1
Architecture: $arch
Depends: ca-bundle, luci-base, rpcd, jshn
Section: net
Priority: optional
Maintainer: Fonu contributors
License: GPL-3.0-only
Source: fonu/openwrt
URL: $url
Installed-Size: $bytes
Description: $description
EOF
  printf '2.0\n' > "$tmp/debian-binary"
  archive "$control" "$tmp/control.tar.gz" .
  archive "$tmp" "$tmp/$filename" ./debian-binary ./data.tar.gz ./control.tar.gz
  mkdir "$tmp/outer" "$tmp/check-control"
  tar -xzf "$tmp/$filename" -C "$tmp/outer"
  [[ "$(cat "$tmp/outer/debian-binary")" = 2.0 ]]
  tar -xzf "$tmp/outer/control.tar.gz" -C "$tmp/check-control"
  diff -qr "$control" "$tmp/check-control"
  tar -xzf "$tmp/outer/data.tar.gz" -C "$inspect"
  verify_data "$inspect"
  tar --numeric-owner -tvzf "$tmp/outer/data.tar.gz" | awk '$2!="0/0" {bad=1} END{exit bad}'
else
  # APK v3 is a different format. Alpine 3.23 includes the native apk
  # mkpkg/extract tools; do not generate an IPK with an .apk extension.
  metadata="$data/lib/apk/packages"
  mkdir -p "$metadata"
  (cd "$data"; find . -type f -printf '/%P\n' | sort) > "$tmp/fonu.list"
  mv "$tmp/fonu.list" "$metadata/fonu.list"
  cp "$control/conffiles" "$metadata/fonu.conffiles"
  printf '/etc/config/fonu %s\n' "$(sha256sum "$data/etc/config/fonu" | cut -d' ' -f1)" > "$metadata/fonu.conffiles_static"
  cat > "$scripts/post-install" <<'EOF'
#!/bin/sh
[ "${IPKG_NO_SCRIPT:-}" = 1 ] && exit 0
[ -s "${IPKG_INSTROOT:-}/lib/functions.sh" ] || exit 0
. "${IPKG_INSTROOT:-}/lib/functions.sh"
export root="${IPKG_INSTROOT:-}" pkgname=fonu
add_group_and_user
default_postinst
ret=$?
if [ -z "${IPKG_INSTROOT:-}" ]; then
  rm -f /tmp/luci-indexcache /tmp/luci-indexcache.*
  [ ! -x /etc/init.d/rpcd ] || /etc/init.d/rpcd reload >/dev/null 2>&1 || true
fi
exit "$ret"
EOF
  { printf '#!/bin/sh\nexport PKG_UPGRADE=1\n'; tail -n +2 "$scripts/post-install"; } > "$scripts/post-upgrade"
  cat > "$scripts/pre-deinstall" <<'EOF'
#!/bin/sh
[ -s "${IPKG_INSTROOT:-}/lib/functions.sh" ] || exit 0
. "${IPKG_INSTROOT:-}/lib/functions.sh"
export root="${IPKG_INSTROOT:-}" pkgname=fonu
default_prerm
EOF
  chmod 755 "$scripts/"*
  image='alpine:3.23'
  docker pull "$image"
  docker run --rm --network none \
    -e "PKG_ARCH=$arch" -e "PKG_VERSION=$pkg_version-r1" \
    -e "PKG_DESC=$description" -e "PKG_URL=$url" -e "PKG_FILE=$filename" \
    -v "$data:/src:ro" -v "$scripts:/scripts:ro" -v "$tmp:/work" \
    "$image" sh -eu -c '
      mkdir /pkg
      cp -a /src/. /pkg/
      chown -R 0:0 /pkg
      apk mkpkg --info name:fonu --info "version:$PKG_VERSION" \
        --info "arch:$PKG_ARCH" --info "description:$PKG_DESC" \
        --info license:GPL-3.0-only --info origin:fonu/openwrt \
        --info "url:$PKG_URL" --info "maintainer:Fonu contributors" \
        --info "depends:ca-bundle luci-base rpcd jshn" \
        --script post-install:/scripts/post-install \
        --script post-upgrade:/scripts/post-upgrade \
        --script pre-deinstall:/scripts/pre-deinstall \
        --files /pkg --output "/work/$PKG_FILE"
      chmod 644 "/work/$PKG_FILE"
      owner="$(stat -c "%u:%g" /work/inspect)"
      trap "chown -R $owner /work/inspect" EXIT
      apk extract --allow-untrusted --destination /work/inspect "/work/$PKG_FILE"
      bad="$(find /work/inspect -mindepth 1 \( ! -user root -o ! -group root \) -print -quit)"
      test -z "$bad"
    '
  verify_data "$inspect"
fi
test -s "$tmp/$filename"
install -m 644 "$tmp/$filename" "$out/$filename"
printf 'Built and checked %s\n' "$out/$filename"
