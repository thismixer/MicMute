package main

import (
	"context"
	"encoding/json"
	"net"
	"runtime"
	"sync"
	"time"

	"micmute/internal/audio"
)

// Keep one current snapshot per subscriber. WebKit, a suspended terminal or a
// client that stopped reading must never block the release of a held input.
type stateHub struct {
	mu      sync.Mutex
	latest  response
	clients map[chan response]struct{}
}

func (h *stateHub) subscribe() (chan response, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.clients == nil {
		h.clients = make(map[chan response]struct{})
	}
	ch := make(chan response, 1)
	h.clients[ch] = struct{}{}
	if h.latest.Online {
		ch <- h.latest
	}
	return ch, func() {
		h.mu.Lock()
		delete(h.clients, ch)
		h.mu.Unlock()
	}
}

func (h *stateHub) publish(r response) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.latest = r
	h.latest.Error = "" // A past command error is not part of the current status.
	for ch := range h.clients {
		select {
		case <-ch:
		default:
		}
		ch <- r
	}
}

func (h *stateHub) serve(ctx context.Context, c net.Conn) {
	if c.SetDeadline(time.Time{}) != nil {
		return
	}
	updates, remove := h.subscribe()
	defer remove()
	closed := make(chan struct{})
	go func() {
		// No more client messages are expected on a watch connection.
		var b [1]byte
		c.Read(b[:])
		close(closed)
	}()
	enc := json.NewEncoder(c)
	for {
		select {
		case <-ctx.Done():
			return
		case <-closed:
			return
		case r := <-updates:
			c.SetWriteDeadline(time.Now().Add(2 * time.Second))
			if enc.Encode(r) != nil {
				return
			}
		}
	}
}

// A notification without an online snapshot asks the UI to read the device
// directly. That path also works with the panel disabled or an older daemon.
func stateFeed(ctx context.Context) <-chan response {
	updates := make(chan response, 1)
	go func() {
		send := func(r response) {
			select {
			case <-updates:
			default:
			}
			updates <- r
		}
		var offline context.CancelFunc
		defer func() {
			if offline != nil {
				offline()
			}
		}()
		var changes <-chan struct{}
		for ctx.Err() == nil {
			watch(ctx, func(r response) {
				if offline != nil {
					offline()
					offline = nil
					changes = nil
				}
				send(r)
			})
			if ctx.Err() != nil {
				return
			}
			if offline == nil {
				changes, offline = offlineChanges(ctx)
			}
			send(response{})
			retry := time.NewTimer(750 * time.Millisecond)
			waiting := true
			for waiting {
				select {
				case <-ctx.Done():
					retry.Stop()
					return
				case <-changes:
					send(response{})
				case <-retry.C:
					waiting = false
				}
			}
		}
	}()
	return updates
}

func offlineChanges(parent context.Context) (<-chan struct{}, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)
	var changes chan struct{}
	if runtime.GOOS == "linux" {
		changes = make(chan struct{}, 1)
		go audio.Subscribe(ctx, changes)
	}
	return changes, cancel
}

func watch(ctx context.Context, send func(response)) {
	path, err := socketPath()
	if err != nil {
		return
	}
	d := net.Dialer{Timeout: 300 * time.Millisecond}
	c, err := d.DialContext(ctx, "unix", path)
	if err != nil {
		return
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	c.SetDeadline(time.Now().Add(4 * time.Second))
	if json.NewEncoder(c).Encode(message{Action: "watch"}) != nil {
		return
	}
	dec := json.NewDecoder(c)
	for {
		// Always decode into a fresh value: omitempty fields may have been cleared.
		var r response
		if dec.Decode(&r) != nil || !r.Online {
			return
		}
		c.SetDeadline(time.Time{})
		send(r)
	}
}

// Streamed snapshots are ordered on one socket. A direct command reply may
// overtake a snapshot in flight, so never mix both sources while subscribed.
type liveView struct {
	watching bool
	last     response
}

func (v *liveView) next(event response) (response, error) {
	v.watching = event.Online
	if event.Online {
		v.last = event
		return event, nil
	}
	return v.command(message{Action: "snapshot"})
}

func (v *liveView) command(m message) (response, error) {
	r, err := execute(m)
	if err != nil {
		return v.last, err
	}
	if r.Online && v.watching {
		prev := v.last
		prev.Error = r.Error
		return prev, nil
	}
	if !r.Online && m.Action != "snapshot" && m.Action != "status" {
		status, e := execute(message{Action: "status"})
		if e != nil {
			return v.last, e
		}
		if r.Error != "" {
			status.Error = r.Error
		}
		r = status
	}
	v.last = r
	return r, nil
}
