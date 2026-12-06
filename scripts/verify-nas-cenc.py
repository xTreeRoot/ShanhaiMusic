#!/usr/bin/env python3
"""Extend the original four roles with CENC, --song-menu, --queue, --play-order, --resume-pages, --browse-pages, --radio, --session, --pdf-reader, --epub-reader, --heif-preview or --attachment-save; native binary patches.

Every rollback is executed on a disposable source copy. Installed accounts,
production and the live NAS instance are never read or written by this script.
"""
import base64
import hashlib
import io
import json
import os
from pathlib import Path
import subprocess
import sys
import tarfile
import tempfile

ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / "work/nas-integration"
REV = OUT / "revisions/cenc-0.1.12"
BASE = "31a9a40367901b7dd3de0fff517da201e8645897"
ORIGINAL = "262daac8939acca8b550494e28e83eea5fdb65af"
ROLES = ["MODIFIED_FILE.tar.gz", "DIFF_FILE.patch", "VERIFICATION.txt", "ROLLBACK.sh"]
INPUTS = ["internal/music/music.go", "internal/nas/backups.go", "internal/nas/media.go",
          "internal/nas/plugins.go", "internal/nas/server.go", "internal/nas/signin.go",
          "internal/nas/source.go", "internal/nas/state.go", "internal/plugin/host.go",
          "internal/plugin/plugin.go", "internal/plugin/source.go", "internal/plugin/cenc.go",
          "internal/plugin/cenc_test.go", "internal/nas/cenc.go", "internal/nas/cenc_test.go",
          "internal/nas/cenc_policy_probe_test.go", "plugins/README.md", "nas/app.json",
          "scripts/verify-nas-cenc.py"]
INPUTS += [p.relative_to(ROOT).as_posix() for p in sorted((ROOT / "internal/cenc").rglob("*")) if p.is_file()]
ATTACHMENT = "--attachment-save" in sys.argv
HEIF = "--heif-preview" in sys.argv
EPUB = "--epub-reader" in sys.argv
PDF = "--pdf-reader" in sys.argv
SELECTION = "--source-selection" in sys.argv
FILES = "--resource-files" in sys.argv or SELECTION or PDF or EPUB or HEIF or ATTACHMENT
RESOURCES = "--resources" in sys.argv or FILES
SESSION = "--session" in sys.argv
RADIO = "--radio" in sys.argv
BROWSE = "--browse-pages" in sys.argv
RESUME = "--resume-pages" in sys.argv
ORDER = "--play-order" in sys.argv
QUEUE = "--queue" in sys.argv
MENU = "--song-menu" in sys.argv
if MENU:
    BASE = "323740ce6e34ca9bb9036a542d24719a5ac8799f"
    REV = OUT / "revisions/song-menu-0.1.13"
    INPUTS = ["internal/nas/web/views.mjs", "internal/nas/web/api.mjs", "internal/nas/web/style.css",
              "internal/nas/server.go", "nas/app.json", "nas/README.md",
              "internal/nas/song_menu_browser_test.go", "scripts/test-nas-now.mjs",
              "scripts/test-nas-song-menu.mjs", "scripts/test-nas-clipboard.mjs", "scripts/verify-nas-cenc.py"]
if QUEUE:
    BASE = "cf756967f4af3a30b65dc8e1a8962b339a258a53"
    REV = OUT / "revisions/queue-0.1.13"
    INPUTS = ["internal/nas/web/player.mjs", "internal/nas/web/views.mjs", "internal/nas/web/main.mjs",
              "internal/nas/web/index.html", "internal/nas/web/style.css", "internal/nas/web/catalog-pages.mjs",
              "internal/nas/web/media-engine.mjs", "internal/nas/web/remote.mjs", "internal/nas/queue_browser_test.go",
              "scripts/test-nas-queue.mjs", "scripts/test-nas-catalog-pages.mjs", "scripts/test-nas-queue-pages-view.mjs",
              "scripts/test-nas-now.mjs", "scripts/test-nas-song-menu.mjs", "scripts/verify-nas-cenc.py"]
if ORDER:
    BASE = "e4db6a7fe87559850a99ba54d1186d567101a209"
    REV = OUT / "revisions/play-order-0.1.13"
    INPUTS = ["internal/nas/web/player.mjs", "internal/nas/web/play-order.mjs", "internal/nas/web/views.mjs",
              "internal/nas/web/index.html", "internal/nas/web/style.css", "internal/nas/web/media-engine.mjs",
              "internal/nas/web/remote.mjs", "internal/nas/state.go", "internal/nas/api.go", "internal/nas/backups.go",
              "internal/nas/play_order_test.go", "internal/nas/queue_browser_test.go",
              "scripts/test-nas-play-order.mjs", "scripts/verify-nas-cenc.py"]
