#!/bin/sh
# Build one platform-specific, hashed native app package; never copy user data.
set -eu
cd "$(dirname "$0")/.."
platform=${1:-darwin}
arch=${2:-arm64}
case "$platform/$arch" in darwin/arm64|darwin/amd64|linux/arm64|linux/amd64) ;; *) echo 'Supported: darwin|linux arm64|amd64' >&2; exit 2;; esac
root=$(pwd)
out="$root/work/nas-integration/packages"
mkdir -p "$out"
stage=$(mktemp -d "$out/.package-XXXXXX")
trap 'rm -f "$stage/bin/shanhai-nas" "$stage/app.json" "$stage/LICENSE" "$stage/README.md" "$stage/SOURCE.json"; rmdir "$stage/bin" "$stage" 2>/dev/null || true' EXIT HUP INT TERM
mkdir "$stage/bin"
CGO_ENABLED=0 GOOS="$platform" GOARCH="$arch" go build -trimpath -ldflags='-s -w' -o "$stage/bin/shanhai-nas" ./cmd/shanhai-nas
cp LICENSE "$stage/LICENSE"
cp nas/README.md "$stage/README.md"
python3 - "$stage" "$platform" "$arch" "$out" <<'PY'
import hashlib,json,pathlib,sys,tarfile
stage=pathlib.Path(sys.argv[1]);manifest=json.loads(pathlib.Path('nas/app.json').read_text())
manifest['runtime'].update(platform=sys.argv[2],arch=sys.argv[3])
source_files=sorted(p for folder in ['cmd/shanhai-nas','internal/nas','internal/music','internal/plugin','internal/pluginprefs','internal/discoveryprefs','internal/local','internal/fusion','internal/lyrics','internal/network','internal/torrent','internal/i18n','internal/devicebackup'] for p in pathlib.Path(folder).rglob('*') if p.is_file())
source_files += [pathlib.Path('go.mod'),pathlib.Path('go.sum'),pathlib.Path('scripts/build-nas.sh')]
source={'baseCommit':__import__('subprocess').check_output(['git','rev-parse','HEAD'],text=True).strip(),'files':{str(p):hashlib.sha256(p.read_bytes()).hexdigest() for p in source_files},'note':'Exact compile inputs; commit may include pending NAS changes. Verify hashes, not only Git HEAD.'}
(stage/'SOURCE.json').write_text(json.dumps(source,ensure_ascii=False,indent=2)+'\n')
manifest['files']={name:hashlib.sha256((stage/name).read_bytes()).hexdigest() for name in ['bin/shanhai-nas','LICENSE','README.md','SOURCE.json']}
(stage/'app.json').write_text(json.dumps(manifest,ensure_ascii=False,indent=2)+'\n')
output=pathlib.Path(sys.argv[4])/f"shanhai-nas-{manifest['version']}-{sys.argv[2]}-{sys.argv[3]}.tar.gz"
with tarfile.open(output,'w:gz') as tar:
    for name in ['app.json',*manifest['files']]:
        info=tar.gettarinfo(str(stage/name),arcname=name);info.uid=info.gid=0;info.uname=info.gname='';info.mtime=0
        info.mode=0o755 if name.startswith('bin/') else 0o644
        with (stage/name).open('rb') as stream:tar.addfile(info,stream)
with tarfile.open(output) as tar:
    assert set(tar.getnames())=={'app.json',*manifest['files']}
    for name,digest in manifest['files'].items():assert hashlib.sha256(tar.extractfile(name).read()).hexdigest()==digest
sha=hashlib.sha256(output.read_bytes()).hexdigest()
output.with_suffix(output.suffix+'.sha256').write_text(f'{sha}  {output.name}\n')
summary={'path':str(output),'sha256':sha,'bytes':output.stat().st_size,'platform':sys.argv[2],'arch':sys.argv[3],'version':manifest['version'],'source':__import__('subprocess').check_output(['git','rev-parse','HEAD'],text=True).strip()}
output.with_suffix('.json').write_text(json.dumps(summary,ensure_ascii=False,indent=2)+'\n')
print(json.dumps(summary,ensure_ascii=False,indent=2))
PY
