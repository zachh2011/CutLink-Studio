'use strict';
let pc,dc,timer,allowed=false,focusOK=false,active=false,shown=false;
const video=$('video'),stage=$('stage');
let invite=location.hash.slice(1);
history.replaceState(null,'','/');
function needLink(){
 $('connect').hidden=true;
 $('headline').textContent='Open a new private link';
 $('description').textContent='In CutLink on Windows, choose Share screen, then Copy link. Open the whole link here, including the part after #.';
}
function reset(message){
 const old=pc;pc=null;dc=null;allowed=focusOK=active=shown=false;
 clearTimeout(timer);old?.close();video.srcObject=null;video.muted=true;
 $('workspace').hidden=true;$('pair').hidden=false;$('connect').disabled=false;
 needLink();
 if(invite){$('connect').hidden=false;$('connect').textContent='Try again';$('headline').textContent='Check your network';$('description').textContent='Check that both devices are on the same home network.'}
 note(message);if(document.fullscreenElement)document.exitFullscreen().catch(()=>{});
}
function send(obj){
 if(dc?.readyState==='open'&&(active||obj.kind==='release'))dc.send(JSON.stringify(obj));
}
function update(s){
 allowed=s.controls;focusOK=s.focus;active=allowed&&focusOK;
 $('state').textContent=active?'●  Live control':allowed?'Click Resolve on the PC to enable input':'View only';
 $('audio').disabled=!s.audio;$('audio').textContent=s.audio?(video.muted?'Sound off':'Sound on'):'No audio';
 for(const b of $('tools').children)b.disabled=!active;
}
function connected(){
 if(shown)return;
 shown=true;clearTimeout(timer);
 $('workspace').hidden=false;$('pair').hidden=true;
 stage.focus();video.play().catch(()=>{});
}
$('connect').onclick=async()=>{
 if(!invite||pc)return;
 $('connect').hidden=true;$('connect').disabled=true;note('');
 $('headline').textContent='Connecting to your PC…';
 $('description').textContent='Keep the Windows app open while the stream starts.';
 let c;
 try{
  c=pc=peer();
  const stream=new MediaStream();video.srcObject=stream;
  c.ontrack=e=>{if(pc===c)stream.addTrack(e.track)};
  c.addTransceiver('video',{direction:'recvonly'});
  c.addTransceiver('audio',{direction:'recvonly'});
  dc=c.createDataChannel('controls',{ordered:true});
  dc.onmessage=e=>{if(c===pc){update(JSON.parse(e.data));connected()}};
  dc.onclose=()=>{if(pc===c)reset('Sharing ended on the PC.')};
  c.onconnectionstatechange=()=>{
   if(c===pc&&['disconnected','failed','closed'].includes(c.connectionState))reset('Connection lost. Check Wi-Fi and restart sharing on your PC.');
  };
  const sdp=await gather(c,await c.createOffer());
  if(pc!==c)return;
  const token=invite;invite='';
  const result=await post('pair',{sdp,invite:token});
  if(c!==pc)return;
  $('headline').textContent='Starting stream…';
  timer=setTimeout(()=>{if(c===pc)reset('Could not receive the stream. Check that the devices can reach each other on your home network.')},24000);
  await c.setRemoteDescription({type:'answer',sdp:result.sdp});
 }catch(e){if(!c||pc===c)reset(e.message)}
};
if(invite)$('connect').onclick();else needLink();
window.addEventListener('hashchange',()=>{
 const next=location.hash.slice(1);
 if(!next)return;
 history.replaceState(null,'','/');
 if(pc)reset('');
 invite=next;$('connect').onclick();
});
$('leave').onclick=()=>reset('Disconnected.');
$('audio').onclick=async()=>{
 video.muted=!video.muted;await video.play().catch(()=>{});$('audio').textContent=video.muted?'Sound off':'Sound on';stage.focus();
};
$('fit').onclick=()=>{$('fit').textContent=stage.classList.toggle('native')?'Fit':'1:1';stage.focus()};
$('full').onclick=async()=>{
 try{if(document.fullscreenElement)await document.exitFullscreen();else await $('workspace').requestFullscreen()}catch{$('state').textContent='Use the Chromebook full-screen key.'}
 stage.focus();
};
document.onfullscreenchange=()=>{$('full').textContent=document.fullscreenElement?'Exit full screen':'Full screen'};
for(const b of $('tools').children)b.onclick=()=>{
 const keys=b.dataset.key.split(' ');
 keys.forEach(key=>send({kind:'kd',key}));keys.reverse().forEach(key=>send({kind:'ku',key}));stage.focus();
};
function coords(e){
 const r=video.getBoundingClientRect(),vw=video.videoWidth,vh=video.videoHeight;
 if(!vw||!vh||!r.width||!r.height)return null;
 const f=Math.min(r.width/vw,r.height/vh),w=vw*f,h=vh*f;
 const x=(e.clientX-r.left-(r.width-w)/2)/w,y=(e.clientY-r.top-(r.height-h)/2)/h;
 if(x<0||y<0||x>1||y>1)return null;
 return {x,y};
}
const pressed=new Set();
video.onpointerdown=e=>{
 if(!active||e.button>2)return;
 const xy=coords(e);if(!xy)return;
 e.preventDefault();stage.focus({preventScroll:true});video.setPointerCapture(e.pointerId);pressed.add(e.button);send({kind:'down',...xy,b:e.button});
};
video.onpointerup=e=>{if(pressed.delete(e.button))send({kind:'up',b:e.button})};
video.onpointermove=e=>{const xy=coords(e);if(xy&&dc?.bufferedAmount<16000)send({kind:'move',...xy})};
video.oncontextmenu=e=>e.preventDefault();
video.ondragstart=e=>e.preventDefault();
video.addEventListener('wheel',e=>{
 const xy=coords(e);if(!active||!xy||!e.deltaY)return;
 e.preventDefault();send({kind:'wheel',...xy,b:e.deltaY>0?1:0});
},{passive:false});
const releaseAll=()=>{pressed.clear();send({kind:'release'})};
video.onpointercancel=releaseAll;window.onblur=releaseAll;window.onpagehide=()=>pc?.close();
stage.onblur=releaseAll;
for(const type of ['keydown','keyup'])stage.addEventListener(type,e=>{
 if(!active||e.metaKey||e.altKey||e.code==='Tab'||e.code.startsWith('F')||e.code==='Escape'&&document.fullscreenElement)return;
 if(e.ctrlKey&&['KeyW','KeyT','KeyN','KeyL','KeyR'].includes(e.code))return;
 e.preventDefault();send({kind:type==='keydown'?'kd':'ku',key:e.code});
});
setInterval(async()=>{
 if(!shown||!pc)return;
 try{const reports=await pc.getStats();reports.forEach(r=>{if(r.type==='inbound-rtp'&&r.kind==='video')$('stats').textContent=video.videoWidth+' × '+video.videoHeight+'   '+Math.round(r.framesPerSecond||0)+' fps'})}catch{}
},1200);