if RESUME:
    BASE = "1953d27f50857b9b094e81faebf0e49a32d0bc5a"
    REV = OUT / "revisions/resume-pages-0.1.13"
    INPUTS = ["internal/nas/web/player.mjs", "internal/nas/web/play-order.mjs", "internal/nas/web/catalog-pages.mjs",
              "internal/nas/web/views.mjs", "internal/nas/web/main.mjs", "internal/nas/web/media-engine.mjs", "internal/nas/web/remote.mjs",
              "internal/nas/state.go", "internal/nas/api.go", "internal/nas/source.go", "internal/nas/catalog.go", "internal/nas/catalog_test.go",
              "internal/nas/plugins.go", "internal/nas/signin.go", "internal/nas/nodes.go", "internal/nas/backups.go", "internal/nas/queue_browser_test.go",
              "scripts/test-nas-resume-pages.mjs", "scripts/test-nas-shell.mjs", "internal/nas/web/api.mjs", "internal/nas/web/navigation.mjs", "scripts/verify-nas-cenc.py"]
if BROWSE:
    BASE = "d7ce70c043f4eb9c4b98c0260c4dfbb2d266f3d6"
    REV = OUT / "revisions/browse-pages-0.1.13"
    INPUTS = ["internal/nas/catalog.go", "internal/nas/source.go", "internal/nas/catalog_test.go", "internal/nas/browse_test.go", "internal/nas/queue_browser_test.go",
              "internal/nas/web/browse-pages.mjs", "internal/nas/web/catalog-pages.mjs", "internal/nas/web/views.mjs", "internal/nas/web/player.mjs",
              "internal/nas/web/play-order.mjs", "internal/nas/web/media-engine.mjs", "internal/nas/web/remote.mjs",
              "scripts/test-nas-browse-pages.mjs", "scripts/test-nas-browse-queue.mjs", "scripts/test-nas-browse-views.mjs",
              "scripts/test-nas-now.mjs", "scripts/test-nas-song-menu.mjs", "scripts/verify-nas-cenc.py"]
if RADIO:
    BASE = "ca5436f78b4bb0adff63dc16f65d8147cd8bd9f4"
    REV = OUT / "revisions/radio-0.1.13"
    INPUTS = ["internal/nas/catalog.go", "internal/nas/source.go", "internal/nas/catalog_test.go", "internal/nas/radio_test.go", "internal/nas/queue_browser_test.go",
              "internal/nas/web/radio.mjs", "internal/nas/web/catalog-pages.mjs", "internal/nas/web/player.mjs", "internal/nas/web/main.mjs", "internal/nas/web/views.mjs", "internal/nas/web/style.css",
              "internal/nas/web/browse-pages.mjs", "internal/nas/web/play-order.mjs", "internal/nas/web/media-engine.mjs", "internal/nas/web/remote.mjs",
              "scripts/test-nas-radio.mjs", "scripts/test-nas-browse-views.mjs", "scripts/test-nas-now.mjs", "scripts/verify-nas-cenc.py"]
if SESSION:
    BASE = "da9d72116177aed59825aac5339002779609c96c"
    REV = OUT / "revisions/session-0.1.13"
    INPUTS = ["internal/nas/session.go", "internal/nas/session_test.go", "internal/nas/api.go", "internal/nas/state.go", "internal/nas/backups.go", "internal/nas/queue_browser_test.go",
              "internal/nas/web/session.mjs", "internal/nas/web/player.mjs", "internal/nas/web/api.mjs", "internal/nas/web/catalog-pages.mjs", "internal/nas/web/radio.mjs", "internal/nas/web/browse-pages.mjs",
              "internal/nas/web/play-order.mjs", "internal/nas/web/media-engine.mjs", "internal/nas/web/remote.mjs",
              "scripts/test-nas-session-flush.mjs", "scripts/test-nas-session-writer.mjs", "scripts/verify-nas-cenc.py"]
if RESOURCES:
    BASE = "cd532bed609cf3630c873c740cea740898fd929f"
    REV = OUT / "revisions/resources-0.1.14"
    INPUTS = [p.relative_to(ROOT).as_posix() for p in sorted((ROOT / "internal/nas/web").rglob("*")) if p.is_file()]
    INPUTS += ["internal/nas/media.go", "internal/nas/server.go", "internal/nas/resources_test.go", "internal/nas/queue_browser_test.go", "nas/app.json", "scripts/test-nas-resources.mjs", "scripts/test-nas-session-flush.mjs", "scripts/test-nas-now.mjs", "scripts/test-nas-song-menu.mjs", "scripts/verify-nas-cenc.py"]
