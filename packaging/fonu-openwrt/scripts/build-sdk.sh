#!/usr/bin/env bash
set -euo pipefail
pkg="$(cd "$(dirname "$0")/.." && pwd)"
[[ $# == 5 ]] || { echo 'usage: build-sdk.sh ipk|apk PACKAGE_ARCH VERSION PAYLOAD_DIR OUT_DIR' >&2; exit 2; }
format="$1"; arch="$2"; version="$3"; payload="$(cd "$4" && pwd)"
mkdir -p "$5"; out="$(cd "$5" && pwd)"
[[ "$version" =~ ^[0-9]+(\.[0-9]+){2,3}(-(beta|rc)\.[0-9]+)?$ ]] || { echo 'Invalid version' >&2; exit 2; }
# APK understands _betaN/_rcN, unlike the GitHub tag spelling.
pkg_version="$(sed -E 's/-(beta|rc)\./_\1/' <<< "$version")"
read -r _ _ release target gcc sha < <(awk -v f="$format" -v a="$arch" '$1==f && $2==a {print}' "$pkg/scripts/sdk-lock.tsv")
[[ "$sha" =~ ^[0-9a-f]{64}$ ]] || { echo 'No pinned SDK' >&2; exit 1; }
case "$arch" in
  x86_64) machine='Advanced Micro Devices X86-64' ;;
  aarch64_generic|aarch64_cortex-a53) machine='AArch64' ;;
  *) exit 2 ;;
esac
(cd "$payload"; sha256sum -c SHA256SUMS)
for bin in fonu frpc; do
  readelf -h "$payload/$bin" | grep -q "$machine"
  if readelf -l "$payload/$bin" | grep -q INTERP; then
    echo "Unexpected dynamic binary $bin" >&2; exit 1
  fi
done
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
archive="openwrt-sdk-$release-${target//\//-}_gcc-${gcc}_musl.Linux-x86_64.tar.zst"
# SDK archives are large; retry transport failures (including curl 92),
# avoid HTTP/2 stream resets and bound slow transfers. Always verify the
# pinned SHA256 below before extracting any downloaded bytes.
curl --fail --location --http1.1 --proto '=https' --proto-redir '=https' \
  --retry 4 --retry-all-errors --retry-delay 5 --retry-max-time 720 \
  --connect-timeout 20 --max-time 360 --speed-limit 131072 --speed-time 60 \
  --silent --show-error \
  "https://downloads.openwrt.org/releases/$release/targets/$target/$archive" -o "$tmp/$archive"
printf '%s  %s\n' "$sha" "$tmp/$archive" | sha256sum -c -
mkdir "$tmp/sdk"
tar --zstd -xf "$tmp/$archive" -C "$tmp/sdk" --strip-components=1
cd "$tmp/sdk"
mkdir -p package/fonu/payload
cp "$pkg/Makefile" package/fonu/
cp -a "$pkg/files" package/fonu/
cp -a "$payload/." package/fonu/payload/
sed -i "s/^PKG_VERSION:=.*/PKG_VERSION:=$pkg_version/" package/fonu/Makefile
./scripts/feeds update -a
./scripts/feeds install ca-bundle luci-base rpcd jshn
# Select the package as a module and retain the SDK's configured target.
printf '\nCONFIG_PACKAGE_fonu=m\n' >> .config
make defconfig
grep -Fx "CONFIG_TARGET_ARCH_PACKAGES=\"$arch\"" .config
grep -Fx 'CONFIG_PACKAGE_fonu=m' .config
if [[ "$format" == apk ]]; then
  grep -Fx 'CONFIG_USE_APK=y' .config
else
  ! grep -Fx 'CONFIG_USE_APK=y' .config
fi
make -j2 package/fonu/compile V=s
mapfile -t packages < <(find bin/packages/"$arch" -type f -name "fonu*.$format")
[[ "${#packages[@]}" == 1 && -s "${packages[0]}" ]] || { echo 'Expected exactly one package' >&2; exit 1; }
install -m 644 "${packages[0]}" "$out/fonu_${version}_${arch}.$format"
