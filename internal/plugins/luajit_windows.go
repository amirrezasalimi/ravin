package plugins

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

func openLua() (func(string) (uintptr, error), error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	h, err := syscall.LoadLibrary(filepath.Join(filepath.Dir(exe), "lua51.dll"))
	if err != nil {
		return nil, fmt.Errorf("load bundled LuaJIT: %w", err)
	}
	return func(name string) (uintptr, error) { return syscall.GetProcAddress(h, name) }, nil
}
