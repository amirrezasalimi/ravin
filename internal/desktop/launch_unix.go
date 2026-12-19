//go:build !windows && !preview

package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

func shellParent() bool {
	// A redirected invocation can still have a controlling terminal.
	tty, err := os.Open("/dev/tty")
	if err != nil {
		return false
	}
	tty.Close()
	return true
}

func detachedProcess() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true}
}

func registerCommand(home, exe string) error {
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0755); err != nil {
		return err
	}
	command := filepath.Join(bin, "ravin")
	if err := os.Symlink(exe, command); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return err
		}
		// Finder may have a shorter PATH than the user's shell.
		target, err := filepath.EvalSymlinks(command)
		if err != nil || target != exe {
			return nil
		}
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if filepath.Clean(dir) == bin {
			return nil
		}
	}

	// GUI launches don't inherit interactive shell configuration.
	profile := filepath.Join(home, ".profile")
	line := `export PATH="$PATH:$HOME/.local/bin"`
	switch filepath.Base(os.Getenv("SHELL")) {
	case "zsh":
		profile = filepath.Join(home, ".zshrc")
		if zd := os.Getenv("ZDOTDIR"); filepath.IsAbs(zd) {
			profile = filepath.Join(zd, ".zshrc")
		}
	case "bash":
		profile = filepath.Join(home, ".bashrc")
		if runtime.GOOS == "darwin" {
			profile = filepath.Join(home, ".bash_profile")
		}
	case "fish":
		profile = filepath.Join(home, ".config", "fish", "conf.d", "ravin.fish")
		if err := os.MkdirAll(filepath.Dir(profile), 0755); err != nil {
			return err
		}
		line = `fish_add_path --append "$HOME/.local/bin"`
	}
	data, err := os.ReadFile(profile)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, s := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(s), "#") && strings.Contains(s, ".local/bin") &&
			(strings.Contains(s, "PATH") || strings.Contains(s, "fish_add_path")) {
			return nil
		}
	}
	f, err := os.OpenFile(profile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString("\n# Ravin CLI\n" + line + "\n")
	return err
}
