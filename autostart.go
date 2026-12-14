package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"micmute/internal/engine"
	"micmute/internal/login"
)

var sessionLogin func(string) (response, bool, error)

func loginEntry() (login.Entry, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return login.Entry{}, err
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return login.Entry{}, err
	}
	exe, err := os.Executable()
	if err != nil {
		return login.Entry{}, err
	}
	if resolved, e := filepath.EvalSymlinks(exe); e == nil {
		exe = resolved
	}
	return login.New(runtime.GOOS, home, config, exe)
}

func loginEnabled() bool {
	entry, err := loginEntry()
	if err != nil {
		return false
	}
	enabled, _ := entry.Enabled()
	return enabled
}

func handle(c *engine.Controller, m message, at time.Time) error {
	if m.Action != "autostart" {
		return c.Handle(m, at)
	}
	if c.State.Backend == "gnome" {
		return errors.New("управляйте автозапуском через расширение GNOME")
	}
	entry, err := loginEntry()
	if err != nil {
		return err
	}
	switch m.Value {
	case "on", "off":
		if err = entry.Set(m.Value == "on"); err != nil {
			return err
		}
	case "status":
	default:
		return errors.New("укажите on, off или status")
	}
	enabled, err := entry.Enabled()
	if err == nil {
		c.State.Autostart = enabled
	}
	return err
}
