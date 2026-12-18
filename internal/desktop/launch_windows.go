//go:build windows && !preview

package desktop

import (
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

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
