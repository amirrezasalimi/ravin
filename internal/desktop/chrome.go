package desktop

import (
	"embed"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var clear = ui.RGBA(255, 255, 255, 0)
var wash = ui.RGBA(255, 255, 255, .07)
var frost = ui.RGB(20, 21, 23)
var edge = ui.RGBA(255, 255, 255, .065)
var icons = map[string]*ui.SVG{}

// Zeron ds/palettes: selected.flat.bg, pressed, hover.
func tabStyle(e ui.Element, active, light bool) {
	e.Selected(active)
	switch {
	case e.Pressed():
		if light {
			e.Background(ink.Alpha(.08))
		} else {
			e.Background(ink.Alpha(.09))
		}
	case active:
		if light {
			e.Background(ink.Alpha(.07))
		} else {
			e.Background(ink.Alpha(.14))
		}
	case e.Hovered():
		e.Background(ink.Alpha(.05))
	}
}

// Zeron 83e151355fd61f063cc3ab758b50d16f6ae5eb08: apps/zgx/ui/assets/icons/ui, assets/icons and
// apps/landing/src/assets/agents/opencode.svg (MIT, ../theme/ZERON-LICENSE).
//
//go:embed icons/*.svg
var iconFiles embed.FS

var iconNames = func() []string {
	files, _ := iconFiles.ReadDir("icons")
	var names []string
	for _, f := range files {
		names = append(names, strings.TrimSuffix(f.Name(), ".svg"))
	}
	return names
}()

func glyph(c *ui.Context, name string) ui.Element {
	if name == "file-text" || name == "file-markdown" {
		variant := "light"
		if c.Theme().Dark {
			variant = "dark"
		}
		name = "symbol-" + strings.TrimPrefix(name, "file-") + "-" + variant
	}
	return ui.Icon(c, glyphSVG(name)).Size(16, 16).TextColor(ink)
}

func glyphSVG(name string) *ui.SVG {
	if alias := iconAlias[name]; alias != "" {
		name = alias
	}
	if name == "grid" {
		name = "widget"
	}
	if name == "left" {
		name = "split-columns"
	}
	if icons[name] == nil {
		if data, err := iconFiles.ReadFile("icons/" + name + ".svg"); err == nil {
			s := strings.ReplaceAll(string(data), `"1em"`, `"24"`)
			svg, err := ui.ParseSVG([]byte(strings.ReplaceAll(s, `"black"`, `"currentColor"`)))
			if err != nil {
				return glyphSVG("monitor")
			}
			icons[name] = svg
		} else {
			return glyphSVG("monitor")
		}
	}
	return icons[name]
}

func action(c *ui.Context, icon, label string, disabled bool) bool {
	return iconAction(c, icon, label, disabled, 27, 16)
}

func iconAction(c *ui.Context, icon, label string, disabled bool, box, size float32) bool {
	b := ui.Row(c.Key(label)).Size(box, box).Center().Radius(6).Cursor(ui.CursorPointer).Focusable().Label(label).Tooltip(label).Disabled(disabled)
	if disabled {
		b.Opacity(.46)
	} else if b.Hovered() {
		b.Background(wash)
	}
	b.Children(func() { glyph(c, icon).TextColor(muted).Size(size, size) })
	return b.Clicked() && !disabled
}

func flat(c *ui.Context, label string) ui.Element {
	b := ui.Button(c, label).FontSize(12).TextColor(ink).Background(clear).Border(0, clear).Radius(7).Height(28).PaddingX(7)
	if b.Hovered() {
		b.Background(wash)
	}
	return b
}

func nav(c *ui.Context, icon, label string, selected bool) bool {
	r := ui.Row(c.Key(label)).Height(32).PaddingX(7).Gap(7).AlignItems(ui.Center).Radius(8).Cursor(ui.CursorPointer).Focusable().Label(label)
	if selected || r.Hovered() {
		r.Background(wash)
	}
	r.Children(func() {
		glyph(c, icon).TextColor(muted)
		text := ui.Text(c, label).Grow(1).MinWidth(0).MaxLines(1).Ellipsis("…").TextColor(ink).FontSize(13).FontWeight(500)
		if label == "New chat" {
			text.Bold()
		}
		if key := map[string]string{"New chat": "⌘N", "Search": "⌘K"}[label]; key != "" {
			ui.Text(c, key).FontSize(11).TextColor(muted.Alpha(.72))
		}
	})
	return r.Clicked()
}

func (a *app) toggleFiles() {
	if a.files {
		a.files = false
	} else {
		a.browse(a.cwd)
	}
}

const interruptHint = "Press Esc again to interrupt"

func (a *app) shortcuts(c *ui.Context) {
	modal := a.dialog != "" || a.renaming != "" || a.previewImage != nil || a.lightbox != "" || a.updates.open
	job := a.tabs[a.current].compact
	canInterrupt := (a.asking && a.turn != nil && !a.turn.pending && !a.turn.stopped || job != nil && !job.stopping) &&
		!a.preferences && !a.workOpen && a.picker == "" && len(a.permissions) == 0 &&
		!modal && !a.palette && !a.terminalFocused && !a.presentation.Queue.Editing && len(a.marked) == 0
	if (a.interruptTurn != nil || a.interruptCompact != nil) && (!canInterrupt || a.interruptTurn != a.turn || a.interruptCompact != job || a.notice != interruptHint || !c.Now().Before(a.interruptUntil)) {
		a.interruptTurn, a.interruptCompact = nil, nil
		if a.notice == interruptHint {
			a.notice = ""
		}
	}
	if modal {
		return
	}
	if len(a.marked) > 0 && c.Shortcut(0, ui.KeyEscape) {
		a.marked = nil
		return
	}
	if a.palette || a.terminalFocused && !a.preferences {
		return
	}
	if a.presentation.Queue.Count > 0 && !a.presentation.Queue.Editing && (!a.opts.CmdEnter || !a.hasPrompt()) && !a.preferences && a.picker == "" && len(a.permissions) == 0 && c.Shortcut(ui.Super, ui.KeyEnter) {
		a.queueDo("steer")
		return
	}
	if a.presentation.Queue.Editing && !a.preferences && a.picker == "" && len(a.permissions) == 0 && c.Shortcut(0, ui.KeyEscape) {
		a.queueDo("cancel")
		return
	}
	if p := a.tabs[a.current].pages; p != nil && p.queued != "" && !a.preferences && a.picker == "" && c.Shortcut(0, ui.KeyEscape) {
		p.queued = ""
		return
	}
	if canInterrupt && c.Shortcut(0, ui.KeyEscape) && !c.ShortcutRepeated() {
		if a.opts.Escape || a.interruptTurn == a.turn && a.interruptCompact == job {
			a.interruptTurn, a.interruptCompact = nil, nil
			if a.notice == interruptHint {
				a.notice = ""
			}
			a.stop()
		} else {
			a.interruptTurn, a.interruptCompact, a.interruptUntil = a.turn, job, c.Now().Add(time.Second)
			a.notice, a.noticeUntil = interruptHint, time.Now().Add(time.Second)
		}
		return
	}
	if c.Shortcut(ui.Super, ui.KeyB) {
		a.hidden = !a.hidden
	}
	if c.Shortcut(ui.Super, ui.KeyK) {
		a.preferences = false
		a.files = false
		a.hidden = false
		a.searching = true
	}
	if c.Shortcut(ui.Super|ui.Shift, ui.KeyB) {
		a.togglePanel()
	}
	if a.tabsLocked() {
		return
	}
	if c.Shortcut(ui.Super, ui.KeyT) || c.Shortcut(ui.Super, ui.KeyN) {
		a.newTab()
	}
	if c.Shortcut(ui.Super, ui.KeyW) {
		a.closeChatTab(a.current)
	}
	if !a.busy && c.Shortcut(ui.Super, ui.KeyR) && a.h != nil && a.tabs[a.current].kind == "" {
		a.refresh()
	}
}

func fadingTitle(c *ui.Context, title string, color ui.Color) {
	t := ui.Text(c, title).Grow(1).MinWidth(0).FontSize(12.5).FontWeight(550).TextColor(color).MaxLines(1).Ellipsis("\u200b")
	if t.Truncated() {
		t.MaskLinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{Color: ink, At: 0.84}, {Color: clear, At: 1}}})
	}
}

