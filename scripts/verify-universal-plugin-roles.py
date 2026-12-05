#!/usr/bin/env python3
"""Extend the existing four roles with public independent-plugin sources.

All rollback execution is against a disposable source copy, never an installed
plugin/data directory. Preserve the older role modes and cumulative source patch.
"""
import base64
import difflib
import hashlib
import io
import json
import os
from pathlib import Path
import subprocess
import tarfile
import tempfile

ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / "work/nas-integration"
REV = OUT / "revisions/plugin-four-in-one"
ESBUILD = "/Users/xugenyin/file/mygo-music-qqmusic/node_modules/.bin/esbuild"
sha = lambda data: hashlib.sha256(data).hexdigest()


def tarbytes(files):
    stream = io.BytesIO()
    with tarfile.open(fileobj=stream, mode="w:gz") as archive:
        for name, data in sorted(files.items()):
            item = tarfile.TarInfo(name)
            item.size, item.mode = len(data), 0o644
            archive.addfile(item, io.BytesIO(data))
    return stream.getvalue()


def readtar(path):
    with (tarfile.open(fileobj=path) if hasattr(path, "read") else tarfile.open(path)) as archive:
        return {item.name: archive.extractfile(item).read() for item in archive if item.isfile()}


def command(args, label, cwd, expected=0):
    result = subprocess.run(list(map(str, args)), cwd=cwd, capture_output=True, text=True)
    record = dict(command=list(map(str, args)), cwd=str(cwd), stdout=result.stdout,
                  stderr=result.stderr, exitStatus=result.returncode)
    with (OUT / "VERIFICATION.txt").open("a") as ledger:
        ledger.write("\n" + label + "\n" + json.dumps(record, ensure_ascii=False, indent=2) + "\n")
    print(label, result.returncode, flush=True)
    assert result.returncode == expected, record
    return record


roles = ["MODIFIED_FILE.tar.gz", "DIFF_FILE.patch", "VERIFICATION.txt", "ROLLBACK.sh"]
before = REV / "roles-before-universal.tar.gz"
live_payload = readtar(OUT / "MODIFIED_FILE.tar.gz")
if before.exists() and not any(name.startswith("external-maintained-plugins/") for name in live_payload):
    initial = REV / "roles-before-universal-initial.tar.gz"
    if not initial.exists():
        initial.write_bytes(before.read_bytes())
    before.write_bytes(tarbytes({name: (OUT / name).read_bytes() for name in roles}))
elif not before.exists():
    before.write_bytes(tarbytes({name: (OUT / name).read_bytes() for name in roles}))
original_roles = readtar(before)
payload = readtar(io.BytesIO(original_roles["MODIFIED_FILE.tar.gz"]))
baseline, modified, reports = {}, {}, []
index = json.loads((OUT / "plugin-four-in-one-baseline.json").read_text())
for entry in index:
    repository = Path(entry["path"])
    prefix = "external-maintained-plugins/" + repository.name + "/"
    baseline.update({prefix + name: data for name, data in readtar(entry["baselineArchive"]).items()})
    # Explicitly include only reviewed tracked public sources and our new builder.
    names = subprocess.check_output(["git", "ls-files", "-z"], cwd=repository).decode().split("\0")
    names = sorted(set(filter(None, names)) | {"scripts/package-universal.py"})
    for name in names:
        path = repository / name
        assert path.is_file() and not path.is_symlink(), path
        assert not any(part in {".git", "node_modules", "plugin-data", "DATA"} for part in path.relative_to(repository).parts)
        modified[prefix + name] = path.read_bytes()

patch = io.StringIO()
for name in sorted(set(baseline) | set(modified)):
    old, new = baseline.get(name), modified.get(name)
    if old == new:
        continue
    patch.write(f"diff --git a/{name} b/{name}\n")
    if old is None:
        patch.write("new file mode 100644\n")
    if new is None:
        patch.write("deleted file mode 100644\n")
    for line in difflib.unified_diff((old or b"").decode().splitlines(keepends=True),
                                     (new or b"").decode().splitlines(keepends=True),
                                     fromfile="a/" + name if old is not None else "/dev/null",
                                     tofile="b/" + name if new is not None else "/dev/null"):
        patch.write(line)
        if not line.endswith("\n"):
            patch.write("\n\\ No newline at end of file\n")