if FILES:
    BASE = "607fcc9be739efc07d9d1f832ccc59eeac519ec7"
    REV = OUT / "revisions/resource-files-0.1.15"
    INPUTS += ["internal/nas/api.go", "internal/nas/resource_file.go", "internal/nas/resource_file_test.go", "scripts/test-nas-resource-file.mjs", "scripts/test-nas-browse-views.mjs", "scripts/test-nas-queue-pages-view.mjs", "nas/README.md"]
if SELECTION:
    BASE = "709312dc1f8bd894bced9fb4c48c4d2c760b2cfa"
    REV = OUT / "revisions/source-selection-0.1.15"
    INPUTS += ["internal/nas/source_selection_test.go", "scripts/test-nas-source-selection.mjs"]
if PDF:
    BASE = "fd0c0cb23e69432fd377342faba31daf71121ea7"
    REV = OUT / "revisions/pdf-reader-0.1.15"
    INPUTS += ["scripts/test-nas-pdf-reader.mjs", "scripts/test-nas-modal-lifetime.mjs"]
    INPUTS += ["internal/nas/testdata/"+name for name in ["resource-two-pages.pdf", "resource-encrypted.pdf", "resource-scripted.pdf"]]
if EPUB:
    BASE = "3ff64795a36b429dadf7abcc203c613116f94b63"
    REV = OUT / "revisions/epub-reader-0.1.15"
    INPUTS += ["internal/nas/epub.go", "internal/nas/epub_markup.go", "internal/nas/epub_test.go", "scripts/test-nas-epub-reader.mjs"]
    INPUTS += [p.relative_to(ROOT).as_posix() for p in sorted((ROOT / "internal/nas/testdata").glob("resource-epub*.epub"))]
if HEIF:
    BASE = "151de2ea5bd6e194978c1a9456b639862aa0a09a"
    REV = OUT / "revisions/heif-preview-0.1.15"
    INPUTS += ["cmd/shanhai-nas/main.go", "internal/nas/server.go", "internal/nas/image_preview.go", "internal/nas/image_worker_darwin.go", "internal/nas/image_worker_other.go", "internal/nas/image_preview_test.go"]
    INPUTS += [p.relative_to(ROOT).as_posix() for p in sorted((ROOT / "internal/nas/testdata").glob("resource-photo*.heic"))]
if ATTACHMENT:
    BASE = "11608a1bd259310480ab54e553f993b0168832e7"
    REV = OUT / "revisions/attachment-save-0.1.15"
    INPUTS += ["internal/nas/attachment_save_test.go", "internal/nas/attachment_browser_test.go", "scripts/test-nas-attachment-save.mjs", "work/nas-integration/app-attachment-download-contract-v1.json"]
BEFORE = "ATTACHMENT_DOWNLOAD_HTTP=404" if ATTACHMENT else "HEIF_PREVIEW=false" if HEIF else "EPUB_READER=false" if EPUB else "PDF_READER=false" if PDF else "RESTORED_SOURCE=local" if SELECTION else "RESOURCE_FILE_OPEN=false" if FILES else "RESOURCE_FOLDER_EDITOR=false" if RESOURCES else "HIDDEN_SAVED_POSITION=7" if SESSION else "RESTORED_RADIO_QUEUE_LENGTH=3" if RADIO else "RESTORED_BROWSE_QUEUE_LENGTH=3" if BROWSE else "RESTORED_QUEUE_LENGTH=3" if RESUME else "SHUFFLE_UNIQUE_FIRST_CYCLE=3" if ORDER else "REMOVED_PENDING_MEDIA_REAPPEARS=true" if QUEUE else "MENU_COPY_COUNT=0 UNDECLARED_COMMENTS=true" if MENU else "CENC_POLICY=false"
AFTER = "ATTACHMENT_DOWNLOAD_HTTP=200" if ATTACHMENT else "HEIF_PREVIEW=true" if HEIF else "EPUB_READER=true" if EPUB else "PDF_READER=true" if PDF else "RESTORED_SOURCE=owned" if SELECTION else "RESOURCE_FILE_OPEN=true" if FILES else "RESOURCE_FOLDER_EDITOR=true" if RESOURCES else "HIDDEN_SAVED_POSITION=13" if SESSION else "RESTORED_RADIO_QUEUE_LENGTH=4" if RADIO else "RESTORED_BROWSE_QUEUE_LENGTH=4" if BROWSE else "RESTORED_QUEUE_LENGTH=4" if RESUME else "SHUFFLE_UNIQUE_FIRST_CYCLE=4" if ORDER else "REMOVED_PENDING_MEDIA_REAPPEARS=false" if QUEUE else "MENU_COPY_COUNT=3 UNDECLARED_COMMENTS=false" if MENU else "CENC_POLICY=true"
PATCH_NAME = "attachment-save.patch" if ATTACHMENT else "heif-preview.patch" if HEIF else "epub-reader.patch" if EPUB else "pdf-reader.patch" if PDF else "source-selection.patch" if SELECTION else "resource-files.patch" if FILES else "resources.patch" if RESOURCES else "session.patch" if SESSION else "radio.patch" if RADIO else "browse-pages.patch" if BROWSE else "resume-pages.patch" if RESUME else "play-order.patch" if ORDER else "queue.patch" if QUEUE else "song-menu.patch" if MENU else "cenc.patch"
sha = lambda b: hashlib.sha256(b).hexdigest()


