package plugins

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// MyGo builds with CGO_ENABLED=0. Bind the LuaJIT 5.1 ABI once per process.
var lua struct {
	newState   func() uintptr
	openLibs   func(uintptr)
	close      func(uintptr)
	setTop     func(uintptr, int32)
	loadBuffer func(uintptr, string, uintptr, string) int32
	pushString func(uintptr, string, uintptr)
	pcall      func(uintptr, int32, int32, int32) int32
	toString   func(uintptr, int32, *uintptr) *byte
	ref        func(uintptr, int32) int32
	rawGetI    func(uintptr, int32, int32)
}

var bindLua = sync.OnceValue(func() error {
	lookup, err := openLua()
	if err != nil {
		return err
	}
	for name, dst := range map[string]any{"luaL_newstate": &lua.newState, "luaL_openlibs": &lua.openLibs, "lua_close": &lua.close, "lua_settop": &lua.setTop, "luaL_loadbuffer": &lua.loadBuffer, "lua_pushlstring": &lua.pushString, "lua_pcall": &lua.pcall, "lua_tolstring": &lua.toString, "luaL_ref": &lua.ref, "lua_rawgeti": &lua.rawGetI} {
		addr, err := lookup(name)
		if err != nil {
			return fmt.Errorf("LuaJIT %s: %w", name, err)
		}
		purego.RegisterFunc(dst, addr)
	}
	return nil
})

//go:embed json.lua runtime.lua lua
var builtins embed.FS

type Adapter struct {
	Icon       string
	Roles      map[string]string
	Name       string
	Args       []string
	Operations []string
}

type Extensions struct {
	Custom, Blocks, Subscriptions []string
	Docks                         []struct{ Name, Title, Icon string }
	Shortcuts                     []struct{ Keys, Command, Scope string }
	Menus                         []struct{ Kind, Key, Label string }
	Tabs                          []struct{ Kind, Title, Icon string }
	Code, CustomMessage           bool
}

type Runtime struct {
	uiWorkers        map[string]*service
	services         map[string]*service
	extensionsLoaded bool
	IconsReady       bool
	Packages         []Package
	Bundled, Loose   []string
	Tools            []Tool
	cancel           context.CancelFunc
	jobContext       context.Context
	jobs             map[int]context.CancelFunc
	Extensions
	compiled                   map[string]int32
	Sections                   [][]string
	Adapters                   map[string]Adapter
	Pages                      []string
	vm                         uintptr
	Commands                   []string
	Placeholder                string
	Accent                     uint32
	Width                      float32
	Sidebar, Files, MessageGap float32
}

func (s *Runtime) Close() {
	if s != nil && s.vm != 0 {
		for _, w := range s.uiWorkers {
			w.cancel()
		}
		for _, w := range s.services {
			w.cancel()
		}
		if s.cancel != nil {
			s.cancel()
		}
		if s.extensionsLoaded {
			_, _ = s.Run(`ravin.shutdown()`, "dispose", "")
		}
		lua.close(s.vm)
		s.vm = 0
	}
}

// Compile only, never run proposed code or share the desktop VM.
func checkPackageSyntax(code string) error {
	if err := bindLua(); err != nil {
		return err
	}
	vm := lua.newState()
	if vm == 0 {
		return fmt.Errorf("cannot allocate LuaJIT state")
	}
	defer lua.close(vm)
	if strings.HasPrefix(code, "\x1b") {
		return fmt.Errorf("expected Lua source, not bytecode")
	}
	if lua.loadBuffer(vm, code, uintptr(len(code)), "@main.lua") != 0 {
		var n uintptr
		ptr := lua.toString(vm, -1, &n)
		return fmt.Errorf("Lua: %s", unsafe.Slice(ptr, n))
	}
	return nil
}

func (s *Runtime) Run(src, name, arg string) (string, error) {
	const registry = -10000 // LUA_REGISTRYINDEX, LuaJIT 5.1
	lua.setTop(s.vm, 0)
	var status int32
	if ref, ok := s.compiled[src]; ok {
		lua.rawGetI(s.vm, registry, ref)
	} else {
		status = lua.loadBuffer(s.vm, src, uintptr(len(src)), name)
		if status == 0 && !strings.HasPrefix(name, "@") {
			s.compiled[src] = lua.ref(s.vm, registry)
			lua.rawGetI(s.vm, registry, s.compiled[src])
		}
	}
	if status == 0 {
		lua.pushString(s.vm, arg, uintptr(len(arg)))
		status = lua.pcall(s.vm, 1, 1, 0)
	}
	var n uintptr
	ptr := lua.toString(s.vm, -1, &n)
	out := string(unsafe.Slice(ptr, n))
	if status != 0 {
		return "", fmt.Errorf("Lua: %s", out)
	}
	return out, nil
}

