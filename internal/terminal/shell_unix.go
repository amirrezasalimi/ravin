//go:build !windows

package terminal

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/creack/pty"
)

func defaultShell() string {
	if shell := os.Getenv("SHELL"); filepath.IsAbs(shell) {
		return shell
	}
	return "/bin/sh"
}

type unixConsole struct{ *os.File }

func (c unixConsole) Resize(cols, rows int) error {
	return pty.Setsize(c.File, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
}

func startShell(ctx context.Context, shell, dir string, size Size) (console, func() error, error) {
	cmd := exec.CommandContext(ctx, shell, "-i")
	cmd.Dir = dir
	cmd.Env = terminalEnv(cmd.Environ())
	master, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(size.Cols), Rows: uint16(size.Rows)})
	if err != nil {
		return nil, nil, err
	}
	return unixConsole{master}, cmd.Wait, nil
}