def archive_bytes(files):
    result = io.BytesIO()
    with tarfile.open(fileobj=result, mode="w:gz") as archive:
        for name, data in sorted(files.items()):
            item = tarfile.TarInfo(name)
            item.size, item.mode, item.mtime = len(data), 0o644, 0
            archive.addfile(item, io.BytesIO(data))
    return result.getvalue()


def read_archive(value):
    with tarfile.open(fileobj=io.BytesIO(value)) as archive:
        return {m.name: archive.extractfile(m).read() for m in archive if m.isfile()}


def git_bytes(ref, name):
    r = subprocess.run(["git", "show", ref + ":" + name], cwd=ROOT, capture_output=True)
    return r.stdout if r.returncode == 0 else None


def command(args, label, cwd=ROOT, env=None):
    if RESOURCES:
        label = label.replace("CENC", "ATTACHMENT_SAVE" if ATTACHMENT else "HEIF_PREVIEW" if HEIF else "EPUB_READER" if EPUB else "PDF_READER" if PDF else "SOURCE_SELECTION" if SELECTION else "RESOURCE_FILES" if FILES else "RESOURCES")
    elif SESSION:
        label = label.replace("CENC", "SESSION")
    elif RADIO:
        label = label.replace("CENC", "RADIO")
    elif BROWSE:
        label = label.replace("CENC", "BROWSE_PAGES")
    elif RESUME:
        label = label.replace("CENC", "QUEUE_RESUME")
    elif ORDER:
        label = label.replace("CENC", "PLAY_ORDER")
    elif QUEUE:
        label = label.replace("CENC", "QUEUE")
    elif MENU:
        label = label.replace("CENC", "SONG_MENU")
    r = subprocess.run(list(map(str, args)), cwd=cwd, env={**os.environ, **(env or {})},
                       capture_output=True, text=True)
    record = dict(command=list(map(str, args)), cwd=str(cwd), stdout=r.stdout,
                  stderr=r.stderr, exitStatus=r.returncode)
    with (OUT / "VERIFICATION.txt").open("a") as f:
        f.write("\n" + label + "\n" + json.dumps(record, ensure_ascii=False, indent=2) + "\n")
    print(label, r.returncode, r.stdout[-350:], flush=True)
    assert r.returncode == 0, record
    return record


def write_files(root, files):
    for name, data in files.items():
        if data is not None:
            path = root / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(data)


def make_patch(old, new):
    parts = []
    with tempfile.TemporaryDirectory(prefix=".cenc-diff-", dir=OUT) as directory:
        tmp = Path(directory)
        write_files(tmp / "old", old)
        write_files(tmp / "new", new)
        # Some valid PDFs have no NUL but use a non-UTF8 binary marker. Git's
        # heuristic otherwise emits them as text. Force exact native binary
        # blocks for non-UTF8 payloads, without modifying the payload bytes.
        binary_names = set()
        for name in set(old) | set(new):
            for data in (old.get(name), new.get(name)):
                if data is not None:
                    try:
                        data.decode("utf-8")
                    except UnicodeDecodeError:
                        binary_names.add(name)
        attributes = tmp / "binary-attributes"
        attributes.write_text("".join(json.dumps(Path(name).name, ensure_ascii=False) + " -diff\n"
                                      for name in sorted(binary_names)))
        for name in sorted(set(old) | set(new)):
            if old.get(name) == new.get(name):
                continue
            args = ["git", "-c", "core.attributesfile=" + str(attributes), "diff", "--no-index", "--binary", "--",
                    "old/" + name if old.get(name) is not None else "/dev/null",
                    "new/" + name if new.get(name) is not None else "/dev/null"]
            r = subprocess.run(args, cwd=tmp, capture_output=True)
            assert r.returncode == 1, (args, r.stderr)
            lines = r.stdout.decode().splitlines(keepends=True)
            for line in lines:
                if line.startswith(("diff --git ", "--- ", "+++ ")):
                    for prefix in ["a/old/", "a/new/", "b/old/", "b/new/"]:
                        line = line.replace(prefix, prefix[:2])
                parts.append(line)
    return "".join(parts).encode()


