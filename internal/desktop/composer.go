package desktop

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"ravin/internal/acp"
)

type draftChip struct {
	Path  string `json:"path"`
	First int    `json:"first,omitempty"`
	Last  int    `json:"last,omitempty"`
	Note  string `json:"note,omitempty"`
}

func (t *chatTab) addChip(chip draftChip) error {
	if strings.TrimSpace(chip.Path) == "" || strings.ContainsAny(chip.Path, "\r\n") || chip.First < 0 || chip.Last < chip.First || chip.First == 0 && (chip.Note != "" || chip.Last != 0) {
		return fmt.Errorf("invalid draft context")
	}
	if !slices.Contains(t.chips, chip) {
		t.chips = append(t.chips, chip)
		if t.pages != nil {
			t.pages.queued = ""
		}
	}
	return nil
}

func (t *chatTab) withContext(text string) string {
	for _, chip := range t.chips {
		if chip.First > 0 {
			text += fmt.Sprintf("\nReview @%s:%d-%d\n%s\n", chip.Path, chip.First, chip.Last, chip.Note)
		} else {
			text += " @" + chip.Path + " "
		}
	}
	return text
}

func (a *app) composer(c *ui.Context) {
	ui.Column(c).MarginX(12).Gap(8).Children(func() {
		tab := &a.tabs[a.current]
		if a.presentation.Queue.Count > 0 {
			a.component(c, "messageQueue", nil, nil)
		}
		a.attachmentChips(c, tab)
		if len(tab.chips) > 0 {
			a.surface(c, "composerContext", props{"chips": tab.chips}, func() {
				ui.Row(c.Key("chips")).FillWidth().Wrap().Gap(4).Children(func() {
					for i, item := range tab.chips {
						title := filepath.Base(item.Path)
						if item.First > 0 {
							title += fmt.Sprintf(":%d–%d", item.First, item.Last)
						}
						if chip(c.Key(i), title+"  ×").Tooltip(item.Path + "\n" + item.Note).Label("Remove " + title).Clicked() {
							tab.chips = slices.Delete(tab.chips, i, i+1)
							if tab.pages != nil {
								tab.pages.queued = ""
							}
							break
						}
					}
				})
			})
		}
		anchor := ui.Row(c).FillWidth().MinHeight(49).Radius(25).Background(windowBG.Alpha(.45)).Border(1, edge).Padding(8, 9).Gap(8).AlignItems(ui.Center)
		var input ui.Element
		tab.files.addPaths(anchor.DroppedFiles())
		if !a.passiveChat {
			if _, over := ui.DragOver[draggedFile](anchor); over {
				anchor.Border(1, c.Theme().Accent)
			}
			if file, ok := ui.Drop[draggedFile](anchor); ok {
				tab.files.addPaths([]string{string(file)})
			}
			if panel, ok := ui.Drop[draggedPanel](anchor); ok && panel.tab.Kind == "files" {
				if d := panel.tab.view; d != nil && d.info != nil && d.info.Mode().IsRegular() {
					tab.files.addPaths([]string{panel.tab.Key})
				}
			}
		}
		var menu *commandMenu
		anchor.Children(func() {
			a.component(c, "composer", nil, parts{
				"add": func(widget) {
					add := ui.Row(c.Key("add")).Size(28, 28).Center().Radius(14).Background(wash).Cursor(ui.CursorPointer).Focusable().Label("Add context").Tooltip("Add context or run a command")
					if add.Hovered() {
						add.Background(ink.Alpha(.14))
					}
					add.Children(func() { glyph(c, "plus").Size(18, 18) })
					if add.Clicked() {
						a.addOpen = !a.addOpen
					}
					popover(c, add, &a.addOpen, func() {
						ui.Column(c).Width(210).Children(func() {
							if nav(c, "clip", "Attach files or images", false) {
								a.addOpen = false
								a.chooseAttachments()
							}
							if nav(c, "folder", "Insert project file path", false) {
								a.browse(a.cwd)
								a.addOpen = false
							}
							for _, name := range a.lua.Commands {
								if nav(c, "grid", name, false) {
									a.runExtension(c, props{"command": name})
									a.addOpen = false
								}
							}
						})
					})
				},
				"prompt": func(widget) {
					draft := &a.draft
					if a.passiveChat {
						draft = &tab.draft
					}
					input = ui.TextArea(c.Key(a.tabs[a.current].key), draft).Label("Prompt").Placeholder(a.lua.Placeholder).PlaceholderColor(faint).Grow(1).MinWidth(0).MinHeight(30).Lines(1, 6).Padding(6, 0).FontSize(14).FixedLineHeight(19).TextColor(ink).Background(clear).Border(0, clear).FocusRing(false).ReadOnly(a.passiveChat)
					if !a.passiveChat && a.tabs[a.current].editing == nil {
						input.AutoFocus()
						if a.focusPrompt || tab.restoreCaret {
							input.Focus()
							a.focusPrompt = false
						}
					}
					if tab.restoreCaret {
						input.SetTextSelection(tab.selectionStart, tab.selectionEnd)
						tab.restoreCaret = false
					}
					a.attachmentInput(input, tab)
					if a.previewFile == nil {
						tab.selectionStart, tab.selectionEnd = input.TextSelection()
					}
					menu = ui.Local(input, "commands", func() commandMenu { return commandMenu{} })
					input.AutoComplete(ui.AutoCompleteList).OnTextKey(func(k ui.TextKey) bool {
						if k.Key == ui.KeyEnter && k.Mods == ui.Super && a.presentation.Queue.Count > 0 && !a.presentation.Queue.Editing && (!a.opts.CmdEnter || strings.TrimSpace(k.Text()) == "" && len(tab.files.active) == 0) {
							a.queueDo("steer")
							return true
						}
						if menu.handle(a, k) {
							return true
						}
						mods := ui.Modifiers(0)
						if a.opts.CmdEnter {
							mods = ui.Super
						}
						if k.Key != ui.KeyEnter || k.Mods != mods {
							return false
						}
						a.draft = k.Text()
						a.send()
						k.SetText(a.draft)
						return true
					})
					input.Direction(textDirection(a.draft))
					if contentFont(a.draft) != "" {
						input.Font("Ravin Vazir UI, system-ui")
					}
					if input.Changed() && commandQuery(a.draft) && a.sid == "" && a.h != nil && !a.busy && a.harnessCommand(a.draft) == nil {
						a.startSession(false)
					}
				},
				"voice": func(widget) {
					if iconAction(c, "microphone", "Use macOS Dictation from the Edit menu", false, 28, 18) {
						a.preferences = true
						a.section = "Voice"
					}
				},
				"send": func(widget) {
					label := "Send message"
					editing := a.presentation.Queue.Editing
					queueing := a.running(a.current) && a.queueMode() != "Off" && a.hasPrompt()
					stop := a.asking && !queueing && !editing
					if editing {
						label = "Save to queue"
					} else if queueing {
						label = a.queueMode() + " message"
					} else if stop {
						label = "Stop response"
					}
					if a.asking && !stop && iconAction(c, "stop", "Stop response", false, 24, 14) {
						a.stop()
					}
					sendable := (!a.busy || editing || queueing) && a.h != nil && !a.disconnected() && a.hasPrompt() && a.turns == nil
					disabled := !sendable && !stop
					send := ui.Row(c.Key("send")).Size(28, 28).Center().Radius(14).Focusable().Label(label).Tooltip(label).Disabled(disabled).DimDisabled(false)
					bg, fg, hover, pressed := ink, frost.Alpha(1), ink.Alpha(.88), ink.Alpha(.78)
					if a.activeTheme() == "Zeron" {
						bg, fg = ui.Hex("#ececee"), ui.Hex("#0b0b0c")
						hover, pressed = ui.Hex("#ffffff"), ui.Hex("#d2d2d7")
						if a.opts.Light {
							bg, fg = ui.Hex("#1b1b1d"), ui.Hex("#ffffff")
							hover, pressed = ui.Hex("#2d2d31"), ui.Hex("#000000")
						}
					}
					if disabled {
						// Fade the disc once, keeping the arrow legible over it.
						bg = bg.Alpha(.4)
					} else {
						send.Cursor(ui.CursorPointer)
						if send.Pressed() {
							bg = pressed
						} else if send.Hovered() {
							bg = hover
						}
					}
					send.Background(bg).Children(func() {
						if stop {
							ui.Row(c).Size(10, 10).Background(fg).Radius(3)
							return
						}
						glyph(c, "arrow-up").Size(14, 14).TextColor(fg)
					})
					if send.Clicked() {
						if stop {
							a.stop()
						} else if sendable {
							a.send()
						}
					}
				},
			})
		})
		if menu != nil {
			a.surface(c, "slashMenu", nil, func() { a.commandList(c, anchor, input, menu) })
		}
		ui.Row(c).FillWidth().Height(24).PaddingX(10).AlignItems(ui.Center).Children(func() {
			w, _ := c.Size()
			wide := w > 870 && !a.files
			a.component(c, "status", props{"wide": wide}, parts{
				"permissions": func(widget) {
					access := a.presentation.Permission
					if access == "" {
						access = "Permissions"
					}
					permissions := ui.Row(c.Key("permissions")).Height(24).PaddingX(6).Gap(6).Radius(8).AlignItems(ui.Center).Tooltip("Permissions are controlled by " + a.name)
					permissions.Children(func() {
						glyph(c, "lock").Size(12, 12).TextColor(faint)
						if wide {
							ui.Text(c, access).FontSize(12).FontWeight(500).TextColor(faint).MaxWidth(112).MaxLines(1)
						}
					})
				},
				"project": func(widget) {
					project := filepath.Base(a.cwd)
					work := ui.Row(c.Key("work")).Height(24).PaddingX(6).Gap(6).AlignItems(ui.Center).MinWidth(0).Shrink(1).Clip().Radius(8).Focusable().Label("Work in").Tooltip(a.device + " › " + project + " › " + a.ref).Cursor(ui.CursorPointer)
					tone := faint
					if work.Hovered() || a.workOpen {
						work.Background(wash)
						tone = muted
					}
					work.Children(func() {
						glyph(c, "folder").Size(12, 12).TextColor(tone)
						if wide {
							ui.Text(c, a.device).FontSize(12).FontWeight(500).TextColor(tone).MaxLines(1).MinWidth(0).Shrink(1)
							glyph(c, "alt-arrow-right").Size(10, 10).TextColor(tone.Alpha(.72))
						}
						ui.Text(c, project).FontSize(12).FontWeight(500).TextColor(tone).MaxLines(1).MinWidth(0).Shrink(1)
						if wide {
							glyph(c, "alt-arrow-right").Size(10, 10).TextColor(tone.Alpha(.72))
							ui.Text(c, a.ref).FontSize(12).FontWeight(500).TextColor(tone).MaxLines(1).MinWidth(0).Shrink(1)
						}
					})
					if work.Clicked() {
						a.workOpen = !a.workOpen
					}
					popover(c, work, &a.workOpen, func() {
						ui.Column(c).Width(255).Gap(2).Children(func() {
							ui.Text(c, "Work in").FontSize(11).TextColor(muted)
							if nav(c, "monitor", a.device, false) {
								a.preferences = true
								a.section = "Devices"
								a.workOpen = false
							}
							if nav(c, "folder", filepath.Base(a.cwd), false) {
								a.browse(a.cwd)
								a.workOpen = false
							}
							if nav(c, "branch", "Local checkout", false) {
								a.preferences = true
								a.section = "Projects"
								a.workOpen = false
							}
						})
					})
				},
				"picker": func(widget) {
					ui.Row(c).Width(192).Height(24).Justify(ui.End).Children(func() {
						a.surface(c, "pickerScreen", nil, func() { a.selectors(c) })
					})
				},
				"usage": func(widget) { a.contextRing(c) },
				"quota": func(widget) { a.quotaRing(c.Key("quota")) },
			})
		})
	})
}

