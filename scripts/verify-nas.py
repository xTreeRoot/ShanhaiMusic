#!/usr/bin/env python3
"""Record literal commands and verify an additive source transaction without touching old files."""
import argparse
import base64
import io
import difflib
import hashlib
import json
import os
from pathlib import Path
import shlex
import shutil
import subprocess
import tarfile
import tempfile

ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / 'work/nas-integration'
OWNED = ['cmd/shanhai-nas', 'internal/nas', 'nas']
SCRIPTS = ['scripts/build-nas.sh', 'scripts/verify-nas.py', 'scripts/test-nas-browser.mjs', 'scripts/test-nas-host.py', 'scripts/make-nas-fixtures.py', 'scripts/test-nas-plugins.mjs', 'scripts/test-nas-remote.mjs', 'scripts/test-nas-player.mjs']


def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def run(command, cwd=ROOT, environment=None, label='COMMAND'):
    result = subprocess.run(command, cwd=cwd, env={**os.environ, **(environment or {})}, capture_output=True, text=True)
    with (OUT / 'VERIFICATION.txt').open('a') as log:
        log.write(f'\n{label}={shlex.join(map(str, command))}\nCWD={cwd}\nSTDOUT_BEGIN\n{result.stdout}STDOUT_END\nSTDERR_BEGIN\n{result.stderr}STDERR_END\nEXIT_STATUS={result.returncode}\n')
    print(label, result.returncode, result.stdout[-2500:], result.stderr[-1000:])
    return result