// Match the macOS inset while keeping a larger hit area around each light.
func trafficLights(w *mygo.Window) func(*ui.Context) {
	mark := func(path string) *ui.SVG {
		return ui.MustParseSVG([]byte(`<svg viewBox="0 0 10 10" width="10" height="10"><path fill="currentColor" d="` + path + `"/></svg>`))
	}
	lights := []struct {
		label string
		color ui.Color
		icon  *ui.SVG
		click func()
	}{
		{"Close window", ui.Hex("#ff5f57"), mark("M2 3L3 2L5 4L7 2L8 3L6 5L8 7L7 8L5 6L3 8L2 7L4 5Z"), w.Close},
		{"Minimize window", ui.Hex("#febc2e"), mark("M1 4.25H9V5.75H1Z"), w.Minimize},
		{"Maximize or restore window", ui.Hex("#28c840"), mark("M1.5 1.5H7L1.5 7ZM8.5 8.5H3L8.5 3Z"), w.ToggleMaximize},
	}
	return func(c *ui.Context) {
		group := ui.Row(c.Key("lights")).Absolute().Left(8).Top(8)
		reveal := group.Hovered() || group.FocusWithin()
		group.Children(func() {
			for i, light := range lights {
				b := ui.ButtonBase(c.Key(light.label)).Size(22, 24).Center().Label(light.label)
				if i == 2 {
					b.MaximizeButton()
				}
				color := light.color
				if !c.WindowActive() && !reveal {
					color = muted.Alpha(.5)
				}
				if b.Pressed() {
					b.Opacity(.7)
				}
				b.Children(func() {
					ui.Row(c).Size(14, 14).Radius(7).Center().Background(color).Border(1, ui.RGBA(0, 0, 0, .1)).Children(func() {
						if reveal {
							ui.Icon(c, light.icon).Size(10, 10).TextColor(ui.RGBA(0, 0, 0, .68))
						}
					})
				})
				if b.Clicked() {
					light.click()
				}
			}
		})
	}
}