func (a *app) startSession(picker bool) {
	a.createSession(a.defaults, func() {
		if picker {
			a.picker = "summary"
		}
	})
}

type commandMenu struct {
	draft              string
	matches            []acp.Command
	index, pluginCount int
	dismissed, reveal  bool
}

func (a *app) harnessCommand(text string) func() {
	spec := acp.Providers[a.key]
	switch {
	case text == "/reload" && spec.Reload != nil:
		return a.reloadHarness
	case text == "/compact" && spec.Compact != nil:
		return a.compactSession
	}
	return nil
}

func commandQuery(text string) bool {
	return strings.HasPrefix(text, "/") && !strings.ContainsAny(text, " \r\n\t")
}

func (m *commandMenu) runPlugin(a *app, c *ui.Context, i int) {
	m.dismissed = true
	a.draft = ""
	a.runExtension(c, props{"command": m.matches[i].Description})
}

func (m *commandMenu) handle(a *app, k ui.TextKey) bool {
	n := len(m.matches)
	if k.Mods != 0 || n == 0 || m.dismissed || k.Text() != m.draft {
		return false
	}
	switch k.Key {
	case ui.KeyEscape:
		m.dismissed = true
	case ui.KeyDown, ui.KeyUp:
		step := 1
		if k.Key == ui.KeyUp {
			step = n - 1
		}
		m.index = (m.index + step) % n
		m.reveal = true
	case ui.KeyTab, ui.KeyEnter:
		if k.Key == ui.KeyEnter && m.index < m.pluginCount {
			m.runPlugin(a, nil, m.index)
			k.SetText(a.draft)
			return true
		}
		name := "/" + m.matches[m.index].Name
		if run := a.harnessCommand(name); k.Key == ui.KeyEnter && run != nil {
			run()
			k.SetText(a.draft)
			return true
		}
		if k.Key == ui.KeyEnter && m.draft == name {
			return false
		}
		k.SetText(name + " ")
	default:
		return false
	}
	return true
}

