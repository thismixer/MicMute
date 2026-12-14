// Embedded in the Go binary. One Gtk.Application per login session.
imports.gi.versions.Gtk = '4.0';
imports.gi.versions.WebKit = '6.0';
imports.gi.versions.Gdk = '4.0';
const {Gtk, Gdk, Gio, GLib} = imports.gi;
const send = (action, key = '', value = '') => print(JSON.stringify({action, key, value}));
function modifiers(state) {
    const M = Gdk.ModifierType;
    return [!!(state & M.CONTROL_MASK), !!(state & M.ALT_MASK),
        !!(state & M.SHIFT_MASK), !!(state & (M.SUPER_MASK | M.META_MASK))];
}
const app = new Gtk.Application({application_id: 'io.micmute.MicMute'});
GLib.set_application_name('MicMute');
let win, web, input, nativeView, recording = false, current;
let localHold = 0;
function releaseMouse() {
    if (localHold) send('up');
    localHold = 0;
}
function read() {
    input.read_line_async(GLib.PRIORITY_DEFAULT, null, (stream, result) => {
        const [line] = stream.read_line_finish_utf8(result);
        if (line === null) {
            app.quit();
            return;
        }
        const data = JSON.parse(line);
        if (data.config) current = data;
        if (nativeView) nativeView.draw(data);
        else if (data.html) web.load_html(data.html, null);
        else web.evaluate_javascript('window.receive(' + JSON.stringify(data) + ')', -1, null, null, null, null);
        read();
    });
}
app.connect('activate', () => {
    if (win) {
        win.present();
        return;
    }
    let StdIn;
    try { StdIn = imports.gi.GioUnix.InputStream; }
    catch (_) { StdIn = Gio.UnixInputStream; }
    input = new Gio.DataInputStream({base_stream: new StdIn({fd: 0, close_fd: false})});
    win = new Gtk.ApplicationWindow({
        application: app, title: 'MicMute', default_width: 510, default_height: 624,
        resizable: false, icon_name: 'io.micmute.MicMute',
    });
    Gtk.Settings.get_default().gtk_application_prefer_dark_theme = true;
    // WebKit can consume back/forward buttons before mouse events reach the DOM.
    const mouse = new Gtk.GestureClick({button: 0, propagation_phase: Gtk.PropagationPhase.CAPTURE});
    mouse.connect('pressed', gesture => {
        const b = gesture.get_current_button();
        const n = b === 2 ? 3 : b >= 8 && b <= 12 ? b - 4 : 0;
        if (!n) return;
        const state = gesture.get_current_event_state();
        // On GNOME Wayland a button delivered to this surface is not
        // delivered to the Shell extension. Only handle our bound buttons.
        if (!recording) {
            if (current?.backend !== 'gnome' || !current.online || current.recording ||
                GLib.getenv('XDG_SESSION_TYPE') !== 'wayland') return;
            const [ctrl, alt, shift, meta] = modifiers(state);
            const combo = [ctrl && 'Ctrl', alt && 'Alt', shift && 'Shift', meta && 'Super', 'Mouse' + n].filter(Boolean).join('+');
            const config = current.config;
            if (combo === config.hold) {
                if (localHold) return;
                localHold = b;
                send('down');
            } else if (!config.double && combo === config.toggle) send('flip');
            else return;
            gesture.set_state(Gtk.EventSequenceState.CLAIMED);
            return;
        }
        const args = [n, ...modifiers(state)];
        gesture.set_state(Gtk.EventSequenceState.CLAIMED);
        if (nativeView) nativeView.bind('Mouse' + n, ...modifiers(state));
        else web.evaluate_javascript('window.recordMouse(' + args.join(',') + ')', -1, null, null, null, null);
    });
    mouse.connect('released', gesture => {
        if (gesture.get_current_button() === localHold) releaseMouse();
    });
    mouse.connect('cancel', releaseMouse);
    win.connect('notify::is-active', () => { if (!win.is_active) releaseMouse(); });
    win.connect('close-request', () => { releaseMouse(); return false; });
    win.add_controller(mouse);
    const remapped = new Gtk.EventControllerKey({propagation_phase: Gtk.PropagationPhase.CAPTURE});
    remapped.connect('key-pressed', (_controller, val, code, mods) => {
        if (!recording || (code !== 191 && code !== 192)) return false;
        const n = code - 187;
        if (!current?.mouseMap?.includes(String(n))) return false;
        if (nativeView) nativeView.bind('Mouse' + n, ...modifiers(mods));
        else web.evaluate_javascript('window.recordMouse(' + [n, ...modifiers(mods)].join(',') + ')', -1, null, null, null, null);
        return true;
    });
    win.add_controller(remapped);
    if (nativeMode) {
        nativeView = createNative(win, send);
        win.present();
        send('ready');
        read();
        return;
    }
    web = new imports.gi.WebKit.WebView();
    web.connect('notify::title', () => {
        win.set_title(web.get_title() || 'MicMute');
    });
    const bridge = web.get_user_content_manager();
    bridge.connect('script-message-received::micmute', (_m, value) => {
        const raw = value.to_string();
        const msg = JSON.parse(raw);
        if (msg.action === 'record') recording = true;
        if (['cancel', 'bind', 'reset'].includes(msg.action)) recording = false;
        print(raw);
    });
    bridge.register_script_message_handler('micmute', null);
    let previousCrash;
    web.connect('web-process-terminated', () => {
        const now = GLib.get_monotonic_time();
        if (previousCrash && now - previousCrash < 10000000) {
            printerr('MicMute: WebKit не смог восстановить окно. Проверьте обновления WebKitGTK и bubblewrap.');
            send('fallback');
            app.quit();
            return;
        }
        previousCrash = now;
        recording = false;
        print('{"action":"cancel"}');
        print('{"action":"load"}');
    });
    win.set_child(web);
    win.present();
    print('{"action":"load"}');
    read();
});
app.run([]);
