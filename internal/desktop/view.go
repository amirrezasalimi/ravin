package desktop

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"golang.org/x/text/unicode/bidi"

	"ravin/internal/acp"
)

var ink = ui.RGB(239, 239, 241)
var muted = ui.RGB(151, 152, 157)
var glass = ui.RGB(47, 48, 51)

func textDirection(text string) ui.Direction {
	dir, _ := strongDirection(text)
	return dir
}

func strongDirection(text string) (ui.Direction, bool) {
	for _, r := range text {
		prop, _ := bidi.LookupRune(r)
		switch prop.Class() {
		case bidi.R, bidi.AL:
			return ui.RightToLeft, true
		case bidi.L:
			return ui.LeftToRight, true
		}
	}
	return ui.LeftToRight, false
}

var appear = ui.ElementTransition{Duration: 160 * time.Millisecond, Colors: true, Enter: &ui.Motion{Y: 5, Opacity: .15}}

func chip(c *ui.Context, label string) ui.Element {
	return ui.Button(c, label).FontSize(12).TextColor(ink).Background(glass).Border(0, glass).Radius(16).Height(30).PaddingX(13)
}

func (a *app) view(c *ui.Context) {
	defer func() {
		if change := a.splitChange; change != nil {
			a.splitChange = nil
			change()
		}
	}()
	a.initWorkspace()
	a.reloadWhenIdle()
	defer a.applyPanelZoom(c)
	a.preparePanels()
	set := a.panelSet()
	focused := func(p *panelStack) bool {
		return p.visible && p.active != nil && p.active.terminal != nil && p.active.terminal.screen.Focused(c)
	}
	a.terminalFocused = focused(&set.left) || focused(&set.right)
	width, height := c.Size()
	a.windowHeight, a.focused = height, c.WindowActive()
	defer a.checkLatest(c)
	a.reducedMotion = c.Preferences().ReduceMotion
	defer a.pluginTick(c)
	a.windowWidth = width
	p, err := a.frame(a.lua, width)
	if err != nil {
		a.scriptError = err.Error()
	}
	a.presentation = p
	a.followSessionLink()
	a.applyTheme(c)
	a.shortcuts(c)
	a.pluginShortcuts(c)
	defer a.trackLayout(c)
	if !a.opts.Sky {
		a.sky = nil
	}
	ui.Column(c).Fill().Background(windowBG).Children(func() {
		a.surface(c, "wallpaper", nil, func() {
			if a.opts.Sky {
				a.drawSky(c)
			}
		})
		a.bar(c)
		if a.terminalConfirm != nil {
			a.terminalDialog(c)
		} else {
			a.sessionDialog(c)
		}
		a.updateDialog(c)
		if a.account != nil {
			a.accountView(c)
		}
		if a.palette {
			a.surface(c, "commandPalette", nil, func() { a.commandPalette(c) })
		}
		if a.report != nil {
			a.reportPanel(c)
		}
		if left := time.Until(a.noticeUntil); left > 0 && a.notice != "" {
			c.After(left)
			a.surface(c, "notification", props{"text": a.notice}, func() {
				ui.Row(c.Key("notice")).Absolute().Bottom(18).Right(18).MaxWidth(min(width-36, 380)).ZIndex(210).Background(popoverBG).Radius(10).Border(1, edge).Padding(8, 12).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, a.notice).FontSize(13).TextColor(ink).MinWidth(0)
					if action(c.Key("dismiss"), "close", "Dismiss notification", false) {
						a.notice = ""
					}
				})
			})
		}
		img := a.pictures[a.lightbox]
		if a.previewImage != nil {
			img = a.previewImage
		}
		if img != nil {
			open := true
			ui.DialogBase(c.Key("lightbox"), &open, func(backdrop, panel ui.Element) {
				backdrop.Background(ui.RGBA(0, 0, 0, .66))
				panel.Background(canvas).Radius(14).Padding(12)
				ui.Image(c, img).Size(width*.84, height*.78).Fit(ui.Contain)
				close := ui.Row(c.Key("dismiss")).Absolute().Top(8).Right(8).Size(26, 26).Radius(13).Center().Background(card.Alpha(.94)).Cursor(ui.CursorPointer).Focusable().Label("Close preview")
				if close.Hovered() {
					close.Background(popoverBG)
				}
				close.Children(func() { glyph(c, "close").Size(14, 14).TextColor(ink) })
				if close.Clicked() {
					open = false
				}
			})
			if !open {
				a.lightbox = ""
				if a.previewFile != nil {
					a.tabs[a.current].restoreCaret = true
					a.focusPrompt = true
				}
				a.previewImage, a.previewFile = nil, nil
			}
		}
		ui.Row(c).FillWidth().Grow(1).MinHeight(0).Padding(0, 5, 5).Children(func() {
			side := min(288, max(210, width*.20))
			if a.lua.Sidebar > 0 {
				side = a.lua.Sidebar
			}
			if !a.sideDragged {
				a.sideWidth = side
			}
			if a.fileWidth == 0 {
				a.fileWidth = a.lua.Files
			}
			center := func() {
				if g := a.tabs[a.current].group; g != nil && !a.preferences && a.page == "" && a.loading == nil {
					a.splitView(c, g.root)
					return
				}
				panel := ui.Column(c.Key("center")).Fill().MinWidth(0).Padding(8, 16, 7).AlignItems(ui.Center).Background(canvas).Radius(12).Border(1, edge).Clip().Transition(ui.ElementTransition{Colors: true, Duration: 160 * time.Millisecond})
				chat := !a.preferences && a.page == "" && a.loading == nil && a.tabs[a.current].kind == ""
				if chat {
					a.chatDrop(c, panel, a.tabs[a.current].key, "")
				}
				a.panelDrop(c, panel, "")
				content := func() {
					if len(a.permissions) > 0 {
						a.content(c)
					} else if a.preferences {
						a.surface(c, "preferences", nil, func() { a.settingsView(c) })
					} else if a.page != "" {
						a.surface(c, "pageScreen", nil, func() { a.workspacePage(c) })
					} else if t := a.tabs[a.current]; t.kind != "" && a.loading == nil {
						a.component(c, "pluginTab", props{"kind": t.kind, "ref": t.ref, "data": t.data}, nil)
					} else {
						screen := "conversation"
						if a.sid == "" && a.loading == nil {
							screen = "home"
						}
						a.surface(c, screen, nil, func() { a.content(c) })
					}
				}
				panel.Children(func() {
					if chat {
						level := &a.tabs[a.current].zoom
						a.zoom.target(panel, level)
						zoomContent(c, *level, content)
						a.chatHandle(c, panel, a.current)
					} else {
						content()
					}
				})
			}
			center, minCenter := a.docked(c, center, width-10)
			right := center
			minRight := minCenter
			if a.files && !a.preferences && width >= minCenter+204 {
				minRight += 194
				right = func() {
					if ui.Split(c.Key("files"), &a.fileWidth, center, func() { a.surface(c, "fileScreen", nil, func() { a.filePane(c) }) }).SplitSecond().SplitReset(a.lua.Files).SplitGap(4).SplitLimits(ui.SplitLimits{FirstMin: minCenter, SecondMin: 190, SecondMax: 450}).Fill().Changed() {
						a.opts.FileWidth = a.fileWidth
					}
				}
			}
			if a.preferences || !a.hidden && width >= minRight+219 {
				if ui.Split(c.Key("sidebar"), &a.sideWidth, func() { a.surface(c, "sidebarScreen", nil, func() { a.sidebar(c) }) }, right).SplitReset(side).SplitGap(4).SplitLimits(ui.SplitLimits{FirstMin: 205, FirstMax: 420, SecondMin: minRight}).Fill().Changed() {
					a.sideDragged = true
					a.opts.SideWidth = a.sideWidth
				}
			} else {
				right()
			}
		})
	})
}

