#!/usr/bin/env python3
"""Extend the same native roles with a 0.1.7 -> desktop-style UI transaction."""
import base64,difflib,hashlib,io,json,os,pathlib,shlex,subprocess,tarfile,tempfile
ROOT=pathlib.Path(__file__).resolve().parents[1];OUT=ROOT/'work/nas-integration';REV=OUT/'revisions/ui-0.1.8'
sha=lambda b:hashlib.sha256(b).hexdigest()
def readtar(path):
 with tarfile.open(path) as t:return {m.name:t.extractfile(m).read() for m in t if m.isfile()}
def command(args,label,env=None,cwd=ROOT):
 r=subprocess.run(list(map(str,args)),cwd=cwd,env={**os.environ,**(env or {})},text=True,capture_output=True)
 record={'command':list(map(str,args)),'cwd':str(cwd),'stdout':r.stdout,'stderr':r.stderr,'exitStatus':r.returncode}
 with (OUT/'VERIFICATION.txt').open('a') as f:f.write('\n'+label+'\n'+json.dumps(record,ensure_ascii=False,indent=2)+'\n')
 print(label,r.returncode,r.stdout[-700:],r.stderr[-200:]);assert r.returncode==0,label;return record
prior_roles=readtar(REV/'roles-before.tar.gz')
with tarfile.open(fileobj=io.BytesIO(prior_roles['MODIFIED_FILE.tar.gz'])) as t:prior={m.name:t.extractfile(m).read() for m in t if m.isfile()}
# Freeze 0.1.7's accepted source rather than treating partially edited UI as pristine.
names=set(prior)
for folder in ['internal/nas/web']:
 names.update(p.relative_to(ROOT).as_posix() for p in (ROOT/folder).rglob('*') if p.is_file())
names.update(['internal/nas/fusion_library.go','internal/nas/fusion_library_test.go','internal/nas/nodes_test.go','scripts/test-nas-shell.mjs','scripts/test-nas-cdn.mjs','scripts/test-nas-browser.mjs','scripts/test-nas-remote.mjs','scripts/test-nas-discovery.mjs','scripts/verify-nas-ui.py'])
names.update(['internal/nas/login_browser.go','internal/nas/websignin.go','internal/nas/websignin_test.go','internal/nas/html_policy_probe_test.go','internal/nas/universal_plugins_test.go','internal/plugin/websignin_html_test.go','scripts/test-nas-now.mjs','scripts/test-universal-plugin-bootstrap.mjs','scripts/verify-universal-plugin-roles.py','plugins/README.md'])
# Files omitted by the earlier role archive may still belong to its Git base.
for n in names:
 if n not in prior:
  r=subprocess.run(['git','show','262daac8939acca8b550494e28e83eea5fdb65af:'+n],cwd=ROOT,capture_output=True)
  if r.returncode==0:prior[n]=r.stdout
current={n:(OUT/'plugin-candidates'/n.removeprefix('external-plugin-candidates/')).read_bytes() if n.startswith('external-plugin-candidates/') else (ROOT/n).read_bytes() for n in sorted(names)}
delta={n:prior.get(n) for n in current if prior.get(n)!=current[n]}
# Extend the original baseline patch, preserving the independent plugin source payloads.
patch=OUT/'DIFF_FILE.patch'
with patch.open('w') as f:
 for n,data in current.items():
  old=None
  if not n.startswith('external-plugin-candidates/'):
   r=subprocess.run(['git','show','262daac8939acca8b550494e28e83eea5fdb65af:'+n],cwd=ROOT,capture_output=True)
   if r.returncode==0:old=r.stdout
  if old==data:continue
  f.write(f'diff --git a/{n} b/{n}\n')
  if old is None:f.write('new file mode 100644\n')
  for line in difflib.unified_diff((old or b'').decode().splitlines(keepends=True),data.decode().splitlines(keepends=True),fromfile='a/'+n if old is not None else '/dev/null',tofile='b/'+n):
   f.write(line)
   if not line.endswith('\n'):f.write('\n\\ No newline at end of file\n')
# A separate focused diff reconstructs only this revision on the accepted snapshot.
ui_patch=REV/'ui.patch'
with ui_patch.open('w') as f:
 for n,old in delta.items():
  f.write(f'diff --git a/{n} b/{n}\n')
  if old is None:f.write('new file mode 100644\n')
  f.writelines(difflib.unified_diff((old or b'').decode().splitlines(keepends=True),current[n].decode().splitlines(keepends=True),fromfile='a/'+n if old is not None else '/dev/null',tofile='b/'+n))
