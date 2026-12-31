#!/usr/bin/env bash
# Build Fonu native .fpk for fnOS (linux/amd64 or linux/arm64).
# Usage: ./scripts/build-fpk.sh <x86_64|arm64> [version] (legacy amd64 accepted)
# FPK_VARIANT=package|root|both (default both). Root is always unsigned;
# ordinary unsigned packages are for local debugging, signed ordinary for distribution.
# Intended for Linux CI. Requires curl, go, node/pnpm, python3, fnpack.
set -euo pipefail

ARCH="${1:?usage: build-fpk.sh x86_64|arm64 [version]}"
VERSION="${2:-dev}"
[[ "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+([.-][A-Za-z0-9.-]+)?$ || "$VERSION" = dev ]] || { echo "Invalid package version" >&2; exit 1; }
FRP_VERSION="${FRP_VERSION:-0.72.0}"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
source "${SCRIPT_DIR}/fpk-arch.sh"
ARCH="$(fpk_arch "${ARCH}")"
PACK_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
REPO_ROOT="$(cd "${PACK_DIR}/../.." && pwd)"
FPK_VERSION="$(bash "${SCRIPT_DIR}/fpk-version.sh" "${VERSION}")"
export FONU_EDITION="${FONU_EDITION:-full}"
GO_FLAGS=()
EDITION_SUFFIX=""
case "$FONU_EDITION" in
  full) ;;
  store)
    FPK_VARIANT="${FPK_VARIANT:-package}"
    [[ "$FPK_VARIANT" == package ]] || { echo "Store builds require package privileges" >&2; exit 1; }
    GO_FLAGS=(-tags=fnstore)
    EDITION_SUFFIX="_store"
    ;;
  *) echo "Invalid FONU_EDITION" >&2; exit 1 ;;
esac
STAGING="${PACK_DIR}/.build-${ARCH}${EDITION_SUFFIX}"
DIST_DIR="${REPO_ROOT}/packaging/dist"
CACHE_DIR="${PACK_DIR}/.cache"

case "${ARCH}" in
  x86_64)
    GOARCH=amd64
    FRP_ARCH=amd64
    MANIFEST_PLATFORM=x86
    ;;
  arm64)
    GOARCH=arm64
    FRP_ARCH=arm64
    MANIFEST_PLATFORM=arm
    ;;
  *)
    echo "unsupported arch: ${ARCH}" >&2
    exit 1
    ;;
esac

sed_inplace() {
  local expr="$1"
  local file="$2"
  if sed --version 2>/dev/null | grep -qi gnu; then
    sed -i "$expr" "$file"
  else
    sed -i '' "$expr" "$file"
  fi
}

IP2REGION_V4_URL="${IP2REGION_V4_URL:-https://raw.githubusercontent.com/lionsoul2014/ip2region/master/data/ip2region_v4.xdb}"
MIN_IP2REGION_BYTES=1048576

bundle_ip2region() {
  local cache="${CACHE_DIR}/ip2region_v4.xdb"
  local dest="${STAGING}/app/geo/ip2region_v4.xdb"
  mkdir -p "${CACHE_DIR}" "${STAGING}/app/geo"
  if [ -f "${cache}" ]; then
    local csz
    csz="$(wc -c <"${cache}" | tr -d ' \n')"
    if [ "${csz:-0}" -ge "${MIN_IP2REGION_BYTES}" ]; then
      echo "==> Using cached ip2region v4 xdb"
      install -m 644 "${cache}" "${dest}"
      return 0
    fi
  fi
  echo "==> Downloading ip2region v4 xdb"
  local tmp="${CACHE_DIR}/ip2region_v4.xdb.part"
  local url
  local urls=("${IP2REGION_V4_URL}")
  urls+=(
    "https://cdn.jsdelivr.net/gh/lionsoul2014/ip2region@master/data/ip2region_v4.xdb"
    "https://gh-proxy.com/${IP2REGION_V4_URL}"
    "https://gh-proxy.org/${IP2REGION_V4_URL}"
  )
  for url in "${urls[@]}"; do
    if curl -fsSL --retry 3 -o "${tmp}" "${url}"; then
      local sz
      sz="$(wc -c <"${tmp}" | tr -d ' \n')"
      if [ "${sz:-0}" -ge "${MIN_IP2REGION_BYTES}" ]; then
        mv "${tmp}" "${cache}"
        install -m 644 "${cache}" "${dest}"
        echo "==> ip2region v4 xdb ready (${sz} bytes)"
        return 0
      fi
    fi
    rm -f "${tmp}"
  done
  echo "WARNING: ip2region v4 download failed; runtime will try to download on first use" >&2
  rmdir "${STAGING}/app/geo" 2>/dev/null || true
}

