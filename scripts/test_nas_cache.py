"""仅旧 NAS Go 测试访问索引的可重建缓存识别，绝不操作真实用户缓存。"""
import hashlib
import importlib.util
import os
from pathlib import Path
import tempfile
import time
import unittest

spec = importlib.util.spec_from_file_location('artifacts', Path(__file__).with_name('artifacts.py'))
artifacts = importlib.util.module_from_spec(spec)
spec.loader.exec_module(artifacts)


class NasCacheTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.now = time.time()
        self.body = (b'# test log\ngetenv HOME\n'
                     b'stat /tmp/TestAdaptiveRepeatedManifestReusesCapabilitiesAndVLCTarget/001\n'
                     b'open ../cenc/testdata/authored-cenc.m4a\n')

    def entry(self, body=None, age=7300):
        data = self.body if body is None else body
        digest = hashlib.sha256(data).hexdigest()
        path = self.root / digest[:2] / (digest + '-d')
        path.parent.mkdir(exist_ok=True)
        path.write_bytes(data)
        os.utime(path, (self.now-age, self.now-age))
        return path

    def select(self):
        return artifacts.nas_test_cache_candidates(self.root, self.now, min_bytes=0)

    def test_exact_old_index_is_selected_without_mutation(self):
        path = self.entry()
        selected = self.select()
        self.assertEqual([item[0] for item in selected], [path])
        self.assertEqual(path.read_bytes(), self.body)
        self.assertEqual(selected[0][2], path.name[:-2])

    def test_newest_and_other_project_or_compiled_payloads_are_kept(self):
        fresh = self.entry(age=7199)
        self.assertEqual(self.select(), [])
        fresh.unlink()
        for body in [b'!<arch>\n'+self.body, self.body.replace(b'../cenc/testdata/authored-cenc.m4a', b'elsewhere'),
                     self.body+b'unknown arbitrary\n', self.body[:-1]]:
            path = self.entry(body)
            self.assertEqual(self.select(), [])
            self.assertTrue(path.exists())
            path.unlink()

    def test_bad_content_address_symlink_hardlink_and_directory_are_kept(self):
        path = self.entry()
        path.write_bytes(self.body+b'stat /changed\n')
        self.assertEqual(self.select(), [])
        path.unlink()
        outside = self.root/'outside'
        outside.write_bytes(self.body)
        path.symlink_to(outside)
        self.assertEqual(self.select(), [])
        path.unlink()
        os.link(outside, path)
        self.assertEqual(self.select(), [])
        path.unlink()
        path.mkdir()
        self.assertEqual(self.select(), [])
        self.assertEqual(outside.read_bytes(), self.body)

    def test_wrong_shard_and_small_entry_are_kept(self):
        path = self.entry()
        wrong = self.root/'ff'/path.name
        wrong.parent.mkdir()
        path.rename(wrong)
        self.assertEqual(self.select(), [])
        wrong.rename(path)
        self.assertEqual(artifacts.nas_test_cache_candidates(self.root, self.now, min_bytes=1000), [])
        self.assertTrue(path.exists())


    def test_actual_removal_only_selected_exact_bytes(self):
        path = self.entry()
        untouched = self.root/'result.log'
        untouched.write_text('official result')
        selected, = self.select()
        artifacts.remove_nas_test_cache_file(*selected, self.now)
        self.assertFalse(path.exists())
        self.assertEqual(untouched.read_text(), 'official result')

    def test_replacement_after_preview_is_refused(self):
        path = self.entry()
        selected, = self.select()
        path.write_bytes(self.body+b'stat /changed\n')
        with self.assertRaises(ValueError):
            artifacts.remove_nas_test_cache_file(*selected, self.now)
        self.assertTrue(path.exists())
        path.unlink()
        path = self.entry()
        selected, = self.select()
        outside = self.root/'outside'
        outside.write_bytes(self.body)
        path.unlink()
        path.symlink_to(outside)
        with self.assertRaises(OSError):
            artifacts.remove_nas_test_cache_file(*selected, self.now)
        self.assertTrue(outside.exists())

    def test_redirected_shard_after_preview_is_refused(self):
        path = self.entry()
        selected, = self.select()
        original = path.parent
        moved = self.root/'moved'
        original.rename(moved)
        original.symlink_to(moved, target_is_directory=True)
        with self.assertRaises(OSError):
            artifacts.remove_nas_test_cache_file(*selected, self.now)
        self.assertTrue((moved/path.name).exists())


if __name__ == '__main__':
    unittest.main()