REV.mkdir(parents=True, exist_ok=True)
backup = REV / "roles-before.tar.gz"
if not backup.exists():
    backup.write_bytes(archive_bytes({name: (OUT / name).read_bytes() for name in ROLES}))
previous_roles = read_archive(backup.read_bytes())
payload = read_archive(previous_roles["MODIFIED_FILE.tar.gz"])
old = {name: git_bytes(BASE, name) for name in INPUTS}
new = {name: (ROOT / name).read_bytes() for name in INPUTS}
delta = {name for name in new if old[name] != new[name]}
payload.update(new)
patch = make_patch(old, new)
(REV / PATCH_NAME).write_bytes(patch)

# Rebuild the cumulative native patch from original baselines, not sequential
# edits of the same path. Git binary blocks preserve the authored AAC fixture.
original = {name: git_bytes(ORIGINAL, name) for name in payload if not name.startswith("external-")}
for entry in json.loads((OUT / "plugin-four-in-one-baseline.json").read_text()):
    prefix = "external-maintained-plugins/" + Path(entry["path"]).name + "/"
    original.update({prefix + name: data for name, data in read_archive(Path(entry["baselineArchive"]).read_bytes()).items()})
cumulative = make_patch(original, payload)
(OUT / "DIFF_FILE.patch").write_bytes(cumulative)
(OUT / "MODIFIED_FILE.tar.gz").write_bytes(archive_bytes(payload))
checks = "".join(sha(new[name]) + " " + name + "\n" for name in sorted(delta))
restored = "".join(sha(old[name]) + " " + name + "\n" for name in sorted(delta) if old[name] is not None)
remove = "\n".join(' rm -f -- "$root/' + name + '"' for name in sorted(delta) if old[name] is None)
encoded = base64.encodebytes(archive_bytes({name: old[name] for name in delta if old[name] is not None})).decode().strip()
mode = '''if [ "$#" -eq 2 ] && [ "$1" = --cenc-previous ]; then
 root=$(CDPATH='' cd -- "$2" && pwd -P)
 [ "$root" != / ] || exit 2
 hash() { if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d ' ' -f 1; else shasum -a 256 "$1" | cut -d ' ' -f 1; fi; }
 cat <<'CENC_CURRENT' | while read -r expected relative; do
@CHECKS@CENC_CURRENT
 part=$relative
 while [ "$part" != . ]; do [ ! -L "$root/$part" ] || exit 3; part=$(dirname "$part"); done
 [ -f "$root/$relative" ] && [ "$(hash "$root/$relative")" = "$expected" ] || { echo "Changed copy refused: $relative" >&2; exit 4; }
 done
 tmp=$(mktemp -d "${TMPDIR:-/tmp}/shanhai-cenc-rollback.XXXXXX")
 trap 'rm -f "$tmp/baseline.tar.gz"; rmdir "$tmp" 2>/dev/null || true' EXIT HUP INT TERM
 if [ "$(uname -s)" = Darwin ]; then flag=-D; else flag=-d; fi
 base64 "$flag" > "$tmp/baseline.tar.gz" <<'CENC_PAYLOAD'
@PAYLOAD@
CENC_PAYLOAD
 tar -xzf "$tmp/baseline.tar.gz" -C "$root"
@REMOVE@
 cat <<'CENC_RESTORED' | while read -r expected relative; do
@RESTORED@CENC_RESTORED
 [ "$(hash "$root/$relative")" = "$expected" ] || exit 5
 done
 printf 'ROLLBACK: pristine 0.1.11 source restored; no account DATA touched\\n'
 exit 0
fi
'''.replace("@CHECKS@", checks).replace("@PAYLOAD@", encoded).replace("@REMOVE@", remove).replace("@RESTORED@", restored)
if RESOURCES:
    mode = mode.replace("--cenc-previous", "--attachment-save-previous" if ATTACHMENT else "--heif-preview-previous" if HEIF else "--epub-reader-previous" if EPUB else "--pdf-reader-previous" if PDF else "--source-selection-previous" if SELECTION else "--resource-files-previous" if FILES else "--resources-previous").replace("pristine 0.1.11", "pristine 0.1.15 HEIF baseline" if ATTACHMENT else "pristine 0.1.15 EPUB baseline" if HEIF else "pristine 0.1.15 PDF baseline" if EPUB else "pristine 0.1.15 selected-source baseline" if PDF else "pristine 0.1.15 source baseline" if SELECTION else "pristine frozen 0.1.14" if FILES else "pristine frozen 0.1.13").replace("shanhai-cenc-rollback", "shanhai-resources-rollback")
