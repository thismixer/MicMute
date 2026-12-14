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
	id, err := strconv.ParseUint(card, 10, 16)
	if err != nil {
		return "не удалось определить звуковую карту этого входа"
	}
	parent := usbParent(filepath.Join(root, "class", "sound", fmt.Sprintf("card%d", id), "device"))
	if parent == "" {
		return "у этого входа не найдено USB-устройство"
	}
	// Include only the USB model, never a serial number or a path.
	label := fmt.Sprintf("Карта %d", id)
	vendor, vErr := usbID(parent, "idVendor")
	product, pErr := usbID(parent, "idProduct")
	if vErr == nil && pErr == nil {
		label = fmt.Sprintf("USB %04x:%04x", vendor, product)
	}
	return label + " · " + indicatorStatus(root, parent, muted, apply)
}

func usbID(parent, key string) (uint64, error) {
	b, err := os.ReadFile(filepath.Join(parent, key))
	if err != nil {
		return 0, err
	}
	return strconv.ParseUint(strings.TrimSpace(string(b)), 16, 16)
}

func indicatorStatus(root, parent string, muted, apply bool) string {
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
		return "Linux не предоставил индикатор micmute для этого входа"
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
	brightness := filepath.Join(target, "brightness")
	colors, err := os.ReadFile(filepath.Join(target, "multi_index"))
	if err == nil {
		return colorIndicator(target, strings.Fields(string(colors)), value, muted)
	}
	if !os.IsNotExist(err) {
		return "не удалось прочитать каналы индикатора"
	}
	if !muted {
		value = 0
	}
	if err := setLEDValue(brightness, strconv.FormatUint(value, 10)); err != nil {
		return ledError(err)
	}
	return "Linux подтвердил яркость индикатора micmute"
}

// Linux exposes LED channel order through multi_index. Never assume RGB
// order or use an unrelated decorative LED as a mute indicator.
func colorIndicator(target string, colors []string, max uint64, muted bool) string {
	want := "green"
	label := "зелёный"
	if muted {
		want = "red"
		label = "красный"
	}
	selected := -1
	var red, green int
	for i, c := range colors {
		switch c {
		case "red":
			red++
		case "green":
			green++
		}
		if c == want {
			selected = i
		}
	}
	if red != 1 || green != 1 {
		return "нет однозначной пары красного и зелёного каналов"
	}
	values := make([]string, len(colors))
	for i := range values {
		values[i] = "0"
	}
	intensity := max
	limits, err := os.ReadFile(filepath.Join(target, "multi_max_intensity"))
	if err == nil {
		items := strings.Fields(string(limits))
		if len(items) != len(colors) {
			return "неизвестны пределы яркости каналов"
		}
		intensity, err = strconv.ParseUint(items[selected], 10, 32)
		if err != nil || intensity == 0 {
			return "канал индикатора недоступен"
		}
	} else if !os.IsNotExist(err) {
		return ledError(err)
	}
	values[selected] = strconv.FormatUint(intensity, 10)
	if err := setLEDValue(filepath.Join(target, "multi_intensity"), strings.Join(values, " ")); err != nil {
		return ledError(err)
	}
	// Preserve the user's brightness if the LED is already lit.
	brightness := filepath.Join(target, "brightness")
	b, err := os.ReadFile(brightness)
	if err != nil {
		return ledError(err)
	}
	current, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 32)
	if err != nil || current > max {
		return "неизвестная яркость индикатора"
	}
	if current == 0 {
		if err := setLEDValue(brightness, strconv.FormatUint(max, 10)); err != nil {
			return ledError(err)
		}
	}
	return "Linux подтвердил цвет micmute · " + label
}

func setLEDValue(path, expected string) error {
	read := func() (string, error) {
		b, err := os.ReadFile(path)
		return strings.Join(strings.Fields(string(b)), " "), err
	}
	before, err := read()
	if err != nil || before == expected {
		return err
	}
	// Only write an existing driver attribute. Do not create sysfs entries.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	_, err = f.WriteString(expected + "\n")
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	actual, err := read()
	if err != nil {
		return err
	}
	if actual != expected {
		return fmt.Errorf("LED readback mismatch")
	}
	return nil
}

func ledError(err error) string {
	if os.IsPermission(err) {
		return "нет разрешения на управление индикатором"
	}
	return "индикатор не подтвердил переключение"
}
