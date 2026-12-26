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
	Inline  string `json:"inline,omitempty"`
	Icon    string `json:"icon,omitempty"`
	Who     string `json:"who,omitempty"`
	Mention string `json:"mention,omitempty"`
	Path    string `json:"path"`
	First   int    `json:"first,omitempty"`
	Last    int    `json:"last,omitempty"`
	Note    string `json:"note,omitempty"`
}

func (t *chatTab) addChip(chip draftChip) error {
	if chip.Inline != "" {
		if chip.Mention == "" || strings.ContainsAny(chip.Inline, "\n\r") {
			return fmt.Errorf("invalid inline reference")
		}
	} else if chip.Who != "" {
		if chip.Note == "" || chip.Path != "" || strings.ContainsAny(chip.Who, "\r\n") {
			return fmt.Errorf("invalid quote")
		}
	} else if strings.TrimSpace(chip.Path) == "" || strings.ContainsAny(chip.Path, "\r\n") || chip.First < 0 || chip.Last < chip.First || chip.First == 0 && (chip.Note != "" || chip.Last != 0) {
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
	var quotes []string
	var replacements []string
	for _, chip := range t.chips {
		if chip.Inline != "" {
			replacements = append(replacements, chip.Mention, chip.Inline)
		} else if chip.Mention != "" {
			replacements = append(replacements, chip.Mention, "> "+chip.Who+":\n> "+strings.ReplaceAll(chip.Note, "\n", "\n> "))
		} else if chip.Who != "" {
			quotes = append(quotes, "- "+chip.Who+": "+strings.ReplaceAll(chip.Note, "\n", "\n  "))
		} else if chip.First > 0 {
			text += fmt.Sprintf("\nReview @%s:%d-%d\n%s\n", chip.Path, chip.First, chip.Last, chip.Note)
		} else {
			text += " @" + chip.Path + " "
		}
	}
	if len(replacements) > 0 {
		text = strings.NewReplacer(replacements...).Replace(text)
	}
	if len(quotes) > 0 {
		text += "\n\nSelected from this conversation:\n" + strings.Join(quotes, "\n")
	}
	return text
}

func (a *app) composer(c *ui.Context) {
	ui.Column(c).MarginX(12).Gap(8).Children(func() {
		tab := &a.tabs[a.current]
		a.extensionPanel(c.Key("extension-panel"))
		if a.dialogOpen() {
			return
		}
		if a.presentation.Queue.Count > 0 {
			a.component(c, "messageQueue", nil, nil)
		}
		a.attachmentChips(c, tab)
		if !a.passiveChat {
			tab.chips = slices.DeleteFunc(tab.chips, func(ch draftChip) bool { return ch.Mention != "" && !strings.Contains(a.draft, ch.Mention) })
		}
		if slices.ContainsFunc(tab.chips, func(ch draftChip) bool { return ch.Mention == "" }) {
			a.surface(c, "composerContext", props{"chips": tab.chips}, func() {
				ui.Row(c.Key("chips")).FillWidth().Wrap().Gap(4).Children(func() {
					for i, item := range tab.chips {
						if item.Mention != "" {
							continue
						}
						title := filepath.Base(item.Path)
						if item.Who != "" {
							title = "❝  " + item.Who + " · " + quoteExcerpt(item.Note, 30)
						}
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
					add := ui.Row(c.Key("add")).Size(28, 28).Center().Radius(14).Background(wash).Cursor(ui.CursorPointer).Focusable().Label("Attach files").Tooltip("Attach files or images")
					if add.Hovered() {
						add.Background(ink.Alpha(.14))
					}
					add.Children(func() { glyph(c, "plus").Size(18, 18) })
					if add.Clicked() {
						a.chooseAttachments()
					}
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
					if !a.passiveChat {
						a.attachmentInput(input, tab)
					}
					highlightComposer(c, input, *draft)
					atoms := inlineTokens(c, anchor, input, tab, *draft)
					for _, ch := range tab.chips {
						if ch.Inline != "" {
							continue
						}
						if ch.Mention != "" {
							if idx := strings.Index(*draft, ch.Mention); idx >= 0 {
								start := utf8.RuneCountInString((*draft)[:idx])
								input.TextRanges(ui.TextRange{Start: start, End: start + utf8.RuneCountInString(ch.Mention), Color: c.Theme().Accent})
							}
						}
					}
					if a.previewFile == nil {
						tab.selectionStart, tab.selectionEnd = input.TextSelection()
					}
					menu = ui.Local(input, "commands", func() commandMenu { return commandMenu{} })
					input.AutoComplete(ui.AutoCompleteList).OnTextKey(func(k ui.TextKey) bool {
						if editInline(k, tab, atoms) {
							return true
						}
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
				"interactive": func(widget) {
					if acp.Providers[a.key].Extensions != nil && !a.passiveChat && iconAction(c.Key("interactive"), a.lua.Adapters[a.key].Icon, "Installed extensions and commands", false, 28, 17) {
						a.piDirectory.showLocal = true
						a.section = "Extensions"
						a.preferences = true
						a.scanExtensions()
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
					compacting := tab.compact != nil
					active := a.asking || compacting && acp.Providers[a.key].StopCompact != nil
					queueing := (compacting || a.running(a.current) && a.queueMode() != "Off") && a.hasPrompt()
					stop := active && !queueing && !editing
					stopLabel := "Stop response"
					if compacting {
						stopLabel = "Stop compaction"
					}
					if editing {
						label = "Save to queue"
					} else if queueing && compacting {
						label = "Queue message"
					} else if queueing {
						label = a.queueMode() + " message"
					} else if stop {
						label = stopLabel
					}
					if active && !stop && iconAction(c, "stop", stopLabel, false, 24, 14) {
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
		if menu != nil && !a.passiveChat {
			a.surface(c, "slashMenu", nil, func() { a.commandList(c, anchor, input, menu) })
		}
		ui.Row(c).FillWidth().Height(24).PaddingX(10).AlignItems(ui.Center).Children(func() {
			w, _ := c.Size()
			wide := w > 870 && !a.files
			a.component(c, "status", props{"wide": wide}, parts{
				"permissions": func(widget) {
					a.accessMenu(c, wide)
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
						room := anchor.LayoutBounds().W
						glyph(c, "monitor").Size(13, 13).TextColor(tone)
						if wide && room > 710 {
							ui.Text(c, a.device).FontSize(12).FontWeight(500).TextColor(tone).MaxLines(1).MinWidth(0).Shrink(1)
							glyph(c, "alt-arrow-right").Size(10, 10).TextColor(tone.Alpha(.72))
						}
						ui.Text(c, project).FontSize(12).FontWeight(500).TextColor(tone).MaxLines(1).MinWidth(0).Shrink(1).Ellipsis("…")
						if wide && room > 600 {
							glyph(c, "alt-arrow-right").Size(10, 10).TextColor(tone.Alpha(.72))
							ui.Text(c, a.ref).FontSize(12).FontWeight(500).TextColor(tone).MaxLines(1).MinWidth(0).Shrink(1)
						}
					})
					a.workPopover(c, work)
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

func (a *app) harnessCommand(text string) func() {
	if run := a.accountCommand(text); run != nil {
		return run
	}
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

func (a *app) stop() {
	if job := a.tabs[a.current].compact; job != nil {
		if !job.stopping && (!a.busy || job.until.IsZero()) {
			a.stopCompaction(job)
		}
		return
	}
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
