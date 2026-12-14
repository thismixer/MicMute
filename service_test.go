package main

import (
	"os"
	"testing"
	"time"

	"micmute/internal/engine"
)

type mock struct{ muted bool }

func (m *mock) Read(string) (engine.Device, []engine.Input, error) {
	return engine.Device{ID: "test", Name: "Test", Muted: m.muted}, nil, nil
}
func (m *mock) Set(_ string, mute bool) error { m.muted = mute; return nil }
func TestRoundTrip(t *testing.T) {
	// Keep the socket name below sockaddr_un's path limit on macOS.
	tmp, err := os.MkdirTemp("", "mm")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmp)
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_RUNTIME_DIR", tmp)
	t.Setenv("XDG_CONFIG_HOME", tmp)
	s, err := startService()
	if err != nil {
		t.Fatal(err)
	}
	dev := &mock{true}
	s.controller.Audio = dev
	s.render = func(response) {}
	done := make(chan struct{})
	go func() { s.run(); close(done) }()
	defer func() {
		s.submit(message{Action: "quit"})
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Fatal("service hung")
		}
		if !dev.muted {
			t.Fatal("quit during hold left mic on")
		}
	}()
	for _, a := range []string{"status", "toggle", "mute", "unmute", "bind"} {
		r, err := execute(message{Action: a, Key: "hold", Value: "F9"})
		if err != nil || !r.Online || r.Error != "" {
			t.Fatal(err, r)
		}
		if a == "bind" && r.Config.Hold != "F9" {
			t.Fatal("lost config")
		}
		if a != "bind" && r.Muted != (a == "status" || a == "mute") {
			t.Fatal(a, r)
		}
	}
	s.submit(message{Action: "down"})
	r, err := execute(message{Action: "status"})
	if err != nil || !r.Holding || r.Muted {
		t.Fatal(err, r)
	}
}
func TestCLI(t *testing.T) {
	for _, args := range [][]string{{"blah"}, {"bind", "toggle"}, {"double"}, {"toggle", "bad"}} {
		if _, err := parse(args); err == nil {
			t.Fatal(args)
		}
	}
}

func TestAutostartCommand(t *testing.T) {
	testHome(t)
	t.Setenv("XDG_CURRENT_DESKTOP", "XFCE")
	t.Setenv("XDG_SESSION_DESKTOP", "xfce")
	for _, action := range []string{"status", "on", "on", "off", "off"} {
		msg, err := parse([]string{"autostart", action})
		if err != nil {
			t.Fatal(err)
		}
		r, err := execute(msg)
		if err != nil || r.Error != "" || r.Autostart != (action == "on") {
			t.Fatal(action, r, err)
		}
	}
	if _, err := parse([]string{"autostart", "other"}); err == nil {
		t.Fatal("invalid option accepted")
	}
}
