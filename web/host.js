'use strict';
const secret=location.hash.slice(1)||sessionStorage.getItem('cutlink');
if(secret)sessionStorage.setItem('cutlink',secret);
history.replaceState(null,'','/');
const local=(path,data)=>post(path,data,secret);
let info,stream,pc,channel,busy=false,sharing=false,controls=false,waiting,queue=[],sending=false,starting=false;
let errors=0;
let firstPoll=true,viewer="";
let surface='monitor';
function renderAddresses(urls){
 const list=$('urls');
 const key=JSON.stringify(urls);
 if(list.dataset.urls===key)return;
 list.dataset.urls=key;
 list.replaceChildren(...urls.map(url=>{
  const btn=document.createElement('button'),text=document.createElement('span'),action=document.createElement('span');
  btn.type='button';btn.className='copyLink';btn.title='Copy this address to your Windows clipboard';
  text.textContent=url;action.textContent='Copy link';action.setAttribute('role','status');btn.append(text,action);
  let timeout;
  btn.onclick=async()=>{
   clearTimeout(timeout);
   let copied=false;
   try{await navigator.clipboard.writeText(url);copied=true}
   catch{
    const selection=window.getSelection(),range=document.createRange();
    range.selectNodeContents(text);selection.removeAllRanges();selection.addRange(range);
    try{copied=document.execCommand('copy')}catch{}
    if(copied)selection.removeAllRanges();
   }
   action.textContent=copied?'Copied!':'Press Ctrl+C';
   btn.classList.toggle('copied',copied);
   timeout=setTimeout(()=>{action.textContent='Copy link';btn.classList.remove('copied')},2200);
  };
  return btn;
 }));
}

