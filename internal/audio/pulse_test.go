package audio

import (
	"strings"
	"testing"
)

func TestPipeWire(t *testing.T) {
	var commands []string
	p := Pulse{Run: func(args ...string) (string, error) {
		cmd := strings.Join(args, " ")
		commands = append(commands, cmd)
		switch cmd {
		case "get-default-source":
			return "usb.input", nil
		case "-f json list sources":
			return `[{"name":"monitor","mute":false},{"name":"usb.input","description":"USB Mic","mute":true}]`, nil
		}
		return "", nil
	}}
	d, err := p.Default()
	if err != nil || !d.Muted || d.Name != "USB Mic" {
		t.Fatal(d, err)
	}
	if err = p.Set(d.ID, false); err != nil || commands[2] != "set-source-mute usb.input 0" {
		t.Fatal(commands, err)
	}
}
