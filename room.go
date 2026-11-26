package main

import (
	"encoding/base64"
	"encoding/json"
	"net"
	"strconv"
	"sync"
	"time"
)

type message struct {
	LocalRoutes []string        `json:"localRoutes,omitempty"`
	Local       bool            `json:"local,omitempty"`
	Stamp       string          `json:"stamp,omitempty"`
	Label       string          `json:"label,omitempty"`
	Point       *click          `json:"point,omitempty"`
	Type        string          `json:"type"`
	ID          string          `json:"id,omitempty"`
	Mode        string          `json:"mode,omitempty"`
	Terminal    bool            `json:"terminal,omitempty"`
	SDP         json.RawMessage `json:"sdp,omitempty"`
	Data        string          `json:"data,omitempty"`
}
type peer struct {
	local  bool
	role   string
	out    chan message
	cancel func()
}

// A slow or disconnected signal recipient must never hold the room lock or
// leave a shell alive. Its read loop runs the regular disconnect cleanup.
func (p *peer) send(m message) {
	if p == nil {
		return
	}
	select {
	case p.out <- m:
	default:
		p.cancel()
	}
}

type room struct {
	target                               *target
	native                               *nativeSession
	mu                                   sync.Mutex
	host, viewer                         *peer
	generation                           uint64
	id                                   string
	approved, requested, terminalEnabled bool
	term                                 *terminal
}

func (r *room) join(p *peer) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	slot := &r.viewer
	if p.role == "host" {
		slot = &r.host
	}
	if *slot != nil {
		return false
	}
	*slot = p
	ready := message{Type: "ready", Terminal: p.role == "host" && r.terminalEnabled}
	if p.role == "host" && r.target != nil {
		ready.Label = r.target.Label
	}
	p.send(ready)
	r.pair()
	return true
}
func (r *room) pair() {
	if r.host == nil || r.viewer == nil || !r.requested || r.id != "" {
		return
	}
	r.generation++
	r.id = strconv.FormatUint(r.generation, 10)
	m := message{Type: "pending", ID: r.id, Local: r.host.local && r.viewer.local}
	r.host.send(m)
	r.viewer.send(m)
}
func (r *room) end() {
	if r.id != "" {
		m := message{Type: "ended", ID: r.id}
		r.host.send(m)
		r.viewer.send(m)
	}
	if r.native != nil {
		r.native.cancel()
		r.native = nil
	}
	r.requested = false
	r.approved = false
	r.id = ""
	if r.term != nil {
		t := r.term
		r.term = nil
		go t.close()
	}
}
func (r *room) leave(p *peer) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch p {
	case r.host:
		r.host = nil
	case r.viewer:
		r.viewer = nil
	default:
		return
	}
	r.end()
}
func (r *room) shutdown() {
	r.mu.Lock()
	t := r.term
	n := r.native
	r.term = nil
	if r.host != nil {
		r.host.cancel()
	}
	if r.viewer != nil {
		r.viewer.cancel()
	}
	r.end()
	r.mu.Unlock()
	if t != nil {
		t.close()
	}
	if n != nil {
		select {
		case <-n.done:
		case <-time.After(3 * time.Second):
		}
	}
}

func (r *room) handle(p *peer, m message) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if p != r.host && p != r.viewer {
		return
	}
	if p == r.viewer && m.Type == "request" {
		r.requested = true
		r.pair()
		return
	}
	if m.ID == "" || m.ID != r.id {
		return
	}
	switch m.Type {
	case "end":
		r.end()
	case "approve":
		if p != r.host || r.approved || (m.Mode != "workspace" && m.Mode != "window" && !(m.Mode == "native" && r.target != nil)) {
			return
		}
		if m.Mode == "native" {
			n, err := r.target.start(r, p, r.id)
			if err != nil {
				p.send(message{Type: "error", ID: r.id, Data: "Could not start the native window helper."})
				r.end()
				return
			}
			r.native = n
		}
		r.approved = true
		if m.Terminal && r.terminalEnabled {
			term, err := newTerminal()
			if err != nil {
				p.send(message{Type: "terminal-error", ID: r.id, Data: "The host could not start the shell."})
			} else {
				r.term = term
				go r.readTerminal(p, r.id, term)
			}
		}
		ack := message{Type: "approved", ID: r.id, Mode: m.Mode, Terminal: r.term != nil}
		if r.host.local && r.viewer.local {
			ack.LocalRoutes = localRoutes()
		}
		r.viewer.send(ack)
		r.host.send(ack)
	case "offer", "answer":
		if !r.approved || len(m.SDP) == 0 || len(m.SDP) > 96<<10 {
			return
		}
		description := message{Type: m.Type, ID: r.id, SDP: m.SDP}
		if m.Type == "offer" && p == r.host {
			r.viewer.send(description)
		}
		if m.Type == "answer" && p == r.viewer {
			r.host.send(description)
		}
	case "snapshot":
		if p == r.viewer && r.native != nil {
			if r.native.frame.Data != "" {
				m := r.native.frame
				m.Type = "snapshot"
				p.send(m)
			} else {
				p.send(message{Type: "error", ID: r.id, Data: "Waiting for a native frame. Try again."})
			}
		}
	case "native-press":
		if p != r.host || r.native == nil || m.Point == nil {
			return
		}
		if m.Point.Stamp == "" || m.Point.Stamp != r.native.frame.Stamp {
			p.send(message{Type: "native-feedback", ID: r.id, Data: "The window changed. Inspect controls again."})
			return
		}
		c := *m.Point
		if c.X >= 0 && c.X <= 1 && c.Y >= 0 && c.Y <= 1 {
			select {
			case r.native.clicks <- c:
			default:
			}
		}
	case "terminal-input":
		if p != r.host || r.term == nil || len(m.Data) > 24<<10 {
			return
		}
		input, err := base64.StdEncoding.DecodeString(m.Data)
		if err != nil {
			return
		}
		// The shell can stop consuming input. Its dedicated writer keeps
		// revocation and socket cleanup independent of a blocked PTY.
		if !r.term.input(input) {
			r.end()
		}
	}
}

func (r *room) readTerminal(p *peer, id string, t *terminal) {
	buf := make([]byte, 4096)
	for {
		n, err := t.stream.Read(buf)
		r.mu.Lock()
		if r.id != id || r.host != p || r.term != t {
			r.mu.Unlock()
			return
		}
		if n > 0 {
			p.send(message{Type: "terminal-output", ID: id, Data: base64.StdEncoding.EncodeToString(buf[:n])})
		}
		if err != nil {
			r.term = nil
			p.send(message{Type: "terminal-closed", ID: id})
		}
		r.mu.Unlock()
		if err != nil {
			t.close()
			return
		}
	}
}

// Both authenticated sockets must originate on the same loopback listener.
// Bypass mDNS lookups on this one host. Never export these addresses to a LAN
// participant or gather point-to-point/tunnel interfaces.
func localRoutes() []string {
	routes := []string{"127.0.0.1"}
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 || i.Flags&net.FlagBroadcast == 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			ip, _, err := net.ParseCIDR(a.String())
			if err == nil && ip.To4() != nil && ip.IsGlobalUnicast() {
				routes = append(routes, ip.String())
			}
			if len(routes) >= 8 {
				return routes
			}
		}
	}
	return routes
}
