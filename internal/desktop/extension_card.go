package desktop

import (
	"fmt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"ravin/internal/acp"
)

type extensionCard struct {
	details   bool
	columns   int
	shortcuts []acp.ExtensionUpdate
	showKeys  bool
	input     string
	items     []acp.ExtensionUpdate
	collapsed bool
}

func (a *connection) extensionUpdate(id string, u acp.ExtensionUpdate) {
	if id == "" {
		return
	}
	if u.Kind == "reset" {
		delete(a.contextLengths, id)
		delete(a.extensionCards, id)
		return
	}
	if u.Kind == "context" {
		if a.contextLengths == nil {
			a.contextLengths = make(map[string]acp.ContextLengths)
		}
		a.contextLengths[id] = u.Lengths
		return
	}
	if a.extensionCards == nil {
		a.extensionCards = make(map[string]*extensionCard)
	}
	card := a.extensionCards[id]
	if card == nil {
		if len(a.extensionCards) >= 128 || u.Text == "" {
			return
		}
		card = &extensionCard{}
		a.extensionCards[id] = card
	}
	if u.Kind == "keys" {
		if i := slices.IndexFunc(card.shortcuts, func(k acp.ExtensionUpdate) bool { return k.Key == u.Key }); i >= 0 {
			card.shortcuts[i] = u
		} else if len(card.shortcuts) < 128 {
			card.shortcuts = append(card.shortcuts, u)
		}
		return
	}
	index := slices.IndexFunc(card.items, func(x acp.ExtensionUpdate) bool { return x.Kind == u.Kind && x.Key == u.Key })
	if u.Kind == "custom" && (index < 0 || card.items[index].Token != u.Token) {
		card.input = ""
		card.details = false
		card.collapsed = false
		card.showKeys = false
	}
	switch {
	case u.Text == "":
		if index >= 0 {
			card.items = slices.Delete(card.items, index, index+1)
		}
	case index >= 0:
		card.items[index] = u
	case u.Kind == "custom":
		card.items = slices.Insert(card.items, 0, u)
	case u.Kind == "draft" && len(card.items) < 24:
		at := 0
		if len(card.items) > 0 && card.items[0].Kind == "custom" {
			at = 1
		}
		card.items = slices.Insert(card.items, at, u)
	case len(card.items) < 24:
		card.items = append(card.items, u)
	}
	if len(card.items) == 0 && len(card.shortcuts) == 0 {
		delete(a.extensionCards, id)
	}
}

func (a *app) dialogOpen() bool {
	card := a.extensionCards[a.sid]
	return !a.passiveChat && card != nil && len(card.items) > 0 && card.items[0].Kind == "custom" && !card.collapsed
}