def transaction():
    baseline = json.loads((OUT / 'source-baseline.json').read_text())
    changed = [name for name, sha in baseline['sha256'].items() if not (ROOT / name).is_file() or digest(ROOT / name) != sha]
    if changed:
        raise RuntimeError(f'Original files changed; no rollback deletion permitted: {changed}')
    files = sorted([p.relative_to(ROOT).as_posix() for folder in OWNED for p in (ROOT / folder).rglob('*') if p.is_file()] + SCRIPTS)
    patch = OUT / 'DIFF_FILE.patch'
    with patch.open('w') as stream:
        for name in files:
            mode = '100755' if os.access(ROOT / name, os.X_OK) else '100644'
            stream.write(f'diff --git a/{name} b/{name}\nnew file mode {mode}\n')
            stream.writelines(difflib.unified_diff([], (ROOT / name).read_text().splitlines(keepends=True), fromfile='/dev/null', tofile=f'b/{name}'))
    pristine = baseline['sha256']['go.mod']
    additions = ''.join(f'{digest(ROOT / name)} {name}\n' for name in files)
    rollback = OUT / 'ROLLBACK.sh'
    rollback.write_text('''#!/bin/sh
# Restores this additive NAS change on an explicitly supplied target COPY.
# Original tracked bytes were never changed. User data is never part of this list.
set -eu
[ "$#" -eq 1 ] || { echo 'Usage: ROLLBACK.sh TARGET_COPY' >&2; exit 2; }
root=$(CDPATH='' cd -- "$1" && pwd -P)
[ "$root" != / ] || exit 2
hash() { if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d ' ' -f 1; else shasum -a 256 "$1" | cut -d ' ' -f 1; fi; }
[ -f "$root/go.mod" ] && [ "$(hash "$root/go.mod")" = 'BASELINE_HASH' ] || { echo 'Baseline go.mod mismatch; nothing changed' >&2; exit 3; }
records() {
cat <<'ADDITIONS'
ADDITION_RECORDSADDITIONS
}
# Preflight every owned path before deleting any path.
records | while read -r expected relative; do
 parent=$(dirname "$relative")
 while [ "$parent" != . ]; do [ ! -L "$root/$parent" ] || { echo 'Symlink parent refused' >&2; exit 4; }; parent=$(dirname "$parent"); done
 if [ -e "$root/$relative" ] || [ -L "$root/$relative" ]; then
  [ -f "$root/$relative" ] && [ ! -L "$root/$relative" ] && [ "$(hash "$root/$relative")" = "$expected" ] || { echo "Changed owned file refused: $relative" >&2; exit 4; }
 fi
done
records | while read -r expected relative; do
 rm -f -- "$root/$relative"
 parent=$(dirname "$relative")
 while [ "$parent" != . ]; do rmdir "$root/$parent" 2>/dev/null || break; parent=$(dirname "$parent"); done
done
printf 'ROLLBACK: pristine tracked bytes preserved; owned NAS additions removed; user data untouched\\n'
'''.replace('BASELINE_HASH', pristine).replace('ADDITION_RECORDS', additions))
    rollback.chmod(0o755)
    # Extend the same rollback role with the accepted 0.1.2 baseline. This is
    # a file-only verification copy, never another Git checkout or build tree.
    previous_base = '2bb9525ecff83befb33ddfb2f7b7b9c24e57aa85'
    previous_files = {}
    changed_files = []
    for name in files:
        result = subprocess.run(['git', 'show', previous_base + ':' + name], cwd=ROOT, capture_output=True)
        previous = result.stdout if result.returncode == 0 else None
        if previous != (ROOT / name).read_bytes():
            changed_files.append(name)
            if previous is not None:
                previous_files[name] = previous
    payload = io.BytesIO()
    with tarfile.open(fileobj=payload, mode='w:gz') as archive:
        for name, data in previous_files.items():
            info = tarfile.TarInfo(name)
            info.size = len(data)
            info.mode = 0o755 if name.startswith('scripts/') else 0o644
            archive.addfile(info, io.BytesIO(data))
    records = ''.join(f'{digest(ROOT / name)} {name}\n' for name in changed_files)
    restore_records = ''.join(f'{hashlib.sha256(data).hexdigest()} {name}\n' for name, data in previous_files.items())
    added = sorted(set(changed_files) - set(previous_files))
    previous_mode = r'''if [ "$#" -eq 2 ] && [ "$1" = --previous ]; then
 root=$(CDPATH='' cd -- "$2" && pwd -P)
 [ "$root" != / ] || exit 2
 hash() { if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d ' ' -f 1; else shasum -a 256 "$1" | cut -d ' ' -f 1; fi; }
 [ "$(hash "$root/go.mod")" = 'BASELINE_HASH' ] || exit 3
 records() { cat <<'MODIFIED_HASHES'
CURRENT_RECORDSMODIFIED_HASHES
 }
 records | while read -r expected relative; do
  parent=$relative
  while [ "$parent" != . ]; do [ ! -L "$root/$parent" ] || exit 4; parent=$(dirname "$parent"); done
  [ -f "$root/$relative" ] && [ "$(hash "$root/$relative")" = "$expected" ] || { echo "Changed copy refused: $relative" >&2; exit 4; }
 done
 tmp=$(mktemp -d "${TMPDIR:-/tmp}/shanhai-rollback.XXXXXX")
 trap 'rm -f "$tmp/baseline.tar.gz"; rmdir "$tmp" 2>/dev/null || true' EXIT HUP INT TERM
 if [ "$(uname -s)" = Darwin ]; then decode='-D'; else decode='-d'; fi
 base64 "$decode" > "$tmp/baseline.tar.gz" <<'BASELINE_PAYLOAD'
ENCODED_PAYLOAD
BASELINE_PAYLOAD
 tar -xzf "$tmp/baseline.tar.gz" -C "$root"
REMOVE_ADDITIONS
 cat <<'RESTORED_HASHES' | while read -r expected relative; do
RESTORE_RECORDSRESTORED_HASHES
  [ "$(hash "$root/$relative")" = "$expected" ] || exit 5
 done
 printf 'ROLLBACK: accepted 0.1.2 source bytes restored; user DATA untouched\n'
 exit 0
fi
'''
    previous_mode = previous_mode.replace('BASELINE_HASH', pristine).replace('CURRENT_RECORDS', records).replace('ENCODED_PAYLOAD', base64.encodebytes(payload.getvalue()).decode().strip()).replace('REMOVE_ADDITIONS', '\n'.join(' rm -f -- "$root/' + name + '"' for name in added)).replace('RESTORE_RECORDS', restore_records)
    rollback.write_text(rollback.read_text().replace('set -eu\n', 'set -eu\n' + previous_mode, 1))
    with tempfile.TemporaryDirectory(prefix='.rollback-check-', dir=OUT) as tmp:
        copy = Path(tmp)
        for name, data in previous_files.items():
            path = copy / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(data)
        shutil.copyfile(ROOT / 'go.mod', copy / 'go.mod')
        node = os.environ.get('NAS_NODE', '/Users/xugenyin/.cache/codex-runtimes/codex-primary-runtime/dependencies/node/bin/node')
        if not Path(node).is_file():
            node = 'node'
        probe = [node, '--experimental-vm-modules', str(ROOT / 'scripts/test-nas-plugins.mjs'), '--probe']
        environment = {'NAS_SOURCE_ROOT': str(copy)}
        player_probe = [node, '--experimental-vm-modules', str(ROOT / 'scripts/test-nas-player.mjs'), '--probe']
        assert run(probe, copy, environment, 'BASELINE_0.1.2').stdout == 'COMMUNITY_SEARCH_PAGING=missing\n'
        assert run(player_probe, copy, environment, 'BASELINE_REMOTE').stdout == 'REMOTE_FROM=0\n'
        for name in changed_files:
            path = copy / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes((ROOT / name).read_bytes())
        assert run(probe, copy, environment, 'MODIFIED_CURRENT').stdout == 'COMMUNITY_SEARCH_PAGING=available\n'
        assert run(player_probe, copy, environment, 'MODIFIED_REMOTE').stdout == 'REMOTE_FROM=2\n'
        assert run([str(rollback), '--previous', str(copy)], copy, label='ROLLBACK_CURRENT_TO_0.1.2').returncode == 0
        assert run(probe, copy, environment, 'RESTORED_0.1.2').stdout == 'COMMUNITY_SEARCH_PAGING=missing\n'
        assert run(player_probe, copy, environment, 'ROLLBACK_REMOTE').stdout == 'REMOTE_FROM=0\n'
        for name, data in previous_files.items():
            assert (copy / name).read_bytes() == data, name
        for name in added:
            assert not (copy / name).exists(), name
        # Reapply only into the verification copy. Real working source stays modified.
        for name in changed_files:
            (copy / name).write_bytes((ROOT / name).read_bytes())
        assert run(probe, copy, environment, 'REAPPLIED_CURRENT').stdout == 'COMMUNITY_SEARCH_PAGING=available\n'
        assert run(player_probe, copy, environment, 'REAPPLIED_REMOTE').stdout == 'REMOTE_FROM=2\n'
    # This is a small validation COPY, not another Git checkout/worktree or build tree.
    with tempfile.TemporaryDirectory(prefix='.rollback-check-', dir=OUT) as tmp:
        copy = Path(tmp)
        for name in ['go.mod', 'go.sum']:
            shutil.copyfile(ROOT / name, copy / name)
        before = {name: digest(copy / name) for name in ['go.mod', 'go.sum']}
        env = {'CGO_ENABLED': '0', 'GIT_CEILING_DIRECTORIES': str(copy.parent)}
        probe = ['go', 'list', './cmd/shanhai-nas']
        assert run(probe, copy, env, 'BASELINE').returncode == 1
        assert run(['git', 'apply', str(patch)], copy, env, 'APPLY_DIFF').returncode == 0
        for name in files:
            assert digest(copy / name) == digest(ROOT / name), name
        assert run(probe, copy, env, 'MODIFIED').returncode == 0
        assert run([str(rollback), str(copy)], copy, env, 'ROLLBACK_EXECUTION').returncode == 0
        assert run(probe, copy, env, 'ROLLBACK').returncode == 1
        assert {name: digest(copy / name) for name in before} == before
        remaining = sorted(p.relative_to(copy).as_posix() for p in copy.rglob('*') if p.is_file())
        assert remaining == ['go.mod', 'go.sum'], remaining
        # Reapply GOAL after rollback and rebuild the exact changed-copy artifact.
        assert run(['git', 'apply', str(patch)], copy, env, 'REAPPLY_GOAL').returncode == 0
        artifact = OUT / 'MODIFIED_FILE.tar.gz'
        with tarfile.open(artifact, 'w:gz') as archive:
            for name in files:
                archive.add(copy / name, arcname=name, recursive=False)
    roles = [OUT / 'MODIFIED_FILE.tar.gz', patch, OUT / 'VERIFICATION.txt', rollback]
    with tarfile.open(roles[0]) as archive:
        assert archive.getnames() == files
        for name in files:
            assert hashlib.sha256(archive.extractfile(name).read()).hexdigest() == digest(ROOT / name)
    for role in roles:
        with role.open('rb') as stream:
            assert stream.read()
    result = {'target': str(ROOT), 'base': baseline['base'], 'originalTrackedFiles': len(baseline['sha256']), 'originalTrackedFilesUnchanged': True, 'roles': [{'path': str(p), 'sha256': digest(p), 'bytes': p.stat().st_size} for p in roles], 'addedFiles': {name: digest(ROOT / name) for name in files}, 'behaviors': {'BASELINE': 'go list ./cmd/shanhai-nas -> directory not found, exit 1', 'MODIFIED': 'go list ./cmd/shanhai-nas -> mygo-music/cmd/shanhai-nas, exit 0', 'ROLLBACK': 'same probe -> directory not found, exit 1; pristine hashes restored; GOAL reapplied'}}
    (OUT / 'transaction.json').write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n')
    print(json.dumps(result, ensure_ascii=False, indent=2))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--transaction', action='store_true')
    parser.add_argument('command', nargs=argparse.REMAINDER)
    args = parser.parse_args()
    OUT.mkdir(parents=True, exist_ok=True)
    if args.transaction:
        transaction()
    elif args.command:
        command = args.command[1:] if args.command[0] == '--' else args.command
        raise SystemExit(run(command).returncode)
    else:
        parser.print_help()