resolve_fnpack_bin() {
  if [ -n "${FNPACK_BIN:-}" ]; then
    if command -v "${FNPACK_BIN}" >/dev/null 2>&1 || [ -f "${FNPACK_BIN}" ]; then
      return 0
    fi
    echo "FNPACK_BIN is set but not executable: ${FNPACK_BIN}" >&2
    return 1
  fi
  if command -v fnpack >/dev/null 2>&1; then
    FNPACK_BIN=fnpack
    return 0
  fi
  local candidate
  for candidate in \
    "${CACHE_DIR}/fnpack" \
    "${CACHE_DIR}/fnpack-1.3.3-linux-amd64" \
    "${CACHE_DIR}/fnpack-1.3.3-linux-arm"; do
    if [ -f "${candidate}" ]; then
      FNPACK_BIN="${candidate}"
      return 0
    fi
  done
  echo "fnpack missing: set FNPACK_BIN to a trusted fnpack executable" >&2
  return 1
}

echo "==> Fonu FPK build (${ARCH}, v${VERSION})"
# Keep compilation and packaging independently runnable in CI.
MODE="${BUILD_MODE:-all}"
case "$MODE" in all|payload|package) ;; *) echo "invalid BUILD_MODE: $MODE" >&2; exit 1 ;; esac
if [ "$MODE" != payload ]; then
  resolve_fnpack_bin
  FNPACK_BIN="$(command -v "$FNPACK_BIN" || printf '%s' "$FNPACK_BIN")"
  if [[ "$FNPACK_BIN" != /* ]]; then FNPACK_BIN="$(cd "$(dirname "$FNPACK_BIN")" && pwd)/$(basename "$FNPACK_BIN")"; fi
  "${FNPACK_BIN}" build --help | grep -q -- --nosign || { echo "fnpack must support explicit --nosign (1.3.3); no legacy fallback" >&2; exit 1; }
  FPK_SIGN_MODE="${FPK_SIGN_MODE:-unsigned}"
  # Root is never signed, even if the caller requests signing.
  if [[ "${FPK_VARIANT:-both}" == root ]]; then
    FPK_SIGN_MODE=unsigned
  fi
  case "$FPK_SIGN_MODE" in
    unsigned) SIGN_ARGS=(--nosign); SIGN_SUFFIX=unsigned ;;
    signed)
      [[ "${FPK_VARIANT:-both}" == package || "${FPK_VARIANT:-both}" == both ]] || { echo "Invalid ordinary package signing variant" >&2; exit 1; }
      : "${FPK_KEY_FILE:?Set absolute developer key path}" "${FPK_CERT_FILE:?Set absolute developer certificate path}"
      [[ "$FPK_KEY_FILE" == /* && "$FPK_CERT_FILE" == /* ]] || { echo "Signing files must use absolute paths" >&2; exit 1; }
      bash "$SCRIPT_DIR/check-signing-material.sh" "$FPK_KEY_FILE" "$FPK_CERT_FILE"
      SIGN_ARGS=(--key "$FPK_KEY_FILE" --cert "$FPK_CERT_FILE")
      SIGN_SUFFIX=signed-test
      ;;
    *) echo "Invalid FPK_SIGN_MODE" >&2; exit 1 ;;
  esac
fi

echo "==> Staging FPK tree"
rm -rf "${STAGING}"
mkdir -p "${STAGING}"
stage_pack_tree() {
  # Copy only package inputs; never copy project-root credentials or scratch files.
  local name
  for name in manifest ICON.PNG ICON_256.PNG cmd config wizard app; do
    if [ -e "${PACK_DIR}/${name}" ]; then
      cp -R "${PACK_DIR}/${name}" "${STAGING}/${name}"
    fi
  done
}

stage_pack_tree
# Fail rather than package signing material accidentally placed in app/config.
if find "${STAGING}" \( -name 'developer.key' -o -name 'developer.csr' -o -name 'developer.crt' -o -name 'developer.pem' -o -name 'developer.cer' -o -name 'developer.p12' -o -name 'developer.pfx' -o -name '.fnp-signing' \) -print -quit | grep -q .; then
  echo "Signing material found in package staging; remove it before building" >&2
  exit 1
fi
mkdir -p "${STAGING}/app"
# A cached local package tree must never reintroduce retired runtime assets.
rm -f -- "${STAGING}/app/Nginx" "${STAGING}/app/nginx" "${STAGING}/app/mime.types"

if [ "$MODE" != package ]; then
if [[ "${FONU_USE_VALIDATED_WEB:-0}" == 1 ]]; then
  # Only reuse a frontend produced by this release's successful validation.
  # Standalone/local builds retain the original install + build path.
  expected_stamp="$(printf '%s\n%s' "$(git -C "${REPO_ROOT}" rev-parse HEAD)" "${VERSION}")"
  if [[ "$FONU_EDITION" == store ]]; then
    expected_stamp+=$'\n'store
  fi
  actual_stamp="$(cat "${REPO_ROOT}/web/dist/.fonu-ci-build")"
  [[ -s "${REPO_ROOT}/web/dist/index.html" && "$actual_stamp" == "$expected_stamp" ]] || { echo "Validated frontend source/version mismatch" >&2; exit 1; }
  echo "==> Using validated release frontend"
else
  echo "==> Building web (Vite)"
  (
    cd "${REPO_ROOT}/web"
    bash scripts/install-deps.sh
    VITE_APP_VERSION="${VERSION}" pnpm run build
  )
fi

python3 "$SCRIPT_DIR/check-edition.py" "$FONU_EDITION" "${REPO_ROOT}/web/dist"

echo "==> Building fonu (GOOS=linux GOARCH=${GOARCH})"
(
  cd "${REPO_ROOT}"
  mkdir -p cmd/fonu/web/dist
  rm -rf cmd/fonu/web/dist
  mkdir -p cmd/fonu/web/dist
  cp -R "${REPO_ROOT}/web/dist/." cmd/fonu/web/dist/
  rm -f cmd/fonu/web/dist/.fonu-ci-build
  CGO_ENABLED=0 GOOS=linux GOARCH="${GOARCH}" go build "${GO_FLAGS[@]}" \
    -ldflags "-X github.com/fonu/fonu/internal/version.Version=${VERSION}" \
    -o "${STAGING}/app/fonu" ./cmd/fonu
)

echo "==> Downloading frpc v${FRP_VERSION} (${FRP_ARCH})"
# Pin official release asset digests; custom releases require an explicit digest.
FRP_SHA256="${FRP_SHA256:-}"
if [ -z "$FRP_SHA256" ]; then
  case "${FRP_VERSION}:${FRP_ARCH}" in
    0.72.0:amd64) FRP_SHA256=daf719b32ca2778770bb92955e231a07414d754378b9af328aa2642862479804 ;;
    0.72.0:arm64) FRP_SHA256=02180b857480302fd934e9ddbd50fe2f73229f99062f88756abc6de9df5e95cf ;;
    *) echo "Set FRP_SHA256 for custom FRP version" >&2; exit 1 ;;
  esac
fi
[[ "$FRP_SHA256" =~ ^[0-9a-fA-F]{64}$ ]] || { echo "Invalid FRP_SHA256" >&2; exit 1; }
(
  FRP_TMP="$(mktemp -d)"
  trap 'rm -rf "$FRP_TMP"' EXIT
  FRP_TGZ="${FRP_TMP}/frp.tar.gz"
  curl -fsSL --retry 3 "https://github.com/fatedier/frp/releases/download/v${FRP_VERSION}/frp_${FRP_VERSION}_linux_${FRP_ARCH}.tar.gz" -o "$FRP_TGZ"
  printf '%s  %s\n' "$FRP_SHA256" "$FRP_TGZ" | sha256sum -c -
  tar -xzf "$FRP_TGZ" -C "$FRP_TMP" "frp_${FRP_VERSION}_linux_${FRP_ARCH}/frpc"
  install -m 755 "${FRP_TMP}/frp_${FRP_VERSION}_linux_${FRP_ARCH}/frpc" "${STAGING}/app/frpc"
)

bundle_ip2region

mkdir -p "${STAGING}/app/migrations"
cp -R "${REPO_ROOT}/migrations/." "${STAGING}/app/migrations/"

mkdir -p "${DIST_DIR}/payload-${ARCH}${EDITION_SUFFIX}"
cp "${STAGING}/app/"{fonu,frpc} "${DIST_DIR}/payload-${ARCH}${EDITION_SUFFIX}/"
(cd "${DIST_DIR}/payload-${ARCH}${EDITION_SUFFIX}" && sha256sum fonu frpc > SHA256SUMS)
if [ "$MODE" = payload ]; then
  echo "==> Payload ready: ${DIST_DIR}/payload-${ARCH}${EDITION_SUFFIX}"
  exit 0
fi
else
  (cd "${DIST_DIR}/payload-${ARCH}${EDITION_SUFFIX}" && sha256sum -c SHA256SUMS)
  cp "${DIST_DIR}/payload-${ARCH}${EDITION_SUFFIX}/"{fonu,frpc} "${STAGING}/app/"
  mkdir -p "${STAGING}/app/migrations"
  cp -R "${REPO_ROOT}/migrations/." "${STAGING}/app/migrations/"
  bundle_ip2region
fi

python3 "$SCRIPT_DIR/check-edition.py" "$FONU_EDITION" "$STAGING/app/fonu"

# Reject wrong-architecture payloads before producing an installable package.
python3 - "${STAGING}/app" "$GOARCH" <<'PYELF'
import pathlib, struct, sys
root, arch = sys.argv[1:]
for name in ('fonu', 'frpc'):
    with (pathlib.Path(root) / name).open('rb') as f:
        header = f.read(20)
    if header[:6] != b'\x7fELF\x02\x01' or struct.unpack('<H', header[18:20])[0] != {'amd64':62, 'arm64':183}[arch]:
        raise SystemExit(f'{name}: expected Linux ELF64 {arch}')
print('All payload architectures verified')
PYELF

echo "==> Updating manifest (app=${VERSION}, fpk=${FPK_VERSION}, platform=${MANIFEST_PLATFORM})"
MANIFEST="${STAGING}/manifest"
sed_inplace "s/@VERSION@/${FPK_VERSION}/g" "${MANIFEST}"
sed_inplace "s/@PLATFORM@/${MANIFEST_PLATFORM}/g" "${MANIFEST}"
description="${PACK_DIR}/description.md"
if [[ "$FONU_EDITION" == store ]]; then
  description="${PACK_DIR}/description-store.md"
fi
python3 "${SCRIPT_DIR}/manifest-metadata.py" "${MANIFEST}" "$description" "${REPO_ROOT}/docs/releases/v${VERSION}.md"
if [[ "$FONU_EDITION" == store ]]; then
  sed -i 's/^changelog=/changelog=商店版仅支持手动部署外部证书。升级会清除外部部署配置、脚本和 SSH 主机凭据，请先在原版本导出备份。<br \/>/' "$MANIFEST"
fi
EXPECTED_DESC="$(sed -n 's/^desc=//p' "${MANIFEST}")"
EXPECTED_CHANGELOG="$(sed -n 's/^changelog=//p' "${MANIFEST}")"

chmod +x "${STAGING}/cmd/"* "${STAGING}/app/fonu" "${STAGING}/app/frpc"
find "${STAGING}/config" "${STAGING}/wizard" "${STAGING}/app/ui" -type f -exec chmod 644 {} +
chmod 644 "${STAGING}/manifest" "${STAGING}/ICON.PNG" "${STAGING}/ICON_256.PNG"
rm -f "${STAGING}/LICENSE"

# Windows checkouts are CRLF. fnOS runs these as shell scripts and parses
# manifest as text; normalize line endings for Linux tooling.
normalize_lf() {
  local f
  while IFS= read -r -d '' f; do
    if grep -q $'\r' "${f}" 2>/dev/null; then
      sed_inplace $'s/\r$//' "${f}"
    fi
  done < <(
    printf '%s\0' "${STAGING}/manifest"
    find "${STAGING}/cmd" -maxdepth 1 -type f -print0
  )
}
normalize_lf

verify_icons() {
  python3 - "${STAGING}" <<'PY'
import struct, sys
root = sys.argv[1]
expect = {
    # fnpack only ships ICON.PNG (64) and ICON_256.PNG at the FPK root.
    "ICON.PNG": (64, 64),
    "ICON_256.PNG": (256, 256),
    "app/ui/images/ICON.PNG": (64, 64),
    "app/ui/images/icon_64.png": (64, 64),
    "app/ui/images/icon_256.png": (256, 256),
}
def png_info(path):
    with open(path, "rb") as f:
        sig = f.read(8)
        if sig != b"\x89PNG\r\n\x1a\n":
            raise SystemExit(f"{path} is not a PNG")
        f.read(8)  # IHDR length + type
        w, h = struct.unpack(">II", f.read(8))
        f.read(1)  # bit depth
        color_type = f.read(1)[0]
        return w, h, color_type
bad = False
for rel, want in expect.items():
    w, h, color_type = png_info(f"{root}/{rel}")
    if (w, h) != want:
        print(f"{rel} is {w}x{h}, need {want[0]}x{want[1]}", file=sys.stderr)
        bad = True
    if color_type != 6:
        print(f"{rel} must be RGBA PNG (color type 6), got {color_type}", file=sys.stderr)
        bad = True
if bad:
    raise SystemExit(1)
print("icons ok")
PY
}
if command -v python3 >/dev/null 2>&1; then
  verify_icons
fi

echo "==> Packing with official fnpack"
resolve_fnpack_bin
chmod +x "${FNPACK_BIN}" 2>/dev/null || true
mkdir -p "${DIST_DIR}"

write_privilege() {
  python3 - "${STAGING}/config/privilege" "$1" <<'PY'
import json, pathlib, sys
path, run_as = sys.argv[1:]
if run_as not in ("package", "root"):
    raise SystemExit(f"unsupported run-as: {run_as}")
doc = {
    "username": "fonu",
    "groupname": "fonu",
    "defaults": {"run-as": run_as},
}
pathlib.Path(path).write_text(json.dumps(doc, indent=4) + "\n", encoding="utf-8")
PY
}

pack_variant() {
  local variant="$1"
  local run_as="package"
  local display_name="Fonu反代"
  local suffix=""
  local sign_suffix="$SIGN_SUFFIX"
  local -a sign_args=("${SIGN_ARGS[@]}")
  if [ "${variant}" = "root" ]; then
    run_as="root"
    suffix="_root"
    sign_suffix=unsigned
    sign_args=(--nosign)
  elif [ "${variant}" != "package" ]; then
    echo "unsupported FPK variant: ${variant}" >&2
    exit 1
  fi

  write_privilege "${run_as}"
  sed_inplace "s/^display_name=.*/display_name=${display_name}/" "${STAGING}/manifest"

  local fpk_name
  fpk_name="$(fpk_filename "${VERSION}" "${ARCH}" "${EDITION_SUFFIX}${suffix}_${sign_suffix}")"
  rm -f "${DIST_DIR}/fonu.fpk" "${DIST_DIR}/${fpk_name}" "${STAGING}/fonu.fpk"
  (
    cd "${DIST_DIR}"
    "${FNPACK_BIN}" build "${sign_args[@]}" --directory "${STAGING}"
  )
  local generated="" candidate
  for candidate in "${DIST_DIR}/fonu.fpk" "${STAGING}/fonu.fpk"; do
    if [ -s "${candidate}" ]; then generated="${candidate}"; break; fi
  done
  if [ -z "${generated}" ]; then
    echo "fnpack completed but fonu.fpk not found; check fnpack output location" >&2
    exit 1
  fi
  mv "${generated}" "${DIST_DIR}/${fpk_name}"

  python3 - "${DIST_DIR}/${fpk_name}" "${MANIFEST_PLATFORM}" "${FPK_VERSION}" "${run_as}" "${display_name}" "${GOARCH}" "${STAGING}/app" "$EXPECTED_DESC" "$EXPECTED_CHANGELOG" <<'PYVERIFY'
import hashlib, io, json, pathlib, struct, tarfile, sys
fpk, platform, version, run_as, display_name, arch, staged_app, expected_desc, expected_changelog = sys.argv[1:]
with tarfile.open(fpk, 'r:gz') as outer:
    members = {m.name.lstrip('./'): m for m in outer.getmembers()}
    needed = ['manifest','app.tgz','ICON.PNG','ICON_256.PNG',
              'cmd/main','config/privilege','config/resource','wizard/install','wizard/config','wizard/uninstall']
    for name in needed:
        assert name in members, f'missing FPK member: {name}'
    manifest = outer.extractfile(members['manifest']).read().decode('utf-8')
    fields = dict(x.split('=',1) for x in manifest.splitlines() if '=' in x)
    fields = {k.strip():v.strip() for k,v in fields.items()}
    assert fields.get('appname') == 'fonu', fields
    assert fields.get('platform') == platform, fields
    assert fields.get('version') == version, fields
    assert fields.get('display_name') == display_name, fields
    assert expected_desc and fields.get('desc') == expected_desc, 'FPK description mismatch'
    assert expected_changelog and fields.get('changelog') == expected_changelog, 'FPK changelog mismatch'
    assert fields.get('desktop_applaunchname') == 'fonu.Application', fields
    resource = json.loads(outer.extractfile(members['config/resource']).read().decode('utf-8'))
    assert resource == {}, 'Fonu must not declare unused shared resources'
    privilege = json.loads(outer.extractfile(members['config/privilege']).read().decode('utf-8'))
    assert privilege.get('defaults', {}).get('run-as') == run_as, privilege
    assert privilege.get('username') == privilege.get('groupname') == 'fonu', privilege
    app = outer.extractfile(members['app.tgz']).read()
    assert hashlib.md5(app).hexdigest() == fields.get('checksum'), 'app.tgz checksum mismatch'
    assert members['cmd/main'].mode & 0o111, 'cmd/main not executable'
    with tarfile.open(fileobj=io.BytesIO(app), mode='r:gz') as inner:
        names = {m.name.lstrip('./') for m in inner.getmembers()}
        assert not ({'Nginx', 'nginx', 'mime.types'} & names), 'retired Nginx assets in payload'
        for need in ('fonu', 'frpc', 'ui/config'):
            assert need in names, f'{need} missing from app.tgz'
        by_name = {m.name.lstrip('./'): m for m in inner.getmembers()}
        ui = json.load(inner.extractfile(by_name['ui/config']))
        assert fields['desktop_applaunchname'] in ui['.url'], 'desktop entry mismatch'
        for name in ('fonu', 'frpc'):
            member = by_name[name]
            assert member.isfile() and member.mode & 0o111, f'{name}: expected executable file'
            with inner.extractfile(member) as payload:
                header = payload.read(20)
                assert header[:6] == b'\x7fELF\x02\x01', f'{name}: not Linux ELF64'
                assert struct.unpack('<H', header[18:20])[0] == {'amd64': 62, 'arm64': 183}[arch], f'{name}: wrong archived architecture'
                payload.seek(0)
                packed_hash = hashlib.file_digest(payload, 'sha256').hexdigest()
            with (pathlib.Path(staged_app) / name).open('rb') as staged:
                assert packed_hash == hashlib.file_digest(staged, 'sha256').hexdigest(), f'{name}: packed payload digest mismatch'
print(f'FPK {run_as}: archive, metadata, checksum, executable and payload OK')
PYVERIFY
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "${DIST_DIR}/${fpk_name}"
  fi
  echo "==> ${variant} ${sign_suffix} FPK: ${DIST_DIR}/${fpk_name}"
}

FPK_VARIANT="${FPK_VARIANT:-both}"
case "${FPK_VARIANT}" in
  both)
    pack_variant package
    pack_variant root
    ;;
  package|root)
    pack_variant "${FPK_VARIANT}"
    ;;
  *)
    echo "unsupported FPK_VARIANT: ${FPK_VARIANT} (package, root, or both)" >&2
    exit 1
    ;;
esac
rm -rf "${STAGING}"
