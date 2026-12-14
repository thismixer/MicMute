package audio

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"micmute/internal/engine"
)

// Pulse works with PulseAudio and PipeWire's pipewire-pulse server.
type Pulse struct {
	Run func(...string) (string, error)
}

func pactl(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, "pactl", args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return "", errors.New("установите libpulse для доступа к pactl")
		}
		if e, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("pactl: %s", strings.TrimSpace(string(e.Stderr)))
		}
		return "", fmt.Errorf("pactl: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}
func (p Pulse) run(args ...string) (string, error) {
	if p.Run != nil {
		return p.Run(args...)
	}
	return pactl(args...)
}
func (p Pulse) Default() (engine.Device, error) {
	var empty engine.Device
	name, err := p.run("get-default-source")
	if err != nil {
		return empty, err
	}
	if name == "" || strings.HasSuffix(name, ".monitor") {
		return empty, errors.New("выберите микрофон в настройках звука")
	}
	out, err := p.run("-f", "json", "list", "sources")
	if err != nil {
		return empty, err
	}
	var devices []struct {
		Name, Description string
		Mute              bool
	}
	if err = json.Unmarshal([]byte(out), &devices); err != nil {
		return empty, fmt.Errorf("pactl: %w", err)
	}
	for _, d := range devices {
		if d.Name == name {
			if d.Description == "" {
				d.Description = d.Name
			}
			return engine.Device{ID: name, Name: d.Description, Muted: d.Mute}, nil
		}
	}
	return empty, errors.New("вход по умолчанию недоступен")
}
func (p Pulse) Set(id string, muted bool) error {
	val := "0"
	if muted {
		val = "1"
	}
	_, err := p.run("set-source-mute", id, val)
	return err
}
func Subscribe(ctx context.Context, changed chan<- struct{}) {
	notify := func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	}
	retry := false
	for ctx.Err() == nil {
		cmd := exec.CommandContext(ctx, "pactl", "subscribe")
		cmd.Env = append(os.Environ(), "LC_ALL=C")
		pipe, err := cmd.StdoutPipe()
		if err == nil && cmd.Start() == nil {
			if retry {
				notify()
			}
			lines := bufio.NewScanner(pipe)
			for lines.Scan() {
				line := lines.Text()
				if strings.Contains(line, " on source ") || strings.Contains(line, " on server ") {
					notify()
				}
			}
			cmd.Wait()
			if ctx.Err() == nil {
				notify()
			}
		}
		retry = true
		select {
		case <-ctx.Done():
			return
		case <-time.After(4 * time.Second):
		}
	}
}
