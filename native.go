package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"time"
)

type target struct {
	Label      string `json:"label"`
	Identity   string `json:"identity"`
	helper, id string
}

func describeWindow(helper, id string) (*target, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, helper, "describe", id).Output()
	if err != nil {
		return nil, errors.New("cannot inspect selected native window; check its ID and the helper's local permissions")
	}
	t := &target{helper: helper, id: id}
	if json.Unmarshal(b, t) != nil || t.Identity == "" || t.Label == "" || len(b) > 8192 {
		return nil, errors.New("invalid native helper descriptor")
	}
	return t, nil
}

type click struct {
	Stamp string  `json:"stamp"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
}
type nativeSession struct {
	done   chan struct{}
	frame  message
	cancel context.CancelFunc
	clicks chan click
}

func (t *target) start(r *room, p *peer, id string) (*nativeSession, error) {
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, t.helper, "share", t.id)
	input, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		cancel()
		return nil, err
	}
	n := &nativeSession{cancel: cancel, clicks: make(chan click, 2), done: make(chan struct{})}
	go func() {
		defer input.Close()
		enc := json.NewEncoder(input)
		if enc.Encode(map[string]string{"identity": t.Identity}) != nil {
			cancel()
			return
		}
		for {
			select {
			case <-ctx.Done():
				return
			case c := <-n.clicks:
				if enc.Encode(c) != nil {
					cancel()
					return
				}
			}
		}
	}()
	go func() {
		defer close(n.done)
		n.read(r, p, id, output)
		cancel()
		_ = cmd.Wait()
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.native == n && r.id == id {
			p.send(message{Type: "error", ID: id, Data: "The native window closed, changed identity, or could not be captured. Check the host permissions."})
			r.end()
		}
	}()
	return n, nil
}
func (n *nativeSession) read(r *room, p *peer, id string, out io.Reader) {
	scan := bufio.NewScanner(out)
	scan.Buffer(make([]byte, 8192), 2<<20)
	for scan.Scan() {
		var m message
		if json.Unmarshal(scan.Bytes(), &m) != nil || (m.Type != "frame" && m.Type != "feedback") {
			return
		}
		if m.Type == "feedback" && len(m.Data) > 512 {
			return
		}
		r.mu.Lock()
		valid := r.native == n && r.id == id && r.host == p
		if valid && m.Type == "frame" {
			if len(m.Stamp) != 64 {
				r.mu.Unlock()
				return
			}
			n.frame = message{Type: "native-frame", ID: id, Stamp: m.Stamp, Data: m.Data}
		}
		if valid && (m.Type != "frame" || len(p.out) < 2) {
			p.send(message{Type: "native-" + m.Type, ID: id, Data: m.Data})
		}
		r.mu.Unlock()
		if !valid {
			return
		}
	}
}
