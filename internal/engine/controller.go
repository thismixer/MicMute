package engine

import (
	"errors"
	"fmt"
	"time"
)

// All transitions, including those from the CLI, run on one event loop.
type Device struct {
	Card     string `json:"-"`
	Instance string `json:"-"`
	ID       string `json:"id"`
	Name     string `json:"name"`
	Muted    bool   `json:"muted"`
}

// Input.ID is the persistent selector (Pulse source name or Core Audio UID).
// Device.ID is the live handle used to release the exact input opened on press.
type Input struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Default bool   `json:"default"`
}
type Audio interface {
	Read(preferred string) (Device, []Input, error)
	Set(id string, muted bool) error
}
type Command struct {
	Action string `json:"action"`
	Key    string `json:"key,omitempty"`
	Value  string `json:"value,omitempty"`
}
type State struct {
	Device
	Indicator       string  `json:"indicator,omitempty"`
	Inputs          []Input `json:"inputs,omitempty"`
	Config          Config  `json:"config"`
	Problem         string  `json:"problem,omitempty"`
	KeyError        string  `json:"keyError,omitempty"`
	Holding         bool    `json:"holding"`
	Recording       string  `json:"recording,omitempty"`
	Autostart       bool    `json:"autostart"`
	Online          bool    `json:"online"`
	Backend         string  `json:"backend,omitempty"`
	BoundHold       string  `json:"boundHold,omitempty"`
	BoundToggle     string  `json:"boundToggle,omitempty"`
	MouseMap        string  `json:"mouseMap,omitempty"`
	ShortcutPresses uint64  `json:"shortcutPresses"`
	Platform        string  `json:"platform"`
}

const (
	DoubleWindow = 340 * time.Millisecond
	TapLimit     = 240 * time.Millisecond
	RecordLimit  = 15 * time.Second
	// Limit exposure if the desktop never dispatches the release (e.g. lock/sleep).
	HoldLimit = 2 * time.Minute
)

type Controller struct {
	Audio                    Audio
	State                    State
	Save                     func(Config) error
	started, tap, recordEnd  time.Time
	startMuted, down, second bool
	target, tapID            string
	pending                  map[string]int
	muteOnReconnect          bool
	indicatorDirty           bool
}

func (c *Controller) Refresh() error {
	previous := c.State.Device
	defer func() {
		d := c.State.Device
		if d.ID == "" {
			c.State.Indicator = ""
		} else if c.indicatorDirty || previous != d || c.State.Indicator == "" {
			if led, ok := c.Audio.(interface{ Indicator(Device, bool) string }); ok {
				c.State.Indicator = led.Indicator(d, c.State.Online || c.indicatorDirty)
			}
		}
		c.indicatorDirty = false
	}()
	d, inputs, err := c.Audio.Read(c.State.Config.Input)
	c.State.Inputs = inputs
	if err != nil {
		c.muteOnReconnect = c.muteOnReconnect || previous.Muted || c.State.Holding
		c.State.Device = Device{}
		c.State.Problem = err.Error()
	} else {
		// Carry silence across a route change, including a period with no input.
		// Never enable a newly connected microphone or fight an external change
		// on the same live device.
		carry := c.muteOnReconnect || ((previous.ID != d.ID || previous.Instance != d.Instance) && previous.Muted)
		c.muteOnReconnect = false
		c.State.Device = d
		c.State.Problem = ""
		if carry && !d.Muted && !c.State.Holding {
			if e := c.write(d.ID, true); e != nil {
				return e
			}
			c.State.Muted = true // both backends verify the write
		}
	}
	// A device may change between the press and any subsequent read,
	// including an explicit status request before the next audio event.
	if c.State.Holding {
		if err != nil || c.target != d.ID || previous.Instance != d.Instance {
			return errors.Join(err, c.Stop())
		}
		if d.Muted {
			// An external mute cancels both the temporary hold and a pending double tap.
			c.State.Holding = false
			c.down = false
			c.target = ""
			c.tap = time.Time{}
		}
	}
	return err
}
func (c *Controller) write(id string, mute bool) error {
	if id == "" {
		return errors.New("нет устройства ввода")
	}
	err := c.Audio.Set(id, mute)
	if err != nil && mute {
		if c.pending == nil {
			c.pending = make(map[string]int)
		}
		c.pending[id] = 5
	} else if err == nil {
		c.indicatorDirty = true
		delete(c.pending, id)
	}
	return err
}

// Close the device opened on press, even if the default changed mid-sentence.
func (c *Controller) closeHold() error {
	if !c.State.Holding {
		return nil
	}
	c.State.Holding = false
	old := c.target
	c.target = ""
	err := c.write(old, true)
	if refreshErr := c.Refresh(); refreshErr != nil {
		c.muteOnReconnect = true
		return errors.Join(err, refreshErr)
	}
	if c.State.ID != old {
		err = errors.Join(err, c.write(c.State.ID, true), c.Refresh())
	}
	return err
}

func (c *Controller) Stop() error {
	c.down = false
	c.tap = time.Time{}
	c.State.Recording = ""
	return c.closeHold()
}

// A failed release may still be awaiting a retry when the app is closed.
func (c *Controller) Shutdown() error {
	err := c.Stop()
	for i := 0; i < 3 && len(c.pending) > 0; i++ {
		err = c.Tick(time.Now(), false)
	}
	return err
}

