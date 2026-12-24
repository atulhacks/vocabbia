/* Preview sound. Words use the device's own speech voice; where there is none, Bia babbles with a small synthesiser.
   The finished product plays Cartesia audio instead and feeds Bia the real frequency bands. */
{
let ctx,an,data,cur=null;
const S=window.Sound={muted:false,
 ready(){if(S.muted)return null;if(!ctx){const X=window.AudioContext||window.webkitAudioContext;if(!X)return null;ctx=new X();an=ctx.createAnalyser();an.fftSize=512;an.smoothingTimeConstant=.6;data=new Uint8Array(an.frequencyBinCount);an.connect(ctx.destination)}ctx.resume();return ctx},
 boop(f=320){const c=S.ready();if(!c)return;const o=c.createOscillator(),g=c.createGain(),t=c.currentTime;o.frequency.setValueAtTime(f,t);o.frequency.exponentialRampToValueAtTime(f*1.9,t+.09);g.gain.setValueAtTime(.0001,t);g.gain.exponentialRampToValueAtTime(.14,t+.015);g.gain.exponentialRampToValueAtTime(.0001,t+.2);o.connect(g).connect(an);o.start(t);o.stop(t+.22)},
 seconds(text,rate=1){return Math.max(1.1,[...text].length/13/rate)},
 /* Height of each bar comes from the text: a hump per word, a gap per space, a rest at punctuation. */
 shape(text,n=64){const ch=[...text],out=[];let seed=7;for(const c of ch)seed=(seed*31+c.codePointAt(0))%9973;for(let i=0;i<n;i++){const p=i/n*ch.length,k=Math.floor(p),c=ch[k]||' ';let a=k;while(a>0&&/\S/.test(ch[a-1]))a--;let b=k;while(b<ch.length&&/\S/.test(ch[b]))b++;const u=(p-a)/Math.max(1,b-a);let h=/\s/.test(c)?.1:/[.,!?।、。؟…]/.test(c)?.14:.32+.6*Math.sin(Math.PI*Math.min(1,u*.9+.1))*(.6+.4*Math.abs(Math.sin(i*2.1+seed)));out.push(Math.min(1,h))}return out},
 stop(){if(!cur)return;const c=cur;cur=null;cancelAnimationFrame(c.raf);clearTimeout(c.guard);try{speechSynthesis.cancel()}catch{}c.nodes.forEach(n=>{try{n.stop()}catch{}});c.done?.(false)},
 get playing(){return!!cur},
 speak(text,v,{rate=1,onprogress,onend}={}){
  S.stop();const r=rate*v.rate,dur=S.seconds(text,r),len=text.length,me=cur={nodes:[],t0:performance.now(),dur,mark:0,markT:performance.now(),mode:'quiet',done:onend,shape:S.shape(text,96),pos:0};
  const finish=()=>{if(cur!==me)return;cur=null;cancelAnimationFrame(me.raf);clearTimeout(me.guard);onprogress?.(1,len);onend?.(true)};
  const babble=()=>{const c=S.ready();me.t0=performance.now();if(!c)return;me.mode='synth';const base=175*v.pitch,t=c.currentTime+.04,sh=S.shape(text,Math.round(dur/.13));sh.forEach((h,i)=>{if(h<.2)return;const o=c.createOscillator(),g=c.createGain(),a=c.createBiquadFilter(),b=c.createBiquadFilter(),at=t+i*.13,q=text.codePointAt(i*2%len)||97;o.type='sawtooth';o.frequency.setValueAtTime(base*(1+.22*Math.sin(i*.8)),at);o.frequency.linearRampToValueAtTime(base*(1+.22*Math.sin(i*.8+.6)),at+.12);a.type=b.type='bandpass';a.frequency.value=380+q%7*90;a.Q.value=5;b.frequency.value=1100+q%5*330;b.Q.value=7;g.gain.setValueAtTime(.0001,at);g.gain.linearRampToValueAtTime(.32*h,at+.03);g.gain.linearRampToValueAtTime(.0001,at+.125);o.connect(a).connect(g);o.connect(b).connect(g);g.connect(an);o.start(at);o.stop(at+.14);me.nodes.push(o)})};
  const list=!S.muted&&window.speechSynthesis?speechSynthesis.getVoices():[],lang=v.code.slice(0,2),fit=list.filter(x=>x.lang.replace('_','-').startsWith(v.code)),any=list.filter(x=>x.lang.startsWith(lang)),pool=fit.length?fit:any;
  if(pool.length){const u=new SpeechSynthesisUtterance(text);u.voice=pool[VOICES.indexOf(v)%pool.length]||pool[0];u.lang=u.voice.lang;u.pitch=Math.min(2,Math.max(.1,v.pitch));u.rate=r;me.mode='device';
   u.onstart=()=>{clearTimeout(me.guard);me.t0=me.markT=performance.now();me.started=true};u.onboundary=e=>{me.mark=e.charIndex;me.markT=performance.now()};u.onend=finish;u.onerror=()=>{if(cur===me&&!me.started){clearTimeout(me.guard);babble()}else finish()};
   me.guard=setTimeout(()=>{if(cur===me&&!me.started){u.onend=u.onerror=null;speechSynthesis.cancel();me.mode='quiet';babble()}},1200);speechSynthesis.cancel();speechSynthesis.speak(u)}
  else babble();
  const tick=()=>{if(cur!==me)return;const n=performance.now();let p=(n-me.t0)/1000/dur;if(me.mode==='device'){if(!me.started)p=0;else if(me.mark)p=(me.mark+Math.min(9,(n-me.markT)/1000*13*r))/len;p=Math.min(p,.985)}me.pos=Math.max(me.pos,Math.min(1,p));onprogress?.(me.pos,Math.floor(me.pos*len));if(p>=1&&me.mode!=='device')return finish();if(me.mode==='device'&&me.started&&n-me.t0>dur*3000+4000)return finish();me.raf=requestAnimationFrame(tick)};tick();return dur},
 /* Seven bands, low to high, 0 to 1. */
 bands(out){if(!cur){if(an&&data){an.getByteFrequencyData(data);for(let i=0;i<7;i++)out[i]=data[2+i*4]/255*.7}else out.fill(0);return out}
  if(cur.mode==='synth'){an.getByteFrequencyData(data);for(let i=0;i<7;i++){const a=Math.floor(1+i*i*1.1+i*2);let m=0;for(let k=a;k<a+4+i;k++)m=Math.max(m,data[k]);out[i]=Math.min(1,m/235)}}
  else{const e=cur.mode==='device'&&!cur.started?0:cur.shape[Math.min(95,Math.floor(cur.pos*96))]||0,t=performance.now()/1000;for(let i=0;i<7;i++)out[i]=e*(.35+.65*Math.abs(Math.sin(t*(7+i*1.7)+i*1.3)))}return out}};
try{speechSynthesis.getVoices()}catch{}
}
