//go:build windows && !preview

package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func detachedProcess() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP}
}

func registerCommand(_, exe string) error {
	dir := filepath.Dir(exe)
	if !strings.EqualFold(filepath.Base(exe), "ravin.exe") || strings.Contains(dir, ";") {
		return nil
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	path, kind, err := key.GetStringValue("Path")
	if err != nil && err != registry.ErrNotExist {
		return err
	}
	for _, entry := range filepath.SplitList(path) {
		if kind == registry.EXPAND_SZ {
			entry, err = registry.ExpandString(entry)
			if err != nil {
				return err
			}
		}
		if strings.EqualFold(filepath.Clean(entry), dir) {
			return nil
		}
	}
	if path != "" && !strings.HasSuffix(path, ";") {
		path += ";"
	}
	if kind == registry.EXPAND_SZ {
		err = key.SetExpandStringValue("Path", path+dir)
	} else {
		err = key.SetStringValue("Path", path+dir)
	}
	if err != nil {
		return err
	}
	// Notify Explorer so new terminals inherit the updated user PATH.
	send := windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW")
	env, _ := windows.UTF16PtrFromString("Environment")
	send.Call(0xffff, 0x001a, 0, uintptr(unsafe.Pointer(env)), 2, 1000, 0)
	return nil
}

// GUI executables can start without console handles even from PowerShell.
func shellParent() bool {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(snapshot)
	parent := uint32(os.Getppid())
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if entry.ProcessID == parent {
			switch strings.ToLower(windows.UTF16ToString(entry.ExeFile[:])) {
			case "cmd.exe", "powershell.exe", "pwsh.exe", "bash.exe", "sh.exe", "nu.exe", "fish.exe", "zsh.exe":
				return true
			}
			return false
		}
	}
	return false
}