func (a *app) bar(c *ui.Context) {
	ui.Row(c).FillWidth().Height(40).Padding(0, 10, 0, 87).AlignItems(ui.Center).DragWindow().Children(func() {
		if a.windowControls != nil {
			a.windowControls(c)
		}
		a.component(c, "toolbar", props{"tabCount": len(a.tabs), "expanded": a.more}, parts{
			"sidebar": func(widget) {
				if iconAction(c, "sidebar", "Toggle sidebar  ⌘B", false, 26, 16) {
					a.hidden = !a.hidden
				}
				ui.Row(c).Width(6)
			},
			"navigation": func(widget) {
				if iconAction(c, "arrow-left", "Back", a.tabsLocked() || a.cursor == 0, 26, 20) {
					a.navigate(-1)
				}
				if iconAction(c, "arrow-right", "Forward", a.tabsLocked() || a.cursor+1 >= len(a.trail), 26, 20) {
					a.navigate(1)
				}
				ui.Row(c).Width(6)
			},
			"menu": func(widget) {
				if iconAction(c, "more-horizontal", "Session actions", false, 26, 16) {
					a.more = !a.more
				}
			},
			"tabs":       func(widget) { a.tabStrip(c) },
			"extensions": func(widget) { a.panel(c, "header") },
			"actions":    func(widget) { a.sessionActions(c) },
			"providers":  func(widget) { a.providerButton(c) },
			"files": func(widget) {
				if action(c, "right", "Toggle panel  ⇧⌘B", false) {
					a.togglePanel()
				}
			},
		})
	})
}

type draggedTab int