func (a *app) extensionPanel(c *ui.Context) {
	card := a.extensionCards[a.sid]
	if card == nil || a.passiveChat {
		return
	}
	var dismiss *acp.ExtensionUpdate
	active := len(card.items) > 0 && card.items[0].Kind == "custom"
	if !active && !a.palette && a.picker == "" && a.dialog == "" && len(a.permissions) == 0 && !a.workOpen {
		for _, binding := range card.shortcuts {
			if mods, key, ok := extensionChord(binding.Key); ok && c.Shortcut(mods, key) {
				a.runBinding(binding)
				break
			}
		}
	}
	panel := ui.Column(c.Key(a.sid)).FillWidth().Padding(9, 12).Gap(6).Background(windowBG.Alpha(.55)).Border(1, edge).Radius(15).Transition(appear)
	if width := panel.LayoutBounds().W; width > 0 {
		cw, _ := c.MeasureText(0, ui.Span{Text: "M", Font: "Menlo", Size: 12})
		cols := min(160, max(24, int((width-56)/max(1, cw))))
		if cols != card.columns {
			if h, ok := a.h.(interface {
				ExtensionInput(string, string, string) bool
			}); ok && h.ExtensionInput(a.sid, "resize", strconv.Itoa(cols)) {
				card.columns = cols
			}
		}
	}
	panel.Children(func() {
		if active {
			a.extensionDialog(c.Key(card.items[0].Token), card, card.items[0])
			return
		}
		ui.Row(c.Key("heading")).FillWidth().AlignItems(ui.Center).Gap(7).Children(func() {
			glyph(c, a.lua.Adapters[a.key].Icon).Size(15, 15).TextColor(c.Theme().Accent)
			ui.Text(c, "Extensions").FontSize(12).FontWeight(550).TextColor(ink)
			summary := fmt.Sprint(len(card.items))
			if len(card.items) == 0 {
				summary = ""
			} else if card.collapsed {
				summary, _, _ = strings.Cut(card.items[0].Text, "\n")
			}
			ui.Text(c, summary).Grow(1).MinWidth(0).SingleLine().FontSize(12).TextColor(muted)
			if len(card.shortcuts) > 0 && !active {
				label := fmt.Sprintf("Shortcuts · %d", len(card.shortcuts))
				if card.showKeys {
					label = "Hide shortcuts"
				}
				if flat(c.Key("keys"), label).Clicked() {
					card.showKeys = !card.showKeys
					card.collapsed = false
				}
			}
			if len(card.items) == 0 || card.showKeys {
				return
			}
			label := "Collapse"
			if card.collapsed {
				label = "Expand"
			}
			if flat(c.Key("expand"), label).Clicked() {
				card.collapsed = !card.collapsed
			}
		})
		if card.collapsed {
			return
		}
		if card.showKeys && !active {
			ui.Scroll(c.Key("bindings")).FillWidth().MaxHeight(180).Children(func() {
				ui.Column(c).FillWidth().Gap(4).Children(func() {
					for _, binding := range card.shortcuts {
						ui.Row(c.Key(binding.Key)).FillWidth().AlignItems(ui.Center).Padding(4, 8).Gap(8).Background(wash).Radius(8).Children(func() {
							ui.Text(c, binding.Text).Grow(1).MinWidth(0).FontSize(13).TextColor(ink)
							label := binding.Key
							if _, _, ok := extensionChord(label); !ok {
								label = "Run · " + label
							}
							if chip(c.Key("run"), label).Disabled(len(a.permissions) > 0).Clicked() {
								a.runBinding(binding)
							}
						})
					}
				})
			})
			return
		}
		if len(card.items) == 0 {
			return
		}
		ui.Scroll(c.Key("live")).FillWidth().MaxHeight(150).Children(func() {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				for _, item := range card.items {
					if item.Kind == "footer" {
						a.extensionText(c.Key("footer"), item)
						continue
					}
					if item.Kind == "status" {
						ui.Row(c.Key("status:"+item.Key)).FillWidth().Gap(10).AlignItems(ui.Center).Padding(3, 8).Children(func() {
							ui.Text(c, item.Key).FontSize(12).TextColor(muted).SingleLine().MaxWidth(120)
							ui.Text(c, item.Text).Grow(1).MinWidth(0).SingleLine().TextColor(ink).FontSize(12).Tooltip(item.Text)
						})
						continue
					}
					ui.Column(c.Key(item.Kind+":"+item.Key)).FillWidth().Padding(7, 10).Radius(9).Background(wash).Gap(4).Children(func() {
						if item.Key != "" {
							ui.Text(c, item.Key).FontSize(11).TextColor(muted).FillWidth().SingleLine()
						}
						a.extensionText(c, item)
						if item.Kind == "draft" {
							ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
								if flat(c.Key("dismiss"), "Dismiss").Clicked() {
									dismiss = &item
								}
								label := "Use draft"
								if a.draft != "" {
									label = "Append to draft"
								}
								if chip(c.Key("insert"), label).Clicked() {
									if a.draft != "" {
										a.draft += "\n"
									}
									a.draft += item.Text
									a.focusPrompt = true
									dismiss = &item
								}
							})
						}
					})
				}
			})
		})
	})
	if dismiss != nil {
		dismiss.Text = ""
		a.extensionUpdate(a.sid, *dismiss)
	}
}

func (a *app) runBinding(binding acp.ExtensionUpdate) {
	if h, ok := a.h.(interface {
		ExtensionInput(string, string, string) bool
	}); ok && binding.Session == a.sid && h.ExtensionInput(a.sid, binding.Token, binding.Key) {
		a.extensionCards[a.sid].showKeys = false
	}
}

// Never intercept plain typing or application Command shortcuts. Bindings
// without a safe native equivalent can still be invoked from the panel.
func extensionChord(name string) (ui.Modifiers, ui.Key, bool) {
	parts := strings.Split(strings.ToLower(name), "+")
	var mods ui.Modifiers
	for _, p := range parts[:len(parts)-1] {
		switch p {
		case "ctrl", "control":
			mods |= ui.Ctrl
		case "shift":
			mods |= ui.Shift
		case "alt", "option":
			mods |= ui.Alt
		default:
			return 0, 0, false
		}
	}
	k := parts[len(parts)-1]
	if strings.HasPrefix(k, "f") {
		if n, e := strconv.Atoi(k[1:]); e == nil && n > 0 && n <= 12 {
			return mods, ui.KeyF1 + ui.Key(n-1), true
		}
	}
	if mods&(ui.Ctrl|ui.Alt) == 0 {
		return 0, 0, false
	}
	if len(k) == 1 && k[0] >= 'a' && k[0] <= 'z' {
		return mods, ui.KeyA + ui.Key(k[0]-'a'), true
	}
	if len(k) == 1 && k[0] >= '0' && k[0] <= '9' {
		return mods, ui.Key0 + ui.Key(k[0]-'0'), true
	}
	key, ok := map[string]ui.Key{"space": ui.KeySpace, "left": ui.KeyLeft, "right": ui.KeyRight, "up": ui.KeyUp, "down": ui.KeyDown, "enter": ui.KeyEnter, "tab": ui.KeyTab, "backspace": ui.KeyBackspace, "escape": ui.KeyEscape, "delete": ui.KeyDelete, "`": ui.KeyBackquote}[k]
	return mods, key, ok
}