type source struct {
	name, body string
	pkg        *Package
}

func load(files []source, worker bool) (s *Runtime, err error) {
	if err = bindLua(); err != nil {
		return nil, err
	}
	s = &Runtime{vm: lua.newState(), compiled: make(map[string]int32)}
	if s.vm == 0 {
		return nil, fmt.Errorf("cannot allocate LuaJIT state")
	}
	lua.openLibs(s.vm)
	defer func() {
		if err != nil {
			s.Close()
		}
	}()
	// Embedded modules are independent chunks. Never search the project's
	// package.path for UI modules or execute files from the open workspace.
	pattern := "lua/*/*.lua"
	if worker {
		pattern = "lua/harnesses/*.lua"
	}
	paths, err := fs.Glob(builtins, pattern)
	if err != nil {
		return
	}
	for _, path := range append([]string{"json.lua", "runtime.lua"}, paths...) {
		if name, ok := strings.CutPrefix(path, "lua/plugins/"); ok {
			s.Bundled = append(s.Bundled, strings.TrimSuffix(name, ".lua"))
		}
		var b []byte
		if b, err = builtins.ReadFile(path); err != nil {
			return
		}
		body := string(b)
		if path == "json.lua" {
			body = "ravin_json=(function()\n" + body + "\nend)()"
		}
		if _, err = s.Run(body, "@"+path, ""); err != nil {
			return
		}
	}
	if worker {
		return s, nil
	}
	s.extensionsLoaded = true
	inventory := make([]map[string]any, 0)
	for _, f := range files {
		if f.pkg != nil {
			inventory = append(inventory, f.pkg.Info(filepath.Dir(f.name)))
		}
	}
	catalog, _ := json.Marshal(inventory)
	if _, err = s.Run(`ravin.setInventory(...)`, "inventory", string(catalog)); err != nil {
		return
	}
	for _, f := range files {
		if f.pkg != nil {
			s.Packages = append(s.Packages, *f.pkg)
			if !f.pkg.Enabled || f.pkg.Blocked != "" {
				continue
			}
			if f.pkg.IsolatedUI {
				if !slices.Contains(f.pkg.Granted, "ui.add") {
					continue
				}
				if s.uiWorkers == nil {
					s.uiWorkers = map[string]*service{}
				}
				w, e := startWorker(f.pkg.ID, f.body, true, false)
				if e != nil {
					err = fmt.Errorf("%s: %w", f.pkg.ID, e)
					return
				}
				s.uiWorkers[f.pkg.ID] = w
			}
			if f.pkg.Service != "" && slices.Contains(f.pkg.Granted, "service") {
				if s.services == nil {
					s.services = map[string]*service{}
				}
				w, e := startService(*f.pkg, false)
				if e != nil {
					err = fmt.Errorf("%s: %w", f.pkg.ID, e)
					return
				}
				s.services[f.pkg.ID] = w
			}
			metadata := *f.pkg
			metadata.Assets = nil // image bytes stay in Go, never in the UI VM
			arg, _ := json.Marshal(struct {
				*Package
				Granted []string
				Values  map[string]any
			}{&metadata, f.pkg.Granted, f.pkg.Values})
			if _, err = s.Run(`ravin.packageContext(...)`, "package", string(arg)); err != nil {
				return
			}
			if f.pkg.IsolatedUI {
				if _, err = s.Run(`ravin.loadIsolatedUI()`, "isolated UI", ""); err != nil {
					return
				}
				continue
			}
			// Pass source as data, never interpolate it into a trusted wrapper.
			if _, err = s.Run(`ravin.loadPackage(assert(loadstring(..., "@main.lua", "t")))`, "package source", f.body); err != nil {
				return
			}
			continue
		} else {
			s.Loose = append(s.Loose, filepath.Base(f.name))
		}
		if _, err = s.Run(f.body, "@"+f.name, ""); err != nil {
			return
		}
	}
	if err = s.loadTools(); err != nil {
		return
	}
	meta, err := s.Run(`return ravin.metadata()`, "metadata", "")
	if err != nil {
		return
	}
	var data struct {
		Sections [][]string
		Adapters map[string]Adapter
		Extensions
	}
	if err = json.Unmarshal([]byte(meta), &data); err != nil {
		return
	}
	s.Sections, s.Adapters = data.Sections, data.Adapters
	s.Extensions = data.Extensions
	config, err := s.Run(`local t=ravin.theme;assert(t.accent:match('^%x%x%x%x%x%x$') and t.width>=420 and t.width<=1200);return t.accent..' '..t.width`, "theme", "")
	if err != nil {
		return
	}
	if _, err = fmt.Sscanf(config, "%x %f", &s.Accent, &s.Width); err != nil {
		return
	}
	layout, err := s.Run(`local l=ravin.layout
assert(l.sidebar==0 or (l.sidebar>=205 and l.sidebar<=420),'sidebar must be 0 or 205–420')
assert(l.files>=190 and l.files<=450,'files must be 190–450')
assert(l.messageGap>=4 and l.messageGap<=60,'messageGap must be 4–60')
return table.concat({l.sidebar,l.files,l.messageGap},' ')`, "layout", "")
	if err != nil {
		return
	}
	if _, err = fmt.Sscanf(layout, "%f %f %f", &s.Sidebar, &s.Files, &s.MessageGap); err != nil {
		return
	}
	if s.Placeholder, err = s.Run(`return ravin.theme.placeholder`, "theme", ""); err != nil {
		return
	}
	pages, err := s.Run(`return table.concat(ravin.pages,'\n')`, "pages", "")
	if err != nil {
		return
	}
	if pages != "" {
		s.Pages = strings.Split(pages, "\n")
	}
	names, err := s.Run(`local a={};for k in pairs(ravin.commands) do table.insert(a,k) end;table.sort(a);return table.concat(a,'\n')`, "commands", "")
	if names != "" {
		s.Commands = strings.Split(names, "\n")
	}
	return
}

