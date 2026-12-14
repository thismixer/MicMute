package desktop

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/godbus/dbus/v5"
	"micmute/internal/engine"
)

const (
	portalBus     = "org.freedesktop.portal.Desktop"
	portalPath    = dbus.ObjectPath("/org/freedesktop/portal/desktop")
	shortcuts     = "org.freedesktop.portal.GlobalShortcuts"
	requestSignal = "org.freedesktop.portal.Request.Response"
)

type options = map[string]dbus.Variant
type shortcut struct {
	ID   string
	Data options
}

func portalKeys(c engine.Config) []shortcut {
	makeKey := func(id, name, combo string) shortcut {
		return shortcut{id, options{"description": dbus.MakeVariant(name), "preferred_trigger": dbus.MakeVariant(trigger(combo))}}
	}
	var list []shortcut
	if mouse(c.Hold) == 0 {
		list = append(list, makeKey("hold", "MicMute · Удерживать для речи", c.Hold))
	}
	if !c.Double && mouse(c.Toggle) == 0 {
		list = append(list, makeKey("toggle", "MicMute · Переключать микрофон", c.Toggle))
	}
	return list
}

// Subscribe before the call. A fast backend can emit the response before the
// method reply arrives. Each session has a private bus connection.
func ask(ctx context.Context, obj dbus.BusObject, signals <-chan *dbus.Signal, owner, method string, args ...any) (options, error) {
	var path dbus.ObjectPath
	if err := obj.CallWithContext(ctx, shortcuts+"."+method, 0, args...).Store(&path); err != nil {
		return nil, err
	}
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case sig, ok := <-signals:
			if !ok {
				return nil, errors.New("D-Bus отключён")
			}
			if sig == nil || sig.Sender != owner || sig.Path != path || sig.Name != requestSignal {
				continue
			}
			var code uint32
			var result options
			if err := dbus.Store(sig.Body, &code, &result); err != nil {
				return nil, err
			}
			if code != 0 {
				return nil, fmt.Errorf("запрос отклонён (%d)", code)
			}
			return result, nil
		}
	}
}

func boundKeys(opts options, send Send) {
	var rows []shortcut
	v, ok := opts["shortcuts"]
	if !ok {
		return
	}
	if err := dbus.Store([]any{v.Value()}, &rows); err != nil {
		return
	}
	labels := map[string]string{}
	for _, row := range rows {
		if val, ok := row.Data["trigger_description"]; ok {
			if s, ok := val.Value().(string); ok {
				labels[row.ID] = s
			}
		}
	}
	send(engine.Command{Action: "bound", Key: labels["hold"], Value: labels["toggle"]})
}

func Portal(ctx context.Context, cfg engine.Config, send Send) error {
	wanted := portalKeys(cfg)
	var warning string
	if HasMouse(cfg) {
		warning = "Портал Wayland поддерживает только клавиши. Назначьте кнопке мыши F13 в настройках мыши и выберите F13 здесь."
		send(engine.Command{Action: "keyError", Value: warning})
	}
	if len(wanted) == 0 {
		return nil
	}
	allowed := map[string]bool{}
	for _, k := range wanted {
		allowed[k.ID] = true
	}
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		return err
	}
	defer bus.Close()
	obj := bus.Object(portalBus, portalPath)
	setup, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	// Optional on older portals. Use the same ID as the installed desktop file.
	obj.CallWithContext(setup, "org.freedesktop.host.portal.Registry.Register", 0, "io.micmute.MicMute", options{})
	var owner string
	if err = bus.BusObject().CallWithContext(setup, "org.freedesktop.DBus.GetNameOwner", 0, portalBus).Store(&owner); err != nil {
		return err
	}
	signals := make(chan *dbus.Signal, 64)
	bus.Signal(signals)
	defer bus.RemoveSignal(signals)
	for _, iface := range []string{"org.freedesktop.portal.Request", "org.freedesktop.portal.Session", shortcuts} {
		if err = bus.AddMatchSignalContext(setup, dbus.WithMatchSender(owner), dbus.WithMatchInterface(iface)); err != nil {
			return err
		}
	}
	if err = bus.AddMatchSignalContext(setup, dbus.WithMatchSender("org.freedesktop.DBus"), dbus.WithMatchMember("NameOwnerChanged"), dbus.WithMatchArg(0, portalBus)); err != nil {
		return err
	}
	response, err := ask(setup, obj, signals, owner, "CreateSession", options{
		"session_handle_token": dbus.MakeVariant("micmute"), "handle_token": dbus.MakeVariant("create")})
	if err != nil {
		return err
	}
	id, ok := response["session_handle"].Value().(string)
	if !ok || !dbus.ObjectPath(id).IsValid() {
		return errors.New("нет сеанса GlobalShortcuts")
	}
	session := dbus.ObjectPath(id)
	defer bus.Object(portalBus, session).Call("org.freedesktop.portal.Session.Close", dbus.FlagNoReplyExpected)
	result, err := ask(setup, obj, signals, owner, "BindShortcuts", session, wanted, "", options{"handle_token": dbus.MakeVariant("bind")})
	if err != nil {
		return err
	}
	cancel()
	send(engine.Command{Action: "keyError", Value: warning})
	boundKeys(result, send)
	pressed := map[string]bool{}
	for {
		select {
		case <-ctx.Done():
			return nil
		case sig, ok := <-signals:
			if !ok || sig == nil {
				return errors.New("соединение с порталом закрыто")
			}
			if sig.Name == "org.freedesktop.DBus.NameOwnerChanged" && sig.Sender == "org.freedesktop.DBus" && len(sig.Body) == 3 && sig.Body[0] == portalBus && sig.Body[1] == owner {
				return errors.New("портал перезапущен")
			}
			if sig.Sender != owner {
				continue
			}
			if sig.Name == "org.freedesktop.portal.Session.Closed" && sig.Path == session {
				return errors.New("сеанс горячих клавиш завершён")
			}
			if sig.Path != portalPath || len(sig.Body) < 2 || sig.Body[0] != session {
				continue
			}
			if sig.Name == shortcuts+".ShortcutsChanged" {
				boundKeys(options{"shortcuts": dbus.MakeVariant(sig.Body[1])}, send)
				continue
			}
			down := sig.Name == shortcuts+".Activated"
			if !down && sig.Name != shortcuts+".Deactivated" {
				continue
			}
			key, _ := sig.Body[1].(string)
			if !allowed[key] || pressed[key] == down {
				continue
			}
			pressed[key] = down
			switch key {
			case "hold":
				if down {
					send(engine.Command{Action: "down"})
				} else {
					send(engine.Command{Action: "up"})
				}
			case "toggle":
				if down && !cfg.Double {
					send(engine.Command{Action: "flip"})
				}
			}
		}
	}
}
