#!/usr/bin/env python3
"""Retain newest beta and newest rc in each maintenance line after publication."""
import json
import os
import re
import subprocess
import sys

PATTERN = re.compile(r"^v(\d+)\.(\d+)\.(\d+)-(beta|rc)\.(\d+)$")

def version(tag):
    m = PATTERN.fullmatch(tag)
    if not m:
        return None
    major, minor, patch, kind, serial = m.groups()
    return (int(major), int(minor), int(patch), kind, int(serial))

def obsolete(current, tags, releases):
    v = version(current)
    if not v:
        raise ValueError("expected a beta or rc tag")
    published = releases.get(current)
    if not published or not published["prerelease"] or published["draft"]:
        raise ValueError("new prerelease is not published")
    # Do not touch another maintenance line, other preview channel, stable
    # release, draft, or any version newer than the just-published version.
    return sorted(tag for tag in tags | set(releases)
                  if (old := version(tag)) and old[:2] == v[:2]
                  and old[3] == v[3] and (old[2], old[4]) < (v[2], v[4])
                  and (tag not in releases or
                       (releases[tag]["prerelease"] and not releases[tag]["draft"])))

def gh(*args):
    return subprocess.check_output(["gh", *args], text=True)

def pages(endpoint):
    return [item for page in json.loads(gh("api", "--paginate", "--slurp", endpoint)) for item in page]

def main():
    repo = os.environ["GITHUB_REPOSITORY"]
    current = os.environ["TAG"]
    if not version(current):
        raise ValueError("invalid prerelease tag")
    releases = {r["tag_name"]: r for r in pages(f"repos/{repo}/releases?per_page=100")}
    tags = {r["name"] for r in pages(f"repos/{repo}/tags?per_page=100")}
    for tag in obsolete(current, tags, releases):
        print(f"Removing superseded prerelease {tag}", flush=True)
        # Release first, then its tag; if a release deletion fails, retain tag.
        if tag in releases:
            gh("api", "--method", "DELETE", f"repos/{repo}/releases/{releases[tag]['id']}")
        if tag in tags:
            gh("api", "--method", "DELETE", f"repos/{repo}/git/refs/tags/{tag}")
    print("Prerelease retention complete", flush=True)

if __name__ == "__main__":
    main()
