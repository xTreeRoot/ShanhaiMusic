#!/usr/bin/env python3
"""Cross-check the real installed app through its actual NAS host; auth may be fixture-only."""
import hashlib
import json
import os
from pathlib import Path
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / 'work/nas-integration'
HOST = os.environ.get('NAS_HOST', 'http://127.0.0.1:18791').rstrip('/')
CREDS = json.loads(Path(os.environ['NAS_FIXTURE_CREDENTIALS']).read_text())
records = []


def send(route, payload=None, user='admin', method='POST', extra=None, raw=False):
    headers = {'Authorization': CREDS[user], **(extra or {})}
    data = payload
    if payload is not None and not isinstance(payload, bytes):
        headers['Content-Type'] = 'application/json'
        data = json.dumps(payload).encode()
    request = urllib.request.Request(HOST + route, data=data if method != 'GET' else None, headers=headers, method=method)
    try:
        with urllib.request.urlopen(request, timeout=45) as response:
            body = response.read()
            return response.status, body if raw else json.loads(body), dict(response.headers)
    except urllib.error.HTTPError as error:
        return error.code, error.read(), dict(error.headers)


def launch(user='admin'):
    status, body, _ = send('/nas-apps/v1/apps/shanhai/session', b'', user)
    assert status == 200, (status, body)
    return body['url']


def app(base, route, payload=None, method='POST', raw=False):
    return send(base + route, payload, method=method, extra={'Origin': 'null', 'X-Shanhai-Request': '1'}, raw=raw)


def expect(name, status, expected, result=None):
    assert status == expected, (name, status, expected, result)
    records.append({'name': name, 'status': status, 'result': result})


try:
    base = launch()
    status, boot, _ = app(base, 'api/bootstrap', method='GET')
    expect('actual installed app bootstrap', status, 200, {'id': boot['id'], 'version': boot['version']})
    # Real external ZIP installed through the same permission confirmation as the browser.
    content = (OUT / 'fixtures/nas-web-fixture.zip').read_bytes()
    boundary = 'ShanhaiNASContractBoundary'
    body = (f'--{boundary}\r\nContent-Disposition: form-data; name="file"; filename="fixture.zip"\r\nContent-Type: application/zip\r\n\r\n'.encode() + content + f'\r\n--{boundary}--\r\n'.encode())
    status, pending, _ = send(base + 'api/plugins/upload', body, extra={'Origin': 'null', 'X-Shanhai-Request': '1', 'Content-Type': 'multipart/form-data; boundary=' + boundary})
    expect('actual ZIP parsed by desktop plugin installer', status, 200, {'id': pending['manifest']['id'], 'supported': pending['supported']})
    status, result, _ = app(base, 'api/plugins', {'operation': 'install', 'ticket': pending['ticket'], 'permissionsSHA256': pending['permissionsSHA256']})
    expect('exact permission digest confirmed installation', status, 200)
    status, result, _ = app(base, 'api/source', {'source': 'nas-web-fixture', 'method': 'setSetting', 'key': 'greeting', 'value': 'Installed package restart test'})
    expect('real plugin setting written', status, 200)
    status, _, _ = app(base, 'api/signin', {'source': 'nas-web-fixture'})
    expect('test-only plugin account sign-in started', status, 200)
    for _ in range(50):
        status, account, _ = app(base, 'api/source', {'source': 'nas-web-fixture', 'method': 'account'})
        if status == 200 and account and account.get('id') == 'contract-owner':
            break
        time.sleep(.1)
    assert account and account['id'] == 'contract-owner'
    records.append({'name': 'real JS host.storage account', 'result': 'fixture account only, not a real platform login'})
    status, result, _ = app(base, 'api/play', {'source': 'nas-web-fixture', 'id': 'owned', 'quality': 'high'})
    expect('plugin resolves opaque media handle, not file URL', status, 200)
    media = urllib.parse.urljoin(base, result['url'])
    status, audio, headers = send(media, method='GET', raw=True, extra={'Origin': 'null', 'Range': 'bytes=4096-8191'})
    assert audio == (OUT / 'fixtures/Original-CC0-Test.wav').read_bytes()[4096:8192]
    expect('actual installed plugin WAV Range exact bytes', status, 206, headers.get('Content-Range'))
    old_base = base
    status, _, _ = send('/nas-apps/v1/apps/shanhai/disable', b'')
    expect('real host stops package', status, 200)
    status, _, _ = app(old_base, 'api/bootstrap', method='GET')
    expect('disabled old scoped grant denied', status, 401)
    status, _, _ = send('/nas-apps/v1/apps/shanhai/enable', b'')
    expect('real host restarts same package and same data', status, 200)
    base = launch()
    status, account, _ = app(base, 'api/source', {'source': 'nas-web-fixture', 'method': 'account'})
    expect('plugin account survives actual process restart', status, 200)
    assert account and account['id'] == 'contract-owner'
    status, setting, _ = app(base, 'api/source', {'source': 'nas-web-fixture', 'method': 'setting', 'key': 'greeting'})
    expect('plugin setting survives actual process restart', status, 200)
    assert setting == 'Installed package restart test'
    status, state, _ = app(base, 'api/state', method='GET')
    expect('app state survives actual process restart', status, 200, {'favorites': len(state['favorites']), 'fusion': len(state['fusion']['playlists']), 'queue': len(state['queue']), 'position': state['position']})
    bob = launch('bob')
    status, _, _ = app(bob, 'api/source', {'source': 'nas-web-fixture', 'method': 'account'})
    expect('other user cannot access plugin account or code', status, 404)
    # Read-only package integrity evidence after the actual native process ran.
    status, installed, _ = send('/nas-apps/v1/apps', method='GET')
    expect('host still reports installed package hash', status, 200, installed)
    report = {'status': 'passed', 'host': HOST, 'authentication': 'explicit test credential file; do not claim production login', 'checks': records}
except Exception as error:
    report = {'status': 'failed', 'host': HOST, 'error': str(error).replace(locals().get('base', ''), '[scoped launch]') if locals().get('base') else str(error), 'checks': records}
    raise
finally:
    target = OUT / ('host-contract-' + urllib.parse.urlsplit(HOST).port.__str__() + '.json')
    target.write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n')
    print(json.dumps(report, ensure_ascii=False, indent=2))
