package terminal

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"github.com/charmbracelet/x/conpty"
	"golang.org/x/sys/windows"
)

func defaultShell() string {
	return filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
}

type windowsConsole struct {
	*conpty.ConPty
	pid uint32
}

func (c windowsConsole) busy() bool {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return true
	}
	defer windows.CloseHandle(snapshot)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	err = windows.Process32First(snapshot, &entry)
	for err == nil {
		if entry.ParentProcessID == c.pid {
			return true
		}
		err = windows.Process32Next(snapshot, &entry)
	}
	return err != windows.ERROR_NO_MORE_FILES
}

func startShell(ctx context.Context, profile Profile, args []string, dir string, size Size) (console, func() error, error) {
	master, err := conpty.New(size.Cols, size.Rows, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("create Windows pseudo console: %w", err)
	}
	attr := &syscall.ProcAttr{Dir: dir, Env: profile.env(os.Environ())}
	if len(args) == 0 {
		args = []string{profile.Shell}
		switch strings.ToLower(filepath.Base(profile.Shell)) {
		case "powershell.exe", "pwsh.exe":
			args = append(args, "-NoLogo")
		}
	}
	pid, handle, err := master.Spawn(args[0], args, attr)
	if err != nil {
		master.Close()
		return nil, nil, fmt.Errorf("start shell: %w", err)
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
			return fmt.Errorf("shell exited with code %d", code)
		}
		return nil
	}
	return windowsConsole{master, uint32(pid)}, wait, nil
}
