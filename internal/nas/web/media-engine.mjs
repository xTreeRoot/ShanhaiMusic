/** 只播放认证媒体句柄：原生格式直连，HLS/DASH 使用已核验且随包提供的 MSE 适配器；不把平台请求头交给浏览器。 */
export const mountMedia=(element,url,type='',onError=()=>{},autoplay=false)=>{
 let disposed=false,engine;const failed=()=>{if(!disposed)onError(Error(`浏览器无法解码媒体（${element.error?.code||'unknown'}）`))};element.addEventListener('error',failed);const format=String(type).toLowerCase();
 const native=()=>{if(disposed)return;element.src=url;element.load();if(autoplay)void element.play().catch(onError);};
 if(/hls|m3u8|mpegurl/.test(format)&&!element.canPlayType?.('application/vnd.apple.mpegurl')){
  void import('./vendor/hls.min.mjs').then(({default:Hls})=>{
   if(disposed)return;if(!Hls.isSupported()){onError(Error('此浏览器没有可用的 HLS 解码能力'));return}
   engine=new Hls({enableWorker:false,lowLatencyMode:true});let recovered=false;
   engine.on(Hls.Events.ERROR,(_,data)=>{if(!data.fatal)return;if(data.type===Hls.ErrorTypes.MEDIA_ERROR&&!recovered){recovered=true;engine.recoverMediaError();return};onError(Error(`HLS 播放失败：${data.details||data.type}`));});
   engine.on(Hls.Events.MANIFEST_PARSED,()=>{if(autoplay&&!disposed)void element.play().catch(onError)});engine.attachMedia(element);engine.loadSource(url);
  }).catch(onError);
 }else if(/dash|mpd/.test(format)){
  void import('./vendor/dash.all.min.mjs').then(()=>{
   if(disposed)return;const dash=globalThis.dashjs;if(!dash?.MediaPlayer){onError(Error('DASH 播放组件未能加载'));return};engine=dash.MediaPlayer().create();
   engine.updateSettings({debug:{logLevel:0}});engine.on(dash.MediaPlayer.events.ERROR,(event)=>onError(Error(`DASH 播放失败：${event.error?.message||event.error?.code||'unknown'}`)));engine.initialize(element,url,autoplay);
  }).catch(onError);
 }else native();
 return{destroy(){disposed=true;element.removeEventListener('error',failed);if(engine?.destroy)engine.destroy();else engine?.reset?.();},subtitleTracks(){return engine?.subtitleTracks||[];},selectSubtitle(index){if(engine&&'subtitleTrack'in engine)engine.subtitleTrack=index;else if(engine?.setTextTrack)engine.setTextTrack(index);}};
};
