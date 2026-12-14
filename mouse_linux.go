package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"micmute/internal/engine"
)

// Mutter routes pointer events over client windows before Shell extensions.
// This opt-in, per-model hwdb snippet lets Mutter grab the two HID side
// buttons as physical function keys. MicMute never opens an input device.
const mouseRule = "/etc/udev/hwdb.d/90-micmute.hwdb"

var mouseModalias = regexp.MustCompile(`^input:b(0003|0005)v[0-9A-F]{4}p[0-9A-F]{4}`)

type pointer struct {
	event, alias, name, modalias string
	buttons                      uint64
}

func mouseDevices(root string) []pointer {
	var result []pointer
	events, _ := filepath.Glob(filepath.Join(root, "event[0-9]*"))
	for _, ev := range events {
		dir := filepath.Join(ev, "device")
		read := func(key string) string {
			b, _ := os.ReadFile(filepath.Join(dir, key))
			return strings.TrimSpace(string(b))
		}
		modalias := read("modalias")
		alias := mouseModalias.FindString(modalias)
		if alias == "" {
			continue
		}
		// sysfs lists the most significant word first. BTN_LEFT, BTN_RIGHT,
		// BTN_SIDE and BTN_EXTRA are 0x110, 0x111, 0x113 and 0x114.
		fields := strings.Fields(read("capabilities/key"))
		if len(fields) < 5 {
			continue
		}
		buttons, e := strconv.ParseUint(fields[len(fields)-5], 16, 64)
		if e != nil || buttons&(3<<16) != 3<<16 || buttons&(3<<19) == 0 {
			continue
		}
		result = append(result, pointer{event: filepath.Base(ev), alias: alias, name: plain(read("name")), modalias: modalias, buttons: buttons})
	}
	return result
}

func sideButtons(c engine.Config) string {
	keys := []string{c.Hold}
	if !c.Double {
		keys = append(keys, c.Toggle)
	}
	var out string
	for _, n := range []string{"4", "5"} {
		for _, combo := range keys {
			if strings.HasSuffix(combo, "Mouse"+n) {
				out += n
				break
			}
		}
	}
	return out
}

func chooseMouse(devices []pointer, event string, c engine.Config) (pointer, error) {
	buttons := sideButtons(c)
	if buttons == "" {
		return pointer{}, errors.New("сначала назначьте Mouse4 или Mouse5 в MicMute")
	}
	var matches []pointer
	var names []string
	for _, dev := range devices {
		if event != "" && event != dev.event {
			continue
		}
		if strings.Contains(buttons, "4") && dev.buttons&(1<<19) == 0 {
			continue
		}
		if strings.Contains(buttons, "5") && dev.buttons&(1<<20) == 0 {
			continue
		}
		matches = append(matches, dev)
		names = append(names, fmt.Sprintf("  %s — micmute mouse-map install %s", dev.name, dev.event))
	}
	if len(matches) == 0 {
		return pointer{}, errors.New("не найдена подходящая USB или Bluetooth мышь с боковой кнопкой")
	}
	if len(matches) > 1 {
		return pointer{}, fmt.Errorf("найдено несколько мышей. Для установки выберите одну команду\n%s", strings.Join(names, "\n"))
	}
	return matches[0], nil
}

func mouseHWDB(device pointer, c engine.Config) (string, error) {
	buttons := sideButtons(c)
	var out strings.Builder
	fmt.Fprintf(&out, "# MicMute mouse sides %s\nevdev:%s*\n", buttons, device.alias)
	for _, n := range buttons {
		f := fmt.Sprintf("f%d", int(n-'0')+9)
		if strings.HasSuffix(strings.ToLower(c.Hold), f) || (!c.Double && strings.HasSuffix(strings.ToLower(c.Toggle), f)) {
			return "", fmt.Errorf("освободите %s в настройках MicMute", strings.ToUpper(f))
		}
		fmt.Fprintf(&out, " KEYBOARD_KEY_9000%c=%s\n", n, f)
	}
	return out.String(), nil
}

func installedMouseMap() string {
	data, _ := os.ReadFile(mouseRule)
	return mappedButtons(string(data))
}

