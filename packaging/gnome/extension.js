import Clutter from 'gi://Clutter';
import Gio from 'gi://Gio';
import GLib from 'gi://GLib';
import Meta from 'gi://Meta';
import Shell from 'gi://Shell';
import St from 'gi://St';
import {Extension} from 'resource:///org/gnome/shell/extensions/extension.js';
import * as Main from 'resource:///org/gnome/shell/ui/main.js';
import * as PanelMenu from 'resource:///org/gnome/shell/ui/panelMenu.js';
import * as PopupMenu from 'resource:///org/gnome/shell/ui/popupMenu.js';

const masks = {
    Ctrl: Clutter.ModifierType.CONTROL_MASK, Shift: Clutter.ModifierType.SHIFT_MASK,
    Alt: Clutter.ModifierType.MOD1_MASK, Super: Clutter.ModifierType.SUPER_MASK | Clutter.ModifierType.MOD4_MASK,
};
function accelerator(shortcut) {
    const mods = shortcut.split('+');
    const key = mods.pop();
    const names = {Backquote: 'grave', Enter: 'Return', Space: 'space', Backspace: 'BackSpace'};
    const keysym = names[key] ?? (key.length === 1 ? key.toLowerCase() : key);
    return mods.map(m => '<' + (m === 'Ctrl' ? 'Control' : m) + '>').join('') + keysym;
}

export default class MicMute extends Extension {
    enable() {
        this._bindings = new Map();
        this._mouse = [];
        this._mouseDown = new Map();
        this._button = new PanelMenu.Button(0.5, 'MicMute', false);
        this._icon = new St.Icon({icon_name: 'microphone-sensitivity-muted-symbolic', style_class: 'system-status-icon'});
        this._button.add_child(this._icon);
        // Handle pointer clicks before PanelMenu.Button opens its menu.
        // Leave keyboard navigation and touch activation to Shell.
        this._button.connect('captured-event', (_button, event) => {
            const type = event.type();
            if (type !== Clutter.EventType.BUTTON_PRESS && type !== Clutter.EventType.BUTTON_RELEASE)
                return Clutter.EVENT_PROPAGATE;
            const button = event.get_button();
            if (button !== 1 && button !== 3) return Clutter.EVENT_PROPAGATE;
            if (type === Clutter.EventType.BUTTON_PRESS) {
                if (button === 3 || !this._available) this._button.menu.toggle();
                else this._send('toggle');
            }
            return Clutter.EVENT_STOP;
        });
        this._status = new PopupMenu.PopupMenuItem('MicMute', {reactive: false});
        this._button.menu.addMenuItem(this._status);
        this._toggle = this._button.menu.addAction('Переключить микрофон', () => this._send('toggle'));
        this._button.menu.addMenuItem(new PopupMenu.PopupSeparatorMenuItem());
        this._button.menu.addAction('Открыть MicMute…', () => {
            try { Gio.Subprocess.new([this._binary, 'gui'], Gio.SubprocessFlags.NONE); }
            catch (e) { Main.notifyError('MicMute', e.message); }
        });
        Main.panel.addToStatusArea(this.uuid, this._button, 0, 'right');
        const userBin = GLib.build_filenamev([GLib.get_home_dir(), '.local', 'bin', 'micmute']);
        this._binary = this.path?.startsWith('/usr/share/') && GLib.file_test('/usr/bin/micmute', GLib.FileTest.IS_EXECUTABLE)
            ? '/usr/bin/micmute' : GLib.file_test(userBin, GLib.FileTest.IS_EXECUTABLE) ? userBin : 'micmute';
        this._press = global.display.connect('accelerator-activated', (_d, id) => {
            const key = this._bindings.get(id);
            if (!key) return;
            if (key.kind === 'hold') {
                this._send('down');
                this._watchModifiers(key.mods);
            } else this._send('flip');
        });
        // Mutter added accelerator-deactivated in GNOME 47.
        this._release = Meta.KeyBindingFlags.TRIGGER_RELEASE ? global.display.connect('accelerator-deactivated', (_d, id) => {
            if (this._bindings.get(id)?.kind === 'hold') {
                this._stopWatch();
                this._send('up');
            }
        }) : 0;
        this._start();
    }

    _start() {
        try {
            this._proc = Gio.Subprocess.new([this._binary, 'panel'],
                Gio.SubprocessFlags.STDIN_PIPE | Gio.SubprocessFlags.STDOUT_PIPE);
            this._out = this._proc.get_stdin_pipe();
            const stream = new Gio.DataInputStream({base_stream: this._proc.get_stdout_pipe()});
            this._read(stream, this._proc);
        } catch (e) { this._fail(e.message); }
    }

    _read(stream, proc) {
        stream.read_line_async(GLib.PRIORITY_DEFAULT, null, (src, result) => {
            if (this._proc !== proc) return;
            try {
                const [line] = src.read_line_finish_utf8(result);
                if (line === null) {
                    this._fail('Служба остановлена');
                    return;
                }
                this._update(JSON.parse(line));
                this._read(stream, proc);
            } catch (e) { this._fail(e.message); }
        });
    }

    _fail(reason) {
        console.error('MicMute: ' + reason);
        this._status.label.text = 'MicMute недоступен';
        this._available = false;
        this._icon.style = 'color: #ffc573;';
        this._icon.icon_name = 'dialog-warning-symbolic';
        this._toggle.setSensitive(false);
        this._unbind();
        this._close();
        this._retry = GLib.timeout_add_seconds(GLib.PRIORITY_DEFAULT, 5, () => {
            this._retry = 0;
            this._start();
            return GLib.SOURCE_REMOVE;
        });
    }

