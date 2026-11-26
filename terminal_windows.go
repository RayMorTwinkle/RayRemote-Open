package main

import (
	"io"
	"os"
	"os/exec"
	"syscall"

	"github.com/UserExistsError/conpty"
)

func openPTY() (io.ReadWriteCloser, func(), error) {
	shell, err := exec.LookPath("cmd.exe")
	if err != nil {
		return nil, nil, err
	}
	c, err := conpty.Start(syscall.EscapeArg(shell), conpty.ConPtyDimensions(80, 24))
	if err != nil {
		return nil, nil, err
	}
	return c, func() {
		if p, e := os.FindProcess(c.Pid()); e == nil {
			_ = p.Kill()
			_ = p.Release()
		}
		_ = c.Close()
	}, nil
}
