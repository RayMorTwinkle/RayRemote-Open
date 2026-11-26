//go:build darwin || linux

package main

import (
	"io"
	"os"
	"os/exec"

	"github.com/creack/pty"
)

func openPTY() (io.ReadWriteCloser, func(), error) {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}
	cmd := exec.Command(shell, "-i")
	cmd.Env = append(os.Environ(), "TERM=xterm-256color")
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: 80, Rows: 24})
	if err != nil {
		return nil, nil, err
	}
	go cmd.Wait()
	return f, func() { _ = f.Close(); _ = cmd.Process.Kill() }, nil
}
