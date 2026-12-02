#!/usr/bin/env python3
"""为 iPhone、iPad 模拟器和 macOS 行为回归构建同一静态 BT 库。"""
from pathlib import Path
import hashlib
import json
import os
import plistlib
import shutil
import subprocess
import tarfile
import zipfile

root = Path(__file__).resolve().parent.parent
work = root / '.build/bt-sdk'
work.mkdir(parents=True, exist_ok=True)
cache = Path.home() / 'Library/Caches/ShanhaiBT'
cache.mkdir(parents=True, exist_ok=True)
downloads = {
    'libtorrent.tar.gz': 'https://api.github.com/repos/arvidn/libtorrent/tarball/v2.1.3',
    'OpenSSL.xcframework.zip': 'https://github.com/krzyzanowskim/OpenSSL/releases/download/3.6.5000/OpenSSL.xcframework.zip',
}
for name, address in downloads.items():
    target = cache / name
    if not target.exists():
        subprocess.run(['curl', '-fLsS', '--retry', '2', '--max-time', '300', '-o', str(target)+'.part', address], check=True)
        Path(str(target)+'.part').rename(target)
if not (work/'source').exists():
    (work/'source').mkdir()
    with tarfile.open(cache/'libtorrent.tar.gz') as archive: archive.extractall(work/'source', filter='data')
if not (work/'boost').exists():
    bottle = next((Path.home()/'Library/Caches/Homebrew/downloads').glob('*--boost-[0-9]*.bottle.tar.gz'))
    with tarfile.open(bottle) as archive:
        archive.extractall(work/'boost', members=[m for m in archive.getmembers() if '/include/' in m.name or '/lib/cmake/' in m.name], filter='data')
if not (work/'json.hpp').exists():
    with (work/'json.hpp').open('wb') as output:
        subprocess.run(['gh', 'api', 'repos/nlohmann/json/contents/single_include/nlohmann/json.hpp?ref=v3.12.0', '-H', 'Accept: application/vnd.github.raw+json'], stdout=output, check=True)
source = next((work/'source').iterdir())
signal = source/'deps/try_signal'
if not (signal/'try_signal.cpp').exists():
    archive_path = cache/'try-signal-105cce5.tar.gz'
    if not archive_path.exists():
        with archive_path.open('wb') as target:
            subprocess.run(['gh','api','repos/arvidn/try_signal/tarball/105cce59972f925a33aa6b1c3109e4cd3caf583d'],stdout=target,check=True)
    with tarfile.open(archive_path) as archive:
        for member in archive.getmembers():
            parts = Path(member.name).parts[1:]
            if not parts: continue
            member.name = str(Path(*parts))
            archive.extract(member, signal, filter='data')

boost = next((work/'boost/boost').iterdir())
native = root/'Native/BT'
digest = hashlib.sha256(b''.join((native/name).read_bytes() for name in ['engine.cpp','mb_torrent.h']) + Path(__file__).read_bytes()).hexdigest()
output = root/'Native/MBBTNative.xcframework'
stamp = work/'built.json'
if output.exists() and stamp.exists() and json.loads(stamp.read_text()).get('source') == digest:
    print('BT XCFramework is current'); raise SystemExit()
project = work/'project'
project.mkdir(exist_ok=True)
(project/'CMakeLists.txt').write_text(f'''cmake_minimum_required(VERSION 3.22)
project(MBBTNative LANGUAGES C CXX)
set(CMAKE_CXX_STANDARD 20)
add_subdirectory("{source}" torrent)
add_library(mb-engine STATIC "{native/'engine.cpp'}")
target_include_directories(mb-engine PRIVATE "{work}")
target_link_libraries(mb-engine PUBLIC torrent-rasterbar)
''')
public_ssl = root/'Native/OpenSSL.xcframework'
if not public_ssl.exists():
    subprocess.run(['unzip','-q',str(cache/'OpenSSL.xcframework.zip'),'-d',str(root/'Native')],check=True)
framework = public_ssl
items = plistlib.load((framework/'Info.plist').open('rb'))['AvailableLibraries']
libraries = []
for sdk, platform, variant in [('iphoneos','ios',None),('iphonesimulator','ios','simulator'),('macosx','macos',None)]:
    item = next(i for i in items if i['SupportedPlatform']==platform and i.get('SupportedPlatformVariant')==variant)
    ssl = framework/item['LibraryIdentifier']/item['LibraryPath']
    include = work/('headers-'+sdk)
    include.mkdir(exist_ok=True)
    headers_path = ssl/'Versions/A/Headers' if (ssl/'Versions/A/Headers').is_dir() else ssl/'Headers'
    header_link = include/'openssl'
    if header_link.is_symlink() and header_link.resolve() != headers_path.resolve(): header_link.unlink()
    if not header_link.exists(): header_link.symlink_to(headers_path, target_is_directory=True)
    binary = framework/item['LibraryIdentifier']/item['BinaryPath']
    build = work/('build-'+sdk)
    command = ['cmake','-S',str(project),'-B',str(build),'-G','Unix Makefiles',
        '-DCMAKE_BUILD_TYPE=Release','-DCMAKE_OSX_ARCHITECTURES=arm64',
        '-DCMAKE_OSX_SYSROOT='+subprocess.check_output(['xcrun','--sdk',sdk,'--show-sdk-path'],text=True).strip(),
        '-DCMAKE_OSX_DEPLOYMENT_TARGET='+('17.0' if platform=='ios' else '14.0'),
        '-DBUILD_SHARED_LIBS=OFF','-Dbuild_tests=OFF','-Dbuild_examples=OFF','-Dbuild_tools=OFF','-Dwebtorrent=OFF',
        '-DBoost_DIR='+str(boost/'lib/cmake/Boost-1.92.0'),
        '-Dboost_headers_DIR='+str(boost/'lib/cmake/boost_headers-1.92.0'),
        '-DCMAKE_PREFIX_PATH='+str(boost),
        '-DOPENSSL_INCLUDE_DIR='+str(include),'-DOPENSSL_SSL_LIBRARY='+str(binary),'-DOPENSSL_CRYPTO_LIBRARY='+str(binary),
        '-DCMAKE_CXX_FLAGS=-DTORRENT_HAVE_MMAP=0']
    if platform=='ios': command+=['-DCMAKE_SYSTEM_NAME=iOS']
    subprocess.run(command,check=True)
    subprocess.run(['cmake','--build',str(build),'--target','mb-engine','--parallel','4'],check=True)
    thin = build/'openssl-arm64.a'
    architectures = subprocess.check_output(['lipo','-archs',str(binary)],text=True).split()
    if len(architectures)>1: subprocess.run(['lipo',str(binary),'-thin','arm64','-output',str(thin)],check=True)
    else: shutil.copyfile(binary,thin)
    library = build/'libMBBTNative.a'
    subprocess.run(['libtool','-static','-o',str(library),str(build/'libmb-engine.a'),str(build/'torrent/libtorrent-rasterbar.a')],check=True)
    libraries += ['-library',str(library),'-headers',str(native/'include')]
headers = native/'include'
headers.mkdir(exist_ok=True)
shutil.copyfile(native/'mb_torrent.h',headers/'mb_torrent.h')
(headers/'module.modulemap').write_text('module MBBTNative { header "mb_torrent.h" export * }\n')
if output.exists(): shutil.rmtree(output)
subprocess.run(['xcodebuild','-create-xcframework',*libraries,'-output',str(output)],check=True)
stamp.write_text(json.dumps({'source':digest,'libtorrent':'2.1.3','openssl':'3.6.5000'}))
print(output)
