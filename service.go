package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"runtime"
	"syscall"
	"time"

	"micmute/internal/audio"
	"micmute/internal/engine"
)

type message = engine.Command
type response struct {
	engine.State
	Error string `json:"error,omitempty"`
}
type request struct {
	msg      message
	reply    chan response
	at       time.Time
	obsolete <-chan struct{}
}
type service struct {
	updates    stateHub
	controller *engine.Controller
	queue      chan request
	listener   net.Listener
	render     func(response)
	show       func()
	exit       func()
}

func configPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "MicMute", "config.json"), nil
}
func socketPath() (string, error) {
	dir, err := os.UserCacheDir()
	if runtime.GOOS == "linux" && os.Getenv("XDG_RUNTIME_DIR") != "" {
		dir, err = os.Getenv("XDG_RUNTIME_DIR"), nil
	}
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "MicMute", "app.sock"), nil
}
func newController() (*engine.Controller, error) {
	file, err := configPath()
	if err != nil {
		return nil, err
	}
	cfg, err := engine.Load(file)
	if err != nil {
		return nil, err
	}
	c := &engine.Controller{Audio: audio.System{}, State: engine.State{Config: cfg, Platform: runtime.GOOS, Autostart: loginEnabled()},
		Save: func(cfg engine.Config) error { return engine.Save(file, cfg) }}
	return c, nil
}

func remote(msg message) (response, bool, error) {
	path, err := socketPath()
	if err != nil {
		return response{}, false, err
	}
	con, err := net.DialTimeout("unix", path, 300*time.Millisecond)
	if errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ECONNREFUSED) {
		return response{}, false, nil
	}
	if err != nil {
		return response{}, false, err
	}
	defer con.Close()
	con.SetDeadline(time.Now().Add(8 * time.Second))
	if err = json.NewEncoder(con).Encode(msg); err != nil {
		return response{}, true, err
	}
	var res response
	err = json.NewDecoder(con).Decode(&res)
	return res, true, err
}

func startService() (*service, error) {
	c, err := newController()
	if err != nil {
		return nil, err
	}
	path, err := socketPath()
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	if err = os.Chmod(dir, 0700); err != nil {
		return nil, err
	}
	l, err := net.Listen("unix", path)
	if errors.Is(err, syscall.EADDRINUSE) {
		if _, active, e := remote(message{Action: "keys"}); e == nil && !active {
			if info, e := os.Lstat(path); e == nil && info.Mode()&os.ModeSocket != 0 {
				if e = os.Remove(path); e != nil {
					return nil, e
				}
				l, err = net.Listen("unix", path)
			}
		}
	}
	if err != nil {
		return nil, err
	}
	c.State.Online = true
	return &service{controller: c, listener: l, queue: make(chan request, 128)}, nil
}
func (s *service) submit(m message) {
	s.queue <- request{msg: m, at: time.Now()}
}
func (s *service) listen(ctx context.Context) {
	for {
		c, err := s.listener.Accept()
		if err != nil {
			return
		}
		go func() {
			defer c.Close()
			c.SetDeadline(time.Now().Add(8 * time.Second))
			var m message
			if json.NewDecoder(io.LimitReader(c, 4096)).Decode(&m) != nil {
				return
			}
			switch m.Action {
			case "watch":
				s.updates.serve(ctx, c)
				return
			case "down", "up", "flip":
				if runtime.GOOS != "linux" {
					return
				}
			case "keys", "device", "devices", "status", "snapshot", "mute", "unmute", "toggle", "show", "record", "cancel", "bind", "double", "reset", "autostart":
			default:
				return
			}
			reply := make(chan response, 1)
			deadline := time.After(8 * time.Second)
			select {
			case s.queue <- request{msg: m, reply: reply, at: time.Now()}:
			case <-deadline:
				return
			}
			select {
			case res := <-reply:
				json.NewEncoder(c).Encode(res)
			case <-deadline:
			}
		}()
	}
}
func answer(c *engine.Controller, err error) response {
	r := response{State: c.State}
	if err != nil {
		r.Error = err.Error()
	}
	return r
}

func (s *service) run() {
	c := s.controller
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer cancel()
	defer func() {
		if err := c.Shutdown(); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		s.listener.Close()
		if s.exit != nil {
			s.exit()
		}
	}()
	go s.listen(ctx)
	changed := make(chan struct{}, 1)
	if runtime.GOOS == "linux" {
		go audio.Subscribe(ctx, changed)
	}
	tick := time.NewTicker(600 * time.Millisecond)
	defer tick.Stop()
	c.Refresh()
	s.updates.publish(answer(c, nil))
	if s.render != nil {
		s.render(answer(c, nil))
	}
	var ticks int
	for {
		old := c.State
		var err error
		force := false
		select {
		case <-ctx.Done():
			return
		case <-changed:
			err = c.Tick(time.Now(), true)
		case now := <-tick.C:
			ticks++
			err = c.Tick(now, runtime.GOOS == "darwin" || ticks%5 == 0 || c.State.Problem != "")
		case req := <-s.queue:
			select {
			case <-req.obsolete:
				continue
			default:
			}
			m := req.msg
			switch m.Action {
			case "quit":
				return
			case "show":
				if s.show != nil {
					s.show()
				}
				force = true
			case "ready":
				if c.State.Backend != "gnome" {
					c.State.Autostart = loginEnabled()
				}
				err = c.Tick(req.at, true)
				force = true
			case "audioChanged":
				err = c.Tick(req.at, true)
			case "snapshot":
			default:
				err = handle(c, m, req.at)
			}
			if req.reply != nil {
				req.reply <- answer(c, err)
			}
		}
		if force || !reflect.DeepEqual(old, c.State) || err != nil {
			r := answer(c, err)
			s.updates.publish(r)
			if s.render != nil {
				s.render(r)
			}
		}
	}
}
func execute(m message) (response, error) {
	if m.Action == "autostart" && sessionLogin != nil {
		if result, ok, err := sessionLogin(m.Value); ok {
			return result, err
		}
	}
	r, ok, err := remote(m)
	if ok || err != nil {
		return r, err
	}
	c, err := newController()
	if err != nil {
		return response{}, err
	}
	if m.Action == "snapshot" {
		m.Action = "status"
	}
	err = handle(c, m, time.Now())
	return answer(c, err), nil
}
