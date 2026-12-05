/** 在 QuickJS 中加载实际四端 ZIP 与只读移动端 bootstrap；验证 JS 合同，不冒充设备或真实账号验收。 */
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs/promises';
import { createRequire } from 'node:module';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const root=path.resolve(path.dirname(fileURLToPath(import.meta.url)),'..');
const inventory=JSON.parse(await fs.readFile(process.env.SHANHAI_UNIVERSAL_PACKAGE_INDEX||path.join(root,'work/nas-integration/plugin-four-in-one-packages.json'),'utf8'));
const require=createRequire(path.join(root,'../mygo-ximalaya/package.json'));
const {getQuickJS}=require('quickjs-emscripten');
const engine=await getQuickJS(),reports=[];
const bootstrapPath='ios/Sources/MBFoundation/Resources/PluginBootstrap.js';
for(const [platform,ref] of [['ios',process.env.SHANHAI_IOS_REF||'ios'],['android',process.env.SHANHAI_ANDROID_REF||'origin/android']]){
  const commit=execFileSync('git',['rev-parse',ref],{cwd:root,encoding:'utf8'}).trim();
  let bootstrap=execFileSync('git',['show',`${commit}:${bootstrapPath}`],{cwd:root,encoding:'utf8'});
  if(platform==='android'){
    // Match PluginRuntime.kt's existing bootstrap platform substitution.
    assert.equal(bootstrap.split('platform: "ios"').length,2);
    bootstrap=bootstrap.replace('platform: "ios"','platform: "android"');
  }
  for(const pkg of inventory){
    const payload=JSON.parse(execFileSync('python3',['-c','import json,sys,zipfile; z=zipfile.ZipFile(sys.argv[1]); print(json.dumps({"source":z.read("index.js").decode(),"manifest":json.loads(z.read("plugin.json"))}))',pkg.path],{encoding:'utf8',maxBuffer:8*1024*1024}));
    const storage=new Map();let requests=0;
    const run=async(restarted)=>{
      const vm=engine.newContext(),deadline=Date.now()+8000;
      vm.runtime.setMemoryLimit(256*1024*1024);vm.runtime.setMaxStackSize(1024*1024);vm.runtime.setInterruptHandler(()=>Date.now()>deadline);
      const evaluate=(source,name='contract.js',options={})=>vm.unwrapResult(vm.evalCode(source,name,options));
      try{
        const bridge=vm.newFunction('__host',(operation,args)=>{
          const op=vm.getString(operation),values=vm.dump(args);let value=null;
          switch(op){
            case 'storage.get':value=storage.get(values[0])??null;break;
            case 'storage.set':storage.set(values[0],structuredClone(values[1]));break;
            case 'storage.remove':storage.delete(values[0]);break;
            case 'setting':value='';break;
            case 't':value=values[0];break;
            case 'language':value='zh-CN';break;
            case 'console':case 'prompt':break;
            case 'md5':value=createHash('md5').update(values[0]).digest('hex');break;
            case 'url':{const u=new URL(values[0],values[1]);value=Object.fromEntries(['protocol','host','hostname','port','pathname','search','hash','href','username','password'].map(k=>[k,u[k]]));break;}
            case 'base64.encode':value=Buffer.from(values[0],'binary').toString('base64');break;
            case 'base64.decode':value=Buffer.from(values[0],'base64').toString('binary');break;
            default:throw Error('unhandled actual bootstrap operation: '+op);
          }
          return vm.unwrapResult(vm.evalCode('('+JSON.stringify({value})+')'));
        });vm.setProp(vm.global,'__host',bridge);bridge.dispose();
        const request=vm.newFunction('__request',()=>{requests++;throw Error('no external request permitted in offline compatibility test');});vm.setProp(vm.global,'__request',request);request.dispose();
        evaluate(bootstrap,'actual-mobile-bootstrap.js').dispose();
        const exported=evaluate(payload.source,'index.js',{type:'module'});vm.setProp(vm.global,'plugin',exported);exported.dispose();
        evaluate(`globalThis.done=false;globalThis.failure=null;globalThis.result=null; (async()=>{try{result=await plugin.account();${pkg.id==='bittorrent'?`if(!${restarted})await plugin.resourceLibrary({action:'createFolder',name:'Mobile contract folder'});result=await plugin.resourceLibrary({action:'snapshot'});`:`if(!${restarted})await plugin.signOut();`}done=true;}catch(error){failure=String(error);done=true;}})();`).dispose();
        for(let i=0;i<1000;i++){
          const pending=vm.runtime.executePendingJobs();if(pending.error){const err=vm.dump(pending.error);pending.error.dispose();throw Error(JSON.stringify(err));}
          const done=evaluate('done');const ready=vm.dump(done);done.dispose();if(ready)break;
          if(i===999)throw Error('plugin promise never completed');
        }
        const failure=evaluate('failure');assert.equal(vm.dump(failure),null,`${platform}/${pkg.id}`);failure.dispose();
        const result=evaluate('JSON.stringify(result)');const value=JSON.parse(vm.getString(result));result.dispose();
        if(pkg.id==='bittorrent')assert.equal(value.folders[0]?.name,'Mobile contract folder');else assert.equal(value,null);
      }finally{vm.dispose();}
    };
    await run(false);const fingerprint=JSON.stringify([...storage]);await run(true);assert.equal(JSON.stringify([...storage]),fingerprint);assert.equal(requests,0);
    const report={platform,id:pkg.id,version:pkg.version,packageSHA256:pkg.sha256,bootstrapCommit:commit,bootstrapSHA256:createHash('sha256').update(bootstrap).digest('hex'),actualQuickJSModule:true,emptyAccount:true,restartStorage:true,externalRequests:requests,scope:'actual JS bootstrap contract only; native UI/engine/platform login not tested'};reports.push(report);console.log(`PASS ${platform}/${pkg.id}: actual QuickJS + host bootstrap, account/storage/restart, external requests=0`);
  }
}
const destination=path.join(root,'work/nas-integration/plugin-four-in-one-mobile-bootstrap.json');await fs.writeFile(destination,JSON.stringify(reports,null,2)+'\n');
