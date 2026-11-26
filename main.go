// RayRemote Open runs one attended room. Role capabilities exist for the
// lifetime of the process and never appear in an HTTP request URL.
package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/coder/websocket"
)

//go:embed web
var assets embed.FS

func capability() string {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(key)
}

type service struct {
	heartbeatInterval time.Duration
	room              *room
	keys              map[string]string
}

func newService(terminal bool) *service {
	return &service{heartbeatInterval: 20 * time.Second, room: &room{terminalEnabled: terminal}, keys: map[string]string{"host": capability(), "viewer": capability()}}
}

func (s *service) signal(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil) // same-origin browser connections
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(128 << 10)
	login, stop := context.WithTimeout(r.Context(), 5*time.Second)
	typ, buf, err := conn.Read(login)
	stop()
	var auth struct{ Role, Key string }
	if err != nil || typ != websocket.MessageText || len(buf) > 512 || json.Unmarshal(buf, &auth) != nil ||
		s.keys[auth.Role] == "" || subtle.ConstantTimeCompare([]byte(auth.Key), []byte(s.keys[auth.Role])) != 1 {
		conn.Close(websocket.StatusPolicyViolation, "invalid invitation")
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	p := &peer{local: net.ParseIP(ip).IsLoopback(), role: auth.Role, out: make(chan message, 64), cancel: cancel}
	if !s.room.join(p) {
		conn.Close(websocket.StatusTryAgainLater, "role already connected")
		return
	}
	defer s.room.leave(p)
	// Ping waits for a pong. Keep it independent of the outbound writer:
	// pausing signal delivery while waiting can strand an SDP answer.
	go func() {
		heartbeat := time.NewTicker(s.heartbeatInterval)
		defer heartbeat.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-heartbeat.C:
				deadline, done := context.WithTimeout(ctx, 30*time.Second)
				err := conn.Ping(deadline)
				done()
				if err != nil {
					cancel()
					return
				}
			}
		}
	}()
	go func() {
		defer cancel()
		for {
			select {
			case <-ctx.Done():
				return
			case m := <-p.out:
				b, _ := json.Marshal(m)
				timeout, done := context.WithTimeout(ctx, 5*time.Second)
				err := conn.Write(timeout, websocket.MessageText, b)
				done()
				if err != nil {
					return
				}
			}
		}
	}()
	for {
		t, b, err := conn.Read(ctx)
		if err != nil {
			return
		}
		var m message
		if t != websocket.MessageText || json.Unmarshal(b, &m) != nil {
			return
		}
		s.room.handle(p, m)
	}
}

func (s *service) handler() http.Handler {
	web, _ := fs.Sub(assets, "web")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /signal", s.signal)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { fmt.Fprintln(w, "ok") })
	mux.Handle("GET /", http.FileServer(http.FS(web)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; connect-src 'self'; img-src 'self' blob: data:; media-src 'self' blob:; style-src 'self' 'unsafe-inline'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'")
		mux.ServeHTTP(w, r)
	})
}

func main() {
	addr := flag.String("listen", "127.0.0.1:8787", "IP address and port to bind")
	cert := flag.String("cert", "", "HTTPS certificate chain in PEM format")
	key := flag.String("key", "", "HTTPS certificate private key file")
	term := flag.Bool("terminal", false, "allow host to grant a local PTY for an approved viewer")
	helper := flag.String("window-helper", "", "path to the locally built native window helper")
	window := flag.String("window-id", "", "single native window ID approved on the host")
	flag.Parse()
	if (*helper == "") != (*window == "") {
		log.Fatal("use -window-helper and -window-id together")
	}
	host, _, err := net.SplitHostPort(*addr)
	if err != nil {
		log.Fatal(err)
	}
	tls := *cert != "" && *key != ""
	ip := net.ParseIP(host)
	if (*key == "") != (*cert == "") || (!tls && !(host == "localhost" || (ip != nil && ip.IsLoopback()))) {
		log.Fatal("use a loopback address for HTTP, or provide -cert and -key for HTTPS")
	}
	if host == "" || (ip != nil && ip.IsUnspecified()) {
		log.Fatal("bind a concrete address reachable by the viewer")
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	s := newService(*term)
	if *helper != "" {
		s.room.target, err = describeWindow(*helper, *window)
		if err != nil {
			log.Fatal(err)
		}
	}
	scheme := "http"
	if tls {
		scheme = "https"
	}
	port := ln.Addr().(*net.TCPAddr).Port
	base := fmt.Sprintf("%s://%s/", scheme, net.JoinHostPort(host, fmt.Sprint(port)))
	fmt.Printf("Open the host link on the computer sharing a window. Give only the viewer link to your guest.\nHost   %s#host=%s\nViewer %s#viewer=%s\n", base, s.keys["host"], base, s.keys["viewer"])
	srv := http.Server{Handler: s.handler(), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() { <-ctx.Done(); s.room.shutdown(); _ = srv.Close() }()
	if tls {
		err = srv.ServeTLS(ln, *cert, *key)
	} else {
		err = srv.Serve(ln)
	}
	if err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
