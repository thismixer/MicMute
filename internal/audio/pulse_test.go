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
		case "get-source-mute usb.input":
			return "Mute: no", nil
		case "get-default-source":
			return "usb.input", nil
		case "-f json list sources":
			return `[{"name":"monitor","mute":false},{"name":"usb.input","description":"USB Mic","mute":true}]`, nil
		}
		return "", nil
	}}
	d, _, err := p.Read("")
	if err != nil || !d.Muted || d.Name != "USB Mic" {
		t.Fatal(d, err)
	}
	if err = p.Set(d.ID, false); err != nil || commands[2] != "set-source-mute usb.input 0" {
		t.Fatal(commands, err)
	}
}

func TestPulseSelectionAndReadback(t *testing.T) {
	reads := 0
	p := Pulse{Run: func(args ...string) (string, error) {
		switch strings.Join(args, " ") {
		case "get-default-source":
			return "built-in", nil
		case "-f json list sources":
			return `[{"name":"built-in","monitor_of_sink":null,"mute":false},{"name":"usb","monitor_of_sink":"n/a","description":"USB","mute":true},{"name":"out.monitor","mute":false},{"name":"speaker-loopback","monitor_source":"speaker","mute":false},{"name":"loop","monitor_of_sink":0,"mute":false}]`, nil
		case "set-source-mute usb 0":
			return "", nil
		case "get-source-mute usb":
			reads++
			if reads == 2 {
				return "Mute: no", nil
			}
			return "Mute: yes", nil
		default:
			t.Fatal(args)
			return "", nil
		}
	}}
	d, items, err := p.Read("usb")
	if err != nil || len(items) != 2 || !items[0].Default || d.ID != "usb" || !d.Muted {
		t.Fatal(d, items, err)
	}
	for _, id := range []string{"gone", "loop", "out.monitor"} {
		if _, _, err = p.Read(id); err == nil {
			t.Fatal("unexpected fallback", id)
		}
	}
	if err = p.Set("usb", false); err != nil || reads != 2 {
		t.Fatal("delayed ack", err, reads)
	}
	if err = p.Set("usb", false); err == nil {
		t.Fatal("ignored write reported as success")
	}
}
