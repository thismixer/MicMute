package audio

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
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
func (p Pulse) Read(preferred string) (engine.Device, []engine.Input, error) {
	var current engine.Device
	var inputs []engine.Input
	name, defaultErr := p.run("get-default-source")
	out, err := p.run("-f", "json", "list", "sources")
	if err != nil {
		return current, nil, err
	}
	var devices []struct {
		Name, Description string
		Index             json.RawMessage
		Properties        map[string]any
		Mute              *bool
		Monitor           json.RawMessage `json:"monitor_of_sink"`
		MonitorSource     json.RawMessage `json:"monitor_source"`
	}
	if err = json.Unmarshal([]byte(out), &devices); err != nil {
		return current, nil, fmt.Errorf("pactl: %w", err)
	}
	for _, d := range devices {
		if d.Name == "" || strings.HasSuffix(d.Name, ".monitor") {
			continue
		}
		if len(d.Monitor) == 0 {
			d.Monitor = d.MonitorSource
		}
		switch strings.Trim(string(d.Monitor), `"`) {
		case "", "null", "(null)", "n/a", "4294967295":
		default:
			continue // loopback of an output, not a microphone
		}
		if d.Description == "" {
			d.Description = d.Name
		}
		inputs = append(inputs, engine.Input{ID: d.Name, Name: d.Description, Default: d.Name == name})
		if d.Name == preferred || (preferred == "" && d.Name == name) {
			if d.Mute != nil {
				current = engine.Device{ID: d.Name, Name: d.Description, Muted: *d.Mute, Instance: string(d.Index)}
				current.Card = alsaCard(d.Properties)
			}
		}
	}
	if current.ID != "" {
		return current, inputs, nil
	}
	if preferred != "" {
		return current, inputs, errors.New("выбранный микрофон недоступен. Подключите его или выберите другой вход")
	}
	if defaultErr != nil {
		return current, inputs, defaultErr
	}
	return current, inputs, errors.New("выберите микрофон в MicMute или настройках звука")
}

// PipeWire may expose the card index only on the PCM node. An object ID
// (device.id) is unrelated to the ALSA index and must never select a LED.
func alsaCard(props map[string]any) string {
	var card string
	for _, key := range []string{"api.alsa.pcm.card", "api.alsa.card", "alsa.card"} {
		value, ok := props[key]
		if !ok {
			continue
		}
		index, err := strconv.ParseUint(fmt.Sprint(value), 10, 16)
		if err != nil {
			continue
		}
		id := strconv.FormatUint(index, 10)
		// Avoid controlling the wrong LED if the server reports conflicting indices.
		if card != "" && card != id {
			return ""
		}
		card = id
	}
	return card
}

func (p Pulse) Set(id string, muted bool) error {
	val, want := "0", "Mute: no"
	if muted {
		val, want = "1", "Mute: yes"
	}
	if _, err := p.run("set-source-mute", id, val); err != nil {
		return err
	}
	// Some servers accept the command before the node reports its new state.
	// Verify the same source, even if the default changed during the write.
	for i := 0; i < 4; i++ {
		actual, err := p.run("get-source-mute", id)
		if err != nil {
			return err
		}
		if actual == want {
			return nil
		}
		if i < 3 {
			time.Sleep(15 * time.Millisecond)
		}
	}
	return errors.New("аудиосервер не подтвердил переключение микрофона")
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
				if strings.Contains(line, " on source ") || strings.Contains(line, " on server ") || strings.Contains(line, " on card ") {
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
