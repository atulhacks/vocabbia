/* Sample voices. Every voice is drawn as its own Bia: seven ring colours and seven ring widths, bottom to top. */
{
const T='#FF7A1A',M='#FFC22E',B='#FF9CC4',R='#D4246A',P='#6A3182',A='#2FB5AC',C='#FFE4D0',S='#6DB4FF';
const v=(id,name,trait,lang,code,ground,rings,radii,pitch,rate,line)=>({id,name,trait,lang,code,ground,rings,radii,pitch,rate,line});
window.VOICES=[
v('bia','Bia','bright and friendly','English','en-IN','#FFB8D4',[T,M,T,'#FF8F36',T,R,M],[.94,1.13,1.2,1.15,1.02,.78,.47],1.25,1,'Hi, I am Bia. Type anything, and I will say it out loud.'),
v('asha','Asha','warm and steady','Hindi','hi-IN','#FFD36B',[R,B,R,B,R,B,C],[1.1,1.18,1.16,1.08,.96,.78,.52],1.08,.95,'नमस्ते! आपका ऑर्डर कल सुबह तक पहुँच जाएगा।'),
v('dev','Dev','deep and calm','English','en-IN','#BFE3FF',[P,P,P,T,T,P,M],[1.28,1.3,1.24,1.14,1,.84,.62],.62,.9,'Good evening. Here is what happened in the world today.'),
v('meera','Meera','quick and cheerful','Tamil','ta-IN','#FFC9A3',[A,C,A,C,A,C,R],[.8,.96,1.06,1.08,1,.84,.58],1.35,1.08,'வணக்கம்! இன்று என்ன செய்யலாம்?'),
v('kabir','Kabir','soft storyteller','English','en-IN','#BDEBE4',[M,M,T,T,R,R,P],[1.24,1.2,1.12,1.03,.94,.76,.5],.8,.86,'Once upon a time, a small sound went looking for its echo.'),
v('tara','Tara','clear newsreader','English','en-US','#FFB8D4',[S,S,C,S,S,C,S],[1,1.08,1.12,1.12,1.04,.88,.6],1.05,1.05,'This is Tara, with the headlines at nine.'),
v('leela','Leela','gentle and slow','Bengali','bn-IN','#E3CCF5',[B,C,B,C,B,C,B],[.88,1.02,1.12,1.1,.98,.72,.42],1.15,.82,'নমস্কার, একটু বসুন। সব ঠিক হয়ে যাবে।'),
v('omar','Omar','rich and confident','Arabic','ar-SA','#FFD36B',[A,A,P,A,A,P,M],[1.3,1.22,1.16,1.12,1.04,.88,.6],.7,.92,'مرحبًا، أهلًا بك معنا اليوم.'),
v('sofia','Sofia','lively and sunny','Spanish','es-ES','#FFC9A3',[R,T,M,R,T,M,R],[.86,1.02,1.14,1.18,1.06,.8,.46],1.22,1.08,'¡Hola! ¿Listos para empezar?'),
v('neel','Neel','young and curious','Hindi','hi-IN','#BFE3FF',[M,A,M,A,M,A,M],[.78,.92,1,1.06,1.02,.88,.62],1.4,1.1,'क्या आपने कभी अपनी आवाज़ को गाते सुना है?'),
v('yuki','Yuki','neat and polite','Japanese','ja-JP','#BDEBE4',[C,R,C,R,C,R,C],[.96,1.04,1.1,1.1,1,.8,.5],1.28,1,'こんにちは。ご予約を確認しました。'),
v('arjun','Arjun','bold announcer','English','en-IN','#E3CCF5',[T,P,T,P,T,P,T],[1.22,1.28,1.26,1.18,1.06,.86,.56],.74,1.04,'Ladies and gentlemen, please welcome tonight’s champion!')];
/* Flat drawing, used until 3D is ready and wherever WebGL is missing. */
window.drawBia=(v,awake=true,n=7)=>{const y=i=>168-i*21,r=v.radii;return'data:image/svg+xml,'+encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 200"><ellipse cx="100" cy="184" rx="66" ry="8" fill="#2A1633" opacity=".18"/><ellipse cx="80" cy="181" rx="14" ry="8" fill="${v.rings[1]}"/><ellipse cx="120" cy="181" rx="14" ry="8" fill="${v.rings[1]}"/>${r.map((w,i)=>`<rect x="${100-w*54}" y="${y(i)-12}" width="${w*108}" height="24" rx="12" fill="${i<n?v.rings[i]:'#FFE9D9'}"/>`).join('')}<circle cx="100" cy="20" r="7" fill="${v.rings[6]}"/>${awake?'<ellipse cx="84" cy="86" rx="8" ry="11" fill="#2A1633"/><ellipse cx="116" cy="86" rx="8" ry="11" fill="#2A1633"/><circle cx="87" cy="82" r="3" fill="#fff"/><circle cx="119" cy="82" r="3" fill="#fff"/>':'<path d="M76 88q8 6 16 0M108 88q8 6 16 0" stroke="#2A1633" stroke-width="4" fill="none" stroke-linecap="round"/>'}</svg>`)};
}