func (a *app) tabStrip(c *ui.Context) {
	var change func()
	locked := a.tabsLocked()
	focusIndex := -1
	var targets []ui.Element
	indices := a.visibleChats()
	strip := ui.ScrollHorizontal(c.Key("chat-tabs")).MarginLeft(7).Height(32).Grow(1).MinWidth(0).Gap(2).Scrollbars(false).AlignItems(ui.Center)
	if key, ok := ui.Drop[draggedPane](strip); ok && !locked {
		if i := a.chatIndex(int(key)); i >= 0 {
			change = func() { a.detachChat(i); a.activate(i) }
		}
	}
	strip.Children(func() {
		for pos, i := range indices {
			t := a.tabs[i]
			tab := ui.Row(c.Key(t.key)).Height(28).Shrink(0).Gap(6).PaddingX(4).Radius(8).AlignItems(ui.Center)
			targets = append(targets, tab)
			active := i == a.current && a.loading == nil
			running := a.running(i)
			tab.Focusable().Cursor(ui.CursorPointer)
			if !locked {
				tab.Drag(draggedTab(t.key))
				if t.kind == "" {
					if pane, ok := ui.DragOver[draggedPane](tab); ok && int(pane) != t.key {
						tab.Border(1, c.Theme().Accent)
					}
					if pane, ok := ui.Drop[draggedPane](tab); ok {
						change = func() { a.splitChat(t.key, "right", "", int(pane)) }
					}
					if id, ok := ui.DragOver[draggedSession](tab); ok && string(id) != t.id {
						tab.Border(1, c.Theme().Accent)
					}
					if id, ok := ui.Drop[draggedSession](tab); ok {
						change = func() { a.splitChat(t.key, "right", string(id), -1) }
					}
				}
				if key, ok := ui.DragOver[draggedTab](tab); ok && int(key) != t.key {
					tab.Border(1, ink.Alpha(.45))
				}
				if key, ok := ui.Drop[draggedTab](tab); ok {
					for from, src := range a.tabs {
						if src.key == int(key) {
							change = func() { a.moveChatTab(from, i); a.reveal = true }
							break
						}
					}
				}
				if button, down := tab.PressedButton(); down && button == 2 {
					change = func() { a.closeChatTab(i) }
				}
				if tab.Focused() {
					switch {
					case tab.Shortcut(0, ui.KeyLeft):
						focusIndex = (pos + len(indices) - 1) % len(indices)
					case tab.Shortcut(0, ui.KeyRight):
						focusIndex = (pos + 1) % len(indices)
					case tab.Shortcut(0, ui.KeyHome):
						focusIndex = 0
					case tab.Shortcut(0, ui.KeyEnd):
						focusIndex = len(indices) - 1
					}
				}
			}
			if !a.reducedMotion {
				tab.Transition(ui.ElementTransition{Colors: true, Duration: 120 * time.Millisecond})
			}
			tabStyle(tab, active, a.opts.Light)
			if active && a.reveal {
				tab.ScrollIntoView()
				a.reveal = false
			}
			tab.Children(func() {
				title := a.title(t.id)
				if t.id == "" && t.key > 0 {
					title = fmt.Sprintf("New chat %d", t.key+1)
				}
				icon := "widget"
				if t.kind != "" {
					title = t.kind
					for _, spec := range a.lua.Tabs {
						if spec.Kind == t.kind {
							title, icon = spec.Title, spec.Icon
						}
					}
				}
				width, _ := c.MeasureText(0, ui.Span{Text: title, Size: 12.5, Weight: 550})
				extra := float32(0)
				if t.group != nil {
					extra = 10
				}
				tab.Width(60 + extra + min(160, width+4)).Tooltip(title + "\n" + t.dir).Label(title)
				data := props{"key": t.key, "kind": t.kind, "ref": t.ref, "data": t.data, "title": title, "id": t.id, "active": active, "cwd": t.dir}
				tab.ContextMenu(func(m *ui.Menu) {
					if t.group != nil && m.Item("Move chat to new tab").Disabled(locked).Chosen() {
						change = func() { a.detachChat(i); a.activate(i) }
					}
					if m.Item("Close tab").Icon(menuIcon("close")).Disabled(locked || running).Chosen() {
						change = func() { a.closeChatTab(i) }
					}
					if m.Item("Close other tabs").Disabled(locked || len(indices) == 1).Chosen() {
						change = func() { a.closeAround(i, true, true) }
					}
					if m.Item("Close tabs to the left").Disabled(locked || pos == 0).Chosen() {
						change = func() { a.closeAround(i, true, false) }
					}
					if m.Item("Close tabs to the right").Disabled(locked || pos == len(indices)-1).Chosen() {
						change = func() { a.closeAround(i, false, true) }
					}
					a.pluginMenu(c, m, "tab", data)
				})
				selectTab := ui.Row(c.Key("select")).Grow(1).MinWidth(0).Height(28).AlignItems(ui.Center).Gap(6)
				selectTab.Children(func() {
					a.surface(c, "tabRow", data, func() {
						if t.kind != "" {
							glyph(c, icon)
						} else {
							a.tabBadge(c, t)
						}
						color := muted
						if active || tab.Hovered() {
							color = ink
						}
						fadingTitle(c, title, color)
					})
				})
				if tab.Clicked() && !locked {
					a.page = ""
					a.preferences = false
					a.activate(i)
				}
				ui.Row(c).Size(20, 20).Center().Children(func() {
					if running {
						if !active && len(t.permissions) > 0 {
							glyph(c, "side-chat").Size(14, 14).TextColor(ink).Tooltip("Waiting for approval")
						} else {
							ui.Spinner(c).Size(12, 12).Label("Working")
						}
					} else if tab.Hovered() {
						if iconAction(c, "close", "Close tab", locked, 20, 12) {
							change = func() { a.closeChatTab(i) }
						}
					}
				})
			})
		}
		if pending := a.loading; pending != nil {
			ui.Row(c.Key("loading")).Height(28).MaxWidth(220).Gap(7).PaddingX(8).Radius(8).Background(glass).AlignItems(ui.Center).ScrollIntoView().Children(func() {
				ui.Spinner(c).Size(12, 12).Label("Loading session")
				ui.Text(c, a.title(pending.id)).FontSize(12).TextColor(ink).MaxLines(1).Ellipsis("…").MinWidth(0)
			})
		}
		if action(c, "plus", "New tab  ⌘T", locked) {
			a.newTab()
		}
		ui.Row(c).Grow(1).FillHeight().DragWindow()
	})
	ui.Row(c).Width(24).FillHeight().DragWindow()
	if change != nil {
		change()
	} else if focusIndex >= 0 {
		targets[focusIndex].Focus().ScrollIntoView()
		a.page, a.preferences = "", false
		a.activate(indices[focusIndex])
	}
}

