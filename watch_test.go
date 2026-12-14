package main

import (
	"context"
	"os"
	"testing"
	"time"

	"micmute/internal/engine"
)

func testHome(t *testing.T) {
	t.Helper()
	dir, err := os.MkdirTemp("", "mm")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	for _, k := range []string{"HOME", "XDG_RUNTIME_DIR", "XDG_CONFIG_HOME"} {
		t.Setenv(k, dir)
	}
}

func TestLiveStatus(t *testing.T) {
	testHome(t)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	start := func(muted bool) (*service, func()) {
		s, err := startService()
		if err != nil {
			t.Fatal(err)
		}
		s.controller.Audio = &mock{muted}
		s.render = func(response) {}
		done := make(chan struct{})
		go func() { s.run(); close(done) }()
		return s, func() { s.submit(message{Action: "quit"}); <-done }
	}
	s, stop := start(true)
	defer func() { stop() }()
	first, second := stateFeed(ctx), stateFeed(ctx)
	get := func(ch <-chan response) response {
		t.Helper()
		select {
		case r := <-ch:
			return r
		case <-ctx.Done():
			t.Fatal("no state event")
		}
		return response{}
	}
	for _, stream := range []<-chan response{first, second} {
		if r := get(stream); !r.Online || !r.Muted {
			t.Fatal("initial state", r)
		}
	}
	for _, action := range []string{"down", "up", "toggle", "mute"} {
		started := time.Now()
		s.submit(message{Action: action})
		for _, stream := range []<-chan response{first, second} {
			r := get(stream)
			if !r.Online || r.Holding != (action == "down") || r.Muted != (action == "up" || action == "mute") {
				t.Fatal(action, r)
			}
		}
		elapsed := time.Since(started)
		t.Logf("%s to both clients: %v", action, elapsed)
		if elapsed >= 400*time.Millisecond {
			t.Fatalf("%s still waiting on a timer: %s", action, elapsed)
		}
		if action == "down" {
			time.Sleep(100 * time.Millisecond)
		}
	}
	r, err := execute(message{Action: "bind", Key: "hold", Value: "Mouse5"})
	if err != nil || r.Error != "" || get(first).Config.Hold != "Mouse5" {
		t.Fatal("settings not streamed", r, err)
	}
	stop()
	stop = func() {}
	if get(first).Online {
		t.Fatal("disconnect not noticed")
	}
	_, stop = start(false)
	for {
		r := get(first)
		if r.Online {
			if r.Muted || r.Config.Hold != "Mouse5" {
				t.Fatal("reconnected with stale state", r)
			}
			break
		}
	}
}

func TestSlowSubscriberGetsLatest(t *testing.T) {
	var hub stateHub
	stream, remove := hub.subscribe()
	defer remove()
	for i := 0; i < 10000; i++ {
		hub.publish(response{State: engine.State{Online: true, Device: engine.Device{Muted: i == 9999}}, Error: "old"})
	}
	if !(<-stream).Muted {
		t.Fatal("stale buffered state")
	}
	newStream, removeNew := hub.subscribe()
	defer removeNew()
	if r := <-newStream; !r.Muted || r.Error != "" {
		t.Fatal(r)
	}
}
