package main

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"micmute/internal/desktop"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

//go:embed ui/gtk.js
var gtkScript string

// The Shell extension owns this pipe. EOF on logout or disable closes a hold.
func panel() error {
	// A closed reader must not abort the process before a held input is muted.
	signal.Ignore(syscall.SIGPIPE)
	s, err := startService()
	if err != nil {
		return err
	}
	s.controller.State.Backend = "gnome"
	enc := json.NewEncoder(os.Stdout)
	s.render = func(r response) { enc.Encode(r) }
	go func() {
		sc := bufio.NewScanner(os.Stdin)
		for sc.Scan() {
			var m message
			if json.Unmarshal(sc.Bytes(), &m) == nil {
				s.submit(m)
			}
		}
		s.submit(message{Action: "quit"})
	}()
	s.run()
	return nil
}

// The settings process stays independent of GNOME Shell. With the extension
// disabled direct audio commands and configuration remain available.
const extensionID = "micmute@io.micmute.desktop"

func enablePanel() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if data, err := exec.CommandContext(ctx, "gsettings", "get", "org.gnome.shell", "disable-user-extensions").Output(); err == nil && strings.TrimSpace(string(data)) == "true" {
		return fmt.Errorf("Включите общий переключатель в приложении «Расширения» и повторите попытку.")
	}
	if _, err := exec.LookPath("gnome-extensions"); err != nil {
		return fmt.Errorf("Для верхней панели нужен GNOME Shell и команда gnome-extensions.")
	}
	cmd := exec.CommandContext(ctx, "gnome-extensions", "enable", extensionID)
	if cmd.Run() != nil {
		return fmt.Errorf("GNOME не смог включить MicMute. Выйдите из сеанса, войдите снова и повторите попытку.")
	}
	for i := 0; i < 24 && ctx.Err() == nil; i++ {
		r, ok, e := remote(message{Action: "snapshot"})
		if e == nil && ok && r.Online && r.Backend == "gnome" {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("Панель не ответила. Войдите в сеанс заново и проверьте micmute в приложении «Расширения».")
}

func gui() error {
	gnome := desktop.GNOME(os.Getenv)
	var launchError string
	if !gnome {
		if _, ok, e := remote(message{Action: "snapshot"}); e == nil && !ok {
			if err := startDaemon(); err != nil {
				launchError = err.Error()
			}
		}
	}
	cmd := exec.Command("gjs", "-c", gtkScript)
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	defer stdin.Close()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return fmt.Errorf("установите gjs, gtk4 и webkitgtk-6.0: %w", err)
	}
	events := make(chan message, 16)
	go func() {
		defer close(events)
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			var m message
			if json.Unmarshal(sc.Bytes(), &m) == nil {
				events <- m
			}
		}
	}()
	refresh := time.NewTicker(550 * time.Millisecond)
	defer refresh.Stop()
	enc := json.NewEncoder(stdin)
	var last response
	var ready, recording bool
	defer func() {
		if recording {
			remote(message{Action: "cancel"})
		}
	}()
	for {
		var m message
		select {
		case msg, ok := <-events:
			if !ok {
				return cmd.Wait()
			}
			m = msg
			switch m.Action {
			case "enablePanel":
				if !gnome {
					continue
				}
				if e := enablePanel(); e != nil {
					failure := last
					failure.Error = e.Error()
					if err = enc.Encode(failure); err != nil {
						return err
					}
					continue
				}
				m.Action = "snapshot"
			case "load":
				if err = enc.Encode(map[string]string{"html": document()}); err != nil {
					return err
				}
				continue
			case "ready":
				ready = true
				m.Action = "snapshot"
			case "record":
				recording = true
			case "cancel", "bind":
				recording = false
			}
		case <-refresh.C:
			if !ready {
				continue
			}
			m.Action = "snapshot"
		}
		r, e := execute(m)
		if e != nil {
			r = last
			r.Problem = e.Error()
		}
		if !r.Online && m.Action != "snapshot" {
			status, err := execute(message{Action: "status"})
			if err == nil {
				status.Error = r.Error
				r = status
			}
		}
		if !r.Online {
			if gnome {
				r.Backend = "gnome"
			} else {
				r.KeyError = launchError
				if launchError == "" {
					r.KeyError = "Служба не запущена. Выполните micmute daemon."
				}
			}
		}
		if r == last && m.Action == "snapshot" {
			continue
		}
		if err = enc.Encode(r); err != nil {
			return err
		}
		last = r
	}
}
