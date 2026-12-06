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
python3 - "$out" "$platform" "$arch" <<'BUDGET'
import json,os,pathlib,re,shutil,sys
out=pathlib.Path(sys.argv[1]);version=json.loads(pathlib.Path('nas/app.json').read_text())['version']
if not re.fullmatch(r'[0-9]+\.[0-9]+\.[0-9]+',version):raise SystemExit('Invalid package version')
output=out/f'shanhai-nas-{version}-{sys.argv[2]}-{sys.argv[3]}.tar.gz'
if any(p.exists() or p.is_symlink() for p in [output,output.with_suffix('.json'),output.with_suffix(output.suffix+'.sha256')]):raise SystemExit('Frozen package path already exists; no overwrite')
root_bytes=0
for name in ['SHANHAI_NAS_BT_ROOT','SHANHAI_NAS_VLC_ROOT','SHANHAI_NAS_BROWSER_ROOT']:
    value=os.environ.get(name)
    if value:root_bytes+=sum(p.stat().st_size for p in pathlib.Path(value).rglob('*') if p.is_file())
# A reused runtime is streamed, not counted again as staged disk bytes. Retain
# the existing512MiB safety margin plus an explicit32MiB main/metadata allowance
# and64MiB linking allowance; the completed stage is checked again before write.
compressed=(200<<20) if root_bytes or os.environ.get('SHANHAI_NAS_RUNTIME_PACKAGE') else (34<<20)
required=(512<<20)+(32<<20)+(64<<20)+root_bytes+compressed
free=shutil.disk_usage(out).free
print(f'PACKAGE_BUDGET available={free} required={required} stagedRuntime={root_bytes}',flush=True)
if free<required:raise SystemExit('Insufficient package disk budget; no stage or archive created')
BUDGET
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
import hashlib,json,pathlib,sys,tarfile,contextlib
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
runtime_files={};runtime_entries={};runtime_members={};runtime_package_digest=None
for environment,folder,entry in [('SHANHAI_NAS_BT_ROOT','bt','mb-bt-engine'),('SHANHAI_NAS_VLC_ROOT','vlc','lib/libvlc.dylib'),('SHANHAI_NAS_BROWSER_ROOT','browser','chrome-headless-shell')]:
    value=os.environ.get(environment)
    if not value:continue
    if pathlib.Path(value).is_symlink():raise SystemExit('Native runtime root symlink refused')
    origin=pathlib.Path(value).resolve()
    if not (origin/entry).is_file():raise SystemExit(f'Missing runtime entry: {environment}')
    runtime_entries[folder]=folder+'/'+entry
    for path in sorted(origin.rglob('*')):
        if path.is_symlink():raise SystemExit('Native runtime symlink refused')
        if path.is_dir():continue
        if not path.is_file():raise SystemExit('Non-regular runtime resource refused')
        relative=path.relative_to(origin).as_posix();target=stage/'runtime'/folder/relative
        target.parent.mkdir(parents=True,exist_ok=True);shutil.copyfile(path,target)
        runtime_files[folder+'/'+relative]=hashlib.sha256(target.read_bytes()).hexdigest()
runtime_package=os.environ.get('SHANHAI_NAS_RUNTIME_PACKAGE')
if runtime_package:
    if runtime_files:raise SystemExit('Choose runtime roots or a verified existing runtime package, not both')
    package=pathlib.Path(runtime_package).resolve()
    if package.stat().st_size>200<<20:raise SystemExit('Runtime input exceeds host compressed limit')
    with package.open('rb') as f:runtime_package_digest=hashlib.file_digest(f,'sha256').hexdigest()
    with tarfile.open(package,'r:gz') as archive:
        entries=archive.getmembers();names=[item.name for item in entries]
        if len(names)!=len(set(names)) or len(names)>10000:raise SystemExit('Invalid runtime archive member list')
        if sum(item.size for item in entries)>512<<20:raise SystemExit('Runtime input exceeds host expanded limit')
        for item in entries:
            name=pathlib.PurePosixPath(item.name)
            if not item.isfile() or item.size<0 or name.is_absolute() or '..' in name.parts or str(name)!=item.name or '\\' in item.name:raise SystemExit('Unsafe runtime archive entry')
        previous=json.load(archive.extractfile('app.json'))
        if previous['runtime']['platform']!=sys.argv[2] or previous['runtime']['arch']!=sys.argv[3]:raise SystemExit('Runtime package platform/architecture mismatch')
        if set(names)!={'app.json',*previous['files']}:raise SystemExit('Undeclared runtime package payload')
        runtime=json.load(archive.extractfile('runtime/RUNTIME.json'))
        if runtime['platform']!=sys.argv[2] or runtime['arch']!=sys.argv[3]:raise SystemExit('Runtime manifest target mismatch')
        for item in entries:
            if item.name=='app.json':continue
            with archive.extractfile(item) as f:digest=hashlib.file_digest(f,'sha256').hexdigest()
            if previous['files'].get(item.name)!=digest:raise SystemExit('Runtime package payload digest mismatch')
            if item.name.startswith('runtime/') and item.name!='runtime/RUNTIME.json':
                relative=item.name.removeprefix('runtime/')
                if runtime['files'].get(relative)!=digest:raise SystemExit('Runtime manifest digest mismatch')
                runtime_files[relative]=digest
                runtime_members[item.name]=item.size
        if set(runtime['files'])!=set(runtime_files):raise SystemExit('Runtime payload set mismatch')
        runtime_entries={key:runtime[key] for key in ['bt','vlc','browser'] if runtime.get(key)}
        if any(entry not in runtime_files for entry in runtime_entries.values()):raise SystemExit('Missing declared runtime entry')
    # Retain only verified identities/sizes. Native bytes are copied directly from
    # the old immutable tar to the new one, never mirrored into the stage.
    source['runtimeReuse']={'package':package.name,'sha256':runtime_package_digest,'payloadVerified':True,'streamed':True,'mirroredNativeBytes':0}

