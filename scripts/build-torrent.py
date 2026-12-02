#!/usr/bin/env python3
"""Build the BT helper from pinned sources for the declared macOS deployment target."""
from pathlib import Path
import hashlib
import json
import os
import platform
import plistlib
import shutil
import subprocess
import sys
from bt_dependencies import fetch, prepare

root = Path(__file__).resolve().parents[1]
architecture = os.environ.get('SHANHAI_TARGET_ARCH') or {'arm64':'arm64','x86_64':'amd64'}.get(platform.machine())
if architecture not in ['arm64','amd64']: raise SystemExit('Unsupported desktop architecture')
if platform.system() != 'Darwin' or architecture is None: raise SystemExit('macOS is required')
work = root/'.build/bt-source-sdk'
source, boost = prepare(work)
openssl = work/'OpenSSL.xcframework'
if not openssl.exists(): subprocess.run(['unzip','-q',str(fetch('OpenSSL.xcframework.zip')),'-d',str(work)],check=True)
items = plistlib.loads((openssl/'Info.plist').read_bytes())['AvailableLibraries']
item = next(value for value in items if value['SupportedPlatform']=='macos')
framework = openssl/item['LibraryIdentifier']/item['LibraryPath']
crypto = openssl/item['LibraryIdentifier']/item['BinaryPath']
headers = work/'headers'; headers.mkdir(exist_ok=True)
if not (headers/'openssl').exists(): (headers/'openssl').symlink_to(framework/'Versions/A/Headers',target_is_directory=True)
native = root/'third_party/bt-engine'
output = root/'resources'/f'darwin-{architecture}'/'bt-engine'
output.mkdir(parents=True,exist_ok=True)
project = work/'project'; project.mkdir(exist_ok=True)
testing = '--test' in sys.argv
main = 'transfer_test.cpp' if testing else 'main.cpp'
name = 'transfer-test' if testing else 'mb-bt-engine'
(project/'CMakeLists.txt').write_text(f'''cmake_minimum_required(VERSION 3.22)
project(ShanhaiBT LANGUAGES C CXX)
set(CMAKE_CXX_STANDARD 20)
add_subdirectory("{source}" torrent)
add_executable({name} "{native/'engine.cpp'}" "{native/main}")
target_include_directories({name} PRIVATE "{work}" "{native}")
target_link_libraries({name} PRIVATE torrent-rasterbar)
{('target_compile_options('+name+' PRIVATE -UNDEBUG)') if testing else ''}
''')
build = work/('build-test' if testing else 'build')
command = ['cmake','-S',str(project),'-B',str(build),'-DCMAKE_BUILD_TYPE=Release',
 '-DCMAKE_OSX_ARCHITECTURES='+('arm64' if architecture=='arm64' else 'x86_64'),'-DCMAKE_OSX_DEPLOYMENT_TARGET=13.0',
 '-DBUILD_SHARED_LIBS=OFF','-Dbuild_tests=OFF','-Dbuild_examples=OFF','-Dbuild_tools=OFF','-Dwebtorrent=OFF',
 '-DCMAKE_POLICY_DEFAULT_CMP0167=OLD','-DBoost_NO_BOOST_CMAKE=ON','-DBOOST_ROOT='+str(boost),'-DBoost_INCLUDE_DIR='+str(boost),'-DBoost_NO_SYSTEM_PATHS=ON',
 '-DOPENSSL_INCLUDE_DIR='+str(headers),'-DOPENSSL_SSL_LIBRARY='+str(crypto),'-DOPENSSL_CRYPTO_LIBRARY='+str(crypto)]
subprocess.run(command,check=True)
subprocess.run(['cmake','--build',str(build),'--parallel',str(min(8,os.cpu_count() or 4))],check=True)
destination = root/'.build/bt-tests' if testing else output
destination.mkdir(parents=True,exist_ok=True)
libs = destination/'lib'; libs.mkdir(exist_ok=True)
shutil.copy2(crypto,libs/'OpenSSL.dylib')
shutil.copy2(build/name,destination/name)
binary = destination/name
for line in subprocess.check_output(['otool','-L',str(binary)],text=True).splitlines()[1:]:
 dependency = line.strip().split(' (')[0]
 if 'OpenSSL.framework' in dependency: subprocess.run(['install_name_tool','-change',dependency,'@loader_path/lib/OpenSSL.dylib',str(binary)],check=True)
subprocess.run(['install_name_tool','-id','@loader_path/OpenSSL.dylib',str(libs/'OpenSSL.dylib')],check=True)
for path in [libs/'OpenSSL.dylib',binary]:
 path.chmod(0o755); subprocess.run(['codesign','--force','--sign','-',str(path)],check=True)
for legacy in ['libcrypto.4.dylib','libssl.4.dylib','libtorrent-rasterbar.2.1.3.dylib']:
    old = libs/legacy
    if old.exists(): old.unlink()
for license_file in native.glob('*LICENSE*'): shutil.copy2(license_file,output/license_file.name)
(output/'sdk.json').write_text(json.dumps({'libtorrent':'2.1.3','boost':'1.92.0','openssl':'3.6.5000','minimumMacOS':'13.0','architecture':architecture},indent=2)+'\n')
print(binary)
