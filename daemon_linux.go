package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"

	"micmute/internal/desktop"
	"micmute/internal/engine"
)

func init() { platformCommand = linuxCommand; sessionLogin = gnomeLogin }
func linuxCommand(args []string) (bool, error) {
	if len(args) > 0 && args[0] == "mouse-map" {
		return true, printMouseMap(args[1:])
	}
	if len(args) == 1 {
		switch args[0] {
		case "enable-panel":
			return true, enablePanel()
		case "daemon":
			return true, daemon()
		case "waybar":
			r, err := execute(message{Action: "snapshot"})
			if err != nil {
				return true, err
			}
			text, style := "🎙 Вкл", "live"
			if r.Problem != "" {
				text, style = "⚠ Вход", "error"
			} else if r.Muted {
				text, style = "⊘ Выкл", "muted"
			}
			return true, json.NewEncoder(os.Stdout).Encode(map[string]string{"text": text, "class": style, "tooltip": statusTitle(r)})
		}
	}
	if len(args) == 2 {
		switch args[0] {
		case "bindings":
			r, err := execute(message{Action: "keys"})
			if err != nil {
				return true, err
			}
			snippet, err := desktop.Bindings(r.Config, args[1])
			if err == nil {
				fmt.Print(snippet)
			}
			return true, err
		case "ptt":
			action := map[string]string{"down": "down", "up": "up", "toggle": "flip"}[args[1]]
			if action == "" {
				return true, fmt.Errorf("укажите down, up или toggle")
			}
			// Never temporarily open an input without a service to handle its release.
			r, ok, err := remote(message{Action: action})
			if err != nil {
				return true, err
			}
			if !ok {
				return true, fmt.Errorf("сначала запустите micmute daemon")
			}
			if r.Error != "" {
				return true, fmt.Errorf("%s", r.Error)
			}
			return true, nil
		}
	}
	return false, nil
}

func startDaemon() error {
	bin, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(bin, "daemon")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err = cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func daemon() error {
	if _, ok, err := remote(message{Action: "snapshot"}); ok || err != nil {
		return err
	}
	if desktop.GNOME(os.Getenv) {
		return enablePanel()
	}
	s, err := startService()
	if err != nil {
		return err
	}
	backend := desktop.Backend(os.Getenv)
	s.controller.State.Backend = backend
	tray := startTray(s)
	var last engine.Config
	var paused bool
	var cancel context.CancelFunc
	var done chan struct{}
	stop := func() {
		if cancel != nil {
			cancel()
			<-done
			cancel = nil
		}
	}
	defer stop()
	s.render = func(r response) {
		tray(r)
		if backend != "portal" && backend != "x11" {
			return
		}
		pause := r.Recording != "" && backend == "x11"
		if last == r.Config.Bindings() && pause == paused {
			return
		}
		stop()
		last, paused = r.Config.Bindings(), pause
		if pause {
			return
		}
		var ctx context.Context
		ctx, cancel = context.WithCancel(context.Background())
		done = make(chan struct{})
		go func() {
			defer close(done)
			send := func(m message) {
				// Discard pending key events from the previous registration.
				select {
				case <-ctx.Done():
				case s.queue <- request{msg: m, at: time.Now(), obsolete: ctx.Done()}:
				}
			}
			var e error
			if backend == "x11" {
				e = desktop.X11(ctx, r.Config, send)
			} else {
				e = desktop.Portal(ctx, r.Config, send)
			}
			if e != nil {
				send(message{Action: "lost", Value: fmt.Sprintf("Горячие клавиши не подключены (%s). %v", backend, e)})
			}
		}()
	}
	s.run()
	return nil
}
