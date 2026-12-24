/* Bia: seven soft rings on springs, one per band of sound. One renderer moves between the screens that need it. */
{
const calm=matchMedia('(prefers-reduced-motion:reduce)');
const MOODS={idle:{lean:0,nod:0,squash:1,look:[0,0],hands:[[-1.38,1.02,.3],[1.38,1.02,.3]],eye:1},
listening:{lean:.34,nod:.14,squash:1.02,look:[.05,.02],hands:[[-1.36,.95,.3],[1.2,1.95,.35]],eye:1.12},
thinking:{lean:-.2,nod:-.05,squash:1.03,look:[-.07,.09],hands:[[-1.3,.85,.35],[.4,1.24,1.36]],eye:.86},
speaking:{lean:0,nod:0,squash:1.02,look:[0,0],hands:[[-1.55,1.3,.45],[1.55,1.3,.45]],eye:1},
happy:{lean:0,nod:-.05,squash:1.06,look:[0,.03],hands:[[-1.45,2.25,.2],[1.45,2.25,.2]],eye:1},
oops:{lean:.12,nod:.2,squash:.8,look:[0,-.08],hands:[[-1.2,.42,.6],[1.2,.42,.6]],eye:.62},
asleep:{lean:.05,nod:.08,squash:.95,look:[0,0],hands:[[-1.28,.62,.45],[1.28,.62,.45]],eye:.07}};
const B=window.Bia={mood:'idle',voice:VOICES[0],fill:7,portraits:{},ready:false,
 attach(){},detach(){},setMood(m){B.mood=m;B.kick()},setVoice(v){B.voice=v;B.kick()},setFill(n){B.fill=n;B.kick()},kick(){},poke(){}};
B.img=(k,v,awake,n)=>B.portraits[k]||drawBia(v,awake,n);
let want=null;B.attach=(el,o)=>{want=[el,o]};B.detach=()=>{want=null};
(async()=>{
const T=await import('https://cdn.jsdelivr.net/npm/three@0.170.0/build/three.module.min.js');
const R=new T.WebGLRenderer({antialias:true,alpha:true,powerPreference:'low-power'});
R.toneMapping=T.NeutralToneMapping;R.toneMappingExposure=1.08;R.shadowMap.enabled=true;R.shadowMap.type=T.PCFSoftShadowMap;
const cv=R.domElement;cv.className='bia-canvas';cv.setAttribute('aria-hidden','true');
const sc=new T.Scene(),cam=new T.PerspectiveCamera(26,1,.1,60);
/* A small photo studio lights the vinyl: soft boxes left, right and above. */
{const room=new T.Scene();room.background=new T.Color('#a8937f');const box=(x,y,z,w,h,c,p)=>{const m=new T.Mesh(new T.PlaneGeometry(w,h),new T.MeshBasicMaterial({color:new T.Color(c).multiplyScalar(p),side:T.DoubleSide}));m.position.set(x,y,z);m.lookAt(0,0,0);room.add(m)};box(-5,4,4,4,5,'#fff6ec',5);box(6,2,2,2.4,6,'#ffd9e6',3);box(0,7,-1,7,4,'#ffffff',3);box(0,-5,2,10,8,'#ffc59a',1.3);const g=new T.PMREMGenerator(R);sc.environment=g.fromScene(room,.035).texture;sc.environmentIntensity=.6;g.dispose()}
const key=new T.DirectionalLight('#fff6ea',2.9);key.position.set(-3.4,6.4,5);key.castShadow=true;key.shadow.mapSize.set(1024,1024);key.shadow.radius=7;key.shadow.normalBias=.035;Object.assign(key.shadow.camera,{left:-4,right:4,top:4.5,bottom:-3,near:1,far:18});key.target.position.set(0,1,0);sc.add(key,key.target);
const vinyl=(c,o={})=>new T.MeshPhysicalMaterial({color:c,roughness:.5,clearcoat:.28,clearcoatRoughness:.3,...o});
const pill=(r,h,e,seg=80)=>{const p=[new T.Vector2(.0001,-h)];for(let i=0;i<=16;i++){const a=-Math.PI/2+i/16*Math.PI;p.push(new T.Vector2(r-e+e*Math.sign(Math.cos(a))*Math.pow(Math.abs(Math.cos(a)),.85),h*Math.sin(a)))}p.push(new T.Vector2(.0001,h));return new T.LatheGeometry(p,seg)};
const bia=new T.Group();sc.add(bia);
const ringG=[.24,.24,.24,.24,.24,.31,.5].map(e=>pill(1,.196,e)),rings=Array.from({length:7},(_,i)=>{const m=new T.Mesh(ringG[i],vinyl('#fff'));m.castShadow=m.receiveShadow=true;bia.add(m);return m});
const ball=(r,c,o)=>{const m=new T.Mesh(new T.SphereGeometry(r,40,28),vinyl(c,o));m.castShadow=true;return m};
const bob=ball(.15,'#fff');bia.add(bob);const feet=[-1,1].map(s=>{const m=ball(.27,'#fff');m.scale.set(1,.55,1.25);m.position.set(s*.42,.13,.42);bia.add(m);return m});
const hands=[-1,1].map(()=>{const m=ball(.21,'#fff');m.scale.set(.95,1.08,.9);bia.add(m);return m});
const face=new T.Group();bia.add(face);const INK='#26102F';
const eyes=[-1,1].map(s=>{const g=new T.Group(),open=new T.Group(),e=new T.Mesh(new T.SphereGeometry(.155,36,28),new T.MeshPhysicalMaterial({color:INK,roughness:.08,clearcoat:1,envMapIntensity:.7}));e.scale.set(1,1.32,.55);const w=new T.MeshBasicMaterial({color:'#fff',toneMapped:false}),a=new T.Mesh(new T.SphereGeometry(.052,20,14),w),b=new T.Mesh(new T.SphereGeometry(.024,14,10),w);a.position.set(.045,.085,.075);b.position.set(-.05,-.075,.075);open.add(e,a,b);
 const arc=new T.Mesh(new T.TorusGeometry(.13,.034,12,28,Math.PI),new T.MeshStandardMaterial({color:INK,roughness:.3}));arc.position.set(0,-.03,.05);g.add(open,arc);g.userData={open,arc,s};face.add(g);return g});
const cheeks=[-1,1].map(s=>{const m=new T.Mesh(new T.SphereGeometry(.15,28,18),new T.MeshStandardMaterial({color:'#FF6F9F',roughness:.8,transparent:true,opacity:.8}));m.scale.set(1.15,.62,.3);m.userData.s=s;face.add(m);return m});
/* The floor is made of rings too: sound leaves Bia and travels across it. */
const floor=new T.Group();sc.add(floor);const FR=11,ground=[];for(let j=0;j<FR;j++){const inner=j?1.7+(j-1)*.72:0,outer=1.7+j*.72-.04,h=1.1,e=.13,p=[];if(j)p.push(new T.Vector2(inner,-h));else p.push(new T.Vector2(.0001,0));if(j)for(let i=0;i<=6;i++){const a=i/6*Math.PI/2;p.push(new T.Vector2(inner+e-e*Math.cos(a),-e+e*Math.sin(a)))}for(let i=0;i<=6;i++){const a=i/6*Math.PI/2;p.push(new T.Vector2(outer-e+e*Math.sin(a),-e+e*Math.cos(a)))}p.push(new T.Vector2(outer,-h));
 const op=1-T.MathUtils.smoothstep(j,FR*.42,FR-1),m=new T.Mesh(new T.LatheGeometry(p,120),new T.MeshStandardMaterial({color:'#FFB8D4',roughness:.75,transparent:op<1,opacity:op,side:T.DoubleSide}));m.receiveShadow=true;floor.add(m);ground.push(m)}
const GHOST=new T.Color('#F6DCCB'),tmp=new T.Color(),tmp2=new T.Color();
const st={s:Array(7).fill(1),sv:Array(7).fill(0),x:Array(7).fill(0),xv:Array(7).fill(0),z:Array(7).fill(0),zv:Array(7).fill(0),r:B.voice.radii.slice(),f:Array(7).fill(1),q:1,qv:0,h:[[-1.38,1.02,.3],[1.38,1.02,.3]],look:[0,0],eye:1,yaw:0,pitch:0,bob:0};
const bands=new Float32Array(7),hist=new Float32Array(160);let hi=0,opt={},stage=null,seen=false,raf=0,last=0,ptr=[0,0],gcol=new T.Color('#FFB8D4'),drawn=false;
const spring=(p,v,goal,k,d,dt)=>{v+=(-k*(p-goal)-d*v)*dt;return[p+v*dt,v]};
function pose(t,dt,snap){
 const asleep=B.fill<7&&opt.clone,m=MOODS[asleep&&B.mood!=='oops'?'asleep':B.mood]||MOODS.idle,v=B.voice,k=snap?1:1-Math.exp(-dt*9),hop=B.mood==='happy'&&!snap?Math.abs(Math.sin(t*5)):0;
 if(!snap)Sound.bands(bands);else bands.fill(0);if(B.mood==='listening'&&!Sound.playing&&!snap)for(let i=0;i<7;i++)bands[i]=.3+.3*Math.sin(t*6-i*.9);
 let e=0;for(const b of bands)e+=b/7;hi=(hi+1)%160;hist[hi]=e;
 const breathe=snap?0:Math.sin(t*1.7)*.012,gq=m.squash+breathe+hop*.05;[st.q,st.qv]=snap?[gq,0]:spring(st.q,st.qv,gq,170,11,dt);
 let y=.32;for(let i=0;i<7;i++){const u=i/6,on=!opt.clone||i<B.fill?1:0;st.f[i]+=(on-st.f[i])*(snap?1:k);st.r[i]+=(v.radii[i]-st.r[i])*(snap?1:k);
  const gs=1+bands[i]*.2,gx=m.lean*Math.pow(u,1.5)*1.1+(snap?0:Math.sin(t*1.1-i*.35)*.018*u)+(B.mood==='thinking'&&!snap?Math.sin(t*2.1-i*.5)*.07*u:0),gz=m.nod*Math.pow(u,1.4)*1.8;
  if(snap){st.s[i]=1;st.x[i]=gx;st.z[i]=gz}else{[st.s[i],st.sv[i]]=spring(st.s[i],st.sv[i],gs,340,17,dt);[st.x[i],st.xv[i]]=spring(st.x[i],st.xv[i],gx,190-i*16,9,dt);[st.z[i],st.zv[i]]=spring(st.z[i],st.zv[i],gz,190-i*16,9,dt)}
  const w=st.r[i]*st.s[i]*(1+(1-st.q)*.45);rings[i].position.set(st.x[i],y,st.z[i]);rings[i].scale.set(w,Math.max(.5,st.q),w);rings[i].rotation.z=-st.x[i]*.12*u;tmp.copy(GHOST).lerp(tmp2.set(v.rings[i]),st.f[i]);snap?rings[i].material.color.copy(tmp):rings[i].material.color.lerp(tmp,k);y+=.352*st.q}
 const top=rings[6].position;st.bob+=((.5+e*.55+hop*.15)-st.bob)*(snap?1:k);bob.position.set(top.x*1.12,top.y+st.bob*(asleep?.68:1)+(snap?0:Math.sin(t*2.3)*.025),top.z*1.1);
 const tint=(mesh,c)=>{tmp.set(c);if(asleep)tmp.copy(GHOST);snap?mesh.material.color.copy(tmp):mesh.material.color.lerp(tmp,k)};tint(bob,v.rings[6]);feet.forEach(f=>tint(f,v.rings[1]));hands.forEach(h=>tint(h,v.rings[0]));
 hands.forEach((h,i)=>{const g=m.hands[i];for(let a=0;a<3;a++)st.h[i][a]+=(g[a]-st.h[i][a])*(snap?1:k*.8);const wave=B.mood==='happy'&&!snap?Math.sin(t*11+i)*.12:0,talk=B.mood==='speaking'&&!snap?Math.sin(t*5+i*2)*.16*Math.min(1,e*3):0;h.position.set(st.h[i][0]+wave+st.x[3]*.7,st.h[i][1]+talk+(snap?0:Math.sin(t*1.7+i)*.02),st.h[i][2])});
 feet.forEach((f,i)=>f.position.set((i?1:-1)*.4*st.r[0],.13,st.r[0]*.72));const r4=rings[4],r3=rings[3],w4=st.r[4]*st.s[4],w3=st.r[3]*st.s[3];for(let a=0;a<2;a++)st.look[a]+=(m.look[a]+(snap?0:ptr[a]*.05)-st.look[a])*(snap?1:k);
 const blink=!snap&&!calm.matches&&(t%4.3<.12||(t%8.6>.24&&t%8.6<.34));st.eye+=((blink?.08:m.eye)-st.eye)*(snap?1:Math.min(1,dt*28));
 const smile=B.mood==='happy'&&!asleep;eyes.forEach(g=>{const{open,arc,s}=g.userData,ang=s*.33+st.look[0];g.position.set(r4.position.x+Math.sin(ang)*w4*1.0,r4.position.y-.05+st.look[1],r4.position.z+Math.cos(ang)*w4*.985);g.rotation.y=ang;open.visible=!smile&&!asleep;arc.visible=smile||asleep;arc.rotation.z=asleep?Math.PI:0;arc.position.y=asleep?.03:-.03;open.scale.y=Math.max(.07,st.eye)});
 cheeks.forEach(c=>{const a=c.userData.s*.62+st.look[0]*.6;c.position.set(r3.position.x+Math.sin(a)*w3*.99,r3.position.y+.1+st.look[1]*.4,r3.position.z+Math.cos(a)*w3*.99);c.rotation.y=a;c.visible=!asleep});
 st.yaw+=((snap?-.14:ptr[0]*.55-.06)-st.yaw)*(snap?1:k*.6);bia.rotation.y=st.yaw;bia.position.y=hop*.42;
 ground.forEach((g,j)=>{const d=B.mood==='listening'?(FR-j)*5:j*5,a=snap?0:hist[(hi-d+320)%160];g.position.y=j?a*.34*(1-j/FR*.6):0})}
function paintGround(k){gcol.lerp(tmp.set(opt.ground||'#FFB8D4'),k);ground.forEach((g,j)=>{tmp.copy(gcol);const hsl={};tmp.getHSL(hsl);tmp.setHSL(hsl.h,hsl.s,Math.min(.96,hsl.l*(j%2?1.045:.965)));g.material.color.copy(tmp)})}
function frame(ms){raf=0;const t=ms/1000,dt=Math.min(.033,Math.max(.001,t-last));last=t;const snap=calm.matches||!drawn;pose(t,dt,snap);paintGround(snap?1:Math.min(1,dt*6));R.render(sc,cam);stage?.classList.add('is-3d');if(!drawn){drawn=true;cv.style.opacity=1}if(!calm.matches)next()}
function next(){if(!raf&&seen&&stage&&!document.hidden)raf=requestAnimationFrame(frame)}
function size(){if(!stage)return;const w=stage.clientWidth,h=stage.clientHeight;if(!w||!h)return;R.setPixelRatio(Math.min(devicePixelRatio,w*h>7e5?1.5:2));R.setSize(w,h,false);const wide=opt.shift&&w>=(opt.from||900),a=w/h;cam.aspect=a;const need=wide?a*(opt.from?.72:.5):a,z=(opt.near||9.6)*Math.max(1,.92/need);cam.position.set(0,opt.high||2.9,z);cam.lookAt(0,opt.aim||1.42,0);if(wide)cam.setViewOffset(w,h,-w*opt.shift,0,w,h);else cam.clearViewOffset();cam.updateProjectionMatrix();if(calm.matches)drawn=true;next()}
const ro=new ResizeObserver(size),io=new IntersectionObserver(e=>{seen=e.at(-1).isIntersecting;next()});
B.kick=next;B.attach=(el,o={})=>{if(stage===el){opt=o;size();return}B.detach();stage=el;opt=o;el.prepend(cv);gcol.set(o.ground||'#FFB8D4');seen=true;ro.observe(el);io.observe(el);size()};
B.detach=()=>{if(!stage)return;stage.classList.remove('is-3d');ro.disconnect();io.disconnect();cv.remove();stage=null};
B.setGround=c=>{opt.ground=c;next()};
B.poke=()=>{st.qv-=5.5;for(let i=0;i<7;i++)st.xv[i]+=(Math.random()-.5)*3*i/6;next()};
B.pop=i=>{if(st.sv[i]!==undefined)st.sv[i]+=4.5;st.qv-=1.2;next()};
addEventListener('pointermove',e=>{if(!stage)return;const b=stage.getBoundingClientRect(),cx=b.left+b.width*(.5+(b.width>=(opt.from||900)&&opt.shift||0));ptr=[Math.max(-1,Math.min(1,(e.clientX-cx)/500)),Math.max(-1,Math.min(1,-(e.clientY-b.top-b.height*.45)/400))]},{passive:true});
document.addEventListener('visibilitychange',next);calm.addEventListener('change',next);
/* Portraits: the same model photographed once per voice. */
const shoot=(name,v,mood,fill,clone)=>{const keep=[B.voice,B.mood,B.fill,opt];B.voice=v;B.mood=mood;B.fill=fill;opt={clone};pose(0,.016,true);R.render(sc,cam);B.portraits[name]=cv.toDataURL('image/webp',.9);[B.voice,B.mood,B.fill,opt]=keep};
const studioShot=fn=>{floor.visible=false;R.setPixelRatio(1);R.setSize(400,400,false);cam.clearViewOffset();cam.aspect=1;cam.position.set(0,2.5,9.2);cam.lookAt(0,1.52,0);cam.updateProjectionMatrix();fn();floor.visible=true;drawn=false;size()};
B.shoot=v=>studioShot(()=>shoot(v.id,v,'idle',7));
studioShot(()=>{for(const v of VOICES)shoot(v.id,v,'idle',7);shoot('step1',VOICES[0],'idle',2,true);shoot('step2',VOICES[0],'idle',5,true);shoot('step3',VOICES[0],'happy',7);shoot('oops',VOICES[0],'oops',7);shoot('think',VOICES[0],'thinking',7)});
B.ready=true;if(want)B.attach(...want);dispatchEvent(new Event('bia-ready'));
})().catch(e=>console.warn('3D is unavailable, so Bia stays a drawing.',e));
}
