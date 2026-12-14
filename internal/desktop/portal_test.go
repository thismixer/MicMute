package desktop

import (
	"context"
	"github.com/godbus/dbus/v5"
	"micmute/internal/engine"
	"os"
	"testing"
	"time"
)

const testSession = dbus.ObjectPath("/org/freedesktop/portal/desktop/session/test")

type testPortal struct{ bus *dbus.Conn }

func (p testPortal) CreateSession(_ options) (dbus.ObjectPath, *dbus.Error) {
	const path = dbus.ObjectPath("/test/create")
	p.bus.Emit(path, requestSignal, uint32(0), options{"session_handle": dbus.MakeVariant(string(testSession))})
	return path, nil
}
func (p testPortal) BindShortcuts(session dbus.ObjectPath, keys []shortcut, _ string, _ options) (dbus.ObjectPath, *dbus.Error) {
	const path = dbus.ObjectPath("/test/bind")
	if session != testSession || len(keys) != 2 {
		return "", dbus.NewError("test.Invalid", nil)
	}
	keys[0].Data["trigger_description"] = dbus.MakeVariant("Ctrl+Alt+Space")
	p.bus.Emit(path, requestSignal, uint32(0), options{"shortcuts": dbus.MakeVariant(keys)})
	return path, nil
}

func TestSessionPortal(t *testing.T) {
	if os.Getenv("MICMUTE_TEST_DBUS") != "1" {
		t.Skip("requires private D-Bus")
	}
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	defer bus.Close()
	if e := bus.Export(testPortal{bus}, portalPath, shortcuts); e != nil {
		t.Fatal(e)
	}
	if status, e := bus.RequestName(portalBus, dbus.NameFlagDoNotQueue); e != nil || status != dbus.RequestNameReplyPrimaryOwner {
		t.Fatal(e, status)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	events := make(chan engine.Command, 16)
	done := make(chan error, 1)
	go func() { done <- Portal(ctx, engine.Defaults(), func(m engine.Command) { events <- m }) }()
	wait := func(want string) engine.Command {
		t.Helper()
		select {
		case m := <-events:
			if m.Action != want {
				t.Fatalf("expected %s got %v", want, m)
			}
			return m
		case e := <-done:
			t.Fatal(e)
		case <-ctx.Done():
			t.Fatalf("no %s", want)
		}
		return engine.Command{}
	}
	wait("keyError")
	if m := wait("bound"); m.Key != "Ctrl+Alt+Space" {
		t.Fatal(m)
	}
	for _, args := range [][2]string{{"Activated", "hold"}, {"Activated", "hold"}, {"Deactivated", "hold"}, {"Activated", "toggle"}} {
		if err := bus.Emit(portalPath, shortcuts+"."+args[0], testSession, args[1], uint64(123), options{}); err != nil {
			t.Fatal(err)
		}
	}
	wait("down")
	wait("up")
	wait("flip")
	cancel()
	select {
	case e := <-done:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("session did not close")
	}
}