function show(){
 if(!info)return;
 $('editor').textContent=({front:'Ready for input',open:'Running. Bring Resolve forward for control.',closed:'Start Resolve before editing.'})[info.resolve];
 $('launch').textContent=info.resolve==='closed'?'Open Resolve':'Focus Resolve';
 $('share').disabled=starting||!info.online;
 $('share').textContent=sharing?'Stop sharing':'Share screen';
 $('share').className=sharing?'red':'mint';
 const source={window:'a window',monitor:'your screen',browser:'a tab'}[surface];
 $('how').textContent=sharing?'Sharing '+source+(stream?.getAudioTracks().length?' with audio.':'.'):'Choose Resolve or its display. The link grants one session.';
 $('control').disabled=sharing||starting;
 $('control').parentElement.hidden=sharing&&surface==='browser';
 const links=sharing&&!pc&&!info.pending?info.urls:[];
 renderAddresses(links);
 $('urls').hidden=!links.length;
 const sec=Math.max(0,info.ttl||0);
 const remaining=Math.floor(sec/60)+'m '+String(sec%60).padStart(2,'0')+'s';
 const connected=pc?.connectionState==='connected';
 $('step').textContent=connected?'Connected to '+viewer:pc||info.pending?'Connecting to your Chromebook…':links.length?'Open this private link in Chrome':sharing?'Creating your link…':'Your private link will appear here';
 $('explain').textContent=!info.online?'Connect to home Wi-Fi and restart CutLink.':connected?(controls?'Control is available while Resolve is in front.':'View only.'):(pc||info.pending)?'Your request reached the PC. Starting the stream.':links.length?'Click to copy. One use only. Expires in '+remaining+'.':'Start sharing, then open the link on your Chromebook. No PIN or second approval.';
}
function reportState(){
 if(channel?.readyState==='open')channel.send(JSON.stringify({focus:info.resolve==='front',controls,audio:!!stream?.getAudioTracks().length}));
}
async function poll(){
 try{
  const data=await local('tick');errors=0;
  info=data;
  if(firstPoll){firstPoll=false;if(info.sharing)await stop('Previous connection ended. Share again to reconnect.')}
  if(!busy&&sharing&&!starting){
   if(!info.sharing)await stop('Sharing ended or the link expired. Click Share screen to create a new link.');
   else if(info.pending&&!pc)void answer(info.pending);
  }
  show();reportState();
 }catch(e){
  if(++errors>=3){if(stream)await stop('');note('The Windows app stopped responding. Close this window and reopen CutLink.');return}
 }
 setTimeout(poll,750);
}
async function launch(){
 $('launch').disabled=true;
 try{await local('open');note('')}catch(e){note(e.message)}
 setTimeout(()=>{$('launch').disabled=false},3000);
}
$('launch').onclick=launch;
$('share').onclick=async()=>{
 if(sharing){await stop('Sharing stopped.');return}
 if(starting)return;
 starting=true;note('');show();
 try{
  if(!navigator.mediaDevices?.getDisplayMedia)throw Error('Screen capture is unavailable. Reopen the Windows app using Edge or Chrome.');
  stream=await navigator.mediaDevices.getDisplayMedia({video:{frameRate:{ideal:30,max:30},displaySurface:'window'},audio:true,systemAudio:'include',monitorTypeSurfaces:'include',selfBrowserSurface:'exclude',surfaceSwitching:'exclude'});
  const track=stream.getVideoTracks()[0],settings=track.getSettings();
  surface=settings.displaySurface==='window'?'window':settings.displaySurface==='browser'?'browser':'monitor';
  track.contentHint='detail';
  track.onended=()=>stop('Screen sharing ended.');
  controls=$('control').checked&&surface!=='browser';
  await local('start',{surface,controls});
  sharing=true;
 }catch(e){await stop(e.name==='NotAllowedError'?'Sharing canceled. Select Share screen to try again.':e.message)}
 finally{starting=false;show()}
};
async function stop(message){
 clearTimeout(waiting);sharing=false;viewer='';queue=[];controls=false;
 if(info){info.urls=[];info.pending=null}
 const old=pc;pc=null;channel=null;old?.close();
 stream?.getTracks().forEach(t=>t.stop());stream=null;
 show();note(message);
 try{await local('stop')}catch{}
}
async function flush(){
 if(sending)return;
 sending=true;
 try{while(queue.length&&pc&&controls){await local('events',queue.splice(0,60))}}
 catch{if(pc)await stop('Controls disconnected. Start sharing again.')}
 finally{sending=false}
}
function onInput(ev){
 if(!controls||typeof ev.data!=='string'||ev.data.length>250)return;
 let data;try{data=JSON.parse(ev.data)}catch{return}
 if(!data||typeof data.kind!=='string')return;
 if(queue.at(-1)?.kind==='move'&&data.kind==='move')queue.pop();
 if(queue.length>120){queue=[{kind:'release'}];return}
 queue.push(data);flush();
}
async function answer(request){
 if(busy||!stream||pc||!sharing)return;
 busy=true;viewer=request.address;
 try{
  const c=pc=peer();show();
  c.ondatachannel=e=>{
   if(c!==pc||e.channel.label!=='controls'||channel){e.channel.close();return}
   channel=e.channel;channel.onmessage=onInput;channel.onopen=reportState;
   channel.onclose=()=>{if(c===pc)stop('Chromebook disconnected.')};reportState();
  };
  c.onconnectionstatechange=()=>{
   if(c!==pc)return;
   if(c.connectionState==='connected'){clearTimeout(waiting);show()}
   if(['failed','disconnected','closed'].includes(c.connectionState))stop('Connection ended. You can start a new session.');
  };
  await c.setRemoteDescription({type:'offer',sdp:request.sdp});
  for(const track of stream.getTracks())c.addTrack(track,stream);
  const sdp=await gather(c,await c.createAnswer());
  if(pc!==c)return;
  await local('answer',{id:request.id,sdp});if(pc!==c)return;
  waiting=setTimeout(()=>{if(c===pc&&c.connectionState!=='connected')stop('Connection timed out. Check the private network firewall and Wi-Fi.')},23000);
  if(controls&&info.resolve!=='closed')await launch();
 }catch(e){await stop(e.message)}
 finally{busy=false}
};
window.addEventListener('pagehide',()=>{
 stream?.getTracks().forEach(t=>t.stop());pc?.close();
 fetch('/stop',{method:'POST',keepalive:true,headers:{'Content-Type':'application/json','X-Host':secret},body:'{}'}).catch(()=>{});
});
poll();
