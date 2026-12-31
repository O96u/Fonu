"""Reject mixed store/full frontends and payloads before signing."""
import argparse
from pathlib import Path

COMMON = (b"/api/certificates/apply", b"/download?part=")
FULL = (b"ssh-host-manager", b"/api/certificate-ssh-hosts", b"/api/certificates/ssh-test",
        b"/api/certificates/local-directory-test", b"/export/sync")
STORE = b"fnstore-manual-download"


def verify(edition, path):
    binary = path.is_file()
    data = path.read_bytes() if binary else b"\n".join(
        f.read_bytes() for f in path.rglob("*.js"))
    store = edition == "store"
    if not all(key in data for key in COMMON) or (STORE in data) != store:
        raise ValueError(f"Missing certificate features or wrong frontend for {edition}")
    for key in FULL:
        if (key in data) == store:
            raise ValueError(f"Unexpected deployment API set for {edition}: {key!r}")
    if binary:
        for key in (b"github.com/pkg/sftp", b"internal/certexport.syncSSHUpload"):
            if (key in data) == store:
                raise ValueError(f"Unexpected transport for {edition}: {key!r}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("edition", choices=["full", "store"])
    parser.add_argument("path", type=Path)
    args = parser.parse_args()
    verify(args.edition, args.path)