elif SESSION:
    mode = mode.replace("--cenc-previous", "--session-previous").replace("pristine 0.1.11", "pristine 0.1.13 radio baseline").replace("shanhai-cenc-rollback", "shanhai-session-rollback")
elif RADIO:
    mode = mode.replace("--cenc-previous", "--radio-previous").replace("pristine 0.1.11", "pristine 0.1.13 browse-catalog baseline").replace("shanhai-cenc-rollback", "shanhai-radio-rollback")
elif BROWSE:
    mode = mode.replace("--cenc-previous", "--browse-pages-previous").replace("pristine 0.1.11", "pristine 0.1.13 offset-catalog baseline").replace("shanhai-cenc-rollback", "shanhai-browse-pages-rollback")
elif RESUME:
    mode = mode.replace("--cenc-previous", "--resume-pages-previous").replace("pristine 0.1.11", "pristine 0.1.13 fixed-order baseline").replace("shanhai-cenc-rollback", "shanhai-resume-pages-rollback")
elif ORDER:
    mode = mode.replace("--cenc-previous", "--play-order-previous").replace("pristine 0.1.11", "pristine 0.1.13 queue baseline").replace("shanhai-cenc-rollback", "shanhai-play-order-rollback")
elif QUEUE:
    mode = mode.replace("--cenc-previous", "--queue-previous").replace("pristine 0.1.11", "pristine 0.1.13 menu baseline").replace("shanhai-cenc-rollback", "shanhai-queue-rollback")
elif MENU:
    mode = mode.replace("--cenc-previous", "--song-menu-previous").replace("pristine 0.1.11", "pristine 0.1.12").replace("shanhai-cenc-rollback", "shanhai-song-menu-rollback")
rollback = OUT / "ROLLBACK.sh"
rollback.write_text(previous_roles["ROLLBACK.sh"].decode().replace("set -eu\n", "set -eu\n" + mode, 1))
rollback.chmod(0o755)
command(["sh", "-n", rollback], "CENC_ROLLBACK_SYNTAX")

