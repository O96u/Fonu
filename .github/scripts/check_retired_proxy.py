#!/usr/bin/env python3
"""Reject accidental reintroduction of the retired reverse-proxy runtime.

Historical migrations, release notes and test fixtures are not runtime code.
The small allowlist below covers only existing upgrade, restore, historical
log labeling and payload rejection references. New runtime matches must be
reviewed rather than silently excluded.
"""
from pathlib import Path
import re
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[2]
PATTERN = re.compile(r"nginx|ngconf|\blegacyconfig\b|client_max_body_size|\bproxy_pass\b", re.I)

# Match only the existing compatibility lines, not entire files.
ALLOWED = {
    "internal/config/config.go": (
        r'LegacyProxyPIDFile:\s+filepath\.Join\(dataDir,\s*"nginx",\s*"nginx\.pid"\)',
        r'return c\.DataDir \+ "/nginx"',
    ),
    "internal/backup/service.go": (
        r'case name == "nginx" \|\| strings\.HasPrefix\(name, "nginx/"\):',
    ),
    "internal/backup/journal.go": (
        r'for _,\s*name\s*:=\s*range\s*\[\]string\{"fonu\.db-wal",\s*"fonu\.db-shm",\s*"fonu\.db",\s*"certs",\s*"gateway",\s*"nginx",\s*secret\.KeyFileName\}',
        r'if !staged && !sidecar && name\s*!=\s*"gateway" && name\s*!=\s*"nginx" \{ continue \}',
    ),
    "internal/service/upgrade_guard.go": (
        r'^\s*client_max_body_size 50m;\s*$',
    ),
    "internal/logstore/display.go": (
        r'case "NGINX": // Historical system records only\.',
    ),
    # Immutable embedded release history, not a runtime configuration path.
    "web/src/utils/version.ts": (
        r"^\s*\{version:\x27(?:3\.0\.0-beta\.1|2\.0\.2|1\.3\.11)\x27,.*markdown:",
    ),
    "web/src/utils/logDisplay.ts": (
        r"NGINX: '历史反代',",
        r"case 'NGINX': // Historical records only\.",
    ),
    # Uninstall only: refuse cleanup while a historical proxy is still running.
    "packaging/fonu-fpk/cmd/uninstall_purge_data.sh": (
        r'^    expected = \{\(target / name\)\.resolve\(\) for name in \("fonu", "frpc", "nginx", "Nginx"\)\}
        r'PID_FILE="\$\{TRIM_PKGVAR\}/nginx/nginx\.pid"',
        r'if \[ -f "\$ENV_FILE" \] && grep -Eq .*FONU_NGINX_',
        r'http="\$\{FONU_PROXY_HTTP_PORT:-\$\{FONU_NGINX_HTTP_PORT:-18080\}\}"',
        r'https="\$\{FONU_PROXY_HTTPS_PORT:-\$\{FONU_NGINX_HTTPS_PORT:-9443\}\}"',
        r"awk .*NGINX_.*PROXY_HTTP_PORT\|PROXY_HTTPS_PORT",
        r'\*/Nginx\|\*/nginx\|""\) echo "Stop the old proxy process before upgrading"',
    ),
    "packaging/fonu-fpk/scripts/build-fpk.sh": (
        r'rm -f -- "\$\{STAGING\}/app/Nginx" "\$\{STAGING\}/app/nginx" "\$\{STAGING\}/app/mime\.types"',
        r"assert not \(\{'Nginx', 'nginx', 'mime\.types'\} & names\), 'retired Nginx assets in payload'",
    ),
}


