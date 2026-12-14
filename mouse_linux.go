package main

import (
	"errors"
	"fmt"
	"os"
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
	event, alias, name string
	buttons            uint64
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
		alias := mouseModalias.FindString(read("modalias"))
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
		result = append(result, pointer{filepath.Base(ev), alias, plain(read("name")), buttons})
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

func mouseHWDB(devices []pointer, event string, c engine.Config) (string, error) {
	buttons := sideButtons(c)
	if buttons == "" {
		return "", errors.New("сначала назначьте Mouse4 или Mouse5 в MicMute")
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
		names = append(names, dev.event+" "+dev.name)
	}
	if len(matches) == 0 {
		return "", errors.New("не найдена подходящая USB или Bluetooth мышь с боковой кнопкой")
	}
	if len(matches) > 1 {
		return "", fmt.Errorf("уточните мышь командой micmute mouse-map eventN из списка\n%s", strings.Join(names, "\n"))
	}
	var out strings.Builder
	fmt.Fprintf(&out, "# MicMute mouse sides %s\nevdev:%s*\n", buttons, matches[0].alias)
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
	var active string
	for _, entry := range strings.Split(string(data), "\n") {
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
	var event string
	if len(args) > 1 {
		return errors.New("используйте micmute mouse-map [eventN]")
	}
	if len(args) == 1 {
		event = args[0]
	}
	r, err := execute(message{Action: "keys"})
	if err != nil {
		return err
	}
	rule, err := mouseHWDB(mouseDevices("/sys/class/input"), event, r.Config)
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "Правило меняет назначенные боковые кнопки на F13/F14 для всей системы, в том числе при закрытом MicMute. Для установки сохраните вывод в", mouseRule, "и обновите systemd-hwdb.")
	fmt.Print(rule)
	return nil
}
