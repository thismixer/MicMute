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
	usbIndicator(root, "2", true, false)
	check("usb1", "0")
	write("usb1/led/trigger", "none [audio-micmute]")
	usbIndicator(root, "2", true, true)
	check("usb1", "0")
	write("usb1/led/trigger", "[none] audio-micmute")
	usbIndicator(root, "2", true, true)
	check("usb1", "1")
	check("usb2", "0")
	usbIndicator(root, "2", false, true)
	check("usb1", "0")
}
