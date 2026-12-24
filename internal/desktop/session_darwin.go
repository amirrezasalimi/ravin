package desktop

import "github.com/ebitengine/purego"

// AppKit can abort inside sharedApplication before MyGo can return an error.
// Only reject a confirmed missing WindowServer session, not a failed lookup.
func desktopAvailable() bool {
	h, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_LAZY)
	if err != nil {
		return true
	}
	defer purego.Dlclose(h)
	copySession, err := purego.Dlsym(h, "CGSessionCopyCurrentDictionary")
	if err != nil {
		return true
	}
	release, err := purego.Dlsym(h, "CFRelease")
	if err != nil {
		return true
	}
	session, _, _ := purego.SyscallN(copySession)
	if session == 0 {
		return false
	}
	purego.SyscallN(release, session)
	return true
}