payload=io.BytesIO()
with tarfile.open(fileobj=payload,mode='w:gz') as t:
 for n,old in delta.items():
  if old is not None:
   i=tarfile.TarInfo(n);i.size=len(old);i.mode=0o644;t.addfile(i,io.BytesIO(old))
checks=''.join(sha(current[n])+' '+n+'\n' for n in delta)
remove='\n'.join(' rm -f -- "$root/'+n+'"' for n,old in delta.items() if old is None)
restores=''.join(sha(old)+' '+n+'\n' for n,old in delta.items() if old is not None)
mode='''if [ "$#" -eq 2 ] && [ "$1" = --ui-previous ]; then
 root=$(CDPATH='' cd -- "$2" && pwd -P)
 [ "$root" != / ] || exit 2
 hash() { if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d ' ' -f 1; else shasum -a 256 "$1" | cut -d ' ' -f 1; fi; }
 cat <<'UI_CURRENT' | while read -r expected relative; do
CHECKSUI_CURRENT
 part=$relative
 while [ "$part" != . ]; do [ ! -L "$root/$part" ] || exit 3; part=$(dirname "$part"); done
 [ -f "$root/$relative" ] && [ "$(hash "$root/$relative")" = "$expected" ] || { echo "Changed copy refused: $relative" >&2; exit 4; }
 done
 tmp=$(mktemp -d "${TMPDIR:-/tmp}/shanhai-ui-rollback.XXXXXX")
 trap 'rm -f "$tmp/baseline.tar.gz"; rmdir "$tmp" 2>/dev/null || true' EXIT HUP INT TERM
 if [ "$(uname -s)" = Darwin ]; then flag=-D; else flag=-d; fi
 base64 "$flag" > "$tmp/baseline.tar.gz" <<'UI_PAYLOAD'
ENCODED
UI_PAYLOAD
 tar -xzf "$tmp/baseline.tar.gz" -C "$root"
REMOVE
 cat <<'UI_RESTORED' | while read -r expected relative; do
RESTORESUI_RESTORED
 [ "$(hash "$root/$relative")" = "$expected" ] || exit 5
 done
 printf 'ROLLBACK: frozen 0.1.7 source restored; no account DATA touched\\n'
 exit 0
fi
'''.replace('CHECKS',checks).replace('ENCODED',base64.encodebytes(payload.getvalue()).decode().strip()).replace('REMOVE',remove).replace('RESTORES',restores)
rollback=OUT/'ROLLBACK.sh';rollback.write_text(prior_roles['ROLLBACK.sh'].decode().replace('set -eu\n','set -eu\n'+mode,1));rollback.chmod(0o755)
with tarfile.open(OUT/'MODIFIED_FILE.tar.gz','w:gz') as t:
 for n,data in current.items():
  i=tarfile.TarInfo(n);i.size=len(data);i.mode=0o755 if n.startswith('scripts/') else 0o644;t.addfile(i,io.BytesIO(data))
