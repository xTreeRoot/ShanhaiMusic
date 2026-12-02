#!/usr/bin/env python3
"""构建独立的桌面 BT 引擎，并将动态依赖放入应用资源目录。"""
from pathlib import Path
import os
import shutil
import subprocess
import sys
import hashlib
import tarfile

root = Path(__file__).resolve().parent.parent
sdk = root / '.build/bt-sdk'
sdk.mkdir(parents=True, exist_ok=True)
cache = Path.home()/'Library/Caches/ShanhaiBT'
cache.mkdir(parents=True, exist_ok=True)
for name, digest, folder in [
    ('boost', '007333f4d5d919653b401a0aed4da917ca9004da4b01f7ae5c1d9bfaaffb902f', 'boost'),
    ('libtorrent-rasterbar', 'b8c5d2a81f2282d0286623d97d5840225fb33f9f22a6f72b51695577dce03d1b', 'torrent'),
]:
    destination = sdk/folder
    if any(destination.glob('*/*/include')): continue
    archive_path = cache/(name+'-'+digest+'.tar.gz')
    if not archive_path.exists():
        candidates = list((Path.home()/'Library/Caches/Homebrew/downloads').glob('*--'+name+'-[0-9]*.bottle.tar.gz'))
        matching = next((p for p in candidates if hashlib.sha256(p.read_bytes()).hexdigest()==digest), None)
        if matching: shutil.copyfile(matching, archive_path)
        else:
            subprocess.run(['curl','-fLsS','--retry','2','--max-time','300','-H','Authorization: Bearer QQ==','-o',str(archive_path),
                'https://ghcr.io/v2/homebrew/core/'+name+'/blobs/sha256:'+digest],check=True)
    if hashlib.sha256(archive_path.read_bytes()).hexdigest()!=digest: raise RuntimeError('Native dependency checksum mismatch')
    with tarfile.open(archive_path) as archive:
        members=[m for m in archive.getmembers() if '/include/' in m.name or '/lib/' in m.name and (folder=='torrent' or '/cmake/' in m.name)]
        archive.extractall(destination,members=members,filter='data')
if not (sdk/'json.hpp').exists():
    with (sdk/'json.hpp').open('wb') as target:
        subprocess.run(['gh','api','repos/nlohmann/json/contents/single_include/nlohmann/json.hpp?ref=v3.12.0','-H','Accept: application/vnd.github.raw+json'],stdout=target,check=True)

source = root / 'third_party/bt-engine'
output = root / 'resources/darwin-arm64/bt-engine'
output.mkdir(parents=True, exist_ok=True)
for name in ['libtorrent-LICENSE.txt', 'json-LICENSE.txt', 'boost-LICENSE.txt', 'openssl-LICENSE.txt']:
    shutil.copyfile(source/name, output/name)
libs = output / 'lib'
libs.mkdir(exist_ok=True)
torrent = sdk / 'torrent/libtorrent-rasterbar/2.1.3'
boost = next((sdk / 'boost/boost').iterdir())
openssl = Path('/opt/homebrew/opt/openssl@4')
dependencies = [torrent / 'lib/libtorrent-rasterbar.2.1.3.dylib',
                openssl / 'lib/libssl.4.dylib', openssl / 'lib/libcrypto.4.dylib']
for dependency in dependencies:
    destination = libs / dependency.name
    shutil.copyfile(dependency, destination)
    destination.chmod(0o755)
    subprocess.run(['install_name_tool', '-id', '@rpath/' + destination.name, str(destination)], check=True)
    lines = subprocess.check_output(['otool', '-L', str(destination)], text=True).splitlines()[1:]
    for line in lines:
        original = line.strip().split(' (')[0]
        if 'HOMEBREW' in original or original.startswith('/opt/homebrew/'):
            name = Path(original).name
            if name.startswith('libtorrent-rasterbar.'):
                name = dependencies[0].name
            subprocess.run(['install_name_tool', '-change', original, '@loader_path/' + name, str(destination)], check=True)
    subprocess.run(['codesign', '--force', '--sign', '-', str(destination)], check=True)
flags = ['-DTORRENT_LINKING_SHARED', '-DBOOST_ASIO_NO_DEPRECATED', '-DBOOST_SYSTEM_USE_UTF8',
         '-DTORRENT_ABI_VERSION=2', '-DTORRENT_USE_OPENSSL', '-DTORRENT_USE_LIBCRYPTO', '-DTORRENT_SSL_PEERS']
command = ['clang++', '-std=c++20', '-O2', '-fexceptions', *flags,
           '-I' + str(torrent / 'include'), '-I' + str(boost / 'include'),
           '-I' + str(openssl / 'include'), '-I' + str(sdk),
           str(source / 'engine.cpp'), str(source / ('transfer_test.cpp' if '--test' in sys.argv else 'main.cpp')),
           str(libs / dependencies[0].name), '-Wl,-rpath,@executable_path/lib',
           '-o', str(output / 'mb-bt-engine')]
if '--test' in sys.argv:
    tests = root/'.build/bt-tests'
    tests.mkdir(exist_ok=True)
    command[-1] = str(tests/'transfer-test')
    command.insert(-2, '-Wl,-rpath,'+str(libs))
subprocess.run(command, check=True)
subprocess.run(['codesign', '--force', '--sign', '-', command[-1]], check=True)
print(output / 'mb-bt-engine')
