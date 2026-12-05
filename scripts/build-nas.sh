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
cleanup() {
 python3 - "$stage" "$out" <<'CLEANUP'
import pathlib,shutil,sys
p=pathlib.Path(sys.argv[1]);parent=pathlib.Path(sys.argv[2]).resolve()
if p.parent.resolve()!=parent or not p.name.startswith('.package-') or p.is_symlink():raise SystemExit('Unsafe package staging cleanup refused')
shutil.rmtree(p)
CLEANUP
}
trap cleanup EXIT HUP INT TERM
mkdir "$stage/bin"
CGO_ENABLED=0 GOOS="$platform" GOARCH="$arch" go build -trimpath -ldflags='-s -w' -o "$stage/bin/shanhai-nas" ./cmd/shanhai-nas
cp LICENSE "$stage/LICENSE"
cp nas/README.md "$stage/README.md"
python3 - "$stage" "$platform" "$arch" "$out" <<'PY'
import hashlib,json,pathlib,sys,tarfile
stage=pathlib.Path(sys.argv[1]);manifest=json.loads(pathlib.Path('nas/app.json').read_text())
manifest['runtime'].update(platform=sys.argv[2],arch=sys.argv[3])
import subprocess,os
# Ask the same Go toolchain for the target's transitive compile/embed inputs.
# A handwritten package list silently missed edge dependencies after parity work.
env={**os.environ,'CGO_ENABLED':'0','GOOS':sys.argv[2],'GOARCH':sys.argv[3]}
raw=subprocess.check_output(['go','list','-deps','-json','./cmd/shanhai-nas'],env=env,text=True)
decoder=json.JSONDecoder();offset=0;packages=[];source_files=set()
while offset<len(raw):
    while offset<len(raw) and raw[offset].isspace():offset+=1
    if offset==len(raw):break
    item,length=decoder.raw_decode(raw[offset:]);offset+=length;packages.append(item)
    if item.get('Standard'):continue
    if not pathlib.Path(item['Dir']).resolve().is_relative_to(pathlib.Path.cwd()):continue
    for field in ['GoFiles','CgoFiles','CFiles','CXXFiles','MFiles','HFiles','FFiles','SFiles','SwigFiles','SwigCXXFiles','SysoFiles','EmbedFiles']:
        for name in item.get(field,[]):
            p=(pathlib.Path(item['Dir'])/name).resolve();source_files.add(p.relative_to(pathlib.Path.cwd()).as_posix())
source_files.update(['go.mod','go.sum','scripts/build-nas.sh'])
source={'baseCommit':subprocess.check_output(['git','rev-parse','HEAD'],text=True).strip(),'files':{p:hashlib.sha256(pathlib.Path(p).read_bytes()).hexdigest() for p in sorted(source_files)},'toolchain':subprocess.check_output(['go','version'],text=True).strip(),'target':{'CGO_ENABLED':'0','GOOS':sys.argv[2],'GOARCH':sys.argv[3]},'dependencyModules':{p['Module']['Path']:{key:p['Module'].get(key) for key in ['Version','Sum','GoModSum','Replace'] if key in p['Module']} for p in packages if p.get('Module') and p['Module']['Path']!='mygo-music'},'note':'Transitive target-specific module source/embed inputs from go list -deps; tests excluded. Third-party versions/checksums and Go toolchain recorded. Pending working source may differ from baseCommit.'}
# Runtime roots are explicit build inputs, never accounts or installed plugins.
# Copy ordinary files only: the host intentionally rejects symlinks and resets modes.
import shutil
runtime_files={};runtime_entries={}
for environment,folder,entry in [('SHANHAI_NAS_BT_ROOT','bt','mb-bt-engine'),('SHANHAI_NAS_VLC_ROOT','vlc','lib/libvlc.dylib'),('SHANHAI_NAS_BROWSER_ROOT','browser','chrome-headless-shell')]:
    value=os.environ.get(environment)
    if not value:continue
    origin=pathlib.Path(value).resolve()
    if not (origin/entry).is_file():raise SystemExit(f'Missing runtime entry: {environment}')
    runtime_entries[folder]=folder+'/'+entry
    for path in sorted(origin.rglob('*')):
        if path.is_dir():continue
        if not path.is_file():raise SystemExit('Non-regular runtime resource refused')
        relative=path.relative_to(origin).as_posix();target=stage/'runtime'/folder/relative
        target.parent.mkdir(parents=True,exist_ok=True);shutil.copyfile(path,target)
        runtime_files[folder+'/'+relative]=hashlib.sha256(target.read_bytes()).hexdigest()
