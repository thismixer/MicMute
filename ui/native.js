// A plain GTK view for systems where the WebKit subprocess cannot start.
// It uses the same service messages as the WebKit interface.
function createNative(win, send) {
    const css = new Gtk.CssProvider();
    const theme = `
      window { background: #1c1c25; color: #f3f4fb; }
      .mic { border-radius: 60px; min-width: 108px; min-height: 108px; padding: 0;
             background: #292a35; border: 2px solid currentColor; }
      .mic:hover { background: #343643; }
      .live { color: #7fe6cc; } .muted { color: #ff9289; }
      .state { font-size: 24px; font-weight: bold; }
      .caption { color: #b9b8cb; font-size: 13px; }
      .warning { color: #ffb6a4; }
      .settings { background: #282832; padding: 8px 16px; border-radius: 16px; }
      .settings button { background: #424351; color: #f3f4fb; border-radius: 7px; }
      .settings button:hover { background: #50515e; }
      switch:checked { background: #7fe6cc; }
    `;
    if (css.load_from_string) css.load_from_string(theme);
    else css.load_from_data(theme);
    Gtk.StyleContext.add_provider_for_display(win.get_display(), css, Gtk.STYLE_PROVIDER_PRIORITY_APPLICATION);
    const box = new Gtk.Box({orientation: Gtk.Orientation.VERTICAL, spacing: 10,
        margin_top: 28, margin_bottom: 18, margin_start: 28, margin_end: 28});
    win.set_child(box);
    const icon = new Gtk.Image({pixel_size: 46});
    const power = new Gtk.Button({halign: Gtk.Align.CENTER, child: icon, sensitive: false, margin_bottom: 8});
    power.add_css_class('mic');
    box.append(power);
    function label(name, props = {}) {
        const widget = new Gtk.Label(props);
        widget.add_css_class(name);
        box.append(widget);
        return widget;
    }
    const state = label('state', {label: 'Проверяем микрофон…'});
    const device = new Gtk.DropDown({halign: Gtk.Align.CENTER, tooltip_text: 'Микрофон для MicMute'});
    box.append(device);
    let inputs = [], signature = '';
    device.connect('notify::selected', () => {
        if (drawing || !last || !inputs[device.selected]) return;
        const id = inputs[device.selected].id;
        if (id !== (last.config.input || '')) send('device', '', id);
    });
    const rows = new Gtk.Box({orientation: Gtk.Orientation.VERTICAL, margin_top: 15});
    rows.add_css_class('settings');
    box.append(rows);
    function row(name, control) {
        const row = new Gtk.Box({spacing: 8, height_request: 54});
        const text = new Gtk.Label({label: name, xalign: 0, hexpand: true});
        row.append(text);
        control.valign = Gtk.Align.CENTER;
        row.append(control);
        rows.append(row);
        return text;
    }
    const hold = new Gtk.Button(), toggle = new Gtk.Button();
    const twice = new Gtk.Switch(), login = new Gtk.Switch();
    row('Удерживать для речи', hold);
    row('Переключать звук', toggle);
    row('Двойное нажатие', twice);
    const loginLabel = row('Запускать при входе в систему', login);
    const reset = new Gtk.Button({label: 'Сбросить горячие клавиши', halign: Gtk.Align.CENTER});
    reset.add_css_class('flat');
    box.append(reset);
    const hint = label('caption', {wrap: true, max_width_chars: 48, justify: Gtk.Justification.CENTER});
    let last, drawing = false, timer = 0;
    function draw(data) {
        if (!data) return;
        last = data;
        drawing = true;
        const {problem, muted, holding, config, backend, autostart} = data;
        const title = problem ? 'Нет входа' : muted ? 'Выключен' : holding ? 'Можно говорить' : 'Включён';
        win.set_title('MicMute — ' + title);
        state.label = problem ? 'Вход недоступен' : muted ? 'Микрофон выключен' : holding ? title : 'Микрофон включён';
        const chosen = config.input || '';
        const available = data.inputs || [];
        const token = JSON.stringify([available, chosen, data.name]);
        if (token !== signature) {
            signature = token;
            const system = available.find(item => item.default)?.name || (!chosen && data.name);
            inputs = [{id: '', name: system ? 'Авто · ' + system : 'Системный микрофон'}, ...available];
            if (chosen && !inputs.some(item => item.id === chosen))
                inputs.push({id: chosen, name: 'Выбранный микрофон отключён'});
            device.model = Gtk.StringList.new(inputs.map(item =>
                item.name.length > 49 ? item.name.slice(0, 46) + '…' : item.name));
        }
        device.selected = inputs.findIndex(item => item.id === chosen);
        device.sensitive = !recording && inputs.length > 1;
        icon.icon_name = problem ? 'dialog-warning-symbolic' :
            muted ? 'microphone-sensitivity-muted-symbolic' : 'microphone-sensitivity-high-symbolic';
        power.sensitive = !problem;
        power.tooltip_text = muted ? 'Включить микрофон' : 'Выключить микрофон';
        power.remove_css_class(muted ? 'live' : 'muted');
        power.add_css_class(muted ? 'muted' : 'live');
        hold.label = recording === 'hold' ? 'Жду нажатия…' : config.hold;
        toggle.label = recording === 'toggle' ? 'Жду нажатия…' : config.double ? '2 × ' + config.hold : config.toggle;
        toggle.sensitive = !config.double;
        twice.active = !!config.double;
        login.active = !!autostart;
        loginLabel.label = backend === 'gnome' ? 'Автозапуск и значок GNOME' : 'Запускать при входе в систему';
        const issue = data.error || problem || data.keyError ||
            (backend === 'gnome' && !data.online && 'Горячие клавиши отключены. Включите «Автозапуск и значок GNOME».');
        hint.label = recording ? 'Нажмите клавишу, колёсико или боковую кнопку. Esc отменит запись.' :
            issue || (backend === 'gnome' ? 'Автозапуск управляет расширением GNOME, значком и горячими клавишами.' :
            'Чтобы изменить сочетание, нажмите на него и выберите клавишу или кнопку мыши.');
        if (!issue && !recording && backend === 'gnome' && [config.hold, config.double ? '' : config.toggle].some(key => {
            const n = key.match(/Mouse([45])$/)?.[1];
            return n && !data.mouseMap?.includes(n);
        })) hint.label = 'Если боковая кнопка не работает в других окнах, выполните micmute mouse-map. Подробности в micmute help.';
        if (issue && !recording) hint.add_css_class('warning');
        else hint.remove_css_class('warning');
        drawing = false;
    }
    function finish(value) {
        if (!recording) return;
        const key = recording;
        recording = false;
        if (timer) GLib.Source.remove(timer);
        timer = 0;
        send(value ? 'bind' : 'cancel', key, value);
        draw(last);
    }
    function start(key) {
        if (!last) return;
        if (recording === key) { finish(); return; }
        finish();
        recording = key;
        send('record', key);
        timer = GLib.timeout_add(GLib.PRIORITY_DEFAULT, 14500, () => {
            timer = 0;
            finish();
            return GLib.SOURCE_REMOVE;
        });
        draw(last);
    }
    function bind(key, ctrl, alt, shift, meta) {
        finish([ctrl && 'Ctrl', alt && 'Alt', shift && 'Shift', meta && 'Super', key].filter(Boolean).join('+'));
    }
    const keys = new Gtk.EventControllerKey({propagation_phase: Gtk.PropagationPhase.CAPTURE});
    keys.connect('key-pressed', (_controller, val, code, mods) => {
        if (!recording) return false;
        const name = Gdk.keyval_name(val);
        if (name === 'Escape') { finish(); return true; }
        const latin = ['QWERTYUIOP','ASDFGHJKL','ZXCVBNM'].map((letters,i) => letters[code - [24,38,52][i]]).find(Boolean);
        const key = latin || (code >= 10 && code <= 19 ? String((code-9)%10) : code === 49 ? 'Backquote' :
            ({Return:'Enter', space:'Space', BackSpace:'Backspace', grave:'Backquote', ISO_Left_Tab:'Tab'})[name] || name);
        if (/^(?:[A-Z0-9]|F[1-9]|F1[0-9]|Tab|Enter|Space|Backquote|Up|Down|Left|Right|Backspace)$/.test(key))
            bind(key, ...modifiers(mods));
        return true;
    });
    win.add_controller(keys);
    win.connect('notify::is-active', () => { if (!win.is_active) finish(); });
    hold.connect('clicked', () => start('hold'));
    toggle.connect('clicked', () => start('toggle'));
    power.connect('clicked', () => { finish(); send('toggle'); });
    reset.connect('clicked', () => { finish(); send('reset'); });
    for (const [widget, action] of [[twice, 'double'], [login, 'autostart']]) {
        widget.connect('notify::active', () => {
            if (drawing || !last) return;
            const value = widget.active ? 'on' : 'off';
            finish();
            send(action, '', value);
        });
    }
    return {draw, bind};
}
