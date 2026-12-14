import {readFileSync} from 'node:fs';
import {runInNewContext} from 'node:vm';
import assert from 'node:assert/strict';
const messages=[], listeners={}, elements={};
function element(){
 return {dataset:{},style:{setProperty(){}},setAttribute(k,v){this[k]=v},append(){},replaceChildren(){},
  querySelector:element,classList:{toggle(){}}};
}
const document={
 querySelector:element,querySelectorAll:()=>[],body:element(),createElement:element,
 getElementById:id=>elements[id]??=element()
};
const window={addEventListener:(name,fn)=>listeners[name]=fn,
 webkit:{messageHandlers:{micmute:{postMessage:raw=>messages.push(JSON.parse(raw))}}}};
runInNewContext(readFileSync(new URL('./app.js',import.meta.url),'utf8'),
 {window,document,setTimeout:()=>1,clearTimeout(){}});
const data={config:{hold:'Mouse4',toggle:'Backquote'},platform:'linux',backend:'gnome',online:false,muted:true};
window.receive(data);
assert.equal(elements.autostart['aria-checked'],'false');
assert.match(elements.loginLabel.textContent,/GNOME/);
elements.autostart.onclick();
assert.deepEqual(messages.at(-1),{action:'autostart',key:'',value:'on'});
window.receive({...data,online:true,autostart:true});
assert.equal(elements.autostart['aria-checked'],'true');
elements.autostart.onclick();
assert.equal(messages.at(-1).value,'off');
window.receive({...data,backend:'x11',holding:true,muted:false});
assert.equal(document.body.dataset.mode,'live');
assert.equal(elements.state.textContent,'Можно говорить');
window.receive({...data,backend:'x11',holding:false,muted:true});
assert.equal(document.body.dataset.mode,'mute');
assert.equal(document.title,'MicMute — Выключен');
assert.equal(elements.state.textContent,'Микрофон выключен');
window.receive({...data,platform:'darwin',backend:'',problem:'Недоступен'});
assert.equal(elements.power.disabled,true);
assert.equal(document.body.dataset.mode,'error');
assert.match(elements.loginLabel.textContent,/входе/);
window.receive({...data,online:true});
assert.equal(elements.power.disabled,false);
const event={preventDefault(){},stopPropagation(){}};
for(const [input,want] of [[{code:'Backquote',key:'ё'},'Backquote'],[{code:'Backquote',shiftKey:true},'Shift+Backquote'],[{button:1},'Mouse3'],[{button:3},'Mouse4'],[{button:4,altKey:true},'Alt+Mouse5']]){
 elements.hold.onclick();
 listeners[input.code?'keydown':'mousedown']({...event,...input});
 assert.deepEqual(messages.at(-1),{action:'bind',key:'hold',value:want});
}
elements.toggle.onclick();
listeners.mousedown({...event,button:0});
listeners.mousedown({...event,button:2});
assert.equal(messages.at(-1).action,'record');
window.recordMouse(4,true,false,false,false);
window.recordMouse(5,false,false,false,false);
assert.deepEqual(messages.at(-1),{action:'bind',key:'toggle',value:'Ctrl+Mouse4'});
console.log('UI shortcuts and GNOME panel activation OK');
const devices=[{id:'built-in',name:'Laptop',default:true},{id:'USB#1',name:'USB'}];
window.receive({...data,inputs:devices});
assert.match(elements.hint.textContent,/Горячие клавиши отключены/);
assert.equal(elements.device.disabled,false);
elements.device.value='USB#1';
elements.device.onchange();
assert.deepEqual(messages.at(-1),{action:'device',key:'',value:'USB#1'});
window.receive({...data,config:{...data.config,input:'USB#1'},problem:'Нет входа'});
assert.equal(elements.device.value,'USB#1');
assert.equal(elements.device.disabled,false);
assert.equal(elements.power.disabled,true);
elements.device.value='';
elements.device.onchange();
assert.deepEqual(messages.at(-1),{action:'device',key:'',value:''});
