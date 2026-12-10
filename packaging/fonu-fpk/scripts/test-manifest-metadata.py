import importlib.util
from pathlib import Path
import unittest

spec = importlib.util.spec_from_file_location('metadata', Path(__file__).with_name('manifest-metadata.py'))
metadata = importlib.util.module_from_spec(spec)
spec.loader.exec_module(metadata)


class MetadataTests(unittest.TestCase):
    def test_description(self):
        self.assertEqual(metadata.description('介绍\n\n- A & B\n- HTTPS'), '介绍<br />• A &amp; B<br />• HTTPS')

    def test_summary(self):
        self.assertEqual(metadata.summary('# v3.0.2\n\n修复 **DDNS**（[#57](https://example.com)）。\n保持稳定。\n\n## 详情\n- 不写入'), '修复 DDNS（#57）。 保持稳定。')

    def test_render(self):
        template = 'appname=fonu\ndesc=@DESCRIPTION@\nchangelog=@CHANGELOG@\n'
        self.assertEqual(metadata.render(template, 'A<br />B', '修复 A=B'), 'appname=fonu\ndesc=A<br />B\nchangelog=修复 A=B\n')
        with self.assertRaises(ValueError):
            metadata.render(template, 'A', 'bad\nplatform=all')
        with self.assertRaises(ValueError):
            metadata.render(template.replace('changelog=@CHANGELOG@\n', ''), 'A', 'B')

    def test_empty(self):
        with self.assertRaises(ValueError):
            metadata.summary('# 标题\n\n')
        with self.assertRaises(ValueError):
            metadata.description('\n')


if __name__ == '__main__':
    unittest.main()
