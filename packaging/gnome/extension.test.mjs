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
    setSensitive(){}
    destroy(){}
}
const sandbox={
    Extension:class{},Clutter:{EventType:{BUTTON_PRESS:1,BUTTON_RELEASE:2},ModifierType:{CONTROL_MASK:4,MOD1_MASK:8,SHIFT_MASK:1,MOD4_MASK:64,SUPER_MASK:128}},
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
state.config={hold:'Backquote',toggle:'Mouse5',double:false};
ext._update(state);
assert.deepEqual([...keys.values()],['grave']);
assert.match(ext._icon.icon_name,/high/);
ext._update({...state,problem:'disconnected'});
assert.match(ext._icon.icon_name,/warning/);
ext.disable();assert.equal(sandbox.global.stage.mouse,null);assert.equal(keys.size,0);
console.log('GNOME Shell adapter: press, release, modifiers, toggle, recording, conflict, panel and disable OK');
