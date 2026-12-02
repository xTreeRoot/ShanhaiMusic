#!/usr/bin/env python3
"""Prepare pinned, redistributable libVLC binaries inside the desktop resources."""
import hashlib
import json
import os
import pathlib
import platform
import shutil
import subprocess
import urllib.request

root = pathlib.Path(__file__).resolve().parents[1]
version = '3.0.24'
target = os.environ.get('SHANHAI_TARGET_ARCH') or {'arm64':'arm64','x86_64':'amd64'}.get(platform.machine())
architecture = {'arm64':'arm64','amd64':'intel64'}.get(target)
if platform.system() != 'Darwin' or architecture is None:
    raise SystemExit('The VLC desktop package currently targets macOS arm64 and x86_64')
sdk = root / '.build/vlc-sdk'
sdk.mkdir(parents=True, exist_ok=True)
name = f'vlc-{version}-{architecture}.dmg'
url = f'https://download.videolan.org/pub/videolan/vlc/{version}/macosx/{name}'
# Values are from VideoLAN's published SHA-256 files.
checksums = {'arm64': '64a89d93cdd30b0e97131743e246373db82d6826ea882d265d46d74b136da2b7', 'intel64': '1ef6c903e2dc026d4e58ddf7b2a9ed0eb6f8caf80a9a9f46f96490340b962707'}
expected = checksums.get(architecture)
if expected is None:
    raise SystemExit('Pin the official Intel SDK checksum before distributing an Intel build')
output = root / 'resources' / ('darwin-arm64' if architecture == 'arm64' else 'darwin-amd64') / 'vlc'
manifest = output / 'sdk.json'
if manifest.exists() and (output/'COPYING.LIB').exists() and json.loads(manifest.read_text()).get('sha256') == expected:
    print(output)
    raise SystemExit(0)
archive = sdk / f'vlc-{architecture}.dmg'
if not archive.exists() or hashlib.sha256(archive.read_bytes()).hexdigest() != expected:
    temporary = archive.with_suffix('.download')
    with urllib.request.urlopen(url, timeout=60) as response, temporary.open('wb') as downloaded:
        shutil.copyfileobj(response, downloaded)
    if hashlib.sha256(temporary.read_bytes()).hexdigest() != expected:
        temporary.unlink()
        raise SystemExit('VLC SDK checksum mismatch')
    temporary.replace(archive)
mount = sdk / 'mount'
if mount.exists() and (mount / 'VLC.app').exists():
    subprocess.run(['hdiutil', 'detach', str(mount)], check=True, stdout=subprocess.DEVNULL)
mount.mkdir(exist_ok=True)
subprocess.run(['hdiutil', 'attach', '-readonly', '-nobrowse', '-mountpoint', str(mount), str(archive)], check=True, stdout=subprocess.DEVNULL)
try:
    source = mount / 'VLC.app/Contents/MacOS'
    output.mkdir(parents=True, exist_ok=True)
    for folder in ['lib', 'plugins', 'share']:
        shutil.copytree(source / folder, output / folder, dirs_exist_ok=True, symlinks=False)
    for cache in (output / 'plugins').glob('*.dat'):
        cache.unlink()  # Regenerated in memory for the app's own resource path.
    for binary in output.rglob('*.dylib'):
        binary.chmod(0o755)
        lines = subprocess.check_output(['otool', '-L', str(binary)], text=True).splitlines()[1:]
        for line in lines:
            dependency = line.strip().split(' (')[0]
            if dependency.startswith('@rpath/libvlc'):
                relative = '@loader_path/' if binary.parent.name == 'lib' else '@loader_path/../lib/'
                subprocess.run(['install_name_tool', '-change', dependency, relative + pathlib.Path(dependency).name, str(binary)], check=True, capture_output=True)
        subprocess.run(['codesign', '--force', '--sign', '-', str(binary)], check=True, capture_output=True)
    manifest.write_text(json.dumps({'version': version, 'url': url, 'sha256': expected,
        'source': f'https://download.videolan.org/pub/videolan/vlc/{version}/vlc-{version}.tar.xz'}, indent=2)+'\n')
    for notice in (root/'third_party/vlc').iterdir():
        if notice.is_file(): shutil.copy2(notice, output/notice.name)
    for name in ['COPYING', 'AUTHORS', 'THANKS']:
        source_file = mount / 'VLC.app/Contents/Resources/English.lproj' / name
        if source_file.exists(): shutil.copy2(source_file, output / name)
finally:
    subprocess.run(['hdiutil', 'detach', str(mount)], check=True, stdout=subprocess.DEVNULL)
print(output)
