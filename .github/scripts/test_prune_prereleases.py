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

    def test_stable_removes_only_previews_of_exact_core(self):
        pre = {"prerelease": True, "draft": False}
        stable = {"prerelease": False, "draft": False}
        current = "v3.0.0"
        releases = {current: stable, "v3.0.0-beta.34": pre, "v3.0.0-rc.1": pre,
                    "v3.0.1-beta.1": pre, "v2.0.3": stable, "v2.0.3-beta.1": pre,
                    "v3.0.0-beta.32": stable,
                    "v3.0.0-beta.33": {"prerelease": True, "draft": True}}
        self.assertEqual(obsolete(current, {"v3.0.0-beta.1", "v3.0.1-rc.1"}, releases),
                         ["v3.0.0-beta.1", "v3.0.0-beta.34", "v3.0.0-rc.1"])

    def test_stable_unpublished_or_draft_fails_closed(self):
        for releases in ({}, {"v3.0.0": {"prerelease": False, "draft": True}},
                         {"v3.0.0": {"prerelease": True, "draft": False}}):
            with self.assertRaises(ValueError):
                obsolete("v3.0.0", {"v3.0.0-rc.1"}, releases)

if __name__ == "__main__":
    unittest.main()
