import unittest
from prune_prereleases import obsolete

class RetentionTest(unittest.TestCase):
    def test_only_older_same_channel_and_line(self):
        current = "v2.1.0-beta.10"
        pre = {"prerelease": True, "draft": False}
        releases = {current: pre, "v2.1.0-beta.9": pre, "v2.1.0-beta.11": pre,
                    "v2.0.9-beta.9": pre, "v2.1.0-rc.1": pre,
                    "v2.1.0": {"prerelease": False, "draft": False},
                    "v2.1.0-beta.7": {"prerelease": False, "draft": False},
                    "v2.1.0-beta.6": {"prerelease": True, "draft": True}}
        self.assertEqual(obsolete(current, {"v2.1.0-beta.8"}, releases),
                         ["v2.1.0-beta.8", "v2.1.0-beta.9"])

    def test_unpublished_fails_closed(self):
        with self.assertRaises(ValueError):
            obsolete("v2.1.0-rc.2", {"v2.1.0-rc.1"}, {})

if __name__ == "__main__":
    unittest.main()
