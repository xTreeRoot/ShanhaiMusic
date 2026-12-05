#!/usr/bin/env python3
"""Extend the existing four roles with a guarded 0.1.6 -> parity transaction."""
import base64,difflib,hashlib,io,json,os,pathlib,shlex,subprocess,tarfile,tempfile
ROOT=pathlib.Path(__file__).resolve().parents[1];OUT=ROOT/'work/nas-integration';BASE='262daac8939acca8b550494e28e83eea5fdb65af'
def sha(data):return hashlib.sha256(data).hexdigest()
def run(cmd,label,env=None,cwd=ROOT):
 r=subprocess.run(list(map(str,cmd)),cwd=cwd,env={**os.environ,**(env or {})},text=True,capture_output=True)
 with (OUT/'VERIFICATION.txt').open('a')as f:f.write(f'\n{label}={shlex.join(list(map(str,cmd)))}\nCWD={cwd}\nSTDOUT_BEGIN\n{r.stdout}STDOUT_END\nSTDERR_BEGIN\n{r.stderr}STDERR_END\nEXIT_STATUS={r.returncode}\n')
 print(label,r.returncode,r.stdout[-900:],r.stderr[-500:]);assert r.returncode==0,label;return {'stdout':r.stdout,'stderr':r.stderr,'exitStatus':r.returncode}
