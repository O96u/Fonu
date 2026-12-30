#!/bin/bash
set -euo pipefail
ui="${TRIM_APPDEST}/ui/config"
[ -f "$ui" ] || exit 0
python3 - "$ui" "$1" <<'PY'
import json, os, pathlib, stat, sys, tempfile
path = pathlib.Path(sys.argv[1])
port = int(sys.argv[2])
if not 1024 <= port <= 65535:
    raise ValueError("invalid Fonu management port")
data = json.loads(path.read_text(encoding="utf-8"))
entry = data[".url"]["fonu.Application"]
if entry.get("port") == str(port) and entry.get("type") == "url":
    sys.exit(0)
entry.update(port=str(port), type="url")
with tempfile.NamedTemporaryFile("w", dir=path.parent, encoding="utf-8", delete=False) as out:
    tmp = pathlib.Path(out.name)
try:
    tmp.write_text(json.dumps(data, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    tmp.chmod(stat.S_IMODE(path.stat().st_mode))
    os.replace(tmp, path)
finally:
    tmp.unlink(missing_ok=True)
PY