func (c *Controller) Tick(now time.Time, refresh bool) error {
	var err error
	for id, n := range c.pending {
		if e := c.Audio.Set(id, true); e == nil {
			delete(c.pending, id)
		} else {
			if n <= 1 {
				delete(c.pending, id)
			} else {
				c.pending[id] = n - 1
			}
			err = errors.Join(err, e)
		}
		refresh = true
	}
	if c.State.Recording != "" && !now.Before(c.recordEnd) {
		c.State.Recording = ""
	}
	if refresh {
		// Device errors live in State.Problem and clear on recovery. Report
		// a separate one-shot error only if closing a hold failed.
		if e := c.Refresh(); e != nil && c.State.Problem == "" {
			err = errors.Join(err, e)
		}
	}
	if c.State.Holding && (now.Sub(c.started) >= HoldLimit || c.target != c.State.ID) {
		err = errors.Join(err, c.Stop())
	}
	return err
}

func (c *Controller) configure(msg Command) error {
	if err := c.Stop(); err != nil {
		return err
	}
	cfg := c.State.Config
	switch msg.Action {
	case "reset":
		cfg = Defaults()
		cfg.Input = c.State.Config.Input
	case "device":
		cfg.Input = msg.Value
		if cfg.Input != "" {
			if _, _, err := c.Audio.Read(cfg.Input); err != nil {
				return err
			}
		}
	case "double":
		if msg.Value != "on" && msg.Value != "off" {
			return errors.New("используйте on или off")
		}
		cfg.Double = msg.Value == "on"
		// While double-tap is on the other binding is hidden. Reuse a free
		// default if the user assigned that binding to hold in the meantime.
		if !cfg.Double && cfg.Hold == cfg.Toggle {
			cfg.Toggle = Defaults().Toggle
			if cfg.Toggle == cfg.Hold {
				cfg.Toggle = Defaults().Hold
			}
		}
	case "bind":
		switch msg.Key {
		case "hold":
			cfg.Hold = msg.Value
		case "toggle":
			cfg.Toggle = msg.Value
			cfg.Double = false
		default:
			return errors.New("укажите hold или toggle")
		}
	}
	cfg, err := cfg.Validate()
	if err != nil {
		return err
	}
	if err = c.Save(cfg); err != nil {
		return err
	}
	if cfg.Bindings() != c.State.Config.Bindings() {
		c.State.BoundHold, c.State.BoundToggle = "", ""
		c.State.KeyError = ""
	}
	c.State.Config = cfg
	if msg.Action == "device" {
		return c.Refresh()
	}
	return nil
}

func (c *Controller) Handle(m Command, now time.Time) error {
	s := &c.State
	switch m.Action {
	case "record":
		if m.Key != "hold" && m.Key != "toggle" {
			return errors.New("неизвестное действие")
		}
		if err := c.Stop(); err != nil {
			return err
		}
		s.Recording = m.Key
		c.recordEnd = now.Add(RecordLimit)
		return nil
	case "cancel":
		s.Recording = ""
		return nil
	case "bind", "double", "reset", "device":
		return c.configure(m)
	case "keys", "show":
		return nil
	case "devices":
		err := c.Refresh()
		if len(s.Inputs) > 0 {
			return nil
		}
		return err
	case "status":
		return c.Refresh()
	case "bound":
		s.BoundHold, s.BoundToggle = m.Key, m.Value
		return nil
	case "lost":
		s.KeyError = m.Value
		s.BoundHold, s.BoundToggle = "", ""
		return c.Stop()
	case "keyError":
		s.KeyError = m.Value
		return nil
	case "stop":
		return c.Stop()
	case "up":
		if !c.down {
			return nil
		}
		c.down = false
		if !s.Holding {
			return nil
		}
		if s.Config.Double && now.Sub(c.started) <= TapLimit {
			if c.second {
				// Latch only on release. A tap followed by a long hold is
				// still push-to-talk, even inside the double-tap window.
				if c.startMuted && c.Refresh() == nil && s.ID == c.target && !s.Muted {
					s.Holding = false
					c.target = ""
					return nil
				}
			} else {
				c.tap = now
				c.tapID = c.target
			}
		}
		err := c.closeHold()
		if err != nil {
			c.tap = time.Time{}
		}
		return err
	case "down":
		s.ShortcutPresses++
		if c.down || s.Recording != "" {
			return nil
		}
		if err := c.Refresh(); err != nil {
			c.tap = time.Time{}
			return err
		}
		c.down = true
		c.second = s.Config.Double && !c.tap.IsZero() && now.Sub(c.tap) <= DoubleWindow && s.ID == c.tapID
		c.tap = time.Time{}
		c.started = now
		if !c.second {
			c.startMuted = s.Muted
		}
		c.target = s.ID
		s.Holding = true
		if err := c.write(s.ID, false); err != nil {
			return errors.Join(err, c.Stop())
		}
		return c.Refresh()
	case "flip":
		s.ShortcutPresses++
		if s.Recording != "" || s.Config.Double {
			return nil
		}
	case "mute", "unmute", "toggle":
	default:
		return fmt.Errorf("неизвестная команда %q", m.Action)
	}
	c.tap = time.Time{}
	if err := c.Refresh(); err != nil {
		return err
	}
	muted := m.Action == "mute" || (m.Action != "unmute" && !s.Muted)
	if s.Holding {
		// An explicit mute always wins over a temporary hold.
		if muted {
			return c.Stop()
		}
		return nil
	}
	err := c.write(s.ID, muted)
	return errors.Join(err, c.Refresh())
}
