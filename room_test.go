package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
	return dialWith(t, url, role, key, nil)
}
func dialWith(t *testing.T, url, role, key string, opts *websocket.DialOptions) *testPeer {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	t.Cleanup(cancel)
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(url, "http")+"/signal", opts)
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

func TestOccupiedRoleMayRetry(t *testing.T) {
	s := newService(false)
	ts := httptest.NewServer(s.handler())
	defer ts.Close()
	h := dial(t, ts.URL, "host", s.keys["host"])
	h.next("ready")
	duplicate := dial(t, ts.URL, "host", s.keys["host"])
	_, _, err := duplicate.c.Read(duplicate.ctx)
	if websocket.CloseStatus(err) != websocket.StatusTryAgainLater {
		t.Fatalf("duplicate role: %v", err)
	}
}

func TestNativeSnapshotAndStaleClick(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses a POSIX process")
	}
	s := newService(false)
	shell := filepath.Join(t.TempDir(), "fixture-helper")
	// The stand-in emits stable, non-image payload bytes. This test checks
	// host binding and transport. OS capture and permissions are separate.
	script := `#!/bin/sh
IFS= read -r binding
case "$binding" in *fixture-id*) ;; *) exit 2;; esac
echo '{"type":"frame","data":"Zml4dHVyZQ==","stamp":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}'
while IFS= read -r point; do
 echo '{"type":"feedback","data":"fixture action reached"}'
done
`
	if err := os.WriteFile(shell, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	s.room.target = &target{Label: "Fixture", Identity: "fixture-id", helper: shell, id: "1"}
	ts := httptest.NewServer(s.handler())
	defer ts.Close()
	h := dial(t, ts.URL, "host", s.keys["host"])
	if h.next("ready").Label != "Fixture" {
		t.Fatal("host lacks binding")
	}
	v := dial(t, ts.URL, "viewer", s.keys["viewer"])
	if v.next("ready").Label != "" {
		t.Fatal("target visible before consent")
	}
	v.send(message{Type: "request"})
	id := h.next("pending").ID
	if !v.next("pending").Local {
		t.Fatal("expected a loopback pair")
	}
	h.send(message{Type: "approve", Mode: "native", ID: id})
	h.next("approved")
	v.next("approved")
	h.next("native-frame")
	v.send(message{Type: "snapshot", ID: id})
	f := v.next("snapshot")
	if f.Data != "Zml4dHVyZQ==" {
		t.Fatal("stale snapshot")
	}
	h.send(message{Type: "native-press", ID: id, Point: &click{X: .4, Y: .4, Stamp: "old"}})
	if got := h.next("native-feedback").Data; !strings.Contains(got, "changed") {
		t.Fatal("invalid stamp reached helper")
	}
	h.send(message{Type: "native-press", ID: id, Point: &click{X: .4, Y: .4, Stamp: f.Stamp}})
	if got := h.next("native-feedback").Data; got != "fixture action reached" {
		t.Fatal("valid action missing")
	}
	s.room.mu.Lock()
	n := s.room.native
	s.room.mu.Unlock()
	v.send(message{Type: "end", ID: id})
	v.next("ended")
	select {
	case <-n.done:
	case <-time.After(3 * time.Second):
		t.Fatal("helper survived revocation")
	}
}

func TestPendingPongStillDeliversSignaling(t *testing.T) {
	s := newService(false)
	s.heartbeatInterval = 5 * time.Millisecond
	ts := httptest.NewServer(s.handler())
	defer ts.Close()
	ping := make(chan struct{}, 1)
	opts := &websocket.DialOptions{OnPingReceived: func(context.Context, []byte) bool {
		select {
		case ping <- struct{}{}:
		default:
		}
		return false
	}}
	h := dialWith(t, ts.URL, "host", s.keys["host"], opts)
	h.next("ready")
	v := dial(t, ts.URL, "viewer", s.keys["viewer"])
	v.next("ready")
	got := make(chan string, 1)
	go func() {
		_, b, err := h.c.Read(h.ctx)
		if err != nil {
			return
		}
		var m message
		if json.Unmarshal(b, &m) == nil {
			got <- m.Type
		}
	}()
	select {
	case <-ping:
	case <-time.After(time.Second):
		t.Fatal("heartbeat fixture unavailable")
	}
	v.send(message{Type: "request"})
	select {
	case kind := <-got:
		if kind != "pending" {
			t.Fatal(kind)
		}
	case <-time.After(time.Second):
		t.Fatal("pending pong blocked handshake delivery")
	}
}