revision_patch = REV / "universal.patch"
revision_patch.write_text(patch.getvalue())
checks = "".join(sha(data) + " " + name + "\n" for name, data in sorted(modified.items()))
restored = "".join(sha(data) + " " + name + "\n" for name, data in sorted(baseline.items()))
remove = "\n".join(' rm -f -- "$root/' + name + '"' for name in sorted(set(modified) - set(baseline)))
encoded = base64.encodebytes(tarbytes(baseline)).decode().strip()
mode = '''if [ "$#" -eq 2 ] && [ "$1" = --universal-plugins-previous ]; then
 root=$(CDPATH='' cd -- "$2" && pwd -P)
 [ "$root" != / ] || exit 2
 hash() { if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d ' ' -f 1; else shasum -a 256 "$1" | cut -d ' ' -f 1; fi; }
 cat <<'UNIVERSAL_CURRENT' | while read -r expected relative; do
CHECKS_UNIVERSAL_CURRENT
 part=$relative
 while [ "$part" != . ]; do [ ! -L "$root/$part" ] || exit 3; part=$(dirname "$part"); done
 [ -f "$root/$relative" ] && [ "$(hash "$root/$relative")" = "$expected" ] || { echo "Changed source copy refused: $relative" >&2; exit 4; }
 done
 tmp=$(mktemp -d "${TMPDIR:-/tmp}/shanhai-plugin-rollback.XXXXXX")
 trap 'rm -f "$tmp/baseline.tar.gz"; rmdir "$tmp" 2>/dev/null || true' EXIT HUP INT TERM
 if [ "$(uname -s)" = Darwin ]; then flag=-D; else flag=-d; fi
 base64 "$flag" > "$tmp/baseline.tar.gz" <<'UNIVERSAL_PAYLOAD'
ENCODED_UNIVERSAL_PAYLOAD
 tar -xzf "$tmp/baseline.tar.gz" -C "$root"
REMOVE
 cat <<'UNIVERSAL_RESTORED' | while read -r expected relative; do
RESTORED_UNIVERSAL_RESTORED
 [ "$(hash "$root/$relative")" = "$expected" ] || exit 5
 done
 printf 'ROLLBACK: eight public plugin source baselines restored; no account DATA touched\n'
 exit 0
fi
'''.replace("CHECKS_", checks).replace("ENCODED_", encoded + "\n").replace("REMOVE", remove).replace("RESTORED_", restored)
rollback = OUT / "ROLLBACK.sh"
rollback.write_text(original_roles["ROLLBACK.sh"].decode().replace("set -eu\n", "set -eu\n" + mode, 1))
rollback.chmod(0o755)
command(["sh", "-n", rollback], "UNIVERSAL_ROLLBACK_SYNTAX", ROOT)
with tempfile.TemporaryDirectory(prefix=".universal-role-", dir=OUT) as directory:
    copy = Path(directory)
    for name, data in baseline.items():
        target = copy / name
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(data)
    args = ["python3", "scripts/package-universal.py", "--esbuild", ESBUILD]
    for entry in index:
        name = Path(entry["path"]).name
        cwd = copy / "external-maintained-plugins" / name
        reports.append(dict(repository=entry["path"], BASELINE=command(args, "BASELINE_UNIVERSAL_" + name, cwd, 2)))
    command(["patch", "-p1", "--batch", "-i", revision_patch], "APPLY_UNIVERSAL_PATCH", copy)
    assert all((copy / name).read_bytes() == data for name, data in modified.items())
    for report in reports:
        cwd = copy / "external-maintained-plugins" / Path(report["repository"]).name
        report["MODIFIED"] = command(args, "MODIFIED_UNIVERSAL_" + cwd.name, cwd)
        report["package"] = json.loads((cwd / "dist/universal-package.json").read_text())
    command([rollback, "--universal-plugins-previous", copy], "ROLLBACK_UNIVERSAL_BYTES", ROOT)
    assert all((copy / name).read_bytes() == data for name, data in baseline.items())
    assert all(not (copy / name).exists() for name in set(modified) - set(baseline))
    for report in reports:
        cwd = copy / "external-maintained-plugins" / Path(report["repository"]).name
        report["ROLLBACK"] = command(args, "ROLLBACK_UNIVERSAL_" + cwd.name, cwd, 2)
    command(["patch", "-p1", "--batch", "-i", revision_patch], "REAPPLY_UNIVERSAL_PATCH", copy)
    assert all((copy / name).read_bytes() == data for name, data in modified.items())
    for report in reports:
        cwd = copy / "external-maintained-plugins" / Path(report["repository"]).name
        report["REAPPLIED"] = command(args, "REAPPLIED_UNIVERSAL_" + cwd.name, cwd)
        assert json.loads((cwd / "dist/universal-package.json").read_text())["sha256"] == report["package"]["sha256"]
payload.update(modified)
(OUT / "MODIFIED_FILE.tar.gz").write_bytes(tarbytes(payload))
(OUT / "DIFF_FILE.patch").write_bytes(original_roles["DIFF_FILE.patch"] + patch.getvalue().encode())
report = dict(target=str(ROOT), independentRepositories=reports, restoredHashesEqualBaseline=True,
              baselineSHA256={name: sha(data) for name, data in baseline.items()},
              modifiedSHA256={name: sha(data) for name, data in modified.items()},
              scope="public source/package transaction only; offline actual VM tests recorded separately")
(OUT / "plugin-four-in-one-transaction.json").write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n")
for name in roles:
    path = OUT / name
    data = path.read_bytes()
    print(json.dumps(dict(role=name, path=str(path), bytes=len(data), sha256=sha(data))))
