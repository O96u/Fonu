#!/bin/bash
set -euo pipefail
ui="${TRIM_APPDEST}/ui/config"
[ -f "$ui" ] || exit 0
python3 - "$ui" "$1" "${2:-iframe}" "${3:-http}" <<'PY'
import json, os, pathlib, stat, sys, tempfile
path = pathlib.Path(sys.argv[1])
port = int(sys.argv[2])
if not 1024 <= port <= 65535:
    raise ValueError("invalid Fonu management port")
data = json.loads(path.read_text(encoding="utf-8"))
entry = data[".url"]["fonu.Application"]
mode, scheme = sys.argv[3:5]
original = entry.copy()
if mode == "iframe":
    entry.pop("port", None)
    entry.update(type="iframe", protocol="", gatewayPrefix="/app/fonu", gatewaySocket="app.sock", url="/app/fonu/")
elif mode == "url" and scheme in ("http", "https"):
    entry.pop("gatewayPrefix", None)
    entry.pop("gatewaySocket", None)
    entry.update(type="url", protocol=scheme, port=str(port), url="/")
else:
    raise ValueError("invalid desktop mode")
if original == entry:
    sys.exit(0)
with tempfile.NamedTemporaryFile("w", dir=path.parent, encoding="utf-8", delete=False) as out:
    tmp = pathlib.Path(out.name)
try:
    tmp.write_text(json.dumps(data, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    tmp.chmod(stat.S_IMODE(path.stat().st_mode))
    os.replace(tmp, path)
finally:
    tmp.unlink(missing_ok=True)
PY
