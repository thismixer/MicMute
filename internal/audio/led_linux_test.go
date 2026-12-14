package audio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUSBIndicator(t *testing.T) {
	root := t.TempDir()
	write := func(path, value string) {
		path = filepath.Join(root, path)
		if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(path, []byte(value), 0600); e != nil {
			t.Fatal(e)
		}
	}
	link := func(src, dst string) {
		dst = filepath.Join(root, dst)
		if e := os.MkdirAll(filepath.Dir(dst), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.Symlink(filepath.Join(root, src), dst); e != nil {
			t.Fatal(e)
		}
	}
	for _, dev := range []string{"usb1", "usb2"} {
		write(dev+"/idVendor", "1234")
		write(dev+"/idProduct", "abcd")
		write(dev+"/led/brightness", "0")
		write(dev+"/led/max_brightness", "1")
		link(dev+"/led", "class/leds/"+dev+"::micmute")
	}
	link("usb1", "class/sound/card2/device")
	check := func(id, want string) {
		b, e := os.ReadFile(filepath.Join(root, id, "led", "brightness"))
		if e != nil || strings.TrimSpace(string(b)) != want {
			t.Fatal(id, b, e)
		}
	}
	if status := usbIndicator(root, "2", true, false); !strings.Contains(status, "USB 1234:abcd") {
		t.Fatal(status)
	}
	check("usb1", "0")
	if status := usbIndicator(root, "", true, true); !strings.Contains(status, "звуковую карту") {
		t.Fatal(status)
	}
	if status := usbIndicator(root, "3", true, true); !strings.Contains(status, "USB-устройство") {
		t.Fatal(status)
	}
	write("usb1/led/trigger", "none [audio-micmute]")
	usbIndicator(root, "2", true, true)
	check("usb1", "0")
	write("usb1/led/trigger", "[none] audio-micmute")
	if status := usbIndicator(root, "2", true, true); !strings.Contains(status, "подтвердил яркость") {
		t.Fatal(status)
	}
	check("usb1", "1")
	check("usb2", "0")
	usbIndicator(root, "2", false, true)
	check("usb1", "0")
	write("usb1/led/multi_index", "green blue red\n")
	write("usb1/led/multi_intensity", "1 0 0\n")
	write("usb1/led/max_brightness", "255")
	usbIndicator(root, "2", true, false)
	check("usb1", "0")
	if status := usbIndicator(root, "2", true, true); !strings.Contains(status, "красный") {
		t.Fatal(status)
	}
	check("usb1", "255")
	checkColors := func(want string) {
		t.Helper()
		b, e := os.ReadFile(filepath.Join(root, "usb1/led/multi_intensity"))
		if e != nil || strings.TrimSpace(string(b)) != want {
			t.Fatal(string(b), e)
		}
	}
	checkColors("0 0 255")
	write("usb1/led/brightness", "80")
	write("usb1/led/multi_max_intensity", "128 255 16")
	if status := usbIndicator(root, "2", false, true); !strings.Contains(status, "зелёный") {
		t.Fatal(status)
	}
	checkColors("128 0 0")
	check("usb1", "80")
	write("usb1/led/multi_index", "white blue red")
	usbIndicator(root, "2", true, true)
	checkColors("128 0 0")
	check("usb2", "0")
	if e := os.Remove(filepath.Join(root, "class/leds/usb1::micmute")); e != nil {
		t.Fatal(e)
	}
	if status := usbIndicator(root, "2", true, true); !strings.Contains(status, "USB 1234:abcd · Linux не предоставил") {
		t.Fatal(status)
	}
	check("usb2", "0")
}