with tempfile.TemporaryDirectory(prefix=".cenc-role-", dir=OUT) as directory:
    copy = Path(directory)
    write_files(copy, old)
    overlay = copy / "overlay.json"
    def probe(label):
        if ATTACHMENT:
            replacements = {str(ROOT / name): str(copy / name) if (copy / name).is_file() else ""
                            for name in INPUTS if name.endswith(".go")}
            # Keep the identical black-box Go/ZIP/JS probe across all states.
            name = "internal/nas/attachment_save_test.go"
            replacements[str(ROOT / name)] = str(ROOT / name)
            overlay.write_text(json.dumps({"Replace": replacements}))
            return command(["go", "test", "-p=1", "-overlay", overlay, "./internal/nas", "-run",
                            "^TestAttachmentSaveTransactionProbe$", "-count=1", "-v"], label,
                           env={"CGO_ENABLED": "0"})
        if RESOURCES:
            return command(["node", ROOT / ("scripts/test-nas-resource-file.mjs" if HEIF else "scripts/test-nas-epub-reader.mjs" if EPUB else "scripts/test-nas-pdf-reader.mjs" if PDF else "scripts/test-nas-source-selection.mjs" if SELECTION else "scripts/test-nas-resources.mjs"), "--heif-probe" if HEIF else "--probe" if EPUB or PDF or SELECTION else "--file-probe" if FILES else "--probe"], label,
                           env={"NAS_SOURCE_ROOT": str(copy), "NODE_OPTIONS": "--experimental-vm-modules"})
        if SESSION:
            return command(["node", ROOT / "scripts/test-nas-session-flush.mjs", "--probe"], label,
                           env={"NAS_SOURCE_ROOT": str(copy), "NODE_OPTIONS": "--experimental-vm-modules"})
        if RADIO:
            return command(["node", ROOT / "scripts/test-nas-radio.mjs", "--probe"], label,
                           env={"NAS_SOURCE_ROOT": str(copy), "NODE_OPTIONS": "--experimental-vm-modules"})
        if BROWSE:
            return command(["node", ROOT / "scripts/test-nas-browse-queue.mjs", "--probe"], label,
                           env={"NAS_SOURCE_ROOT": str(copy), "NODE_OPTIONS": "--experimental-vm-modules"})
        if RESUME:
            return command(["node", ROOT / "scripts/test-nas-resume-pages.mjs", "--probe"], label,
                           env={"NAS_SOURCE_ROOT": str(copy), "NODE_OPTIONS": "--experimental-vm-modules"})
        if ORDER:
            return command(["node", ROOT / "scripts/test-nas-play-order.mjs", "--probe"], label,
                           env={"NAS_SOURCE_ROOT": str(copy), "NODE_OPTIONS": "--experimental-vm-modules"})
        if QUEUE:
            return command(["node", ROOT / "scripts/test-nas-queue.mjs", "--probe"], label,
                           env={"NAS_SOURCE_ROOT": str(copy), "NODE_OPTIONS": "--experimental-vm-modules"})
        if MENU:
            return command(["node", ROOT / "scripts/test-nas-song-menu.mjs", "--probe"], label,
                           env={"NAS_SOURCE_ROOT": str(copy), "NODE_OPTIONS": "--experimental-vm-modules"})
        replacements = {str(ROOT / name): str(copy / name) if (copy / name).is_file() else ""
                        for name in INPUTS if name.endswith(".go")}
        # One unchanged black-box JS installer probe at every source state.
        name = "internal/nas/cenc_policy_probe_test.go"
        replacements[str(ROOT / name)] = str(ROOT / name)
        overlay.write_text(json.dumps({"Replace": replacements}))
        return command(["go", "test", "-p=1", "-overlay", overlay, "./internal/nas", "-run",
                        "^TestCENCPolicyTransactionProbe$", "-count=1", "-v"], label,
                       env={"CGO_ENABLED": "0"})
    baseline = probe("BASELINE_CENC")
    assert BEFORE in baseline["stdout"]
    command(["git", "apply", "--binary", REV / PATCH_NAME], "APPLY_CENC", cwd=copy, env={"GIT_CEILING_DIRECTORIES": str(OUT)})
    assert all((copy / name).read_bytes() == data for name, data in new.items())
    modified = probe("MODIFIED_CENC")
    assert AFTER in modified["stdout"]
    command([rollback, "--attachment-save-previous" if ATTACHMENT else "--heif-preview-previous" if HEIF else "--epub-reader-previous" if EPUB else "--pdf-reader-previous" if PDF else "--source-selection-previous" if SELECTION else "--resource-files-previous" if FILES else "--resources-previous" if RESOURCES else "--session-previous" if SESSION else "--radio-previous" if RADIO else "--browse-pages-previous" if BROWSE else "--resume-pages-previous" if RESUME else "--play-order-previous" if ORDER else "--queue-previous" if QUEUE else "--song-menu-previous" if MENU else "--cenc-previous", copy], "ROLLBACK_CENC_BYTES")
    assert all((copy / name).read_bytes() == data if data is not None else not (copy / name).exists() for name, data in old.items())
    restored_probe = probe("ROLLBACK_CENC")
    assert BEFORE in restored_probe["stdout"]
    command(["git", "apply", "--binary", REV / PATCH_NAME], "REAPPLY_CENC", cwd=copy, env={"GIT_CEILING_DIRECTORIES": str(OUT)})
    reapplied = probe("REAPPLIED_CENC")
    assert AFTER in reapplied["stdout"]
    assert all((copy / name).read_bytes() == data for name, data in new.items())
with tempfile.TemporaryDirectory(prefix=".cenc-full-patch-", dir=OUT) as directory:
    copy = Path(directory)
    write_files(copy, original)
    command(["git", "apply", "--binary", OUT / "DIFF_FILE.patch"], "FULL_CENC_PATCH_RECONSTRUCTION", cwd=copy, env={"GIT_CEILING_DIRECTORIES": str(OUT)})
    assert all((copy / name).read_bytes() == data for name, data in payload.items())
    assert all(not (copy / name).exists() for name in set(original) - set(payload))
