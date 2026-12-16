//go:build !windows

package plugins

import (
	"fmt"
	"runtime"

	"github.com/ebitengine/purego"
)

func openLua() (func(string) (uintptr, error), error) {
	paths := []string{"libluajit-5.1.so.2"}
	hint := "install the LuaJIT 5.1 runtime"
	if runtime.GOOS == "darwin" {
		paths = []string{"/opt/homebrew/opt/luajit/lib/libluajit-5.1.dylib", "/usr/local/opt/luajit/lib/libluajit-5.1.dylib"}
		hint = "run brew install luajit"
	}
	for _, path := range paths {
		if h, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL); err == nil {
			return func(name string) (uintptr, error) { return purego.Dlsym(h, name) }, nil
		}
	}
	return nil, fmt.Errorf("cannot load LuaJIT; %s", hint)
}