func (a *app) sessionActions(c *ui.Context) {
	if a.more && a.sid != "" {
		if parent := a.parents[a.sid]; parent != "" && a.caps.Load && action(c, "prev", "Parent session", a.tabsLocked()) {
			a.open(parent)
		}
		if a.caps.Fork && action(c, "branch", "Fork session", a.busy) {
			a.fork(nil, 0)
		}
		if a.editor != nil && a.caps.Load && action(c, "new", "Edit prompt…", a.busy) {
			a.chooseTurn()
		}
	}
	if a.more && action(c, "command", "Plugin commands  ⇧⌘P", false) {
		a.openPalette("")
	}
	if a.more && action(c, "refresh", "Refresh  ⌘R", a.h == nil || a.busy || a.tabs[a.current].kind != "") {
		a.refresh()
	}
}

func (a *app) filePane(c *ui.Context) {
	pane := ui.Column(c).Fill().Background(frost).Border(1, edge).Radius(12).Padding(10).Gap(5)
	a.listenFiles(pane, a.folder, func(bool) { a.refreshFolder() })
	pane.Children(func() {
		a.component(c, "files", props{"folder": a.folder}, parts{
			"extensions": func(widget) { a.panel(c, "files") },
			"header": func(widget) {
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "Files").Bold().TextColor(ink).Grow(1)
					if action(c, "refresh", "Refresh files", false) {
						a.browse(a.folder)
					}
					if action(c, "close", "Hide files", false) {
						a.files = false
					}
				})
			},
			"folder": func(widget) {
				if nav(c, "folder", filepath.Base(a.folder), true) && a.folder != a.cwd {
					a.browse(filepath.Dir(a.folder))
				}
			},
			"entries": func(widget) {
				ui.Scroll(c.Key(a.folder)).FillWidth().Grow(1).Children(func() {
					for _, e := range a.entries {
						if strings.HasPrefix(e.Name(), ".") {
							continue
						}
						path := filepath.Join(a.folder, e.Name())
						data := props{"path": path, "directory": e.IsDir(), "name": e.Name()}
						open := false
						row := ui.Column(c.Key(path)).FillWidth()
						if !e.IsDir() {
							row.Drag(draggedFile(path))
						}
						row.ContextMenu(func(m *ui.Menu) { a.pluginMenu(c, m, "file", data) })
						row.Children(func() {
							a.surface(c, "fileRow", data, func() {
								if e.IsDir() {
									open = nav(c, "folder", e.Name(), false)
								} else if nav(c, "file", e.Name(), false) {
									a.addPath(path)
								}
							})
						})
						if open {
							a.browse(path)
							break
						}
					}
				})
			},
		})
	})
}
