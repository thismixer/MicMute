// Embedded in the Go binary. One Gtk.Application per login session.
imports.gi.versions.Gtk = '4.0';
imports.gi.versions.WebKit = '6.0';
const {Gtk, WebKit, Gio, GLib} = imports.gi;
const app = new Gtk.Application({application_id: 'io.micmute.MicMute'});
GLib.set_application_name('MicMute');
let win, web, input;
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
    const StdIn = Gio.UnixInputStream ?? imports.gi.GioUnix.InputStream;
    input = new Gio.DataInputStream({base_stream: new StdIn({fd: 0, close_fd: false})});
    win = new Gtk.ApplicationWindow({
        application: app, title: 'MicMute', default_width: 510, default_height: 548,
        resizable: false, icon_name: 'io.micmute.MicMute',
    });
    Gtk.Settings.get_default().gtk_application_prefer_dark_theme = true;
    web = new WebKit.WebView();
    const bridge = web.get_user_content_manager();
    bridge.connect('script-message-received::micmute', (_m, value) => print(value.to_string()));
    bridge.register_script_message_handler('micmute', null);
    win.set_child(web);
    win.present();
    print('{"action":"load"}');
    read();
});
app.run([]);
