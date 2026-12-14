import {readFileSync} from 'node:fs';
import {runInNewContext} from 'node:vm';
import assert from 'node:assert/strict';
const source=readFileSync(new URL('./extension.js',import.meta.url),'utf8')
    .replace(/^import .*;$/gm,'').replace('export default class','class');
let timer,mods=12,press,release;
const keys=new Map(), actions=[];
let count=0;
const display={
    grab_accelerator(key,flags){
        assert.ok(flags===144 || flags===16);
        if(key==='F7')return 0;
        keys.set(++count,key);return count;
    },
    ungrab_accelerator(id){keys.delete(id);},
    connect(signal,fn){if(signal==='accelerator-activated')press=fn;else release=fn;return signal;},
    disconnect(){},
};
class Item{
    constructor(){this.label={};this.menu={addAction:()=>new Item(),addMenuItem(){}};}
    add_child(){}
    connect(name,func){this[name]=func;}
    setSensitive(){}
    destroy(){}
}
const sandbox={
    Extension:class{},Clutter:{EVENT_STOP:true,EVENT_PROPAGATE:false,EventType:{BUTTON_PRESS:1,BUTTON_RELEASE:2},ModifierType:{CONTROL_MASK:4,MOD1_MASK:8,SHIFT_MASK:1,MOD4_MASK:64,SUPER_MASK:128}},
    GLib:{Source:{remove(){timer=null;}},timeout_add(_,ms,fn){timer=fn;return 1;},
        build_filenamev(){},get_home_dir(){},file_test(){return false;},FileTest:{}},
    Meta:{KeyBindingFlags:{IGNORE_AUTOREPEAT:16,TRIGGER_RELEASE:128},external_binding_name_for_action:x=>x},
    Main:{wm:{allowKeybinding(){}},panel:{addToStatusArea(){}},notifyError(){}},
    Shell:{ActionMode:{NORMAL:1,OVERVIEW:2,NONE:0}},
    St:{Icon:class{}}, PanelMenu:{Button:Item},PopupMenu:{PopupMenuItem:Item,PopupSeparatorMenuItem:Item},
    global:{display,stage:{connect(signal,fn){this.mouse=fn;return 3},disconnect(){this.mouse=null}},get_pointer:()=>[0,0,mods]},
};
const ext=runInNewContext(source+'\nnew MicMute()',sandbox);
ext._start=()=>{};
ext._send=(name,value)=>actions.push(value||name);
ext.enable();
const state={config:{hold:'Ctrl+Alt+Space',toggle:'Ctrl+Alt+M',double:false}};
ext._update(state);
assert.deepEqual([...keys.values()],['<Control><Alt>space','<Control><Alt>m']);
let menus=0;
ext._button.menu.toggle=()=>menus++;
const click=(type,b)=>ext._button['captured-event'](null,{type:()=>type,get_button:()=>b});
const countBefore=actions.length;
assert.ok(click(1,1)&&click(2,1));
assert.equal(actions.length,countBefore+1);
assert.equal(actions.at(-1),'toggle');
assert.ok(click(1,3));
assert.equal(menus,1);
assert.equal(actions.length,countBefore+1);
assert.match(ext._icon.style,/7fe6cc/);
ext._update({...state,config:{...state.config,input:'new USB input'},muted:true});
assert.match(ext._icon.style,/ff9289/);
assert.equal(count,2);
press(null,1);release(null,1);press(null,2);release(null,2);
assert.deepEqual(actions.slice(-3),['down','up','flip']);
press(null,1);mods=8;timer();
assert.equal(actions.at(-1),'up');
state.config.double=true;ext._update(state);assert.equal(keys.size,1);
ext._update({...state,recording:'hold'});assert.equal(keys.size,0);
state.config.hold='F7';ext._update(state);assert.match(actions.at(-1),/F7/);
state.config.hold='F8';ext._update({...state,muted:true});assert.match(ext._icon.icon_name,/muted/);
state.config={hold:'Ctrl+Mouse4',toggle:'Mouse3',double:false};
ext._update(state);
const mouse=(type,b,mask=0)=>sandbox.global.stage.mouse(null,{type:()=>type,get_button:()=>b,get_state:()=>mask});
assert.equal(mouse(1,1),false);
assert.equal(mouse(1,8),false);
assert.equal(mouse(1,8,4),true);
assert.equal(mouse(2,8),true);
assert.equal(mouse(1,2),true);
assert.equal(mouse(2,2),true);
assert.deepEqual(actions.slice(-3),['down','up','flip']);
mouse(1,2);
mouse(1,2);
assert.deepEqual(actions.slice(-2),['flip','flip']);
state.config={hold:'Backquote',toggle:'Mouse5',double:false};
ext._update(state);
assert.deepEqual([...keys.values()],['grave']);
assert.match(ext._icon.icon_name,/high/);
state.config={hold:'Ctrl+Mouse4',toggle:'Mouse5',double:false};
ext._update({...state,mouseMap:'45'});
assert.deepEqual([...keys.values()],['<Control>0xbf','0xc0']);
const [holdId,flipId]=keys.keys();
press(null,holdId);release(null,holdId);press(null,flipId);release(null,flipId);
assert.deepEqual(actions.slice(-3),['down','up','flip']);
ext._update({...state,problem:'disconnected'});
assert.match(ext._icon.icon_name,/warning/);
click(1,1);
assert.equal(menus,2);
ext.disable();assert.equal(sandbox.global.stage.mouse,null);assert.equal(keys.size,0);
// A fresh login with the user's Mouse5 double-tap setting must register
// F14 without visiting settings first. One press/release per tap.
ext.enable();
ext._update({config:{hold:'Mouse5',double:true,toggle:'Ctrl+Alt+M'},mouseMap:'5'});
assert.deepEqual([...keys.values()],['0xc0']);
const [mouse5]=keys.keys();
press(null,mouse5);release(null,mouse5);
press(null,mouse5);release(null,mouse5);
assert.deepEqual(actions.slice(-4),['down','up','down','up']);
ext.disable();
assert.equal(keys.size,0);
console.log('GNOME Shell adapter: press, release, modifiers, toggle, recording, conflict, panel and disable OK');
