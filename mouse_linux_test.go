package main

import (
	"micmute/internal/engine"
	"os"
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
	got, e := mouseHWDB(devices, "", cfg)
	if e != nil || got != "# MicMute mouse sides 45\nevdev:input:b0003vABCDp0137*\n KEYBOARD_KEY_90004=f13\n KEYBOARD_KEY_90005=f14\n" {
		t.Fatal(got, e)
	}
	if _, e = mouseHWDB(append(devices, devices...), "", cfg); e == nil {
		t.Fatal("ambiguous device")
	}
	cfg.Double = true
	if got, e = mouseHWDB(devices, "event2", cfg); e != nil || strings.Contains(got, "f14") {
		t.Fatal(got, e)
	}
	cfg.Double = false
	cfg.Toggle = "F13"
	if _, e = mouseHWDB(devices, "event2", cfg); e == nil {
		t.Fatal("binding conflict")
	}
}
