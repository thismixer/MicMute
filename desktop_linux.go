package main

import (
	"bufio"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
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
func gui() error {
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
		if r == last && m.Action == "snapshot" {
			continue
		}
		if !r.Online && m.Action != "snapshot" {
			status, err := execute(message{Action: "status"})
			if err == nil {
				status.Error = r.Error
				r = status
			}
		}
		if err = enc.Encode(r); err != nil {
			return err
		}
		last = r
	}
}
