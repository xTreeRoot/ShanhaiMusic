/** 同输入复验独立插件选择已声明CDN备用流；不调用真实平台，不访问账号。 */
import fs from 'node:fs/promises';
import path from 'node:path';
import {createHash} from 'node:crypto';
const root=process.env.NAS_PLUGIN_ROOT||path.resolve('work/nas-integration/plugin-candidates');
const source=await fs.readFile(path.join(root,'bilibili/index.js'),'utf8');
globalThis.host={t:v=>v,storage:{get:()=>undefined},crypto:{md5:v=>createHash('md5').update(v).digest('hex')}};
globalThis.fetch=async address=>({ok:true,status:200,json:async()=>({code:0,data:
 new URL(address).pathname==='/x/web-interface/view'?{aid:1,cid:2}:
 new URL(address).pathname==='/x/web-interface/nav'?{wbi_img:{img_url:`https://i.example/${'a'.repeat(32)}.png`,sub_url:`https://i.example/${'b'.repeat(32)}.png`}}:
 {dash:{audio:[{base_url:'https://untrusted.edge.mountaintoys.cn/a.m4a',mime_type:'audio/mp4',backup_url:['https://media.bilivideo.com/a.m4a']}]}}
})});
const plugin=await import('data:text/javascript;base64,'+Buffer.from(source).toString('base64'));
const stream=await plugin.stream({id:'BVfixture'});
console.log('MEDIA_FALLBACK='+new URL(stream.url).hostname);