    _send(action, value = '') {
        if (!this._out) return;
        try {
            const bytes = new TextEncoder().encode(JSON.stringify({action, value}) + '\n');
            this._out.write_all(bytes, null);
        } catch (e) { this._fail(e.message); }
    }

    // Some compositors match release against the *current* modifiers.
    // End the hold when a required modifier goes up before the main key.
    _watchModifiers(mods) {
        this._stopWatch();
        if (!mods.length) return;
        this._watch = GLib.timeout_add(GLib.PRIORITY_DEFAULT, 35, () => {
            const state = global.get_pointer()[2];
            if (mods.every(m => state & masks[m])) return GLib.SOURCE_CONTINUE;
            this._watch = 0;
            this._send('up');
            return GLib.SOURCE_REMOVE;
        });
    }
    _stopWatch() {
        if (this._watch) GLib.Source.remove(this._watch);
        this._watch = 0;
    }
    _mouseEvent(event) {
        const type = event.type();
        const down = type === Clutter.EventType.BUTTON_PRESS;
        if (!down && type !== Clutter.EventType.BUTTON_RELEASE) return false;
        const button = event.get_button();
        if (!down) {
            const kind = this._mouseDown.get(button);
            this._mouseDown.delete(button);
            if (kind === 'hold') {
                this._stopWatch();
                this._send('up');
            }
            return !!kind;
        }
        // Mouse buttons have no keyboard-style auto-repeat. A missing release
        // (e.g. unplug or a Shell grab) must not swallow the next press.
        if (this._mouseDown.get(button) === 'hold') {
            this._stopWatch();
            this._send('up');
        }
        this._mouseDown.delete(button);
        const state = event.get_state();
        const match = this._mouse.find(b => b.button === button &&
            Object.keys(masks).every(m => !!(state & masks[m]) === b.mods.includes(m)));
        if (!match) return false;
        this._mouseDown.set(button, match.kind);
        this._send(match.kind === 'hold' ? 'down' : 'flip');
        if (match.kind === 'hold') this._watchModifiers(match.mods);
        return true;
    }

    _unbind() {
        if (this._mouseSignal) global.stage.disconnect(this._mouseSignal);
        this._mouseSignal = 0;
        this._mouse = [];
        this._mouseDown.clear();
        this._stopWatch();
        for (const id of this._bindings.keys()) {
            Main.wm.allowKeybinding(Meta.external_binding_name_for_action(id), Shell.ActionMode.NONE);
            global.display.ungrab_accelerator(id);
        }
        this._bindings.clear();
        this._registered = '';
    }

    _update(s) {
        const status = s.problem ? 'Вход недоступен' : s.muted ? 'Микрофон выключен' : 'Микрофон включён';
        this._icon.icon_name = s.problem ? 'dialog-warning-symbolic' :
            s.muted ? 'microphone-sensitivity-muted-symbolic' : 'microphone-sensitivity-high-symbolic';
        this._available = !s.problem;
        this._icon.style = 'color: ' + (s.problem ? '#ffc573' : s.muted ? '#ff9289' : '#7fe6cc') + ';';
        this._button.accessible_name = status;
        this._status.label.text = s.name ? status + ' · ' + s.name : status;
        this._toggle.label.text = s.muted ? 'Включить микрофон' : 'Выключить микрофон';
        this._toggle.setSensitive(!s.problem);
        const signature = s.recording ? 'paused' : JSON.stringify([s.config.hold, s.config.toggle, s.config.double, s.mouseMap]);
        if (this._registered === signature) return;
        this._unbind();
        this._registered = signature;
        if (s.recording) return;
        const failed = [];
        for (const kind of (s.config.double ? ['hold'] : ['hold', 'toggle'])) {
            let combo = s.config[kind];
            const mods = combo.split('+');
            const main = mods.pop();
            if (/^Mouse[3-8]$/.test(main)) {
                const n = Number(main[5]);
                this._mouse.push({button: n === 3 ? 2 : n + 4, mods, kind});
                // Optional per-model Linux HID mapping. Physical F13/F14
                // keycodes survive XKB layouts that name them XF86Tools etc.
                if (!s.mouseMap?.includes(String(n))) continue;
                combo = [...mods, n === 4 ? '0xbf' : '0xc0'].join('+');
            }
            if (kind === 'hold' && !this._release) {
                failed.push(combo + ' (удержание клавиши требует GNOME 47+)');
                continue;
            }
            const flags = Meta.KeyBindingFlags.IGNORE_AUTOREPEAT |
                (kind === 'hold' ? Meta.KeyBindingFlags.TRIGGER_RELEASE : 0);
            const id = global.display.grab_accelerator(accelerator(combo), flags);
            if (!id) {
                failed.push(combo);
                continue;
            }
            this._bindings.set(id, {kind, mods});
            Main.wm.allowKeybinding(Meta.external_binding_name_for_action(id),
                Shell.ActionMode.NORMAL | Shell.ActionMode.OVERVIEW);
        }
        if (this._mouse.length)
            this._mouseSignal = global.stage.connect('captured-event', (_stage, event) => this._mouseEvent(event));
        const warning = failed.length ? 'Не удалось назначить ' + failed.join(', ') + '. Выберите другие клавиши.' : '';
        this._send('keyError', warning);
        if (warning) Main.notifyError('MicMute', warning);
    }

    _close() {
        const out = this._out;
        this._out = null;
        this._proc = null;
        if (out) out.close_async(GLib.PRIORITY_DEFAULT, null, null);
    }

    disable() {
        if (this._retry) GLib.Source.remove(this._retry);
        this._retry = 0;
        global.display.disconnect(this._press);
        if (this._release) global.display.disconnect(this._release);
        this._unbind();
        this._close();
        this._button.destroy();
        this._button = null;
    }
}
