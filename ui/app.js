'use strict';
const byId=id=>document.getElementById(id);
const send=(action,key='',value='')=>window.webkit.messageHandlers.micmute.postMessage(JSON.stringify({action,key,value}));
let last, recording='', timer, noticeTimer, notice='';
const macSymbols={Ctrl:'⌃',Alt:'⌥',Shift:'⇧',Super:'⌘'};
const commonSymbols={Backquote:'`',Left:'←',Right:'→',Up:'↑',Down:'↓',Backspace:'⌫',Enter:'↵',Tab:'⇥'};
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
 const signature=[combo,active,twice,last.platform].join(':');
 if(btn.comboSignature===signature)return;
 btn.comboSignature=signature;
 btn.classList.toggle('recording',active);
 btn.disabled=twice;
 holder.replaceChildren();
 if(active){holder.textContent='Жду нажатия…';return}
 if(twice)holder.append('2 × ');
 for(const token of combo.split('+')){
  const cap=document.createElement('kbd');
  const label=(last.platform==='darwin' && macSymbols[token])||commonSymbols[token]||token;
  cap.textContent=label.replace(/^Mouse([3-8])$/, 'Мышь $1');
  if(label!==token)cap.className='symbol';
  holder.append(cap);
 }
}
function drawInputs(){
 const select=byId('device'), inputs=last.inputs||[], chosen=last.config.input||'';
 const signature=JSON.stringify([inputs,chosen,last.name]);
 if(select.signature!==signature){
  select.signature=signature;
  select.replaceChildren();
  const add=(id,name)=>{
   const option=document.createElement('option');
   option.value=id;
   option.textContent=name;
   select.append(option);
  };
  const system=inputs.find(item=>item.default)?.name||(!chosen && last.name);
  add('',system?'Авто · '+system:'Системный микрофон');
  for(const item of inputs)add(item.id,item.name);
  if(chosen&&!inputs.some(item=>item.id===chosen))add(chosen,'Выбранный микрофон отключён');
 }
 select.value=chosen;
 select.disabled=!!recording||(!inputs.length&&!chosen);
 select.title='Управлять этим входом в MicMute. Системный выбор не изменится.';
}
function draw(){
 if(!last)return;
 const {problem,muted,holding,config,platform,online,keyError,autostart,backend}=last;
 document.querySelector('header').hidden=platform==='linux';
 document.body.dataset.mode=problem?'error':muted?'mute':'live';
 document.body.classList.toggle('held',holding);
 byId('state').textContent=problem?'Вход недоступен':muted?'Микрофон выключен':holding?'Можно говорить':'Микрофон включён';
 if(platform==='linux'){
  document.title='MicMute — '+(problem?'Нет входа':muted?'Выключен':holding?'Можно говорить':'Включён');
 }
 drawInputs();
 const power=byId('power');
 power.disabled=!!problem;
 power.title=muted?'Включить микрофон':'Выключить микрофон';
 power.setAttribute('aria-label',power.title);
 power.setAttribute('aria-pressed',String(!muted && !problem));
 buttons('hold',config.hold,false);
 buttons('toggle',config.double?config.hold:config.toggle,config.double);
 byId('double').setAttribute('aria-checked',String(config.double));
 const login=byId('autostart');
 login.disabled=!!recording;
 login.setAttribute('aria-checked',String(!!autostart));
 byId('loginLabel').textContent=backend==='gnome'?'Автозапуск и значок на панели GNOME':'Запускать при входе в систему';
 const help={
  hyprland:'Сохраните вывод micmute bindings hyprland в конфигурацию Hyprland.',
  sway:'Добавьте вывод micmute bindings sway в конфигурацию Sway.',
  manual:'Настройте команды micmute ptt down и micmute ptt up в окружении.',
  gnome:online?'Расширение GNOME запускает MicMute при входе. Если его выключить, значок и горячие клавиши отключатся.':'Горячие клавиши отключены. Включите «Автозапуск и значок на панели GNOME».',
  portal:[last.boundHold,last.boundToggle].filter(Boolean).join(' · ')
 };
 const needsMap=[config.hold,config.double?'':config.toggle].some(key=>{
  const n=key.match(/Mouse([45])$/)?.[1];
  return n&&!last.mouseMap?.includes(n);
 });
 if(backend==='gnome'&&online&&needsMap)help.gnome='Если боковая кнопка не работает поверх других окон, выполните micmute mouse-map. Подробности в micmute help.';
 const warning=notice||problem||keyError||(!online && backend==='gnome' && help.gnome);
 const hint=byId('hint');
 hint.classList.toggle('alert',!!warning && !recording);
 hint.textContent=recording?'Нажмите клавишу, колёсико или боковую кнопку мыши. Esc отменит запись.':warning||help[last.backend]||
  (config.double?'Удерживайте для речи. Два быстрых нажатия включат или выключат микрофон до следующего переключения.':
  'Чтобы изменить сочетание, выберите строку и нажмите клавишу или кнопку мыши.');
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
 else draw();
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
byId('device').onchange=()=>{
 notice='';
 send('device','',byId('device').value);
};
byId('autostart').onclick=()=>{
 if(!last||recording)return;
 notice='';
 send('autostart','',last.autostart?'off':'on');
};
byId('reset').onclick=()=>{cancel();notice='';send('reset')};
byId('power').onclick=()=>{cancel();send('toggle')};
byId('double').onclick=()=>{cancel();notice='';send('double','',last.config.double?'off':'on')};
window.addEventListener('blur',cancel);
window.addEventListener('keydown',e=>{
 if(!recording)return;
 e.preventDefault();
 e.stopPropagation();
 if(e.repeat)return;
 const code=e.code||'';
 if(code==='Escape'){cancel();return}
 if(/^(Shift|Control|Alt|Meta|OS|Fn)/.test(code))return;
 let key=(code==='Backquote'||(!code && /^[ёЁ`]$/.test(e.key)))?'Backquote':code.replace(/^(Key|Digit|Arrow)/,'');
 if(!/^(?:[A-Z0-9]|F[1-9]|F1[0-9]|Backquote|Space|Tab|Enter|Up|Down|Left|Right|Backspace)$/.test(key)){
  cancel();warn('Выберите букву, цифру, F1–F19, `, стрелку, Space, Tab, Enter, Backspace или кнопку мыши.');return;
 }
 finish(key,e);
},true);
function finish(key,e){
 if(!recording)return;
 const keys=[e.ctrlKey&&'Ctrl',e.altKey&&'Alt',e.shiftKey&&'Shift',e.metaKey&&'Super',key].filter(Boolean).join('+');
 const id=recording;
 recording='';
 clearTimeout(timer);
 send('bind',id,keys);
 draw();
}
window.recordMouse=(n,ctrlKey,altKey,shiftKey,metaKey)=>{
 if(!recording||n<3||n>8)return;
 finish('Mouse'+n,{ctrlKey,altKey,shiftKey,metaKey});
};
window.addEventListener('mousedown',e=>{
 if(!recording||e.button===0||e.button===2)return;
 e.preventDefault();
 e.stopPropagation();
 window.recordMouse(e.button===1?3:e.button+1,e.ctrlKey,e.altKey,e.shiftKey,e.metaKey);
},true);
window.addEventListener('auxclick',e=>e.preventDefault(),true);
send('ready');
