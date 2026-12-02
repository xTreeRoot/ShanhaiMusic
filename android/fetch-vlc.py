#!/usr/bin/env python3
"""Fetch the pinned official VideoLAN Android SDK without executing it."""
import hashlib
from pathlib import Path
import shutil
import urllib.request

root = Path(__file__).resolve().parent
output = root / '.build/libvlc-all-3.6.5.aar'
expected = '6a15a1f7acd0738a31acce0c7e5eb6f5f340b62e6b64d8f83df547da56a44b47'
url = 'https://repo.maven.apache.org/maven2/org/videolan/android/libvlc-all/3.6.5/libvlc-all-3.6.5.aar'
if not output.exists() or hashlib.sha256(output.read_bytes()).hexdigest() != expected:
    output.parent.mkdir(parents=True, exist_ok=True)
    temporary = output.with_suffix('.download')
    with urllib.request.urlopen(url, timeout=90) as response, temporary.open('wb') as target:
        shutil.copyfileobj(response, target)
    if hashlib.sha256(temporary.read_bytes()).hexdigest() != expected:
        temporary.unlink()
        raise SystemExit('VideoLAN Android SDK checksum mismatch')
    temporary.replace(output)
print(output)
