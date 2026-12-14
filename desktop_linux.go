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
	"reflect"
	"strings"
	"syscall"
	"time"
)

//go:embed ui/native.js
var nativeScript string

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
	s.controller.State.MouseMap = installedMouseMap()
	s.controller.State.Autostart = true
	// GNOME Shell uses the same nonblocking feed as the other views.
	updates, remove := s.updates.subscribe()
	defer remove()
	done := make(chan struct{})
	defer close(done)
	go func() {
		enc := json.NewEncoder(os.Stdout)
		for {
			select {
			case <-done:
				return
			case r := <-updates:
				if enc.Encode(r) != nil {
					s.submit(message{Action: "quit"})
					return
				}
			}
		}
	}()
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

// GNOME already starts the panel's subprocess on login. Keep that single
// owner instead of installing an additional service that races the extension.
func gnomeLogin(value string) (response, bool, error) {
	if !desktop.GNOME(os.Getenv) {
		return response{}, false, nil
	}
	var err error
	switch value {
	case "on":
		err = enablePanel()
	case "off":
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		if e := exec.CommandContext(ctx, "gnome-extensions", "disable", extensionID).Run(); e != nil {
			err = fmt.Errorf("Не удалось выключить расширение MicMute в GNOME.")
		}
	case "status":
	default:
		err = fmt.Errorf("укажите on, off или status")
	}
	r, _, _ := remote(message{Action: "snapshot"})
	r.Autostart = r.Online && r.Backend == "gnome"
	if err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		out, e := exec.CommandContext(ctx, "gnome-extensions", "list", "--enabled").Output()
		if e != nil {
			err = fmt.Errorf("Не удалось проверить автозапуск MicMute в GNOME.")
		} else {
			r.Autostart = false
			for _, id := range strings.Fields(string(out)) {
				if id == extensionID {
					r.Autostart = true
					break
				}
			}
			if (value == "on" && !r.Autostart) || (value == "off" && r.Autostart) {
				err = fmt.Errorf("Проверьте MicMute в приложении «Расширения» GNOME.")
			}
		}
	}
	if err != nil {
		r.Error = err.Error()
	}
	return r, true, nil
}

func background() error {
	if desktop.GNOME(os.Getenv) || !loginEnabled() {
		return nil
	}
	return daemon()
}

// Ubuntu Noble can deny WebKit's sandbox at process startup. Use plain
// GTK there and keep both the system and WebKit sandbox policies intact.
func nativeByDefault(release string) bool {
	for _, line := range strings.Split(release, "\n") {
		key, value, _ := strings.Cut(line, "=")
		if (key == "UBUNTU_CODENAME" || key == "VERSION_CODENAME") && strings.Trim(value, `" `) == "noble" {
			return true
		}
	}
	return false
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
	release, _ := os.ReadFile("/etc/os-release")
	mode := os.Getenv("MICMUTE_UI")
	if mode != "gtk" && (mode == "webkit" || !nativeByDefault(string(release))) {
		if err := runWindow(gnome, launchError, false); err == nil {
			return nil
		} else {
			fmt.Fprintln(os.Stderr, "MicMute: запускаю окно GTK после ошибки WebKit:", err)
		}
	}
	return runWindow(gnome, launchError, true)
}

func runWindow(gnome bool, launchError string, native bool) error {
	script := fmt.Sprintf("const nativeMode=%t;\n", native)
	if native {
		script += nativeScript + "\n"
	}
	cmd := exec.Command("gjs", "-c", script+gtkScript)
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
		return fmt.Errorf("установите gjs и gtk4: %w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events := make(chan message, 16)
	go func() {
		defer close(events)
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			var m message
			if json.Unmarshal(sc.Bytes(), &m) == nil {
				select {
				case events <- m:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	var updates <-chan response
	var view liveView
	enc := json.NewEncoder(stdin)
	var last response
	var recording, fallback, localHold bool
	defer func() {
		if localHold {
			remote(message{Action: "up"})
		}
		if recording {
			remote(message{Action: "cancel"})
		}
	}()
	for {
		var m message
		var r response
		var e error
		select {
		case msg, ok := <-events:
			if !ok {
				err := cmd.Wait()
				if fallback {
					return fmt.Errorf("процесс WebKit остановлен")
				}
				return err
			}
			m = msg
			switch m.Action {
			case "fallback":
				fallback = true
				continue
			case "load":
				if err = enc.Encode(map[string]string{"html": document()}); err != nil {
					return err
				}
				continue
			case "ready":
				if updates == nil {
					updates = stateFeed(ctx)
				} else if err = enc.Encode(last); err != nil {
					return err
				}
				continue
			case "record":
				recording = true
			case "cancel", "bind":
				recording = false
			}
			r, e = view.command(m)
		case event := <-updates:
			r, e = view.next(event)
		}
		if e != nil {
			r = last
			r.Problem = e.Error()
			r.Platform = "linux"
		}
		if !r.Online {
			if gnome {
				r.Backend = "gnome"
				r.Autostart = false
			} else {
				r.KeyError = launchError
				if launchError == "" {
					r.KeyError = "Служба не запущена. Выполните micmute daemon."
				}
			}
		}
		if reflect.DeepEqual(r, last) && r.Error == "" {
			continue
		}
		if err = enc.Encode(r); err != nil {
			return err
		}
		last = r
	}
}
