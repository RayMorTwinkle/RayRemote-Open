package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

type testPeer struct {
	c   *websocket.Conn
	t   *testing.T
	ctx context.Context
}

func dial(t *testing.T, url, role, key string) *testPeer {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	t.Cleanup(cancel)
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(url, "http")+"/signal", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.CloseNow() })
	b, _ := json.Marshal(map[string]string{"role": role, "key": key})
	if err := conn.Write(ctx, websocket.MessageText, b); err != nil {
		t.Fatal(err)
	}
	return &testPeer{conn, t, ctx}
}
func (p *testPeer) next(kind string) message {
	p.t.Helper()
	_, b, err := p.c.Read(p.ctx)
	if err != nil {
		p.t.Fatal(err)
	}
	var m message
	if json.Unmarshal(b, &m) != nil || m.Type != kind {
		p.t.Fatalf("wanted %s, got %q", kind, m.Type)
	}
	return m
}
func (p *testPeer) send(m message) {
	p.t.Helper()
	b, err := json.Marshal(m)
	if err != nil {
		p.t.Fatal(err)
	}
	if err = p.c.Write(p.ctx, websocket.MessageText, b); err != nil {
		p.t.Fatal(err)
	}
}

func TestAttendedRoomOverWebSocket(t *testing.T) {
	s := newService(false)
	ts := httptest.NewServer(s.handler())
	defer ts.Close()
	h := dial(t, ts.URL, "host", s.keys["host"])
	h.next("ready")
	v := dial(t, ts.URL, "viewer", s.keys["viewer"])
	v.next("ready")
	v.send(message{Type: "request"})
	id := h.next("pending").ID
	if id != v.next("pending").ID {
		t.Fatal("room mismatch")
	}
	sdp := json.RawMessage(`{"type":"offer","sdp":"fixture"}`)
	// Neither an early offer nor viewer approval may unlock forwarding.
	h.send(message{Type: "offer", ID: id, SDP: sdp})
	v.send(message{Type: "approve", ID: id, Mode: "workspace", Terminal: true})
	h.send(message{Type: "approve", ID: id, Mode: "workspace", Terminal: true})
	h.next("approved")
	if v.next("approved").Terminal {
		t.Fatal("terminal should be disabled")
	}
	h.send(message{Type: "offer", ID: id, SDP: sdp})
	v.next("offer")
	v.send(message{Type: "answer", ID: id, SDP: json.RawMessage(`{"type":"answer","sdp":"fixture"}`)})
	h.next("answer")
	v.send(message{Type: "end", ID: id})
	h.next("ended")
	v.next("ended")
	v.send(message{Type: "request"})
	newID := h.next("pending").ID
	v.next("pending")
	if id == newID {
		t.Fatal("stale generation reused")
	}
	h.send(message{Type: "end", ID: id})
	h.send(message{Type: "approve", ID: newID, Mode: "workspace"})
	h.next("approved")
	v.next("approved")
	h.c.CloseNow()
	v.next("ended")
}
func TestRejectInvalidCapability(t *testing.T) {
	s := newService(false)
	ts := httptest.NewServer(s.handler())
	defer ts.Close()
	p := dial(t, ts.URL, "host", s.keys["viewer"])
	_, _, err := p.c.Read(p.ctx)
	if websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Fatalf("wrong close: %v", err)
	}
}
func TestIndependentRoleCapabilities(t *testing.T) {
	s := newService(false)
	if s.keys["viewer"] == s.keys["host"] || len(s.keys["viewer"]) < 40 || len(s.keys["host"]) < 40 {
		t.Fatal("invalid role secrets")
	}
	ts := httptest.NewServer(s.handler())
	defer ts.Close()
	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Referrer-Policy") != "no-referrer" {
		t.Fatal("bad console response")
	}
}
func TestLocalPTYThroughApprovedHost(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture uses POSIX printf")
	}
	t.Setenv("SHELL", "/bin/sh")
	s := newService(true)
	ts := httptest.NewServer(s.handler())
	defer ts.Close()
	h := dial(t, ts.URL, "host", s.keys["host"])
	h.next("ready")
	v := dial(t, ts.URL, "viewer", s.keys["viewer"])
	v.next("ready")
	v.send(message{Type: "request"})
	id := h.next("pending").ID
	v.next("pending")
	h.send(message{Type: "approve", ID: id, Mode: "workspace", Terminal: true})
	if !h.next("approved").Terminal {
		t.Fatal("PTY did not start")
	}
	v.next("approved")
	// The output marker does not occur as a literal in the input or echo.
	b := []byte("printf 'open_%s_ok\\n' pty\r")
	h.send(message{Type: "terminal-input", ID: id, Data: base64.StdEncoding.EncodeToString(b)})
	var out strings.Builder
	for !strings.Contains(out.String(), "open_pty_ok") {
		m := h.next("terminal-output")
		b, err := base64.StdEncoding.DecodeString(m.Data)
		if err != nil {
			t.Fatal(err)
		}
		out.Write(b)
	}
	v.send(message{Type: "end", ID: id})
	v.next("ended")
}
