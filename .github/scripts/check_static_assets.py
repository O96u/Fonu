#!/usr/bin/env python3
"""Inventory versioned static resources; guard the current runtime against retired assets.

Historical documentation and release notes may legitimately describe old resources.
FPK icon names are a packaging contract, not just frontend imports.
"""
from pathlib import Path
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[2]
SELF = Path(__file__).resolve().relative_to(ROOT).as_posix()
tracked = sorted(subprocess.check_output(
    ["git", "ls-files", "-z"], cwd=ROOT
).decode("utf-8").rstrip("\0").split("\0"))
static_suffixes = {".png", ".svg", ".jpg", ".jpeg", ".gif", ".webp",
                   ".ico", ".avif", ".woff", ".woff2", ".ttf", ".otf", ".css"}
frontend = [p for p in tracked if p.startswith(("web/src/assets/", "web/public/"))
            or (p.startswith("web/src/") and Path(p).suffix.lower() == ".css")]
docs = [p for p in tracked if p.startswith("docs/") and Path(p).suffix.lower() in static_suffixes]
package_icons = [p for p in tracked if p.startswith("packaging/fonu-fpk/")
                 and Path(p).suffix.lower() in static_suffixes]
texts = {}
for p in tracked:
    if not p or p == SELF or p in frontend or p in docs or p in package_icons:
        continue
    if Path(p).suffix.lower() in static_suffixes:
        continue
    try:
        value = (ROOT / p).read_text(encoding="utf-8")
    except (UnicodeError, OSError):
        continue
    if "\0" not in value:
        texts[p] = value

errors = []
for p in tracked:
    if p.startswith("web/assets/image/") or p in {
        "web/src/assets/brand/ca/ca-logos.png",
        "web/src/assets/brand/ca/custom-acme.svg",
        "packaging/fonu-fpk/ICON_64.PNG",
    }:
        errors.append(f"Retired asset tracked: {p}")
retired = ("web/assets/image", "ca-logos.png", "custom-acme.svg", "ICON_64.PNG")
for p, value in texts.items():
    if p.startswith("docs/") or Path(p).suffix.lower() == ".md":
        continue
    for token in retired:
        if token in value:
            errors.append(f"Retired reference: {p}: {token}")

print("Frontend static asset inventory:")
for p in frontend:
    if p.startswith("web/src/assets/"):
        token = p.removeprefix("web/src/")
    elif p.startswith("web/public/"):
        token = "/" + p.removeprefix("web/public/")
    else:
        token = Path(p).name
    # Source CSS can itself reference another asset.
    refs = [name for name, value in texts.items() if token in value]
    for css in frontend:
        if css != p and css.endswith(".css"):
            if token in (ROOT / css).read_text(encoding="utf-8"):
                refs.append(css)
    print(f"  {p} ({(ROOT / p).stat().st_size:,} bytes): {', '.join(refs) or 'REVIEW: no literal reference'}")
    if not refs:
        errors.append(f"Frontend asset has no literal reference: {p}; verify dynamic use or remove it")

required_icons = {
    "packaging/fonu-fpk/ICON.PNG",
    "packaging/fonu-fpk/ICON_256.PNG",
    "packaging/fonu-fpk/app/ui/images/ICON.PNG",
    "packaging/fonu-fpk/app/ui/images/icon_64.png",
    "packaging/fonu-fpk/app/ui/images/icon_256.png",
}
for p in sorted(required_icons - set(package_icons)):
    errors.append(f"Missing FPK packaging icon: {p}")
print(f"FPK static resources: {len(package_icons)}; documented icon contract preserved.")
print(f"Documentation images: {len(docs)} (not runtime assets; historical screenshots retained).")
for p in docs:
    token = p.removeprefix("docs/")
    refs = [name for name, value in texts.items() if token in value]
    print(f"  {p}: {', '.join(refs) or 'historical screenshot / review'}")
if errors:
    print("\n".join(errors), file=sys.stderr)
    sys.exit(1)
print("Static resource checks passed.")