func (a *app) content(c *ui.Context) {
	t := a.lua
	p := a.tabs[a.current].pages
	if p != nil && a.loading == nil && !a.passiveChat {
		a.prepareHistory(p)
	}
	ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Gap(6).Children(func() {
		if a.loading == nil {
			a.panel(c, "chat")
		}
		if pending := a.loading; pending != nil {
			if len(pending.messages) > 0 {
				a.transcript(c.Key("recent:"+pending.id), pending, pending.messages)
			} else {
				ui.Column(c).Grow(1).Center().Children(func() { ui.Spinner(c).Size(18, 18).Label("Loading messages") })
			}
		} else if a.turns != nil {
			ui.Scroll(c.Key("turns")).Grow(1).MinHeight(0).FillWidth().AlignItems(ui.Center).Padding(32, 0, 24).Children(func() {
				ui.Column(c).FillWidth().MaxWidth(t.Width + 26).Gap(t.MessageGap).Children(func() {
					ui.Text(c, "Choose a prompt to edit").Bold().TextColor(ink)
					for i, t := range a.turns {
						tab := &a.tabs[a.current]
						if edit := tab.editing; edit != nil && edit.chooser && edit.message.MessageID == t.ID {
							a.editMessage(c.Key(t.ID), tab)
							continue
						}
						ui.Text(c, t.Text).FillWidth().TextColor(ink)
						if chip(c.Key(t.ID), fmt.Sprintf("Edit prompt %d", i+1)).Disabled(a.busy).Clicked() {
							tab.editing = &inlineEdit{chooser: true, focus: true, text: t.Text, message: acp.Event{MessageID: t.ID, Role: "You", Text: t.Text}}
						}
					}
				})
			})
		} else if len(a.messages) > 0 || p != nil && (p.older != "" || len(p.ahead) > 0) {
			tab := &a.tabs[a.current]
			a.transcript(c.Key(fmt.Sprint(a.key, ":", tab.key, ":", a.sid)), tab, a.messages)
			if tab.compact != nil && (len(a.messages) == 0 || a.messages[len(a.messages)-1].Compaction != "running") {
				ui.Text(c, "Waiting for compaction…").FontSize(12).TextColor(muted)
			}
		} else if p != nil && !p.loaded {
			ui.Column(c).Grow(1).Center().Children(func() {
				if p.fetching {
					ui.Spinner(c).Size(18, 18).Label("Loading messages")
				} else if p.failure != "" {
					ui.Text(c, "Couldn’t load messages").TextColor(muted)
					ui.Text(c, p.failure).MaxWidth(t.Width).MaxLines(4).Selectable().TextColor(danger)
					ui.Row(c).Gap(6).Children(func() {
						if chip(c, "Retry").Disabled(a.busy).Clicked() {
							a.fetchHistory(p)
						}
						if chip(c, "Full reload").Disabled(a.busy).Clicked() {
							a.refresh()
						}
					})
				}
			})
		}
		// Showing “Jump to latest” must not remount the auto-focused composer.
		ui.Column(c.Key("conversation-dock")).FillWidth().MaxWidth(t.Width + 26).Gap(6).Children(func() {
			if len(a.permissions) > 0 {
				p := a.permissions[0]
				if p.Form != nil {
					a.questionPanel(c.Key(fmt.Sprintf("question:%p", p.Form)), p.Form)
					return
				}
				a.approval(c, p)
				return
			}
			problem := a.problem
			if problem == "" && p != nil {
				problem = p.resumeError
			}
			if problem == "" && a.disconnected() {
				problem = "ACP agent disconnected"
			}
			for i, msg := range []string{problem, a.scriptError} {
				if msg != "" {
					ui.Row(c.Key(fmt.Sprintf("error:%d", i))).FillWidth().AlignItems(ui.Center).Gap(6).Background(glass).Radius(10).Padding(9).Children(func() {
						ui.Text(c, msg).Grow(1).MinWidth(0).MaxLines(4).Ellipsis("…").Tooltip(msg).Selectable().TextColor(danger)
						if i == 0 && (a.h == nil || a.disconnected()) {
							if chip(c, "Reconnect").Disabled(a.busy || a.resuming != nil || a.loading != nil).Clicked() {
								a.reconnect()
							}
						} else if i == 1 || a.problem != "" {
							if action(c, "close", "Dismiss error", false) {
								if i == 0 {
									a.problem = ""
								} else {
									a.scriptError = ""
								}
							}
						}
					})
				}
			}
			if pending := a.loading; pending != nil {
				ui.Column(c).MarginX(12).Gap(3).Children(func() {
					ui.Row(c).FillWidth().Radius(25).Background(windowBG.Alpha(.45)).Border(1, edge).Padding(8, 16).Children(func() {
						input := ui.TextArea(c.Key("draft:"+pending.id), &pending.draft).AutoFocus().Label("Prompt").Placeholder(a.lua.Placeholder).PlaceholderColor(muted).FillWidth().MinHeight(30).Lines(1, 6).Padding(6, 0).FontSize(14).TextColor(ink).Background(clear).Border(0, clear).FocusRing(false)
						contentText(input, pending.draft)
					})
					ui.Text(c, "Loading full history… You can draft a reply.").Height(28).Padding(6, 8).FontSize(12).TextColor(muted)
				})
				return
			}
			a.component(c, "dock", nil, parts{
				"above":    func(widget) { a.panel(c, "above") },
				"composer": func(widget) { a.composer(c) },
				"below":    func(widget) { a.panel(c, "below") },
			})
		})
	})
}
