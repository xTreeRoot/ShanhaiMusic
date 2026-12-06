"""执行真实打包Python管线的本地格式/流式/拒绝/原子发布回归；小型载荷仅为打包夹具，不冒充原生引擎。"""
from contextlib import redirect_stdout
import hashlib
from io import BytesIO, StringIO
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tarfile
import tempfile
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[1]
SOURCE = Path(os.environ.get('NAS_BUILD_SCRIPT', ROOT / 'scripts/build-nas.sh'))


def body(path):
    return path.read_text().split("<<'PY'\n", 1)[1].rsplit('\nPY\n', 1)[0]


class PackageTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.stage, self.out, self.tools = [self.root / n for n in ('stage', 'out', 'tools')]
        for p in (self.stage/'bin', self.out, self.tools, self.root/'scripts', self.root/'nas'):
            p.mkdir(parents=True, exist_ok=True)
        (self.stage/'bin/shanhai-nas').write_bytes(b'unit packaging payload, not an app executable\n')
        (self.stage/'LICENSE').write_text('CC0 unit fixture')
        (self.stage/'README.md').write_text('unit fixture')
        for name in ('go.mod', 'go.sum', 'entry.go'):
            (self.root/name).write_text('unit fixture')
        shutil.copy(SOURCE, self.root/'scripts/build-nas.sh')
        manifest = {'schemaVersion':1, 'id':'shanhai', 'name':'Unit fixture', 'version':'9.9.9',
                    'basePath':'/apps/shanhai/', 'runtime':{'platform':'darwin','arch':'amd64',
                    'executable':'bin/shanhai-nas','healthPath':'/apps/shanhai/healthz'},
                    'permissions':[], 'files':{}}
        (self.root/'nas/app.json').write_text(json.dumps(manifest))
        go = self.tools/'go'
        go.write_text("#!/bin/sh\nif [ \"$1\" = list ]; then printf '%s' '{\"Dir\":\"'\"$PWD\"'\",\"GoFiles\":[\"entry.go\"]}'; else echo fixture-toolchain; fi\n")
        git = self.tools/'git';git.write_text("#!/bin/sh\nprintf '%040d\\n' 0\n")
        go.chmod(0o755);git.chmod(0o755)
        self.payloads = {'bt/mb-bt-engine':b'bt-unit-bytes'*41,
                         'vlc/lib/libvlc.dylib':b'vlc-unit-bytes'*113,
                         'browser/chrome-headless-shell':b'browser-unit-bytes'*17000}
        self.reference = self.root/'reference.tar.gz'
        self.make_reference()
        self.output = self.out/'shanhai-nas-9.9.9-darwin-amd64.tar.gz'

    def make_reference(self, *, corrupt=None, arch='amd64', extra=None):
        files = {'runtime/'+n:b for n,b in self.payloads.items()}
        runtime = {'schemaVersion':1,'platform':'darwin','arch':arch,
                   'bt':'bt/mb-bt-engine','vlc':'vlc/lib/libvlc.dylib',
                   'browser':'browser/chrome-headless-shell',
                   'files':{n:hashlib.sha256(b).hexdigest() for n,b in self.payloads.items()}}
        files['runtime/RUNTIME.json'] = json.dumps(runtime).encode()
        files['ignored-source.txt'] = b'also verify non-runtime declared payload'
        manifest = {'runtime':{'platform':'darwin','arch':arch},
                    'files':{n:hashlib.sha256(b).hexdigest() for n,b in files.items()}}
        if corrupt:
            files[corrupt] += b'CORRUPTED'
        with tarfile.open(self.reference, 'w:gz') as z:
            for name,data in {'app.json':json.dumps(manifest).encode(), **files}.items():
                m=tarfile.TarInfo(name);m.size=len(data);z.addfile(m,BytesIO(data))
            if extra:
                m=tarfile.TarInfo(extra[0]);m.type=extra[1]
                if m.issym() or m.islnk():m.linkname='/outside'
                z.addfile(m)

    def execute(self):
        before = Path.cwd()
        env={k:v for k,v in os.environ.items() if not k.startswith('SHANHAI_NAS_')}
        env.update(PATH=str(self.tools)+os.pathsep+os.environ['PATH'],SHANHAI_NAS_RUNTIME_PACKAGE=str(self.reference))
        try:
            os.chdir(self.root)
            with patch.dict(os.environ,env,clear=True), patch.object(sys,'argv', ['-',str(self.stage),'darwin','amd64',str(self.out)]), redirect_stdout(StringIO()):
                exec(compile(body(self.root/'scripts/build-nas.sh'),str(SOURCE),'exec'),{'__name__':'__main__'})
        finally:
            os.chdir(before)

    def test_actual_full_payload_manifest_and_modes_without_native_mirror(self):
        self.execute()
        with tarfile.open(self.output) as z:
            manifest=json.load(z.extractfile('app.json'))
            self.assertEqual(set(z.getnames()), {'app.json',*manifest['files']})
            for name,digest in manifest['files'].items():
                self.assertEqual(hashlib.sha256(z.extractfile(name).read()).hexdigest(),digest)
                self.assertEqual(z.getmember(name).mode,0o755 if name.startswith('bin/') else 0o644)
            for name,data in self.payloads.items():
                self.assertEqual(z.extractfile('runtime/'+name).read(),data)
                self.assertFalse((self.stage/'runtime'/name).exists())
            source=json.load(z.extractfile('SOURCE.json'))
            self.assertTrue(source['runtimeReuse']['streamed'])
            self.assertEqual(source['runtimeReuse']['mirroredNativeBytes'],0)
        self.assertFalse((self.stage/'package.partial.tar.gz').exists())
        self.assertTrue(self.output.with_suffix('.json').is_file())

    def test_identity_architecture_hash_and_unsafe_entries_rejected(self):
        for kwargs in [{'arch':'arm64'}, {'corrupt':'runtime/browser/chrome-headless-shell'},
                       {'extra':('../escape',tarfile.REGTYPE)}, {'extra':('link',tarfile.SYMTYPE)},
                       {'extra':('hardlink',tarfile.LNKTYPE)}, {'extra':('device',tarfile.CHRTYPE)},
                       {'extra':('ignored-source.txt',tarfile.REGTYPE)},
                       {'extra':('runtime\\evil',tarfile.REGTYPE)}]:
            with self.subTest(kwargs=kwargs):
                self.make_reference(**kwargs)
                with self.assertRaises((SystemExit,AssertionError,tarfile.TarError)):
                    self.execute()
                self.assertFalse(self.output.exists())
                self.assertFalse((self.root/'escape').exists())

    def test_corrupt_non_runtime_input_also_rejected(self):
        self.make_reference(corrupt='ignored-source.txt')
        with self.assertRaises(SystemExit):self.execute()
        self.assertFalse(self.output.exists())

    def test_collision_and_sidecar_preserved(self):
        for name in [self.output,self.output.with_suffix('.json'),self.output.with_suffix(self.output.suffix+'.sha256')]:
            name.write_bytes(b'existing frozen artifact')
            with self.assertRaises(SystemExit):self.execute()
            self.assertEqual(name.read_bytes(),b'existing frozen artifact')
            name.unlink()

    def test_write_failure_has_no_frozen_output_or_partial(self):
        with patch.object(tarfile.TarFile,'addfile',side_effect=OSError('owned injected write error')):
            with self.assertRaises(OSError):self.execute()
        self.assertFalse(self.output.exists())
        self.assertFalse((self.stage/'package.partial.tar.gz').exists())

    def test_reserve_exhaustion_during_write_is_not_published(self):
        actual=shutil.disk_usage
        calls=0
        def dwindling(directory):
            nonlocal calls
            calls+=1
            if calls==1:return actual(directory)
            return shutil._ntuple_diskusage(2<<30,2<<30,(512<<20))
        with patch.object(shutil,'disk_usage',side_effect=dwindling):
            with self.assertRaises(OSError):self.execute()
        self.assertFalse(self.output.exists())
        self.assertFalse((self.stage/'package.partial.tar.gz').exists())

    def test_collision_during_atomic_publish_does_not_replace_winner(self):
        link=os.link
        def competing(src,dst):
            Path(dst).write_bytes(b'other frozen publisher')
            return link(src,dst)
        with patch.object(os,'link',side_effect=competing):
            with self.assertRaises(FileExistsError):self.execute()
        self.assertEqual(self.output.read_bytes(),b'other frozen publisher')
        self.assertFalse((self.stage/'package.partial.tar.gz').exists())


if __name__ == '__main__':
    if '--probe' in sys.argv:
        fixture=PackageTests('test_actual_full_payload_manifest_and_modes_without_native_mirror');fixture.setUp()
        try:
            fixture.execute()
            mirrored=sum((fixture.stage/'runtime'/n).is_file() for n in fixture.payloads)
            with tarfile.open(fixture.output) as z:
                for name,data in fixture.payloads.items():assert z.extractfile('runtime/'+name).read()==data
            print('NATIVE_RUNTIME_MIRRORED='+str(mirrored>0).lower())
            print('NATIVE_PAYLOAD_BYTES_EXACT=true')
        finally:fixture.doCleanups()
    else:
        unittest.main()
