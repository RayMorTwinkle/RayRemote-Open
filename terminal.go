package main

import (
	"io"
	"sync"
)

type terminal struct {
	stream io.ReadWriteCloser
	stop   func()
	done   chan struct{}
	writes chan []byte
	once   sync.Once
}

func newTerminal() (*terminal, error) {
	stream, stop, err := openPTY()
	if err != nil {
		return nil, err
	}
	t := &terminal{stream: stream, stop: stop, done: make(chan struct{}), writes: make(chan []byte, 32)}
	go func() {
		for {
			select {
			case <-t.done:
				return
			case b := <-t.writes:
				if _, err := stream.Write(b); err != nil {
					return
				}
			}
		}
	}()
	return t, nil
}
func (t *terminal) input(b []byte) bool {
	select {
	case <-t.done:
		return false
	case t.writes <- b:
		return true
	default:
		return false
	}
}
func (t *terminal) close() {
	t.once.Do(func() { close(t.done); t.stop() })
}