if runtime_files:
    runtime={'schemaVersion':1,'platform':sys.argv[2],'arch':sys.argv[3],**runtime_entries,'files':runtime_files}
    (stage/'runtime').mkdir(exist_ok=True)
    (stage/'runtime/RUNTIME.json').write_text(json.dumps(runtime,indent=2)+'\n')
    source['nativeBuildInputs']={p.as_posix():hashlib.sha256(p.read_bytes()).hexdigest() for p in [pathlib.Path('scripts/build-torrent.py'),pathlib.Path('scripts/bt_dependencies.py'),pathlib.Path('scripts/build-vlc.py'),*pathlib.Path('third_party/bt-engine').glob('*'),*pathlib.Path('third_party/vlc').glob('*')] if p.is_file()}
    source['nativeRuntime']={'entries':runtime_entries,'files':runtime_files,'note':'All ordinary payload bytes included in package manifest. Helper mode prepared only after runtime checksum verification.'}
(stage/'SOURCE.json').write_text(json.dumps(source,ensure_ascii=False,indent=2)+'\n')
manifest['files']={p.relative_to(stage).as_posix():hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(stage.rglob('*')) if p.is_file() and p.name!='app.json'}
manifest['files'].update({'runtime/'+name:digest for name,digest in runtime_files.items()})
manifest['files']=dict(sorted(manifest['files'].items()))
(stage/'app.json').write_text(json.dumps(manifest,ensure_ascii=False,indent=2)+'\n')
output=pathlib.Path(sys.argv[4])/f"shanhai-nas-{manifest['version']}-{sys.argv[2]}-{sys.argv[3]}.tar.gz"
expanded=sum(runtime_members.get(name,(stage/name).stat().st_size if (stage/name).exists() else 0) for name in manifest['files'])
expanded+=(stage/'app.json').stat().st_size
assert expanded<=512<<20,'Expanded payload exceeds host limit'
assert len(manifest['files'])+1<=10000
assert (stage/'app.json').stat().st_size<=1<<20
if any(p.exists() or p.is_symlink() for p in [output,output.with_suffix('.json'),output.with_suffix(output.suffix+'.sha256')]):raise SystemExit('Frozen package path already exists; choose a new version, do not overwrite')
# Bound compressed bytes by the raw tar plus conservative header/deflate slack,
# capped at the actual host limit; small unit fixtures need no oversized budget.
compressed_budget=min(200<<20,expanded+(len(manifest['files'])+1)*1024+(1<<20))
if shutil.disk_usage(stage).free<(512<<20)+compressed_budget:raise SystemExit('Insufficient archive disk budget;512MiB reserve retained')
partial=stage/'package.partial.tar.gz'
class ReservedWriter:
    def __init__(self,raw,directory):self.raw,self.directory=raw,directory
    def __getattr__(self,name):return getattr(self.raw,name)
    def write(self,data):
        block=os.statvfs(self.directory).f_frsize or 4096
        needed=((len(data)+block-1)//block+2)*block
        if shutil.disk_usage(self.directory).free<(512<<20)+needed:raise OSError('Archive write stopped;512MiB disk reserve retained')
        return self.raw.write(data)
try:
    with contextlib.ExitStack() as stack:
        reused=stack.enter_context(tarfile.open(package,'r:gz')) if runtime_package else None
        raw_output=stack.enter_context(partial.open('wb'))
        tar=stack.enter_context(tarfile.open(fileobj=ReservedWriter(raw_output,stage),mode='w:gz'))
        for name in ['app.json',*manifest['files']]:
            if name in runtime_members:
                info=tarfile.TarInfo(name);info.size=runtime_members[name]
                stream=reused.extractfile(name)
            else:
                info=tar.gettarinfo(str(stage/name),arcname=name);stream=(stage/name).open('rb')
            info.uid=info.gid=0;info.uname=info.gname='';info.mtime=0
            info.mode=0o755 if name.startswith('bin/') else 0o644
            with stream:tar.addfile(info,stream)
    assert partial.stat().st_size<=200<<20,'Compressed payload exceeds host limit'
    with tarfile.open(partial) as tar:
        assert set(tar.getnames())=={'app.json',*manifest['files']}
        for name,digest in manifest['files'].items():
            with tar.extractfile(name) as f:assert hashlib.file_digest(f,'sha256').hexdigest()==digest
    if runtime_package:
        with package.open('rb') as f:assert hashlib.file_digest(f,'sha256').hexdigest()==runtime_package_digest,'Runtime input changed during streaming'
    # A validated archive becomes visible atomically, without replacing a frozen
    # path even if a competing publisher created it after the initial check.
    os.link(partial,output)
finally:
    partial.unlink(missing_ok=True)
with output.open('rb') as f:sha=hashlib.file_digest(f,'sha256').hexdigest()
output.with_suffix(output.suffix+'.sha256').write_text(f'{sha}  {output.name}\n')
summary={'path':str(output),'sha256':sha,'bytes':output.stat().st_size,'platform':sys.argv[2],'arch':sys.argv[3],'version':manifest['version'],'source':__import__('subprocess').check_output(['git','rev-parse','HEAD'],text=True).strip()}
output.with_suffix('.json').write_text(json.dumps(summary,ensure_ascii=False,indent=2)+'\n')
print(json.dumps(summary,ensure_ascii=False,indent=2))
PY
