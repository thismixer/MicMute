package desktop

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
	"micmute/internal/engine"
)

func xkey(combo string) (xproto.Keysym, uint16) {
	mods, key := keyParts(combo)
	var mask uint16
	for _, m := range mods {
		mask |= map[string]uint16{"Ctrl": xproto.ModMaskControl, "Alt": xproto.ModMask1, "Super": xproto.ModMask4, "Shift": xproto.ModMaskShift}[m]
	}
	if len(key) == 1 {
		return xproto.Keysym(key[0]), mask
	}
	if strings.HasPrefix(key, "F") {
		n, _ := strconv.Atoi(key[1:])
		return xproto.Keysym(0xffbd + n), mask
	}
	return map[string]xproto.Keysym{"grave": 0x60, "space": 32, "Tab": 0xff09, "Return": 0xff0d, "BackSpace": 0xff08,
		"Left": 0xff51, "Up": 0xff52, "Right": 0xff53, "Down": 0xff54}[key], mask
}

type grab struct {
	code   xproto.Keycode
	mask   uint16
	button bool
}

func mapKeys(conn *xgb.Conn, cfg engine.Config) (map[grab]string, error) {
	setup := xproto.Setup(conn)
	kb, e := xproto.GetKeyboardMapping(conn, setup.MinKeycode, byte(setup.MaxKeycode-setup.MinKeycode+1)).Reply()
	if e != nil {
		return nil, e
	}
	codes := map[xproto.Keysym]xproto.Keycode{}
	for i, sym := range kb.Keysyms {
		if i%int(kb.KeysymsPerKeycode) == 0 || codes[sym] == 0 {
			codes[sym] = setup.MinKeycode + xproto.Keycode(i/int(kb.KeysymsPerKeycode))
		}
	}
	modmap, e := xproto.GetModifierMapping(conn).Reply()
	if e != nil {
		return nil, e
	}
	ignored := uint16(xproto.ModMaskLock)
	for i, k := range modmap.Keycodes {
		if k != 0 && (k == codes[0xff7f] || k == codes[0xff14]) {
			ignored |= 1 << (i / int(modmap.KeycodesPerModifier))
		}
	}
	bindings := map[string]string{cfg.Hold: "hold"}
	if !cfg.Double {
		bindings[cfg.Toggle] = "toggle"
	}
	keys := map[grab]string{}
	for combo, id := range bindings {
		sym, mask := xkey(combo)
		code := codes[sym]
		n := mouse(combo)
		if n > 0 {
			code = xproto.Keycode(xButton(n))
		}
		if code == 0 {
			return nil, fmt.Errorf("в раскладке X11 нет %s", combo)
		}
		for locks := ignored; ; locks = (locks - 1) & ignored {
			k := grab{code, mask | locks, n > 0}
			if keys[k] != "" {
				return nil, fmt.Errorf("конфликт клавиш X11: %s", combo)
			}
			keys[k] = id
			if locks == 0 {
				break
			}
		}
	}
	return keys, nil
}

func X11(ctx context.Context, cfg engine.Config, send Send) error {
	conn, err := xgb.NewConn()
	if err != nil {
		return fmt.Errorf("X11: %w", err)
	}
	defer conn.Close()
	root := xproto.Setup(conn).DefaultScreen(conn).Root
	keys, err := mapKeys(conn, cfg)
	if err != nil {
		return err
	}
	for k, kind := range keys {
		if k.button {
			err = xproto.GrabButtonChecked(conn, false, root, xproto.EventMaskButtonPress|xproto.EventMaskButtonRelease, xproto.GrabModeAsync, xproto.GrabModeAsync, 0, 0, byte(k.code), k.mask).Check()
		} else {
			err = xproto.GrabKeyChecked(conn, false, root, k.mask, k.code, xproto.GrabModeAsync, xproto.GrabModeAsync).Check()
		}
		if err != nil {
			key := cfg.Hold
			if kind == "toggle" {
				key = cfg.Toggle
			}
			return fmt.Errorf("X11: сочетание %s уже занято", key)
		}
	}
	send(engine.Command{Action: "keyError"})
	stream := make(chan xgb.Event, 32)
	go func() {
		defer close(stream)
		for {
			ev, err := conn.WaitForEvent()
			if err != nil || ev == nil {
				return
			}
			select {
			case stream <- ev:
			case <-ctx.Done():
				return
			}
		}
	}()
	// X11 auto-repeat consists of a release followed by a press with the
	// same timestamp. Suppress those pairs without swallowing real double taps.
	buttons := map[xproto.Button]string{}
	active := map[xproto.Keycode]string{}
	var pending *xproto.KeyReleaseEvent
	var timeout <-chan time.Time
	flush := func() {
		if pending == nil {
			return
		}
		if active[pending.Detail] == "hold" {
			send(engine.Command{Action: "up"})
		}
		delete(active, pending.Detail)
		pending = nil
		timeout = nil
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-timeout:
			flush()
		case ev, ok := <-stream:
			if !ok {
				return fmt.Errorf("соединение X11 закрыто")
			}
			switch k := ev.(type) {
			case xproto.ButtonPressEvent:
				flush()
				id := keys[grab{xproto.Keycode(k.Detail), k.State & 255, true}]
				if id == "" || buttons[k.Detail] != "" {
					continue
				}
				buttons[k.Detail] = id
				if id == "hold" {
					send(engine.Command{Action: "down"})
				} else {
					send(engine.Command{Action: "flip"})
				}
			case xproto.ButtonReleaseEvent:
				if buttons[k.Detail] == "hold" {
					send(engine.Command{Action: "up"})
				}
				delete(buttons, k.Detail)
			case xproto.KeyPressEvent:
				if pending != nil && pending.Detail == k.Detail && pending.Time == k.Time {
					pending = nil
					timeout = nil
					continue
				}
				flush()
				id := keys[grab{k.Detail, k.State & 255, false}]
				if id == "" || active[k.Detail] != "" {
					continue
				}
				active[k.Detail] = id
				if id == "hold" {
					send(engine.Command{Action: "down"})
				} else {
					send(engine.Command{Action: "flip"})
				}
			case xproto.KeyReleaseEvent:
				flush()
				if active[k.Detail] != "" {
					pending = &k
					timeout = time.After(12 * time.Millisecond)
				}
			}
		}
	}
}