def runtime_file(path: str) -> bool:
    if path.startswith(("internal/", "cmd/")):
        return path.endswith(".go") and not path.endswith("_test.go")
    if path.startswith("web/src/"):
        return Path(path).suffix in {".ts", ".js", ".vue", ".css", ".html"}
    if path.startswith("packaging/fonu-fpk/"):
        return (not path.endswith("test-lifecycle.sh")
                and ("/cmd/" in path or "/wizard/" in path or "/config/" in path
                     or path.endswith(("/manifest", "/app/ui/config", "/build-fpk.sh"))))
    return path in {
        "Dockerfile", "docker-compose.yml", ".dockerignore", ".gitignore",
        "web/index.html", "web/package.json", "web/vite.config.ts",
        "web/scripts/install-deps.sh", "go.mod",
    } or path.startswith((".github/workflows/", ".github/ISSUE_TEMPLATE/"))


def check() -> int:
    tracked = subprocess.check_output(["git", "ls-files", "-z"], cwd=ROOT).decode().split("\0")
    paths = [p for p in tracked if p and runtime_file(p)]
    errors = []
    for path in paths:
        for number, line in enumerate((ROOT / path).read_text(encoding="utf-8").splitlines(), 1):
            if PATTERN.search(line) and not any(
                re.search(allowed, line) for allowed in ALLOWED.get(path, ())
            ):
                errors.append(f"{path}:{number}: {line.strip()}")
    # Do not accept a retired implementation even if its files contain no
    # matching identifier in their contents.
    for path in tracked:
        if path.startswith(("internal/nginx/", "internal/legacyconfig/")):
            errors.append(f"{path}: retired implementation")
    if errors:
        print("\n".join(errors), file=sys.stderr)
        return 1
    print(f"Retired proxy source check passed ({len(paths)} files)")
    return 0


if __name__ == "__main__":
    sys.exit(check())
,
        r'^    for rel in \("fonu\.pid", "frp/frpc\.pid", "nginx/nginx\.pid"\):
        r'PID_FILE="\$\{TRIM_PKGVAR\}/nginx/nginx\.pid"',
        r'if \[ -f "\$ENV_FILE" \] && grep -Eq .*FONU_NGINX_',
        r'http="\$\{FONU_PROXY_HTTP_PORT:-\$\{FONU_NGINX_HTTP_PORT:-18080\}\}"',
        r'https="\$\{FONU_PROXY_HTTPS_PORT:-\$\{FONU_NGINX_HTTPS_PORT:-9443\}\}"',
        r"awk .*NGINX_.*PROXY_HTTP_PORT\|PROXY_HTTPS_PORT",
        r'\*/Nginx\|\*/nginx\|""\) echo "Stop the old proxy process before upgrading"',
    ),
    "packaging/fonu-fpk/scripts/build-fpk.sh": (
        r'rm -f -- "\$\{STAGING\}/app/Nginx" "\$\{STAGING\}/app/nginx" "\$\{STAGING\}/app/mime\.types"',
        r"assert not \(\{'Nginx', 'nginx', 'mime\.types'\} & names\), 'retired Nginx assets in payload'",
    ),
}


def runtime_file(path: str) -> bool:
    if path.startswith(("internal/", "cmd/")):
        return path.endswith(".go") and not path.endswith("_test.go")
    if path.startswith("web/src/"):
        return Path(path).suffix in {".ts", ".js", ".vue", ".css", ".html"}
    if path.startswith("packaging/fonu-fpk/"):
        return (not path.endswith("test-lifecycle.sh")
                and ("/cmd/" in path or "/wizard/" in path or "/config/" in path
                     or path.endswith(("/manifest", "/app/ui/config", "/build-fpk.sh"))))
    return path in {
        "Dockerfile", "docker-compose.yml", ".dockerignore", ".gitignore",
        "web/index.html", "web/package.json", "web/vite.config.ts",
        "web/scripts/install-deps.sh", "go.mod",
    } or path.startswith((".github/workflows/", ".github/ISSUE_TEMPLATE/"))


