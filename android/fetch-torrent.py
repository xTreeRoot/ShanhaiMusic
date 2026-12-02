#!/usr/bin/env python3
"""下载固定版本的官方 Maven 构件，校验发布的 SHA-1，供 Gradle 离线复用。"""
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
import hashlib
import subprocess

root = Path(__file__).resolve().parent / '.build/torrent-libs'
root.mkdir(parents=True, exist_ok=True)
version = '2.1.0-39'
artifacts = ['libtorrent4j', 'libtorrent4j-android-arm64', 'libtorrent4j-android-arm', 'libtorrent4j-android-x86', 'libtorrent4j-android-x86_64']

def fetch(artifact):
    name = f'{artifact}-{version}.jar'
    path = root/name
    checksum = root/(name+'.sha1')
    if path.exists() and checksum.exists() and hashlib.sha1(path.read_bytes()).hexdigest() == checksum.read_text().strip(): return
    url = f'https://repo.maven.apache.org/maven2/org/libtorrent4j/{artifact}/{version}/{name}'
    for address, output in [(url+'.sha1', checksum), (url, Path(str(path)+'.part'))]:
        subprocess.run(['curl','-fLsS','--retry','2','--connect-timeout','15','--max-time','180','-o',str(output),address],check=True)
    temporary = Path(str(path)+'.part')
    if hashlib.sha1(temporary.read_bytes()).hexdigest() != checksum.read_text().strip(): raise RuntimeError(f'{artifact}: SHA-1 mismatch')
    temporary.rename(path)
    print('Verified', name, flush=True)

with ThreadPoolExecutor(max_workers=3) as pool: list(pool.map(fetch, artifacts))