runtime_package=os.environ.get('SHANHAI_NAS_RUNTIME_PACKAGE')
if runtime_package:
    if runtime_files:raise SystemExit('Choose runtime roots or a verified existing runtime package, not both')
    package=pathlib.Path(runtime_package).resolve()
    with tarfile.open(package,'r:gz') as archive:
        entries=archive.getmembers();names=[item.name for item in entries]
        if len(names)!=len(set(names)) or len(names)>10000:raise SystemExit('Invalid runtime archive member list')
        for item in entries:
            name=pathlib.PurePosixPath(item.name)
            if not item.isfile() or name.is_absolute() or '..' in name.parts or str(name)!=item.name:raise SystemExit('Unsafe runtime archive entry')
        previous=json.load(archive.extractfile('app.json'))
        if previous['runtime']['platform']!=sys.argv[2] or previous['runtime']['arch']!=sys.argv[3]:raise SystemExit('Runtime package platform/architecture mismatch')
        if set(names)!={'app.json',*previous['files']}:raise SystemExit('Undeclared runtime package payload')
        runtime=json.load(archive.extractfile('runtime/RUNTIME.json'))
        if runtime['platform']!=sys.argv[2] or runtime['arch']!=sys.argv[3]:raise SystemExit('Runtime manifest target mismatch')
        for item in entries:
            if not item.name.startswith('runtime/'):continue
            blob=archive.extractfile(item).read()
            digest=hashlib.sha256(blob).hexdigest()
            if previous['files'].get(item.name)!=digest:raise SystemExit('Runtime package payload digest mismatch')
            if item.name!='runtime/RUNTIME.json':
                relative=item.name.removeprefix('runtime/')
                if runtime['files'].get(relative)!=digest:raise SystemExit('Runtime manifest digest mismatch')
                runtime_files[relative]=digest
            target=stage/item.name;target.parent.mkdir(parents=True,exist_ok=True);target.write_bytes(blob)
        if set(runtime['files'])!=set(runtime_files):raise SystemExit('Runtime payload set mismatch')
        runtime_entries={key:runtime[key] for key in ['bt','vlc','browser'] if runtime.get(key)}
    source['runtimeReuse']={'package':package.name,'sha256':hashlib.sha256(package.read_bytes()).hexdigest(),'payloadVerified':True}
if runtime_files:
    runtime={'schemaVersion':1,'platform':sys.argv[2],'arch':sys.argv[3],**runtime_entries,'files':runtime_files}
    (stage/'runtime/RUNTIME.json').write_text(json.dumps(runtime,indent=2)+'\n')
    source['nativeBuildInputs']={p.as_posix():hashlib.sha256(p.read_bytes()).hexdigest() for p in [pathlib.Path('scripts/build-torrent.py'),pathlib.Path('scripts/bt_dependencies.py'),pathlib.Path('scripts/build-vlc.py'),*pathlib.Path('third_party/bt-engine').glob('*'),*pathlib.Path('third_party/vlc').glob('*')] if p.is_file()}
    source['nativeRuntime']={'entries':runtime_entries,'files':runtime_files,'note':'All ordinary payload bytes included in package manifest. Helper mode prepared only after runtime checksum verification.'}
(stage/'SOURCE.json').write_text(json.dumps(source,ensure_ascii=False,indent=2)+'\n')
manifest['files']={p.relative_to(stage).as_posix():hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(stage.rglob('*')) if p.is_file() and p.name!='app.json'}
(stage/'app.json').write_text(json.dumps(manifest,ensure_ascii=False,indent=2)+'\n')
output=pathlib.Path(sys.argv[4])/f"shanhai-nas-{manifest['version']}-{sys.argv[2]}-{sys.argv[3]}.tar.gz"
assert sum((stage/name).stat().st_size for name in manifest['files'])<=512<<20,'Expanded payload exceeds host limit'
assert len(manifest['files'])+1<=10000
assert (stage/'app.json').stat().st_size<=1<<20
if output.exists():raise SystemExit('Frozen package path already exists; choose a new version, do not overwrite')
with tarfile.open(output,'w:gz') as tar:
    for name in ['app.json',*manifest['files']]:
        info=tar.gettarinfo(str(stage/name),arcname=name);info.uid=info.gid=0;info.uname=info.gname='';info.mtime=0
        info.mode=0o755 if name.startswith('bin/') else 0o644
        with (stage/name).open('rb') as stream:tar.addfile(info,stream)
assert output.stat().st_size<=200<<20,'Compressed payload exceeds host limit'
with tarfile.open(output) as tar:
    assert set(tar.getnames())=={'app.json',*manifest['files']}
    for name,digest in manifest['files'].items():assert hashlib.sha256(tar.extractfile(name).read()).hexdigest()==digest
sha=hashlib.sha256(output.read_bytes()).hexdigest()
output.with_suffix(output.suffix+'.sha256').write_text(f'{sha}  {output.name}\n')
summary={'path':str(output),'sha256':sha,'bytes':output.stat().st_size,'platform':sys.argv[2],'arch':sys.argv[3],'version':manifest['version'],'source':__import__('subprocess').check_output(['git','rev-parse','HEAD'],text=True).strip()}
output.with_suffix('.json').write_text(json.dumps(summary,ensure_ascii=False,indent=2)+'\n')
print(json.dumps(summary,ensure_ascii=False,indent=2))
PY