with tempfile.TemporaryDirectory(prefix='.ui-role-',dir=OUT) as directory:
 copy=pathlib.Path(directory);overlay=copy/'overlay.json'
 for n,old in prior.items():
  p=copy/n;p.parent.mkdir(parents=True,exist_ok=True);p.write_bytes(old)
 def make_overlay():
  replace={}
  for n in delta:
   if n.endswith('.go') or n.startswith('internal/nas/web/'):
    replace[str(ROOT/n)]=str(copy/n) if (copy/n).is_file() else ''
  # The same new black-box probe runs at every state.
  replace[str(ROOT/'internal/nas/fusion_library_test.go')]=str(ROOT/'internal/nas/fusion_library_test.go')
  replace[str(ROOT/'internal/nas/html_policy_probe_test.go')]=str(ROOT/'internal/nas/html_policy_probe_test.go')
  overlay.write_text(json.dumps({'Replace':replace}))
 make_overlay();args=['go','test','-overlay',overlay,'./internal/nas','-run','^TestFusionLibraryTransactionProbe$','-count=1','-v']
 baseline=command(args,'BASELINE_UI',{'CGO_ENABLED':'0'});baseline_cdn=command(['node',ROOT/'scripts/test-nas-cdn.mjs'],'BASELINE_CDN',{'NAS_PLUGIN_ROOT':str(copy/'external-plugin-candidates')});assert 'MEDIA_FALLBACK=untrusted.edge.mountaintoys.cn' in baseline_cdn['stdout'];assert 'LINKED=0 MERGED_TRACKS=0' in baseline['stdout']
 html_args=['go','test','-overlay',overlay,'./internal/nas','-run','^TestHTMLPolicyTransactionProbe$','-count=1','-v']
 baseline_html=command(html_args,'BASELINE_HTML_POLICY',{'CGO_ENABLED':'0'});assert 'HTML_POLICY=false' in baseline_html['stdout']
 baseline_now=command(['node',ROOT/'scripts/test-nas-now.mjs','--probe'],'BASELINE_NOW',{'NAS_SOURCE_ROOT':str(copy),'NODE_OPTIONS':'--experimental-vm-modules'});assert 'NOW_WITHOUT_LYRICS=false' in baseline_now['stdout']
 baseline_video=command(['node',ROOT/'scripts/test-nas-player.mjs','--video-probe'],'BASELINE_VIDEO',{'NAS_SOURCE_ROOT':str(copy),'NODE_OPTIONS':'--experimental-vm-modules'});assert 'VIDEO_LOADS=2' in baseline_video['stdout']
 baseline_restore=command(['node',ROOT/'scripts/test-nas-player.mjs','--restore-probe'],'BASELINE_RESTORE',{'NAS_SOURCE_ROOT':str(copy),'NODE_OPTIONS':'--experimental-vm-modules'});assert 'RESTORE_REQUESTS=2' in baseline_restore['stdout']
 command(['patch','-p1','--batch','-i',ui_patch],'APPLY_UI_PATCH',cwd=copy)
 assert all((copy/n).read_bytes()==data for n,data in current.items())
 make_overlay();modified=command(args,'MODIFIED_UI',{'CGO_ENABLED':'0'});modified_cdn=command(['node',ROOT/'scripts/test-nas-cdn.mjs'],'MODIFIED_CDN',{'NAS_PLUGIN_ROOT':str(copy/'external-plugin-candidates')});assert 'MEDIA_FALLBACK=media.bilivideo.com' in modified_cdn['stdout'];assert 'LINKED=1 MERGED_TRACKS=2' in modified['stdout']
 modified_html=command(html_args,'MODIFIED_HTML_POLICY',{'CGO_ENABLED':'0'});assert 'HTML_POLICY=true' in modified_html['stdout']
 modified_now=command(['node',ROOT/'scripts/test-nas-now.mjs','--probe'],'MODIFIED_NOW',{'NAS_SOURCE_ROOT':str(copy),'NODE_OPTIONS':'--experimental-vm-modules'});assert 'NOW_WITHOUT_LYRICS=true' in modified_now['stdout']
 modified_video=command(['node',ROOT/'scripts/test-nas-player.mjs','--video-probe'],'MODIFIED_VIDEO',{'NAS_SOURCE_ROOT':str(copy),'NODE_OPTIONS':'--experimental-vm-modules'});assert 'VIDEO_LOADS=1 METADATA_ARMED=true' in modified_video['stdout']
 modified_restore=command(['node',ROOT/'scripts/test-nas-player.mjs','--restore-probe'],'MODIFIED_RESTORE',{'NAS_SOURCE_ROOT':str(copy),'NODE_OPTIONS':'--experimental-vm-modules'});assert 'RESTORE_REQUESTS=1' in modified_restore['stdout']
 command([rollback,'--ui-previous',copy],'ROLLBACK_UI_BYTES')
 assert all((copy/n).read_bytes()==old if old is not None else not(copy/n).exists() for n,old in delta.items())
 make_overlay();restored=command(args,'ROLLBACK_UI',{'CGO_ENABLED':'0'});restored_cdn=command(['node',ROOT/'scripts/test-nas-cdn.mjs'],'ROLLBACK_CDN',{'NAS_PLUGIN_ROOT':str(copy/'external-plugin-candidates')});assert restored_cdn['stdout']==baseline_cdn['stdout'];assert 'LINKED=0 MERGED_TRACKS=0' in restored['stdout']
 restored_html=command(html_args,'ROLLBACK_HTML_POLICY',{'CGO_ENABLED':'0'});assert 'HTML_POLICY=false' in restored_html['stdout']
 restored_now=command(['node',ROOT/'scripts/test-nas-now.mjs','--probe'],'ROLLBACK_NOW',{'NAS_SOURCE_ROOT':str(copy),'NODE_OPTIONS':'--experimental-vm-modules'});assert restored_now['stdout']==baseline_now['stdout']
 restored_video=command(['node',ROOT/'scripts/test-nas-player.mjs','--video-probe'],'ROLLBACK_VIDEO',{'NAS_SOURCE_ROOT':str(copy),'NODE_OPTIONS':'--experimental-vm-modules'});assert restored_video['stdout']==baseline_video['stdout']
 restored_restore=command(['node',ROOT/'scripts/test-nas-player.mjs','--restore-probe'],'ROLLBACK_RESTORE',{'NAS_SOURCE_ROOT':str(copy),'NODE_OPTIONS':'--experimental-vm-modules'});assert restored_restore['stdout']==baseline_restore['stdout']
 command(['patch','-p1','--batch','-i',ui_patch],'REAPPLY_UI_PATCH',cwd=copy)
 make_overlay();reapplied=command(args,'REAPPLIED_UI',{'CGO_ENABLED':'0'});reapplied_cdn=command(['node',ROOT/'scripts/test-nas-cdn.mjs'],'REAPPLIED_CDN',{'NAS_PLUGIN_ROOT':str(copy/'external-plugin-candidates')});assert reapplied_cdn['stdout']==modified_cdn['stdout'];assert 'LINKED=1 MERGED_TRACKS=2' in reapplied['stdout']
 reapplied_html=command(html_args,'REAPPLIED_HTML_POLICY',{'CGO_ENABLED':'0'});assert 'HTML_POLICY=true' in reapplied_html['stdout']
 reapplied_now=command(['node',ROOT/'scripts/test-nas-now.mjs','--probe'],'REAPPLIED_NOW',{'NAS_SOURCE_ROOT':str(copy),'NODE_OPTIONS':'--experimental-vm-modules'});assert reapplied_now['stdout']==modified_now['stdout']
 reapplied_video=command(['node',ROOT/'scripts/test-nas-player.mjs','--video-probe'],'REAPPLIED_VIDEO',{'NAS_SOURCE_ROOT':str(copy),'NODE_OPTIONS':'--experimental-vm-modules'});assert reapplied_video['stdout']==modified_video['stdout']
 reapplied_restore=command(['node',ROOT/'scripts/test-nas-player.mjs','--restore-probe'],'REAPPLIED_RESTORE',{'NAS_SOURCE_ROOT':str(copy),'NODE_OPTIONS':'--experimental-vm-modules'});assert reapplied_restore['stdout']==modified_restore['stdout']
 assert all((copy/n).read_bytes()==data for n,data in current.items())
