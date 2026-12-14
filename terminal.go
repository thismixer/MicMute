package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"unicode"
)

func plain(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, value)
}
func terminalMode(args ...string) (string, error) {
	cmd := exec.Command("stty", args...)
	cmd.Stdin = os.Stdin
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func dashboard(r response) string {
	var b strings.Builder
	line := func(s string) { fmt.Fprintln(&b, "   "+s) }
	status, code, shape := "Микрофон включён", "1;32", "▂▅▃▇▂▆▄"
	if r.Holding {
		status = "Можно говорить"
	}
	if r.Muted {
		status, code, shape = "Микрофон выключен", "1;31", "· · · ·"
	}
	if r.Problem != "" {
		status, code, shape = "Вход недоступен", "1;33", "· · ? ·"
	}
	line("")
	line(paint("36;1", "MicMute") + "    " + paint("2", plain(r.Name)))
	line("")
	line(paint(code, shape+"   "+status))
	line("")
	toggle := combo(r.Config.Toggle)
	if r.Config.Double {
		toggle = "2 × " + combo(r.Config.Hold)
	}
	line("Удерживать     " + paint("1", combo(r.Config.Hold)))
	line("Переключать    " + paint("1", toggle))
	switch {
	case r.Problem != "":
		line(paint("33", plain(r.Problem)))
	case r.Error != "":
		line(paint("33", plain(r.Error)))
	case r.KeyError != "":
		line(paint("33", plain(r.KeyError)))
	case !r.Online:
		line(paint("2", "Глобальные клавиши сейчас неактивны"))
	}
	line("")
	line(paint("7", " Space ") + " звук   " + paint("7", " M ") + " выключить   " + paint("7", " Q ") + " выход")
	return b.String()
}

func terminal() error {
	out, err := os.Stdout.Stat()
	if err != nil || out.Mode()&os.ModeCharDevice == 0 {
		return fmt.Errorf("откройте micmute tui в терминале")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGTSTP, syscall.SIGQUIT)
	defer cancel()
	saved, err := terminalMode("-g")
	if err != nil {
		return fmt.Errorf("нужен интерактивный терминал со stty")
	}
	if _, err = terminalMode("-echo", "-icanon", "min", "1", "time", "0"); err != nil {
		return err
	}
	defer terminalMode(saved)
	fmt.Print("\033[?1049h\033[?25l")
	defer fmt.Print("\033[0m\033[?25h\033[?1049l")
	input := make(chan rune)
	go func() {
		in := bufio.NewReader(os.Stdin)
		for {
			ch, _, err := in.ReadRune()
			if err != nil {
				close(input)
				return
			}
			select {
			case input <- ch:
			case <-ctx.Done():
				return
			}
		}
	}()
	updates := stateFeed(ctx)
	var view liveView
	prev := ""
	for {
		var r response
		var e error
		select {
		case <-ctx.Done():
			return nil
		case event := <-updates:
			r, e = view.next(event)
		case ch, ok := <-input:
			if !ok {
				return nil
			}
			var action string
			switch unicode.ToLower(ch) {
			case 'q', 'й':
				return nil
			case ' ':
				action = "toggle"
			case 'm', 'ь':
				action = "mute"
			default:
				continue
			}
			r, e = view.command(message{Action: action})
		}
		if e != nil {
			r.Problem = e.Error()
		}
		screen := dashboard(r)
		if screen != prev {
			fmt.Print("\033[H\033[J" + screen)
			prev = screen
		}
	}
}
