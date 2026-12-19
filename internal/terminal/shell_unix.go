//go:build !windows

package terminal

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

func defaultShell() string {
	if shell := os.Getenv("SHELL"); filepath.IsAbs(shell) {
		return shell
	}
	return "/bin/sh"
}

type unixConsole struct {
	*os.File
	pid int
}

func (c unixConsole) busy() bool {
	raw, err := c.SyscallConn()
	if err != nil {
		return true
	}
	busy := true
	err = raw.Control(func(fd uintptr) {
		group, err := unix.IoctlGetInt(int(fd), unix.TIOCGPGRP)
		busy = err != nil || group != c.pid
	})
	return err != nil || busy
}

func (c unixConsole) Resize(cols, rows int) error {
	return pty.Setsize(c.File, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
}

func startShell(ctx context.Context, profile Profile, command []string, dir string, size Size) (console, func() error, error) {
	if len(command) == 0 {
		command = []string{profile.Shell, "-i"}
	}
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.Dir = dir
	cmd.Env = profile.env(cmd.Environ())
	if filepath.Base(command[0]) == "tmux" {
		cmd.Env = slices.DeleteFunc(cmd.Env, func(s string) bool {
			return strings.HasPrefix(s, "TMUX=") || strings.HasPrefix(s, "TMUX_PANE=") || strings.HasPrefix(s, "TMUX_TMPDIR=")
		})
		cmd.Env = append(cmd.Env, "SHELL="+profile.Shell)
	}
	master, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(size.Cols), Rows: uint16(size.Rows)})
	if err != nil {
		return nil, nil, err
	}
	return unixConsole{master, cmd.Process.Pid}, cmd.Wait, nil
}