func mappedButtons(data string) string {
	var active string
	for _, entry := range strings.Split(data, "\n") {
		switch strings.TrimSpace(entry) {
		case "KEYBOARD_KEY_90004=f13":
			active += "4"
		case "KEYBOARD_KEY_90005=f14":
			active += "5"
		}
	}
	return active
}

func printMouseMap(args []string) error {
	install := len(args) > 0 && args[0] == "install"
	if install {
		args = args[1:]
	}
	var event string
	if len(args) > 1 {
		return errors.New("используйте micmute mouse-map [install] [eventN]")
	}
	if len(args) == 1 {
		event = args[0]
	}
	r, err := execute(message{Action: "keys"})
	if err != nil {
		return err
	}
	dev, err := chooseMouse(mouseDevices("/sys/class/input"), event, r.Config)
	if err != nil {
		return err
	}
	rule, err := mouseHWDB(dev, r.Config)
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "Это правило заменяет обычное действие назначенных кнопок на F13/F14 у всех мышей этой модели, даже при закрытом MicMute.")
	fmt.Print(rule)
	if !install {
		fmt.Fprintln(os.Stderr, "Показан предварительный просмотр. Для установки выполните micmute mouse-map install", event)
		return nil
	}
	return installMouseMap(rule, dev)
}

// Only the explicit install subcommand may write the fixed system file.
// Never run MicMute itself with elevated privileges.
func installMouseMap(rule string, dev pointer) error {
	if os.Geteuid() == 0 {
		return errors.New("выполните micmute mouse-map install без sudo, чтобы использовать ваши настройки")
	}
	hwdb, err := exec.LookPath("systemd-hwdb")
	if err != nil {
		return errors.New("нужна команда systemd-hwdb")
	}
	if _, err = exec.LookPath("sudo"); err != nil {
		return errors.New("для установки правила нужен sudo")
	}
	if err = canInstallRule(mouseRule, rule); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "Мышь %s (%s). Системное правило будет сохранено в %s.\n", dev.name, dev.event, mouseRule)
	// Pass the generated text on stdin. No user-controlled path is opened by sudo.
	if err = runAdmin(rule, "/usr/bin/install", "-Dm644", "/dev/stdin", mouseRule); err != nil {
		return fmt.Errorf("не удалось установить правило: %w", err)
	}
	saved, err := os.ReadFile(mouseRule)
	if err != nil || string(saved) != rule {
		return fmt.Errorf("содержимое %s не совпало с правилом", mouseRule)
	}
	if err = runAdmin("", "/usr/bin/systemd-hwdb", "update"); err != nil {
		return fmt.Errorf("правило сохранено, но база не обновлена. Повторите sudo systemd-hwdb update: %w", err)
	}
	out, err := exec.Command(hwdb, "query", "evdev:"+dev.modalias).Output()
	if err != nil || !matchesRule(rule, string(out)) {
		return fmt.Errorf("база hwdb не подтвердила привязку для %s. Проверьте конфликты в /etc/udev/hwdb.d", dev.event)
	}
	fmt.Println("Правило сохранено и проверено. Перезагрузите компьютер, затем проверьте нажатия через micmute doctor.")
	return nil
}

func runAdmin(data string, args ...string) error {
	cmd := exec.Command("sudo", args...)
	cmd.Stdin = strings.NewReader(data)
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	return cmd.Run()
}

func matchesRule(rule, query string) bool {
	want, got := mappedButtons(rule), mappedButtons(query)
	if want == "" {
		return false
	}
	for _, n := range want {
		if !strings.ContainsRune(got, n) {
			return false
		}
	}
	return true
}

// Do not overwrite an existing rule that was extended by hand.
var generatedRule = regexp.MustCompile(`^# MicMute mouse sides (4|5|45)\nevdev:input:b(0003|0005)v[0-9A-F]{4}p[0-9A-F]{4}\*\n( KEYBOARD_KEY_90004=f13\n)?( KEYBOARD_KEY_90005=f14\n)?$`)

func canInstallRule(path, rule string) error {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s не является обычным файлом", path)
	}
	old, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(old) > 0 && string(old) != rule && !generatedRule.Match(old) {
		return fmt.Errorf("файл %s уже содержит другое правило. Сохраните его отдельно перед установкой", path)
	}
	return nil
}
