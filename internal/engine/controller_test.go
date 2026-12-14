package engine

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

type fakeAudio struct {
	current string
	muted   map[string]bool
	writes  int
	fail    bool
}

func (a *fakeAudio) Read(preferred string) (Device, []Input, error) {
	id := preferred
	if id == "" {
		id = a.current
	}
	var inputs []Input
	for _, name := range []string{"A", "B"} {
		if _, ok := a.muted[name]; ok {
			inputs = append(inputs, Input{ID: name, Name: name, Default: name == a.current})
		}
	}
	if _, ok := a.muted[id]; !ok {
		return Device{}, inputs, errors.New("нет входа")
	}
	return Device{ID: id, Muted: a.muted[id]}, inputs, nil
}
func (a *fakeAudio) Set(id string, muted bool) error {
	a.writes++
	if a.fail {
		return errors.New("ошибка записи")
	}
	a.muted[id] = muted
	return nil
}
func setup() (*Controller, *fakeAudio) {
	a := &fakeAudio{"A", map[string]bool{"A": true, "B": false}, 0, false}
	c := &Controller{Audio: a, State: State{Config: Defaults()}, Save: func(Config) error { return nil }}
	return c, a
}
func event(t *testing.T, c *Controller, action string, ms int) {
	t.Helper()
	if err := c.Handle(Command{Action: action}, time.UnixMilli(int64(ms))); err != nil {
		t.Fatal(err)
	}
}
func TestHoldAndRepeat(t *testing.T) {
	c, a := setup()
	event(t, c, "down", 0)
	event(t, c, "down", 1)
	if a.muted["A"] || !c.State.Holding || a.writes != 1 {
		t.Fatal("press or autorepeat", c.State)
	}
	event(t, c, "up", 1000)
	event(t, c, "up", 1001)
	if !a.muted["A"] || c.State.Holding || a.writes != 2 {
		t.Fatal("release")
	}
	event(t, c, "flip", 1002)
	if a.muted["A"] {
		t.Fatal("flip")
	}
	event(t, c, "down", 1003)
	event(t, c, "up", 1203)
	if !a.muted["A"] {
		t.Fatal("release when initially live")
	}
}
func TestDouble(t *testing.T) {
	cases := []struct {
		name              string
		start             bool
		up, gap, duration int
		want              bool
	}{
		{"enable", true, 60, 90, 90, false}, {"disable", false, 30, 190, 75, true},
		{"slow first", true, 400, 80, 40, true}, {"slow second", true, 40, 90, 425, true},
		{"too far apart", true, 75, 341, 60, true}, {"boundary", true, 240, 340, 240, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, a := setup()
			c.State.Config.Double = true
			a.muted["A"] = tc.start
			event(t, c, "down", 0)
			event(t, c, "up", tc.up)
			if !a.muted["A"] {
				t.Fatal("single tap didn't mute")
			}
			event(t, c, "down", tc.up+tc.gap)
			event(t, c, "up", tc.up+tc.gap+tc.duration)
			if a.muted["A"] != tc.want || c.State.Holding {
				t.Fatalf("got %+v", c.State)
			}
			event(t, c, "flip", 2000)
			if a.muted["A"] != tc.want {
				t.Fatal("separate toggle must be inactive")
			}
		})
	}
}
func TestDeviceSwitchAndDisconnect(t *testing.T) {
	for _, beforeRelease := range []bool{false, true} {
		c, a := setup()
		event(t, c, "down", 0)
		a.current = "B"
		if beforeRelease {
			c.Tick(time.UnixMilli(90), true)
		}
		event(t, c, "up", 100)
		if !a.muted["A"] || !a.muted["B"] || c.State.Holding {
			t.Fatal("switched device left open")
		}
	}
	c, a := setup()
	event(t, c, "down", 0)
	a.current = ""
	c.Tick(time.UnixMilli(1000), true)
	if !a.muted["A"] || c.State.Problem == "" || c.State.Holding {
		t.Fatal("disconnect")
	}
}
func TestRetryAndSafety(t *testing.T) {
	c, a := setup()
	event(t, c, "down", 0)
	a.fail = true
	if c.Handle(Command{Action: "up"}, time.UnixMilli(90)) == nil || c.State.Muted {
		t.Fatal("false mute")
	}
	a.fail = false
	c.Tick(time.UnixMilli(600), false)
	if !a.muted["A"] {
		t.Fatal("failed mute wasn't retried")
	}
	event(t, c, "down", 1000)
	c.Tick(time.UnixMilli(1000).Add(HoldLimit), false)
	if !a.muted["A"] || c.State.Holding {
		t.Fatal("missing release")
	}
	event(t, c, "down", 130000)
	event(t, c, "mute", 130010)
	event(t, c, "up", 131000)
	if !a.muted["A"] {
		t.Fatal("explicit mute lost")
	}
	event(t, c, "down", 131100)
	c.Stop()
	if !a.muted["A"] {
		t.Fatal("exit")
	}
}
func TestRecordAndConflict(t *testing.T) {
	c, a := setup()
	c.Handle(Command{Action: "record", Key: "hold"}, time.UnixMilli(0))
	event(t, c, "flip", 1)
	event(t, c, "down", 2)
	if a.writes != 0 {
		t.Fatal("recording triggered mic")
	}
	c.Tick(time.UnixMilli(0).Add(RecordLimit), false)
	if c.State.Recording != "" {
		t.Fatal("stale recorder")
	}
	if c.Handle(Command{"bind", "toggle", "alt+ctrl+space"}, time.Time{}) == nil {
		t.Fatal("duplicate key allowed")
	}
	c.Save = func(Config) error { return errors.New("read only") }
	if c.Handle(Command{"bind", "hold", "F6"}, time.Time{}) == nil || c.State.Config != Defaults() {
		t.Fatal("unsaved key applied")
	}
}
func TestConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "MicMute", "config.json")
	cfg, err := Load(path)
	if err != nil || cfg != Defaults() {
		t.Fatal(err, cfg)
	}
	cfg.Hold = "F8"
	cfg.Double = true
	if err = Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil || got != cfg {
		t.Fatal(err, got)
	}
	for _, bad := range []string{"", "Ctrl", "a+b", "F20", "Cmd+Super+M", "Alt++Space", "Alt+Alt+M", "Ctrl+Foo"} {
		if _, err = Shortcut(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	for in, want := range map[string]string{"option+ctrl+m": "Ctrl+Alt+M", "Cmd+Shift+F19": "Shift+Super+F19", "Space": "Space", "8": "8", "F": "F", "Ctrl+left": "Ctrl+Left"} {
		if v, e := Shortcut(in); e != nil || v != want {
			t.Fatal(in, v, e)
		}
	}
}

func TestExternalMuteAndReplug(t *testing.T) {
	c, a := setup()
	event(t, c, "down", 0)
	a.muted["A"] = true
	event(t, c, "status", 50)
	if c.State.Holding || !c.State.Muted {
		t.Fatal("external mute ignored")
	}
	event(t, c, "up", 65)
	event(t, c, "down", 1000)
	a.current = "B"
	event(t, c, "status", 1010)
	if c.State.Holding || !a.muted["A"] || !a.muted["B"] {
		t.Fatal("stale hold after device switch")
	}
	a.current = ""
	if c.Handle(Command{Action: "down"}, time.UnixMilli(1100)) == nil {
		t.Fatal("missing device")
	}
	a.current = "A"
	event(t, c, "down", 1200)
	if !c.State.Holding {
		t.Fatal("lost press after reconnect")
	}
	a.fail = true
	if c.Handle(Command{Action: "up"}, time.UnixMilli(1300)) == nil {
		t.Fatal("expected write error")
	}
	a.fail = false
	if err := c.Shutdown(); err != nil || !a.muted["A"] {
		t.Fatal("no retry on shutdown", err)
	}
}

func TestDoubleOffAfterRebind(t *testing.T) {
	c, _ := setup()
	for _, m := range []Command{{Action: "double", Value: "on"}, {Action: "bind", Key: "hold", Value: Defaults().Toggle}, {Action: "double", Value: "off"}} {
		if err := c.Handle(m, time.Now()); err != nil {
			t.Fatal(m, err)
		}
	}
	if cfg := c.State.Config; cfg.Double || cfg.Hold == cfg.Toggle {
		t.Fatal(cfg)
	}
}

func TestHotplugMuteFollowsDefaultWithoutOpeningAnotherMic(t *testing.T) {
	c, a := setup()
	event(t, c, "status", 0)
	a.current = "B"
	event(t, c, "status", 10)
	if !a.muted["B"] || !c.State.Muted || a.writes != 1 {
		t.Fatal("new default left live")
	}
	a.muted["B"] = false
	event(t, c, "status", 20)
	a.current = "A"
	event(t, c, "status", 30)
	if !a.muted["A"] || a.writes != 1 {
		t.Fatal("external change overridden or another input opened")
	}
	a.current = ""
	if c.Refresh() == nil {
		t.Fatal("disconnect")
	}
	a.current = "B"
	event(t, c, "status", 40)
	if !a.muted["B"] {
		t.Fatal("mute lost across unplug")
	}
}
func TestPinAndReconnect(t *testing.T) {
	c, a := setup()
	choose := func(id string) error { return c.Handle(Command{Action: "device", Value: id}, time.Now()) }
	if err := choose("B"); err != nil {
		t.Fatal(err)
	}
	event(t, c, "flip", 0)
	if !a.muted["B"] || !a.muted["A"] {
		t.Fatal("wrong toggle target")
	}
	event(t, c, "down", 1)
	if a.muted["B"] || !a.muted["A"] {
		t.Fatal("wrong hold target")
	}
	event(t, c, "up", 2)
	event(t, c, "reset", 3)
	delete(a.muted, "B")
	if c.Refresh() == nil || c.State.ID != "" || c.State.Config.Input != "B" {
		t.Fatal("fell back to a different input")
	}
	if err := choose("missing"); err == nil || c.State.Config.Input != "B" {
		t.Fatal("saved invalid choice")
	}
	if c.Handle(Command{Action: "flip"}, time.Now()) == nil || !a.muted["A"] {
		t.Fatal("opened unrelated mic")
	}
	a.muted["B"] = false
	event(t, c, "status", 20)
	if !a.muted["B"] || c.State.ID != "B" {
		t.Fatal("failed to restore mute")
	}
	if err := choose(""); err != nil || c.State.ID != "A" {
		t.Fatal("follow default", err)
	}
}