func (a *app) commandList(c *ui.Context, anchor, input ui.Element, m *commandMenu) {
	if m.draft != a.draft {
		*m = commandMenu{draft: a.draft, matches: m.matches[:0]}
	}
	m.matches = m.matches[:0]
	if m.dismissed || a.busy || !commandQuery(a.draft) {
		return
	}
	query := strings.ToLower(a.draft[1:])
	for _, name := range a.lua.Commands {
		slug := ":" + strings.ReplaceAll(name, " ", "-")
		if strings.Contains(strings.ToLower(slug), query) {
			m.matches = append(m.matches, acp.Command{Name: slug, Description: name})
		}
	}
	m.pluginCount = len(m.matches)
	spec := acp.Providers[a.key]
	if spec.Reload != nil && strings.Contains("reload", query) {
		m.matches = append(m.matches, acp.Command{Name: "reload", Description: "Reload MCP, skills, models, agents, plugins and commands across all projects. Cancels pending permissions and forms."})
	}
	if spec.Compact != nil && strings.Contains("compact", query) {
		m.matches = append(m.matches, acp.Command{Name: "compact", Description: "Summarize this chat to free context"})
	}
	for _, cmd := range a.commands[a.sid] {
		if a.harnessCommand("/"+cmd.Name) != nil {
			continue
		}
		if strings.Contains(strings.ToLower(cmd.Name), query) {
			m.matches = append(m.matches, cmd)
		}
	}
	n := len(m.matches)
	if n == 0 {
		return
	}
	m.index = min(m.index, n-1)
	panel := ui.Scroll(c.Key("slash:"+query)).AttachTo(anchor, ui.AnchorTop, ui.AnchorBottom).MarginBottom(6).FillWidth().Height(float32(min(5, n)*30+10)).Padding(4).Background(popoverBG).Radius(12).Border(1, edge).KeepFocus()
	if panel.PressedOutside() || a.addOpen {
		m.dismissed = true
		panel.Hidden(true)
		return
	}
	panel.Children(func() {
		for i, cmd := range m.matches {
			label := "/" + cmd.Name
			if cmd.Input != nil {
				label += "  " + cmd.Input.Hint
			}
			row := ui.Row(c.Key(cmd.Name)).FillWidth().Height(30).Shrink(0).PaddingX(8).Gap(8).AlignItems(ui.Center).Radius(7).KeepFocus().Cursor(ui.CursorPointer).Label(label).Tooltip(cmd.Description)
			if i == m.index {
				row.Background(c.Theme().Accent.Alpha(.16))
				if m.reveal {
					row.ScrollIntoView()
					m.reveal = false
				}
			} else if row.Hovered() {
				row.Background(wash)
			}
			row.Children(func() {
				ui.Text(c, label).FontSize(13).TextColor(ink).Grow(1).MinWidth(0).MaxLines(1).Ellipsis("…")
				ui.Text(c, cmd.Description).FontSize(12).TextColor(muted).MaxWidthPercent(50).MaxLines(1).Ellipsis("…")
			})
			if row.Clicked() {
				if run := a.harnessCommand("/" + cmd.Name); run != nil {
					n := utf8.RuneCountInString(a.draft)
					run()
					if a.draft == "" {
						input.ReplaceText(0, n, "").Focus()
					}
					return
				}
				if i < m.pluginCount {
					input.ReplaceText(0, utf8.RuneCountInString(a.draft), "")
					m.runPlugin(a, c, i)
					return
				}
				m.dismissed = true
				input.ReplaceText(0, utf8.RuneCountInString(a.draft), "/"+cmd.Name+" ").Focus()
			}
		}
	})
}

func (a *app) stop() {
	turn := a.turn
	if !a.running(a.current) || turn.pending || turn.stopped {
		return
	}
	turn.pending, turn.stopped = true, true
	conn, id := a.connection, a.sid
	go func() {
		err := conn.h.Cancel(id)
		a.updateTurn(turn, func() {
			turn.pending = false
			if err != nil {
				a.problem = err.Error()
				turn.stopped = false
				a.queueDo("cancelFailed")
			}
			a.finishTurn()
		})
	}()
}
