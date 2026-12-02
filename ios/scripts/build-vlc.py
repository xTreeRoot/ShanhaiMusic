#!/usr/bin/env python3
"""Install the pinned official MobileVLCKit XCFramework for iOS builds."""
import hashlib
import json
from pathlib import Path
import shutil
import tarfile
import urllib.request

root = Path(__file__).resolve().parents[1]
url = 'https://download.videolan.org/cocoapods/prod/MobileVLCKit-3.7.5-a213fd11-6de05adc.tar.xz'
expected = 'a76f7a6cfcde4209b56f943e6e18400659d8a7a93ff482f8b1d059468d11e6be'
sdk = root / '.build/vlc-sdk'
output = root / 'Native/MobileVLCKit.xcframework'
archive = sdk / 'MobileVLCKit.tar.xz'
if output.exists() and (sdk/'sdk.json').exists() and json.loads((sdk/'sdk.json').read_text()).get('sha256') == expected:
    print(output); raise SystemExit(0)
sdk.mkdir(parents=True, exist_ok=True)
if not archive.exists() or hashlib.sha256(archive.read_bytes()).hexdigest() != expected:
    temporary = archive.with_suffix('.download')
    with urllib.request.urlopen(url, timeout=90) as response, temporary.open('wb') as target:
        shutil.copyfileobj(response, target)
    if hashlib.sha256(temporary.read_bytes()).hexdigest() != expected:
        temporary.unlink(); raise SystemExit('MobileVLCKit SDK checksum mismatch')
    temporary.replace(archive)
with tarfile.open(archive, 'r:xz') as bundle:
    for member in bundle:
        prefix = 'MobileVLCKit-binary/'
        if not member.name.startswith(prefix + 'MobileVLCKit.xcframework/') and member.name != prefix + 'COPYING.txt':
            continue
        member.name = member.name[len(prefix):]
        if member.name == 'COPYING.txt': member.name = 'MobileVLCKit-COPYING.txt'
        bundle.extract(member, root/'Native', filter='data')
(sdk/'sdk.json').write_text(json.dumps({'version':'3.7.5','url':url,'sha256':expected,'source':'https://github.com/videolan/vlckit/tree/3.7.5'},indent=2)+'\n')
print(output)
