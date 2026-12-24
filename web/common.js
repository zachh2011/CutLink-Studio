'use strict';
const $=id=>document.getElementById(id);
const note=s=>{$('msg').textContent=s};
async function post(path,obj={},token=''){
 const headers={'Content-Type':'application/json'};
 if(token)headers['X-Host']=token;
 const res=await fetch('/'+path,{method:'POST',headers,body:JSON.stringify(obj),cache:'no-store'});
 if(!res.ok)throw Error(await res.text());
 return res.json();
}
async function gather(pc,description){
 await pc.setLocalDescription(description);
 if(pc.iceGatheringState!=='complete')await new Promise(resolve=>{
  const done=()=>{pc.removeEventListener('icegatheringstatechange',onChange);clearTimeout(timeout);resolve()};
  const onChange=()=>{if(pc.iceGatheringState==='complete')done()};
  const timeout=setTimeout(done,5000);pc.addEventListener('icegatheringstatechange',onChange);onChange();
 });
 if(!pc.localDescription?.sdp.includes('a=candidate:'))throw Error('No network path found. Check your Wi-Fi, then reconnect.');
 return pc.localDescription.sdp;
}
function peer(){
 if(!window.RTCPeerConnection)throw Error('Please use Chrome or Edge with WebRTC enabled.');
 return new RTCPeerConnection({iceServers:[],bundlePolicy:'max-bundle'});
}
