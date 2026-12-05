/** 承接插件现有 webSignIn：隔离远端网页登录页与有边界的手动 Cookie 提交，不读取其他应用或浏览器资料。 */
import {requestApi,el,button,toast} from './api.mjs';
export const showWebLogin=(source,id,challenge,parent)=>{
 const root=el('section','section'),head=el('h3','','网页登录'),destination=el('p','subtitle',`Cookie 仅交给当前插件，作用地址：${challenge.cookiesOf}`);
 root.append(head,destination);parent.append(root);let closed=false,timer;
 const data={source,id,challenge:challenge.id};
 const send=(extra)=>requestApi('signin-page',{...data,...extra});
 if(challenge.browser){
  const screen=el('img','login-screen');screen.alt='隔离网页登录页面';screen.width=900;screen.height=700;screen.draggable=false;
  const imageURL=new URL('./api/signin-page',document.baseURI);for(const [k,v]of Object.entries(data))imageURL.searchParams.set(k,v);
  const refresh=()=>{if(closed)return;imageURL.searchParams.set('frame',String(Date.now()));screen.src=imageURL.href;timer=setTimeout(refresh,1200);};
  screen.addEventListener('click',(event)=>{const rect=screen.getBoundingClientRect();void send({action:'click',x:(event.clientX-rect.left)*900/rect.width,y:(event.clientY-rect.top)*700/rect.height}).catch(e=>toast(e.message));});
  const input=el('input');input.type='password';input.autocomplete='off';input.setAttribute('aria-label','发送到隔离登录页的文字');
  const controls=el('div','actions');controls.append(input,button('输入文字',async()=>{const text=input.value;input.value='';if(text)await send({action:'text',text});}));
  for(const [label,key]of [['回车','Enter'],['Tab','Tab'],['退格','Backspace'],['取消键','Escape']])controls.append(button(label,()=>send({action:'key',key})));
  controls.append(button('向下滚动',()=>send({action:'scroll',y:500})),button('向上滚动',()=>send({action:'scroll',y:-500})));
  root.append(screen,controls);refresh();
 } else root.append(el('p','subtitle','未配置隔离网页登录引擎。可以导入本人会话 Cookie；不会读取桌面或系统浏览器账号。'));
 const details=el('details'),summary=el('summary','','导入本人 Cookie'),field=el('textarea');field.setAttribute('aria-label','本人会话 Cookie');field.autocomplete='off';field.spellcheck=false;
 const required=el('p','subtitle',`需包含：${challenge.until.join('、')}。不要填写其他平台的 Cookie。`);
 details.append(summary,required,field,button('提交给当前插件',async()=>{const cookie=field.value;field.value='';await requestApi('signin-cookie',{...data,cookie});toast('已交给插件验证，等待账号结果');}));root.append(details);
 return()=>{closed=true;clearTimeout(timer);root.remove();};
};
