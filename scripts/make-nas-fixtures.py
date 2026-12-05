#!/usr/bin/env python3
"""Generate authored CC0 audio and an external contract-test plugin, never bundled in the app."""
import hashlib
import json
import math
from pathlib import Path
import struct
import wave
import zipfile

root = Path(__file__).resolve().parents[1] / 'work/nas-integration/fixtures'
root.mkdir(parents=True, exist_ok=True)
media = root / 'Original-CC0-Test.wav'
with wave.open(str(media), 'wb') as output:
    output.setnchannels(1)
    output.setsampwidth(2)
    output.setframerate(22050)
    output.writeframes(b''.join(struct.pack('<h', int(3500 * math.sin(2 * math.pi * (220 + 110 * (i // 22050 % 4)) * i / 22050))) for i in range(24 * 22050)))
license_text = 'Original synthesized 24-second four-tone audio created for regression. No third-party recordings. Dedicated to the public domain under CC0 1.0.\n'
(root / 'LICENSE.txt').write_text(license_text + 'SHA256=' + hashlib.sha256(media.read_bytes()).hexdigest() + '\n')
manifest = {'id': 'nas-web-fixture', 'name': 'Contract fixture (test only)', 'version': '1.0.0', 'main': 'index.js', 'permissions': {'network': []}, 'settings': [{'key': 'greeting', 'label': 'Greeting'}]}
script = '''
const track = {id: 'owned', name: 'Original CC0 contract audio', artists: [{id:'author',name:'Test author'}], album: {id:'test-album',name:'CC0 contract'}, duration:24000};
export function home() { return {title: host.setting('greeting') || 'Contract fixture', sections:[{title:'Authored CC0 test audio',tracks:[track]}]}; }
export function search({offset}) {return {tracks:[track],more:offset===0,nextOffset:offset===0?17:0};}
export function stream(){return {url:'file://'+host.dir+'/owned.wav',type:'wav'};}
export function account(){return host.storage.get('active') ? host.storage.get('account') : null;}
export function signIn(){host.signInPrompt({qr:'shanhai-contract-test-only',text:'Local contract fixture, not a platform login'});host.storage.set('account',{id:'contract-owner',name:'Fixture account'});host.storage.set('active',true);return account();}
export function signOut(){host.storage.set('active',false);}
export function lyrics(){return {lrc:'[00:00.00]Original CC0 audio\\n[00:12.00]Seek and persistence test'};}
'''
with zipfile.ZipFile(root / 'nas-web-fixture.zip', 'w', zipfile.ZIP_DEFLATED) as archive:
    archive.writestr('plugin.json', json.dumps(manifest))
    archive.writestr('index.js', script)
    archive.writestr('LICENSE', license_text)
    archive.write(media, 'owned.wav')
print('Authored test media:', media, media.stat().st_size)
print('External test-only plugin:', root / 'nas-web-fixture.zip')