report={'target':str(ROOT),'branch':'nas','BASELINE':baseline,'MODIFIED':modified,'ROLLBACK':restored,'REAPPLIED':reapplied,'CDN':{'BASELINE':baseline_cdn,'MODIFIED':modified_cdn,'ROLLBACK':restored_cdn,'REAPPLIED':reapplied_cdn},'restoredHashesEqualBaseline':True,'changedFiles':list(delta),'baselineSHA256':{n:sha(v) if v is not None else None for n,v in delta.items()},'modifiedSHA256':{n:sha(current[n]) for n in delta}}
report.update(version='0.1.11-unfrozen',HTML_POLICY={'BASELINE':baseline_html,'MODIFIED':modified_html,'ROLLBACK':restored_html,'REAPPLIED':reapplied_html},NOW={'BASELINE':baseline_now,'MODIFIED':modified_now,'ROLLBACK':restored_now,'REAPPLIED':reapplied_now})
report['VIDEO']={'BASELINE':baseline_video,'MODIFIED':modified_video,'ROLLBACK':restored_video,'REAPPLIED':reapplied_video}
report['RESTORE']={'BASELINE':baseline_restore,'MODIFIED':modified_restore,'ROLLBACK':restored_restore,'REAPPLIED':reapplied_restore}
(OUT/'ui-0.1.8-transaction.json').write_text(json.dumps(report,ensure_ascii=False,indent=2)+'\n')
command(['sh','-n',rollback],'ROLLBACK_UI_SYNTAX')
# Verify the cumulative patch reconstructs every source from its original base.
with tempfile.TemporaryDirectory(prefix='.ui-patch-',dir=OUT) as directory:
 copy=pathlib.Path(directory)
 for n in current:
  r=subprocess.run(['git','show','262daac8939acca8b550494e28e83eea5fdb65af:'+n],cwd=ROOT,capture_output=True)
  if r.returncode==0:p=copy/n;p.parent.mkdir(parents=True,exist_ok=True);p.write_bytes(r.stdout)
 command(['patch','-p1','--batch','-i',patch],'FULL_UI_PATCH_RECONSTRUCTION',cwd=copy)
 assert all((copy/n).read_bytes()==data for n,data in current.items())
for name in ['MODIFIED_FILE.tar.gz','DIFF_FILE.patch','VERIFICATION.txt','ROLLBACK.sh']:
 p=OUT/name;data=p.read_bytes();print(json.dumps({'role':name,'path':str(p),'bytes':len(data),'sha256':sha(data)}))
