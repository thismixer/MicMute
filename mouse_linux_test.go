package main

import (
	"micmute/internal/engine"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMouseRule(t *testing.T) {
	root := t.TempDir()
	for id, bits := range map[string]string{"event2": "1f0000", "event3": "30000"} {
		dir := filepath.Join(root, id, "device")
		if err := os.MkdirAll(filepath.Join(dir, "capabilities"), 0700); err != nil {
			t.Fatal(err)
		}
		for key, val := range map[string]string{"modalias": "input:b0003vABCDp0137e0111-some-data", "capabilities/key": bits + " 0 0 0 0", "name": "USB Mouse"} {
			if err := os.WriteFile(filepath.Join(dir, key), []byte(val), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	devices := mouseDevices(root)
	if len(devices) != 1 {
		t.Fatal(devices)
	}
	cfg := engine.Config{Hold: "Ctrl+Mouse4", Toggle: "Mouse5"}
	got, e := mouseHWDB(devices[0], cfg)
	if e != nil || got != "# MicMute mouse sides 45\nevdev:input:b0003vABCDp0137*\n KEYBOARD_KEY_90004=f13\n KEYBOARD_KEY_90005=f14\n" {
		t.Fatal(got, e)
	}
	if _, e = chooseMouse(append(devices, devices...), "", cfg); e == nil {
		t.Fatal("ambiguous device")
	}
	cfg.Double = true
	if got, e = mouseHWDB(devices[0], cfg); e != nil || strings.Contains(got, "f14") {
		t.Fatal(got, e)
	}
	cfg.Double = false
	cfg.Toggle = "F13"
	if _, e = mouseHWDB(devices[0], cfg); e == nil {
		t.Fatal("binding conflict")
	}
}

func TestMouse5BootRule(t *testing.T) {
	cfg := engine.Config{Hold: "Mouse5", Toggle: "Ctrl+Alt+M", Double: true}
	device := pointer{event: "event17", alias: "input:b0003vABCDp0137", name: "Wireless", buttons: 0x1f0000}
	other := pointer{event: "event12", alias: "input:b0003vABC2p0001", name: "Keyboard Mouse", buttons: 0x1f0000}
	if _, err := chooseMouse([]pointer{other, device}, "", cfg); err == nil || !strings.Contains(err.Error(), "micmute mouse-map install event17") {
		t.Fatal("missing instructions", err)
	}
	selected, err := chooseMouse([]pointer{other, device}, "event17", cfg)
	if err != nil || selected != device {
		t.Fatal(selected, err)
	}
	rule, err := mouseHWDB(selected, cfg)
	if err != nil || mappedButtons(rule) != "5" || strings.Contains(rule, "90004") || !matchesRule(rule, "KEYBOARD_KEY_90005=f14\n") || matchesRule(rule, "KEYBOARD_KEY_90005=f13\n") {
		t.Fatal(rule, err)
	}
	file := filepath.Join(t.TempDir(), "90-micmute.hwdb")
	if err = canInstallRule(file, rule); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(file, []byte(rule), 0644); err != nil {
		t.Fatal(err)
	}
	if err = canInstallRule(file, rule); err != nil {
		t.Fatal(err)
	}
	if !generatedRule.MatchString(rule) {
		t.Fatal(rule)
	}
	if err = os.WriteFile(file, []byte(rule+"# existing local settings"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = canInstallRule(file, rule); err == nil {
		t.Fatal("overwriting a local rule")
	}
	if err = os.Symlink(file, file+".link"); err != nil {
		t.Fatal(err)
	}
	if err = canInstallRule(file+".link", rule); err == nil {
		t.Fatal("following a symlink")
	}
}

// Exercise the actual install and hwdb utilities in a private root only.
// This never runs sudo, alters a device, or changes the host database.
func TestMouseSystemdDatabase(t *testing.T) {
	hwdb, err := exec.LookPath("systemd-hwdb")
	if err != nil {
		t.Skip("systemd-hwdb unavailable")
	}
	dev := pointer{event: "event17", alias: "input:b0003vABCDp0137", modalias: "input:b0003vABCDp0137e0111-e0,1,2,k110,111,114,r0,1,", buttons: 0x1f0000}
	rule, err := mouseHWDB(dev, engine.Config{Hold: "Mouse5", Double: true})
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	path := filepath.Join(root, mouseRule)
	cmd := exec.Command("install", "-Dm644", "/dev/stdin", path)
	cmd.Stdin = strings.NewReader(rule)
	if data, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(string(data), err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != rule {
		t.Fatal("rule mismatch", err)
	}
	if data, err := exec.Command(hwdb, "--root="+root, "--strict", "update").CombinedOutput(); err != nil {
		t.Fatal(string(data), err)
	}
	data, err := exec.Command(hwdb, "--root="+root, "query", "evdev:"+dev.modalias).CombinedOutput()
	if err != nil || !matchesRule(rule, string(data)) {
		t.Fatal(string(data), err)
	}
}
