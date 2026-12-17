package terminal

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/charmbracelet/x/conpty"
	"golang.org/x/sys/windows"
)

func defaultShell() string {
	return filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
}

func startShell(ctx context.Context, shell, dir string, size Size) (console, func() error, error) {
	master, err := conpty.New(size.Cols, size.Rows, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("create Windows pseudo console: %w", err)
	}
	attr := &syscall.ProcAttr{Dir: dir, Env: terminalEnv(os.Environ())}
	_, handle, err := master.Spawn(shell, []string{shell, "-NoLogo"}, attr)
	if err != nil {
		master.Close()
		return nil, nil, fmt.Errorf("start PowerShell: %w", err)
	}
	process := windows.Handle(handle)
	wait := func() error {
		defer windows.CloseHandle(process)
		// ConPTY holds the output pipe open even after the shell exits.
		defer master.Close()
		if _, err := windows.WaitForSingleObject(process, windows.INFINITE); err != nil {
			return err
		}
		var code uint32
		if err := windows.GetExitCodeProcess(process, &code); err != nil {
			return err
		}
		if code != 0 {
			return fmt.Errorf("PowerShell exited with code %d", code)
		}
		return nil
	}
	return master, wait, nil
}
