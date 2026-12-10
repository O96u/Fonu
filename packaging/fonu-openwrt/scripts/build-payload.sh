#!/usr/bin/env bash
set -euo pipefail
repo="$(cd "$(dirname "$0")/../../.." && pwd)"
[[ $# == 3 ]] || { echo 'usage: build-payload.sh amd64|arm64 VERSION OUT_DIR' >&2; exit 2; }
arch="$1"; version="$2"; mkdir -p "$3"; out="$(cd "$3" && pwd)"
[[ "$version" =~ ^[0-9]+(\.[0-9]+){2,3}(-(beta|rc)\.[0-9]+)?$ ]] || { echo 'Invalid version' >&2; exit 2; }
case "$arch" in
  amd64) frp_sha=daf719b32ca2778770bb92955e231a07414d754378b9af328aa2642862479804 ;;
  arm64) frp_sha=02180b857480302fd934e9ddbd50fe2f73229f99062f88756abc6de9df5e95cf ;;
  *) echo 'Unsupported Go architecture' >&2; exit 2 ;;
esac
frp_version=0.72.0
cd "$repo"
test -s web/dist/index.html
mkdir -p cmd/fonu/web/dist
# A fresh embed directory prevents stale frontend files from leaking in.
rm -rf cmd/fonu/web/dist
mkdir -p cmd/fonu/web/dist
cp -a web/dist/. cmd/fonu/web/dist/
rm -f cmd/fonu/web/dist/.fonu-ci-build
CGO_ENABLED=0 GOOS=linux GOARCH="$arch" GOAMD64=v1 GOARM64=v8.0 go build -tags fonu_openwrt \
  -trimpath -ldflags "-s -w -X github.com/fonu/fonu/internal/version.Version=$version" \
  -o "$out/fonu" ./cmd/fonu
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
frp_dir="frp_${frp_version}_linux_${arch}"
curl --fail --location --proto '=https' --proto-redir '=https' --retry 3 \
  "https://github.com/fatedier/frp/releases/download/v$frp_version/$frp_dir.tar.gz" -o "$tmp/frp.tgz"
printf '%s  %s\n' "$frp_sha" "$tmp/frp.tgz" | sha256sum -c -
tar -xzf "$tmp/frp.tgz" -C "$tmp" "$frp_dir/frpc" "$frp_dir/LICENSE"
install -m 755 "$tmp/$frp_dir/frpc" "$out/frpc"
install -m 644 "$tmp/$frp_dir/LICENSE" "$out/FRP-LICENSE"
install -m 644 LICENSE "$out/LICENSE"
mkdir -p "$out/migrations"
cp migrations/*.sql "$out/migrations/"
for bin in fonu frpc; do
  case "$arch" in
    amd64) readelf -h "$out/$bin" | grep -q 'Advanced Micro Devices X86-64' ;;
    arm64) readelf -h "$out/$bin" | grep -q 'AArch64' ;;
  esac
  if readelf -l "$out/$bin" | grep -q INTERP; then
    echo "$bin is dynamically linked; refusing OpenWrt payload" >&2; exit 1
  fi
done
(cd "$out"; sha256sum fonu frpc LICENSE FRP-LICENSE migrations/*.sql > SHA256SUMS)