def check() -> int:
    tracked = subprocess.check_output(["git", "ls-files", "-z"], cwd=ROOT).decode().split("\0")
    paths = [p for p in tracked if p and runtime_file(p)]
    errors = []
    for path in paths:
        for number, line in enumerate((ROOT / path).read_text(encoding="utf-8").splitlines(), 1):
            if PATTERN.search(line) and not any(
                re.search(allowed, line) for allowed in ALLOWED.get(path, ())
            ):
                errors.append(f"{path}:{number}: {line.strip()}")
    # Do not accept a retired implementation even if its files contain no
    # matching identifier in their contents.
    for path in tracked:
        if path.startswith(("internal/nginx/", "internal/legacyconfig/")):
            errors.append(f"{path}: retired implementation")
    if errors:
        print("\n".join(errors), file=sys.stderr)
        return 1
    print(f"Retired proxy source check passed ({len(paths)} files)")
    return 0


if __name__ == "__main__":
    sys.exit(check())
,
    ),
    "packaging/fonu-fpk/cmd/upgrade_callback": (
        r'PID_FILE="\$\{TRIM_PKGVAR\}/nginx/nginx\.pid"',
        r'if \[ -f "\$ENV_FILE" \] && grep -Eq .*FONU_NGINX_',
        r'http="\$\{FONU_PROXY_HTTP_PORT:-\$\{FONU_NGINX_HTTP_PORT:-18080\}\}"',
        r'https="\$\{FONU_PROXY_HTTPS_PORT:-\$\{FONU_NGINX_HTTPS_PORT:-9443\}\}"',
        r"awk .*NGINX_.*PROXY_HTTP_PORT\|PROXY_HTTPS_PORT",
        r'\*/Nginx\|\*/nginx\|""\) echo "Stop the old proxy process before upgrading"',
    ),
    "packaging/fonu-fpk/scripts/build-fpk.sh": (
        r'rm -f -- "\$\{STAGING\}/app/Nginx" "\$\{STAGING\}/app/nginx" "\$\{STAGING\}/app/mime\.types"',
        r"assert not \(\{'Nginx', 'nginx', 'mime\.types'\} & names\), 'retired Nginx assets in payload'",
    ),
}


def runtime_file(path: str) -> bool:
    if path.startswith(("internal/", "cmd/")):
        return path.endswith(".go") and not path.endswith("_test.go")
    if path.startswith("web/src/"):
        return Path(path).suffix in {".ts", ".js", ".vue", ".css", ".html"}
    if path.startswith("packaging/fonu-fpk/"):
        return (not path.endswith("test-lifecycle.sh")
                and ("/cmd/" in path or "/wizard/" in path or "/config/" in path
                     or path.endswith(("/manifest", "/app/ui/config", "/build-fpk.sh"))))
    return path in {
        "Dockerfile", "docker-compose.yml", ".dockerignore", ".gitignore",
        "web/index.html", "web/package.json", "web/vite.config.ts",
        "web/scripts/install-deps.sh", "go.mod",
    } or path.startswith((".github/workflows/", ".github/ISSUE_TEMPLATE/"))


def check() -> int:
    tracked = subprocess.check_output(["git", "ls-files", "-z"], cwd=ROOT).decode().split("\0")
    paths = [p for p in tracked if p and runtime_file(p)]
    errors = []
    for path in paths:
        for number, line in enumerate((ROOT / path).read_text(encoding="utf-8").splitlines(), 1):
            if PATTERN.search(line) and not any(
                re.search(allowed, line) for allowed in ALLOWED.get(path, ())
            ):
                errors.append(f"{path}:{number}: {line.strip()}")
    # Do not accept a retired implementation even if its files contain no
    # matching identifier in their contents.
    for path in tracked:
        if path.startswith(("internal/nginx/", "internal/legacyconfig/")):
            errors.append(f"{path}: retired implementation")
    if errors:
        print("\n".join(errors), file=sys.stderr)
        return 1
    print(f"Retired proxy source check passed ({len(paths)} files)")
    return 0


if __name__ == "__main__":
    sys.exit(check())
