package desktop

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"micmute/internal/engine"
)

func TestBindings(t *testing.T) {
	for in, want := range map[string]string{"`": "Backquote", "ё": "Backquote", "Ctrl+Ё": "Ctrl+Backquote", "alt+grave": "Alt+Backquote", "Middle": "Mouse3", "ctrl+mouse4": "Ctrl+Mouse4", "Shift+forward": "Shift+Mouse5"} {
		if got, err := engine.Shortcut(in); err != nil || got != want {
			t.Errorf("%q %v %v", in, got, err)
		}
	}
	for _, in := range []string{"Mouse1", "Mouse2", "Mouse9", "Mouse4+M", "Backquote+F1"} {
		if _, err := engine.Shortcut(in); err == nil {
			t.Error(in)
		}
	}
	cfg := engine.Config{Hold: "Ctrl+Mouse4", Toggle: "Backquote"}
	for target, needle := range map[string]string{"hyprland": "CTRL + mouse:275", "hyprland-legacy": "bindr = CTRL, mouse:275", "sway": "--release --whole-window Control+button8"} {
		got, err := Bindings(cfg, target)
		if err != nil || !strings.Contains(got, needle) || !strings.Contains(got, "grave") || !strings.Contains(got, "micmute ptt up") {
			t.Error(got, err)
		}
	}
	keys := portalKeys(cfg)
	if len(keys) != 1 || keys[0].ID != "toggle" || keys[0].Data["preferred_trigger"].Value() != "grave" {
		t.Fatal(keys)
	}
	cfg.Double = true
	out, _ := Bindings(cfg, "sway")
	if strings.Contains(out, "toggle") || len(portalKeys(cfg)) != 0 {
		t.Fatal(out)
	}
	if key, mask := xkey("Ctrl+Backquote"); key != 0x60 || mask != 4 {
		t.Error(key, mask)
	}
}

func TestSessions(t *testing.T) {
	for want, env := range map[string]map[string]string{
		"sway":     {"SWAYSOCK": "1", "DISPLAY": ":1"},
		"hyprland": {"XDG_CURRENT_DESKTOP": "Hyprland"},
		"portal":   {"XDG_SESSION_TYPE": "wayland", "DISPLAY": ":1", "XDG_CURRENT_DESKTOP": "KDE"},
		"x11":      {"DISPLAY": ":1", "XDG_CURRENT_DESKTOP": "XFCE"},
		"manual":   {},
	} {
		if got := Backend(func(k string) string { return env[k] }); got != want {
			t.Errorf("%s != %s", got, want)
		}
	}
	if !GNOME(func(k string) string { return "ubuntu:GNOME" }) {
		t.Fatal("Ubuntu")
	}
}

// This opt-in integration test must only run on a private Xvfb instance.
func TestXvfb(t *testing.T) {
	if os.Getenv("MICMUTE_TEST_XVFB") != "1" {
		t.Skip("requires private Xvfb")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	events := make(chan string, 16)
	go func() {
		err := X11(ctx, engine.Config{Hold: "Ctrl+Mouse4", Toggle: "Backquote"}, func(m engine.Command) { events <- m.Action })
		if err != nil {
			events <- err.Error()
		}
	}()
	wait := func(want string) {
		t.Helper()
		select {
		case got := <-events:
			if got != want {
				t.Fatalf("expected %s, got %s", want, got)
			}
		case <-ctx.Done():
			t.Fatalf("no %s", want)
		}
	}
	xdo := func(args ...string) {
		if b, e := exec.CommandContext(ctx, "xdotool", args...).CombinedOutput(); e != nil {
			t.Fatal(string(b), e)
		}
	}
	wait("keyError")
	xdo("keydown", "ctrl", "mousedown", "8")
	wait("down")
	xdo("keyup", "ctrl", "mouseup", "8")
	wait("up")
	xdo("key", "grave")
	wait("flip")
}