func (a *app) extensionText(c *ui.Context, item acp.ExtensionUpdate) {
	if item.Styled == "" || (item.Kind != "custom" && !strings.Contains(item.Styled, "\x1b")) {
		ui.Text(c, item.Text).FillWidth().FontSize(13).TextColor(ink).Selectable()
		return
	}
	palette := a.terminalColors("Auto")
	var spans []ui.Span
	var previous ui.Span
	var text strings.Builder
	flush := func() {
		if text.Len() > 0 {
			run := previous
			run.Text = text.String()
			spans = append(spans, run)
			text.Reset()
		}
	}
	for i, line := range uv.NewStyledString(item.Styled).Lines(ansi.GraphemeWidth) {
		if i > 0 {
			text.WriteByte('\n')
		}
		for _, cell := range line {
			if cell.Width == 0 {
				continue
			}
			st := cell.Style
			run := ui.Span{Color: palette.resolve(st.Fg, ink), Background: palette.resolve(st.Bg, clear), Italic: st.Attrs&uv.AttrItalic != 0, Underline: st.Underline != 0, Strikethrough: st.Attrs&uv.AttrStrikethrough != 0}
			if st.Attrs&uv.AttrReverse != 0 {
				run.Background, run.Color = run.Color, palette.resolve(st.Bg, canvas)
			}
			if st.Attrs&uv.AttrBold != 0 {
				run.Weight = 700
			}
			if st.Attrs&uv.AttrFaint != 0 {
				run.Color = run.Color.Mix(canvas, .4)
			}
			if run != previous {
				flush()
				previous = run
			}
			if st.Attrs&uv.AttrConceal != 0 {
				text.WriteByte(' ')
			} else {
				text.WriteString(cell.Content)
			}
		}
	}
	flush()
	ui.RichText(c, spans...).Font("Menlo").FontSize(12).FixedLineHeight(17).FillWidth().Selectable()
}

func (a *app) extensionDialog(c *ui.Context, card *extensionCard, item acp.ExtensionUpdate) {
	target, ok := a.h.(interface {
		ExtensionInput(string, string, string) bool
	})
	if !ok {
		return
	}
	send := func(key string) bool { return target.ExtensionInput(item.Session, item.Token, key) }
	if item.Servers != nil {
		serverDialog(c, card, item.Servers, send)
		return
	}
	dialog := parseDialog(item.Text)
	ui.Row(c.Key("header")).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, dialog.title).FontSize(16).FontWeight(600).TextColor(ink).MinWidth(0).Grow(1).Selectable()
		if !dialog.readOnly && flat(c.Key("keyboard"), "Keyboard").Clicked() {
			card.details = !card.details
		}
		if flat(c.Key("close"), dialog.closeLabel).Clicked() {
			send(dialog.closeKey)
		}
	})
	ui.Scroll(c.Key("content")).FillWidth().MaxHeight(320).Children(func() { dialog.body(c) })
	if len(dialog.actions) > 0 {
		ui.Row(c.Key("actions")).FillWidth().Gap(6).Wrap().Children(func() {
			for i, action := range dialog.actions {
				if chip(c.Key(i), action.label).Tooltip(action.hint).Clicked() {
					send(action.code)
				}
			}
		})
	}
	keys := []struct {
		name, code string
		key        ui.Key
	}{{"↑", "\x1b[A", ui.KeyUp}, {"↓", "\x1b[B", ui.KeyDown}, {"←", "\x1b[D", ui.KeyLeft}, {"→", "\x1b[C", ui.KeyRight}, {"Tab", "\t", ui.KeyTab}, {"Esc", "\x1b", ui.KeyEscape}, {"Enter", "\r", ui.KeyEnter}}
	if !card.details || dialog.readOnly {
		if !a.palette && a.dialog == "" && a.picker == "" && !a.workOpen {
			for _, k := range keys {
				if k.key != ui.KeyTab && (!dialog.readOnly || k.key == ui.KeyEscape) && c.Shortcut(0, k.key) {
					send(k.code)
					break
				}
			}
		}
		return
	}
	ui.Row(c.Key("keys")).FillWidth().Gap(4).Wrap().AlignItems(ui.Center).Children(func() {
		for _, k := range keys {
			if flat(c.Key(k.name), k.name).Clicked() {
				send(k.code)
			}
		}
		ui.Row(c).Grow(1)
		if flat(c.Key("close"), "Dismiss").Clicked() {
			send("")
		}
	})
	ui.Row(c.Key("entry")).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
		field := ui.TextInput(c.Key("input"), &card.input).AutoFocus().Label("Extension input").Placeholder("Type a response").MinWidth(0).Grow(1).Height(30)
		field.OnTextKey(func(k ui.TextKey) bool {
			if k.Mods == ui.Ctrl && k.Key >= ui.KeyA && k.Key <= ui.KeyZ {
				return send(string(rune(k.Key - ui.KeyA + 1)))
			}
			if k.Mods == 0 && k.Text() == "" {
				for _, key := range keys {
					if key.key == k.Key && k.Key != ui.KeyTab {
						return send(key.code)
					}
				}
			}
			return false
		})
		if (chip(c.Key("apply"), "Send text").Disabled(card.input == "").Clicked() || field.Submitted()) && card.input != "" && send(card.input) {
			card.input = ""
		}
	})
}