def transaction():
 folders=['cmd/shanhai-nas','internal/nas','internal/network','internal/plugin','internal/local','internal/lyrics','internal/music','nas']
 names=sorted({p.relative_to(ROOT).as_posix()for folder in folders for p in (ROOT/folder).rglob('*')if p.is_file()}|{'.gitignore','go.mod','go.sum','scripts/build-nas.sh','scripts/verify-nas.py','scripts/verify-nas-parity.py','scripts/prepare-nas-runtime.py','scripts/test-nas-player.mjs','scripts/test-nas-plugins.mjs'})
 current={n:(ROOT/n).read_bytes()for n in names};prior={};delta={}
 for name in names:
  r=subprocess.run(['git','show',BASE+':'+name],cwd=ROOT,capture_output=True);old=r.stdout if r.returncode==0 else None
  prior[name]=old
  if old!=current[name]:delta[name]=old
 # The earliest original-file contract remains enforced for unrelated files.
 original=json.loads((OUT/'source-baseline.json').read_text())['sha256']
 allowed={'.gitignore','internal/music/music.go','internal/network/proxy.go','internal/plugin/host.go','internal/plugin/plugin.go','internal/plugin/install.go','internal/plugin/stars.go','internal/plugin/community.go'}
 for n,h in original.items():
  if n not in allowed:assert (ROOT/n).is_file()and sha((ROOT/n).read_bytes())==h,('unexpected original edit',n)
 patch=OUT/'DIFF_FILE.patch'
 with patch.open('w')as f:
  for n,old in delta.items():
   f.write(f'diff --git a/{n} b/{n}\n')
   if old is None:f.write('new file mode '+('100755'if os.access(ROOT/n,os.X_OK)else'100644')+'\n')
   for line in difflib.unified_diff((old or b'').decode().splitlines(keepends=True),current[n].decode().splitlines(keepends=True),fromfile='/dev/null'if old is None else 'a/'+n,tofile='b/'+n):
    f.write(line)
    if not line.endswith('\n'):f.write('\n\\ No newline at end of file\n')
 payload=io.BytesIO()
 with tarfile.open(fileobj=payload,mode='w:gz')as t:
  for n,old in delta.items():
   if old is not None:
    i=tarfile.TarInfo(n);i.size=len(old);i.mode=0o755 if n.startswith('scripts/')else 0o644;t.addfile(i,io.BytesIO(old))
 # Preserve old rollback modes verbatim from the immutable 0.1.6 role archive.
 with tarfile.open(OUT/'revisions/0.1.6-roles.tar.gz')as t:
  member=next(m for m in t if pathlib.PurePosixPath(m.name).name=='ROLLBACK.sh');legacy=t.extractfile(member).read().decode()
 checks=''.join(sha(current[n])+' '+n+'\n'for n in delta)
 restores=''.join(sha(old)+' '+n+'\n'for n,old in delta.items()if old is not None)
 remove='\n'.join(' rm -f -- "$root/'+n+'"'for n,old in delta.items()if old is None)
 mode='''if [ "$#" -eq 2 ] && [ "$1" = --parity-previous ]; then
 root=$(CDPATH='' cd -- "$2" && pwd -P)
 [ "$root" != / ] || exit 2
 hash() { if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d ' ' -f 1; else shasum -a 256 "$1" | cut -d ' ' -f 1; fi; }
 [ "$(hash "$root/go.mod")" = 'MODHASH' ] || exit 3
 cat <<'CURRENT_HASHES' | while read -r expected relative; do
CHECKSCURRENT_HASHES
  parent=$relative
  while [ "$parent" != . ]; do [ ! -L "$root/$parent" ] || exit 4; parent=$(dirname "$parent"); done
  [ -f "$root/$relative" ] && [ "$(hash "$root/$relative")" = "$expected" ] || { echo "Changed copy refused: $relative" >&2; exit 4; }
 done
 tmp=$(mktemp -d "${TMPDIR:-/tmp}/shanhai-parity-rollback.XXXXXX")
 trap 'rm -f "$tmp/baseline.tar.gz"; rmdir "$tmp" 2>/dev/null || true' EXIT HUP INT TERM
 if [ "$(uname -s)" = Darwin ]; then decode='-D'; else decode='-d'; fi
 base64 "$decode" > "$tmp/baseline.tar.gz" <<'PAYLOAD'
ENCODED
PAYLOAD
 tar -xzf "$tmp/baseline.tar.gz" -C "$root"
REMOVE
 cat <<'BASELINE_HASHES' | while read -r expected relative; do
RESTORESBASELINE_HASHES
  [ "$(hash "$root/$relative")" = "$expected" ] || exit 5
 done
 printf 'ROLLBACK: accepted 0.1.6 source bytes restored; private account/DATA untouched\\n'
 exit 0
fi
'''.replace('MODHASH',sha(current['go.mod'])).replace('CHECKS',checks).replace('ENCODED',base64.encodebytes(payload.getvalue()).decode().strip()).replace('REMOVE',remove).replace('RESTORES',restores)
 rollback=OUT/'ROLLBACK.sh';rollback.write_text(legacy.replace('set -eu\n','set -eu\n'+mode,1));rollback.chmod(0o755)
 with tarfile.open(OUT/'MODIFIED_FILE.tar.gz','w:gz')as t:
  for n in names:t.add(ROOT/n,arcname=n,recursive=False)
 # A small file-only backing set, never a checkout or a duplicate build tree.
 with tempfile.TemporaryDirectory(prefix='.parity-role-',dir=OUT)as tmp:
  copy=pathlib.Path(tmp);overlay=copy/'overlay.json'
  probe_name='internal/nas/parity_probe_test.go'
  for n,old in prior.items():
   if old is not None:p=copy/n;p.parent.mkdir(parents=True,exist_ok=True);p.write_bytes(old)
  def update_overlay():
   replacements={str(ROOT/n):str(copy/n)if(copy/n).is_file()else ''for n in names if n.endswith('.go')and n!=probe_name}
   # Map the web embed inputs too; go's embed uses the backing source tree.
   for n in names:
    if n.startswith('internal/nas/web/'):replacements[str(ROOT/n)]=str(copy/n)if(copy/n).is_file()else ''
   for n in names:
    if n.startswith('internal/nas/web/') and not(copy/n).is_file():
     replacements[str(ROOT/n)]=str(ROOT/n)
   overlay.write_text(json.dumps({'Replace':replacements}))
  # Keep immutable current embedded vendor assets available to both probes;
  # the baseline's own route determines whether they can be served.
  for n in names:
   if n.startswith('internal/nas/web/')and not(copy/n).exists():p=copy/n;p.parent.mkdir(parents=True,exist_ok=True);p.write_bytes(current[n])
  def hashes():return {n:sha((copy/n).read_bytes())if(copy/n).is_file()else None for n in delta if n!=probe_name and not n.startswith('internal/nas/web/')}
  update_overlay();command=['go','test','-overlay',str(overlay),'./internal/nas','-run','^TestParityTransactionProbe$','-count=1','-v']
  baseline_hashes={n:sha(old)if old is not None else None for n,old in delta.items()};baseline=run(command,'BASELINE_PARITY',{'CGO_ENABLED':'0'});assert 'NETWORK=404 NODE=404 BACKUP=404 VENDOR=404'in baseline['stdout']
  # Construct modified solely by applying the delivered patch.
  for n,old in delta.items():
   if old is None and(copy/n).exists():(copy/n).unlink()
  run(['patch','-p1','--batch','-i',patch], 'APPLY_PARITY_DIFF',cwd=copy)
  assert not [n for n in names if not (copy/n).is_file() or (copy/n).read_bytes()!=current[n]], [n for n in names if not (copy/n).is_file() or (copy/n).read_bytes()!=current[n]]
  update_overlay();modified=run(command,'MODIFIED_PARITY',{'CGO_ENABLED':'0'});assert 'NETWORK=200 NODE=200 BACKUP=200 VENDOR=200'in modified['stdout']
  run([rollback,'--parity-previous',copy],'ROLLBACK_PARITY_BYTES')
  assert {n:sha((copy/n).read_bytes())if(copy/n).is_file()else None for n in delta}==baseline_hashes,'baseline byte hashes did not restore'
  update_overlay();restored=run(command,'ROLLBACK_PARITY',{'CGO_ENABLED':'0'});assert 'NETWORK=404 NODE=404 BACKUP=404 VENDOR=404'in restored['stdout']
  run(['patch','-p1','--batch','-i',patch],'REAPPLY_PARITY_DIFF',cwd=copy)
  update_overlay();reapplied=run(command,'REAPPLIED_PARITY',{'CGO_ENABLED':'0'});assert 'NETWORK=200 NODE=200 BACKUP=200 VENDOR=200'in reapplied['stdout']
  assert not [n for n in names if not (copy/n).is_file() or (copy/n).read_bytes()!=current[n]], [n for n in names if not (copy/n).is_file() or (copy/n).read_bytes()!=current[n]]
 report={'target':str(ROOT),'base':BASE,'changedFields':['ServeHTTP.static embedded vendor routes','route api/network api/node api/backup/export','per-user network proxy and plugin transport','VLC conversion capability relay'],'sameCommand':command,'BASELINE':baseline,'MODIFIED':modified,'ROLLBACK':restored,'REAPPLIED':reapplied,'restoredHashesEqualBaseline':True,'baselineHashes':baseline_hashes,'sourceFileCount':len(names),'changedFileCount':len(delta),'scope':'working parity snapshot, NOT frozen or fully accepted 0.1.7'}
 (OUT/'candidate-transaction-0.1.7.json').write_text(json.dumps(report,indent=2)+'\n')
 # Reopen every native role after execution and report its real identity.
 for name in ['MODIFIED_FILE.tar.gz','DIFF_FILE.patch','VERIFICATION.txt','ROLLBACK.sh']:
  p=OUT/name;data=p.read_bytes();print(json.dumps({'role':name,'path':str(p),'sha256':sha(data),'bytes':len(data)}))
 with tarfile.open(OUT/'MODIFIED_FILE.tar.gz')as t:assert len(t.getmembers())==len(names)
 assert subprocess.run(['sh','-n',rollback]).returncode==0
if __name__=='__main__':transaction()
