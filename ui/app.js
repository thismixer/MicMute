'use strict';
const byId=id=>document.getElementById(id);
const send=(action,key='',value='')=>window.webkit.messageHandlers.micmute.postMessage(JSON.stringify({action,key,value}));
let last, recording='', timer, noticeTimer, notice='';
const macSymbols={Ctrl:'⌃',Alt:'⌥',Shift:'⇧',Super:'⌘'};
const commonSymbols={Left:'←',Right:'→',Up:'↑',Down:'↓',Backspace:'⌫',Enter:'↵',Tab:'⇥'};
for(const wave of document.querySelectorAll('.wave')){
 [6,12,17,9,24,44,21,34,72,48,22,44,88,54,23,12].forEach((h,i)=>{
  const bar=document.createElement('i');
  bar.style.setProperty('--h',h+'px');
  bar.style.setProperty('--o',Math.min(.9,.15+i*.053));
  wave.append(bar);
 });
}
function buttons(id,combo,twice){
 const btn=byId(id), holder=btn.querySelector('.combo');
 const active=recording===id;
 btn.classList.toggle('recording',active);
 btn.disabled=twice;
 holder.replaceChildren();
 if(active){holder.textContent='Нажмите клавиши…';return}
 if(twice)holder.append('2 × ');
 for(const token of combo.split('+')){
  const cap=document.createElement('kbd');
  const label=(last.platform==='darwin' && macSymbols[token])||commonSymbols[token]||token;
  cap.textContent=label;
  if(label!==token)cap.className='symbol';
  holder.append(cap);
 }
}
function draw(){
 if(!last)return;
 const {problem,muted,holding,config,platform,online,keyError}=last;
 document.querySelector('header').hidden=platform==='linux';
 document.body.dataset.mode=problem?'error':muted?'mute':'live';
 document.body.classList.toggle('held',holding);
 byId('state').textContent=problem?'Вход недоступен':muted?'Микрофон выключен':holding?'Можно говорить':'Микрофон включён';
 byId('device').textContent=last.name||'Системный микрофон';
 const power=byId('power');
 power.disabled=!!problem;
 power.title=muted?'Включить микрофон':'Выключить микрофон';
 power.setAttribute('aria-label',power.title);
 power.setAttribute('aria-pressed',String(!muted && !problem));
 buttons('hold',config.hold,false);
 buttons('toggle',config.double?config.hold:config.toggle,config.double);
 byId('double').setAttribute('aria-checked',String(config.double));
 const warning=notice||problem||keyError||(!online && platform==='linux'?'Для глобальных клавиш включите расширение MicMute в GNOME.':'');
 const hint=byId('hint');
 hint.classList.toggle('alert',!!warning && !recording);
 hint.textContent=recording?'Нажмите клавишу или сочетание. Esc отменит запись.':warning||
  (config.double?'Удерживайте клавишу для речи. Два быстрых нажатия включат или выключат микрофон до следующего переключения.':
  'Нажмите на сочетание, чтобы изменить его. Когда вы отпустите клавишу удержания, микрофон выключится.');
}
function warn(text){
 notice=text;
 clearTimeout(noticeTimer);
 noticeTimer=setTimeout(()=>{notice='';draw()},5000);
 draw();
}
window.receive=data=>{
 last=data;
 if(data.error)warn(data.error);
 draw();
};
function cancel(){
 if(!recording)return;
 recording='';
 clearTimeout(timer);
 send('cancel');
 draw();
}
for(const id of ['hold','toggle']){
 byId(id).onclick=()=>{
  if(recording===id){cancel();return}
  clearTimeout(timer);
  notice='';
  recording=id;
  send('record',id);
  timer=setTimeout(cancel,14500);
  draw();
 };
}
byId('reset').onclick=()=>{cancel();notice='';send('reset')};
byId('power').onclick=()=>{cancel();send('toggle')};
byId('double').onclick=()=>{cancel();notice='';send('double','',last.config.double?'off':'on')};
window.addEventListener('blur',cancel);
window.addEventListener('keydown',e=>{
 if(!recording)return;
 e.preventDefault();
 e.stopPropagation();
 if(e.repeat)return;
 const code=e.code;
 if(code==='Escape'){cancel();return}
 if(/^(Shift|Control|Alt|Meta|OS|Fn)/.test(code))return;
 let key=code.replace(/^(Key|Digit|Arrow)/,'');
 if(!/^(?:[A-Z0-9]|F[1-9]|F1[0-9]|Space|Tab|Enter|Up|Down|Left|Right|Backspace)$/.test(key)){
  cancel();warn('Выберите букву, цифру, F1–F19, стрелку, Space, Tab, Enter или Backspace.');return;
 }
 const keys=[e.ctrlKey&&'Ctrl',e.altKey&&'Alt',e.shiftKey&&'Shift',e.metaKey&&'Super',key].filter(Boolean).join('+');
 const id=recording;
 recording='';
 clearTimeout(timer);
 send('bind',id,keys);
 draw();
},true);
send('ready');
