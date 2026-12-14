package audio

import (
	"fmt"
	"micmute/internal/engine"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// A LED is useful only when it belongs to the USB device providing this
// exact input. Never touch a laptop key LED or take ownership from a driver.
func (Pulse) Indicator(d engine.Device, apply bool) string {
	return usbIndicator("/sys", d.Card, d.Muted, apply)
}

func usbParent(link string) string {
	path, err := filepath.EvalSymlinks(link)
	if err != nil {
		return ""
	}
	for ; path != filepath.Dir(path); path = filepath.Dir(path) {
		if _, e := os.Stat(filepath.Join(path, "idVendor")); e != nil {
			continue
		}
		if _, e := os.Stat(filepath.Join(path, "idProduct")); e == nil {
			return path
		}
	}
	return ""
}

func usbIndicator(root, card string, muted, apply bool) string {
	const absent = "Linux не предоставил индикатор micmute для этого входа"
	id, err := strconv.ParseUint(card, 10, 16)
	if err != nil {
		return absent
	}
	parent := usbParent(filepath.Join(root, "class", "sound", fmt.Sprintf("card%d", id), "device"))
	if parent == "" {
		return absent
	}
	leds, _ := filepath.Glob(filepath.Join(root, "class", "leds", "*:*:micmute"))
	var target string
	for _, led := range leds {
		if usbParent(led) != parent {
			continue
		}
		if target != "" {
			return "обнаружено несколько индикаторов, управление оставлено устройству"
		}
		target = led
	}
	if target == "" {
		return absent
	}
	trigger, err := os.ReadFile(filepath.Join(target, "trigger"))
	if !os.IsNotExist(err) && (err != nil || !strings.Contains(string(trigger), "[none]")) {
		return "индикатором управляет драйвер Linux"
	}
	if !apply {
		return "обнаружен индикатор micmute на USB-устройстве"
	}
	max, err := os.ReadFile(filepath.Join(target, "max_brightness"))
	if err != nil {
		return "недоступна яркость индикатора"
	}
	value, err := strconv.ParseUint(strings.TrimSpace(string(max)), 10, 32)
	if err != nil || value == 0 {
		return "недоступна яркость индикатора"
	}
	if !muted {
		value = 0
	}
	expected := strconv.FormatUint(value, 10)
	brightness := filepath.Join(target, "brightness")
	read := func() string { b, _ := os.ReadFile(brightness); return strings.TrimSpace(string(b)) }
	if read() != expected {
		f, e := os.OpenFile(brightness, os.O_WRONLY|os.O_TRUNC, 0)
		if e != nil {
			return "индикатор доступен только для чтения"
		}
		_, e = f.WriteString(expected + "\n")
		if closeErr := f.Close(); e != nil || closeErr != nil || read() != expected {
			return "индикатор не подтвердил переключение"
		}
	}
	return "индикатор micmute синхронизирован"
}