report = dict(target=str(ROOT), branch="nas", changedSymbol="serveResourceFile.download attachment-only leaf + createAttachmentSave parent-bound protocol + openResourceFile original-identity save" if ATTACHMENT else "resourceFileFormat.heif + same-executable ImageIO worker + original-download-preserving raster preview" if HEIF else "resourceFileFormat.epub + serveEPUB bounded archive IR + createEPUBReader chapters/positions" if EPUB else "resourceFileFormat.pdf + createPDFReader safe canvas lifecycle + modal replacement cleanup" if PDF else "initialSource/settings.source + serial createSourceSelection + restored-history origin" if SELECTION else "prepareResourceFile/serveResourceFile + openResourceFile bounded browser preview" if FILES else "resourceView + generic resource history initial-position + location-redacted resource DTO" if RESOURCES else "createSessionWriter + visibilitychange/pagehide + sessionProgress/writer sequence fence" if SESSION else "createPlayer.startRadio/endRadio/waitingPage + createRadioFeed + QueueContinuation.stationNext" if RADIO else "Browse single-section continuation/section merge + QueueContinuation.Page/Visited" if BROWSE else "State.Continuation/SourceContexts + serialized catalog feed + account/code revision invalidation" if RESUME else "createPlayer fixed PlayOrder + independent shuffle/repeat + atomic session/portable backup" if ORDER else "createPlayer.loadPage/stopPlayback/save + views queue feed + main track event" if QUEUE else "createViews.moreTrack + copyText + button trusted activation" if MENU else "host.capabilities.cencAudio + music.Stream.Encryption",
              scope="same actual ZIP/JS/authorized file GET download leaf changes404 to200; exact child and browser fixture source archived; independent real opaque IAB/default frozen parent confirmation/native save recorded in broker-iab-actual-save.json (not frozen package acceptance)" if ATTACHMENT else "actual resource-file controller exposes HEIF converted raster before=false/after=true and preserves original attachment; native decoder/HTTP/opaque UI separately exercised" if HEIF else "actual EPUB controller reads authored structural chapter IR before=false/after=true; real archive/JS/HTTP/opaque-browser separately verified" if EPUB else "actual PDF controller constructs rendered page before=false/after=true; real decoder and browser separately verified" if PDF else "actual main bootstrap with identical saved owned-source input; selected local before, owned after; no actual platform API" if SELECTION else "actual non-AV file action missing before, present after; real HTTP/JS/security/preview tests separate" if FILES else "actual resource view folder editor unavailable before, usable after; full behavior/storage/browser tests separate" if RESOURCES else "actual createPlayer hidden/unload event saves latest13s instead of last7s" if SESSION else "actual createPlayer restored source-bound radio feed appends next playable batch" if RADIO else "actual createPlayer restored Browse opaque-page token loads new tracks" if BROWSE else "actual createPlayer restored catalog cursor retrieves next page from unchanged initial state" if RESUME else "deterministic actual createPlayer first shuffle cycle unique-entry count" if ORDER else "actual pending media response after current queue item removal" if QUEUE else "actual menu action count/capability filtering, not final clipboard commit" if MENU else "actual plugin JS CENC capability policy; functional media tests separate",
              BASELINE=baseline, MODIFIED=modified, ROLLBACK=restored_probe, REAPPLIED=reapplied,
              restoredHashesEqualBaseline=True, binaryFixtureReconstructed=True,
              baselineSHA256={n: sha(b) if b is not None else None for n, b in old.items()},
              modifiedSHA256={n: sha(b) for n, b in new.items()})
report["roles"] = []
for name in ROLES:
    path = OUT / name
    data = path.read_bytes()
    entry = dict(path=str(path), bytes=len(data), sha256=sha(data))
    report["roles"].append(entry)
    print(json.dumps(entry))
(OUT / ("attachment-save-0.1.15-transaction.json" if ATTACHMENT else "heif-0.1.15-transaction.json" if HEIF else "epub-0.1.15-transaction.json" if EPUB else "pdf-0.1.15-transaction.json" if PDF else "source-selection-0.1.15-transaction.json" if SELECTION else "resource-files-0.1.15-transaction.json" if FILES else "resource-0.1.14-transaction.json" if RESOURCES else "session-0.1.13-transaction.json" if SESSION else "radio-0.1.13-transaction.json" if RADIO else "browse-pages-0.1.13-transaction.json" if BROWSE else "resume-pages-0.1.13-transaction.json" if RESUME else "play-order-0.1.13-transaction.json" if ORDER else "queue-0.1.13-transaction.json" if QUEUE else "song-menu-0.1.13-transaction.json" if MENU else "cenc-0.1.12-transaction.json")).write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n")
