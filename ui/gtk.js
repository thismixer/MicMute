// Embedded in the Go binary. One Gtk.Application per login session.
imports.gi.versions.Gtk = '4.0';
imports.gi.versions.WebKit = '6.0';
imports.gi.versions.Gdk = '4.0';
const {Gtk, Gdk, WebKit, Gio, GLib} = imports.gi;
const app = new Gtk.Application({application_id: 'io.micmute.MicMute'});
GLib.set_application_name('MicMute');
let win, web, input, recording = false;
function read() {
    input.read_line_async(GLib.PRIORITY_DEFAULT, null, (stream, result) => {
        const [line] = stream.read_line_finish_utf8(result);
        if (line === null) {
            app.quit();
            return;
        }
        const data = JSON.parse(line);
        if (data.html) web.load_html(data.html, null);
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
    web = new WebKit.WebView();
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
    // WebKit can consume back/forward buttons before mouse events reach the DOM.
    const mouse = new Gtk.GestureClick({button: 0, propagation_phase: Gtk.PropagationPhase.CAPTURE});
    mouse.connect('pressed', gesture => {
        if (!recording) return;
        const b = gesture.get_current_button();
        const n = b === 2 ? 3 : b >= 8 && b <= 12 ? b - 4 : 0;
        if (!n) return;
        const state = gesture.get_current_event_state();
        const M = Gdk.ModifierType;
        const args = [n, !!(state & M.CONTROL_MASK), !!(state & M.ALT_MASK),
            !!(state & M.SHIFT_MASK), !!(state & (M.SUPER_MASK | M.META_MASK))];
        gesture.set_state(Gtk.EventSequenceState.CLAIMED);
        web.evaluate_javascript('window.recordMouse(' + args.join(',') + ')', -1, null, null, null, null);
    });
    win.add_controller(mouse);
    bridge.register_script_message_handler('micmute', null);
    let previousCrash;
    web.connect('web-process-terminated', () => {
        const now = GLib.get_monotonic_time();
        if (previousCrash && now - previousCrash < 10000000) {
            printerr('MicMute: WebKit не смог восстановить окно. Проверьте обновления WebKitGTK и bubblewrap.');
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