func Watch(ctx context.Context, dir string, apply func(*Runtime, error)) {
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	last := "-"
	for {
		names, err := filepath.Glob(filepath.Join(dir, "*.lua"))
		var files []source
		for _, name := range names {
			var b []byte
			b, err = os.ReadFile(name)
			if err != nil {
				break
			}
			files = append(files, source{name: name, body: string(b)})
		}
		var signature string
		if err == nil {
			files, signature, err = packages(dir, files)
		}
		key := signature + fmt.Sprint(err)
		if err != nil {
			// A malformed manifest may stop discovery before the revoked package.
			paths, _ := filepath.Glob(filepath.Join(filepath.Dir(dir), "grants", "*"))
			for _, path := range paths {
				b, _ := os.ReadFile(path)
				key += path + "\x00" + string(b)
			}
		}
		for _, f := range files {
			if f.pkg == nil {
				key += f.name + "\x00" + f.body + "\x00"
			}
		}
		if key != last {
			last = key
			if err != nil {
				apply(nil, err)
			} else {
				apply(load(files, false))
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func New() (*Runtime, error) { return load(nil, false) }

// Keep existing installations on their original profile until it is moved.
func ConfigDir(home string) string {
	dir := filepath.Join(home, ".config", "ravin")
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		legacy := filepath.Join(home, ".config", "veyr")
		if info, err := os.Stat(legacy); err == nil && info.IsDir() {
			return legacy
		}
	}
	return dir
}

// Preview only packages explicitly approved in the user's plugin directory.
func ApprovedPackages() (*Runtime, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	files, _, err := packages(filepath.Join(ConfigDir(home), "plugins"), nil)
	if err != nil {
		return nil, err
	}
	return load(files, false)
}

// Operation runs a bundled adapter on the calling worker goroutine. A VM
// belongs to this request only; the UI VM and user plugins never run here.
func Operation(provider, operation string, params any, run func([]string) ([]byte, error), result any) error {
	vm, err := load(nil, true)
	if err != nil {
		return err
	}
	defer vm.Close()
	arg, err := json.Marshal(map[string]any{"provider": provider, "operation": operation, "params": params})
	if err != nil {
		return err
	}
	step, err := vm.Run(`return ravin.start(...)`, "adapter", string(arg))
	for err == nil {
		if len(step) < 2 {
			return fmt.Errorf("empty adapter response: %s", operation)
		}
		switch step[0] {
		case '=':
			return json.Unmarshal([]byte(step[1:]), result)
		case '>':
			var args []string
			if err = json.Unmarshal([]byte(step[1:]), &args); err != nil {
				return err
			}
			if len(args) == 0 {
				return fmt.Errorf("empty adapter command")
			}
			out, cmdErr := run(args)
			if cmdErr != nil {
				step, err = vm.Run(`return ravin.resume(nil,...)`, "adapter error", cmdErr.Error())
			} else {
				step, err = vm.Run(`return ravin.resume(...)`, "adapter reply", string(out))
			}
		default:
			return fmt.Errorf("invalid adapter response: %s", operation)
		}
	}
	return err
}
