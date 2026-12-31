import runpy
import tempfile
import unittest
from pathlib import Path

check = runpy.run_path(str(Path(__file__).with_name("check-edition.py")))
verify = check["verify"]


class EditionTests(unittest.TestCase):
    def test_reject_mixed_artifacts(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            common = b" ".join(check["COMMON"])
            full = b" ".join(check["FULL"])
            store = check["STORE"]
            transport = b"github.com/pkg/sftp internal/certexport.syncSSHUpload"
            for edition, other, markers, backend in (
                ("full", "store", full, transport),
                ("store", "full", store, b""),
            ):
                (root / "app.js").write_bytes(common + markers)
                verify(edition, root)
                with self.assertRaises(ValueError):
                    verify(other, root)
                binary = root / "fonu"
                binary.write_bytes(common + markers + backend)
                verify(edition, binary)
                binary.write_bytes(common + markers + (b"" if backend else transport))
                with self.assertRaises(ValueError):
                    verify(edition, binary)
            (root / "stale.js").write_bytes(full)
            with self.assertRaises(ValueError):
                verify("store", root)


if __name__ == "__main__":
    unittest.main()
