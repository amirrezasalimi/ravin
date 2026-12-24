//go:build !preview

package desktop

import (
	"context"
	"flag"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/charmbracelet/x/term"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"ravin/internal/acp"
	"ravin/internal/bridge"
	"ravin/internal/plugins"
)

func ensureCommand(home string) {
	if _, err := exec.LookPath("ravin"); err == nil {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return
	}
	// Never persist a go run, mounted installer or translocated app path.
	path := filepath.ToSlash(exe)
	if strings.Contains(path, "/go-build") || strings.Contains(path, "/AppTranslocation/") ||
		strings.HasPrefix(path, "/Volumes/") || strings.HasPrefix(path, "/tmp/") ||
		strings.HasPrefix(path, "/private/var/folders/") {
		return
	}
	if err := registerCommand(home, exe); err != nil {
		log.Printf("Register ravin command: %v", err)
	}
}

func Run() {
	relay := flag.Bool("mcp", false, "connect an MCP stdio client to the running desktop")
	key := flag.String("agent", acp.Default, "registered ACP provider")
	safe := flag.Bool("safe-mode", false, "start with bundled UI only")
	inspect := flag.Bool("check-zeron", false, "check a Zeron package directory without installing it")
	service := flag.String("service-stdio", "", "serve one approved Luau plugin over JSON lines without opening a window")
	flag.Parse()
	if *service != "" {
		if *safe || *relay || *inspect || flag.NArg() != 0 {
			log.Fatal("usage: ravin --service-stdio plugin-id")
		}
		if err := plugins.ServeStdio(*service, os.Stdin, os.Stdout); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *inspect {
		if flag.NArg() != 1 {
			log.Fatal("usage: ravin --check-zeron directory")
		}
		if err := plugins.InspectZeron(flag.Arg(0)); err != nil {
			log.Fatal(err)
		}
		log.Print("Zeron static checks passed; no plugin code executed")
		return
	}
	if *relay {
		home, err := os.UserHomeDir()
		if err != nil {
			log.Fatal(err)
		}
		if err = bridge.Relay(plugins.ConfigDir(home), flag.Arg(0)); err != nil {
			log.Fatal(err)
		}
		return
	}
	cwd, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}
	link := isSessionLink(flag.Arg(0))
	if flag.NArg() > 1 {
		log.Fatal("usage: ravin [directory or session link]")
	}
	explicitDir := flag.NArg() > 0 && !link
	if explicitDir {
		cwd, err = filepath.Abs(flag.Arg(0))
		if err != nil {
			log.Fatal(err)
		}
		if info, err := os.Stat(cwd); err != nil {
			log.Fatal(err)
		} else if !info.IsDir() {
			log.Fatalf("not a directory: %s", cwd)
		}
	}
	// Keep the process supervised by mygo dev alive for reloads and diagnostics.
	// Only standalone terminal launches should detach.
	if !mygo.IsDev() && (term.IsTerminal(os.Stdin.Fd()) || term.IsTerminal(os.Stdout.Fd()) || term.IsTerminal(os.Stderr.Fd()) || shellParent()) {
		exe, err := os.Executable()
		if err != nil {
			log.Fatal(err)
		}
		cmd := exec.Command(exe, os.Args[1:]...)
		cmd.SysProcAttr = detachedProcess()
		if err := cmd.Start(); err != nil {
			log.Fatal(err)
		}
		cmd.Process.Release()
		return
	}
	if mygo.IsDev() && !desktopAvailable() {
		log.Fatal("Ravin Dev cannot access the macOS desktop. Run mygo dev . from Terminal.app in your logged-in desktop session, outside SSH or tmux.")
	}
	s, err := plugins.New()
	if err != nil {
		log.Fatal(err)
	}
	if err = acp.Register(s); err != nil {
		log.Fatal(err)
	}
	spec, ok := acp.Providers[*key]
	if !ok {
		log.Fatalf("unknown ACP provider: %s", *key)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	dir := filepath.Join(plugins.ConfigDir(home), "plugins")
	if err = os.MkdirAll(dir, 0700); err != nil {
		log.Fatal(err)
	}
	a := &app{lua: s, connection: &connection{key: *key, name: spec.Name, cwd: cwd}, connections: make(map[string]*connection)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.ctx = ctx
	a.setup(filepath.Dir(dir))
	a.launchDir = cwd
	a.explicitDir = explicitDir
	if link {
		a.sessionLink = flag.Arg(0)
	}
	mygo.App.OnOpenURL(func(raw string) {
		if isSessionLink(raw) {
			if a.update == nil {
				a.sessionLink = raw
			} else {
				a.update(func() { a.sessionLink = raw })
			}
		}
	})
	explicitAgent := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "agent" {
			explicitAgent = true
		}
	})
	if saved, ok := acp.Providers[a.saved.Provider]; ok && !explicitAgent {
		*key = a.saved.Provider
		a.key, a.name = *key, saved.Name
	}
	mygo.App.WhenReady(func() {
		go ensureCommand(home)
		w := mygo.NewWindow(mygo.WindowOptions{
			Title: "Ravin", Width: 1150, Height: 790, MinWidth: 680, MinHeight: 560,
			Vibrancy: mygo.VibrancyUnderWindow, TitleBarStyle: mygo.TitleBarHiddenInset,
			TrafficLightPosition: &mygo.Point{X: 12, Y: 13}, TitleBarHeight: 40,
			HideWindowButtons: runtime.GOOS == "windows",
			StateKey:          "main", Content: ui.View(a.view),
		})
		if runtime.GOOS == "windows" {
			a.windowControls = trafficLights(w)
		}
		a.update = w.Update
		a.watchReleases()
		a.checkProviders()
		var confirming, discard bool
		w.OnClose(func(e *mygo.CloseEvent) {
			if a.updates.installing {
				e.PreventDefault()
				w.Update(func() { a.updates.open = true })
				return
			}
			if discard {
				return
			}
			edits, busy := a.hasFileEdits(), a.hasBusyTerminals()
			if edits || busy {
				e.PreventDefault()
				if confirming {
					return
				}
				confirming = true
				message, detail := "Discard unsaved file edits?", "Return to the file viewer to save your changes."
				if busy {
					message, detail = "Close busy terminals?", "Closing Ravin will end your shells and may interrupt running commands."
					if edits {
						detail += " Unsaved file edits will also be lost."
					}
				}
				go func() {
					r, err := mygo.Dialog.Message(mygo.MessageOptions{Parent: w, Message: message, Detail: detail, Buttons: []string{"Cancel", "Discard and close"}, DestructiveButtons: []int{1}})
					w.Update(func() {
						confirming = false
						if err == nil && r.Button == 1 {
							discard = true
							w.Close()
						}
					})
				}()
			}
		})
		w.OnBlur(func() { w.Update(a.cancelLatest) })
		w.OnFocus(func() { w.Update(a.scheduleLatest) })
		if runtime.GOOS == "darwin" {
			// Native Close Window and Reload consume ⌘W and ⌘R before the view.
			mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
				{Role: mygo.RoleAppMenu},
				{Label: "File", Submenu: []*mygo.MenuItem{
					{Label: "New Chat", Accelerator: "Cmd+N", Click: func(*mygo.MenuItem, *mygo.Window) { w.Update(a.newTab) }},
					{Label: "Close Tab", Accelerator: "Cmd+W", Click: func(*mygo.MenuItem, *mygo.Window) {
						w.Update(func() { a.closeChatTab(a.current) })
					}},
				}},
				{Role: mygo.RoleEditMenu},
				{Label: "View", Submenu: []*mygo.MenuItem{
					{Label: "Reset Panel Zoom", Accelerator: "Cmd+0", Click: func(*mygo.MenuItem, *mygo.Window) { w.Update(func() { a.zoom.reset = true }) }},
					{Label: "Zoom Panel In", Accelerator: "Cmd+Plus", Click: func(*mygo.MenuItem, *mygo.Window) { w.Update(func() { a.zoom.delta++ }) }},
					{Label: "Zoom Panel Out", Accelerator: "Cmd+-", Click: func(*mygo.MenuItem, *mygo.Window) { w.Update(func() { a.zoom.delta-- }) }},
					mygo.Separator(), {Role: mygo.RoleToggleFullScreen},
				}},
				{Role: mygo.RoleWindowMenu},
			}))
		}
		w.OnClosed(func() {
			if a.workspaceDirty || !a.saveAt.IsZero() {
				a.savePrefs()
			}
			a.hook("unload", "")
			a.cancelLatest()
			cancel()
		})
		if !*safe {
			a.bridge, err = bridge.Start(ctx, a.configDir, a.reviewPlugin, a.controlACP)
			if err != nil {
				a.scriptError = err.Error()
			}
			go plugins.Watch(ctx, dir, func(s *plugins.Runtime, err error) { w.Update(func() { a.reload(s, err) }) })
		}
		a.connect(*key)
	})
	if err = mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	// Shutdown drains queued prompt callbacks after OnClosed. They can still
	// dispatch Lua hooks when a pending question is interrupted.
	a.lua.Close()
}
