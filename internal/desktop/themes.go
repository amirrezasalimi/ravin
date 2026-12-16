package desktop

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"ravin/internal/theme"
)

var canvas, windowBG, card, popoverBG, danger, faint, warning ui.Color

var codeScopes = map[editor.TokenKind]string{
	editor.TokenKeyword: "keyword", editor.TokenOperator: "keyword.operator",
	editor.TokenType: "entity.name.type", editor.TokenFunction: "entity.name.function",
	editor.TokenNumber: "constant.numeric", editor.TokenConstant: "constant",
	editor.TokenString: "string", editor.TokenEscape: "constant.character.escape",
	editor.TokenComment: "comment", editor.TokenTag: "entity.name.tag",
	editor.TokenProperty: "variable.other.property", editor.TokenRegexp: "string.regexp",
	editor.TokenVariable: "variable", editor.TokenPunctuation: "punctuation",
}

type syntaxTheme struct {
	palette *theme.Palette
	dark    bool
	colors  *editor.Theme
}

func (a *app) codeColors(c *ui.Context) *editor.Theme {
	p := a.activePalette()
	base := c.Theme()
	if s := a.syntax; s.palette == p && s.dark == base.Dark && s.colors.Text == base.Text {
		return s.colors
	}
	th := editor.DefaultTheme(base)
	for i, kind := range []editor.TokenKind{editor.TokenComment, editor.TokenKeyword, editor.TokenString, editor.TokenNumber, editor.TokenType, editor.TokenFunction, editor.TokenProperty, editor.TokenConstant, editor.TokenOperator, editor.TokenTag, editor.TokenAttribute, editor.TokenInvalid} {
		if i < len(p.Syntax) && i != 7 {
			th.Tokens[kind].Color = ui.Hex(p.Syntax[i])
		}
	}
	for kind, scope := range codeScopes {
		if value := p.Scopes[scope]; value != "" {
			th.Tokens[kind].Color = ui.Hex(value)
		}
	}
	a.syntax = syntaxTheme{palette: p, dark: base.Dark, colors: th}
	return th
}

func popover(c *ui.Context, anchor ui.Element, open *bool, draw func()) {
	ui.PopoverBase(c, anchor, open, func(panel ui.Element) {
		panel.Column().MinWidth(anchor.Bounds().W).MarginTop(5).Padding(4).Radius(10).
			Background(popoverBG).Border(1, edge).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, .30))
		draw()
	})
}

func (a *app) activeTheme() string {
	if a.opts.Light {
		return a.opts.LightTheme
	}
	return a.opts.Theme
}

func (a *app) activePalette() *theme.Palette {
	f := theme.Builtins[0]
	for _, t := range a.library() {
		if t.Name == a.activeTheme() {
			f = t
			break
		}
	}
	p := f.Dark
	if a.opts.Light {
		p = f.Light
	}
	if p == nil {
		p = theme.Builtins[0].Dark
		if a.opts.Light {
			p = theme.Builtins[0].Light
		}
	}
	return p
}

func (a *app) applyTheme(c *ui.Context) {
	p := a.activePalette()
	style := ui.DarkTheme()
	if a.opts.Light {
		style = ui.LightTheme()
	}
	ink, muted, glass = ui.Hex(p.Text), ui.Hex(p.Muted), ui.Hex(p.Raised)
	faint, warning = ui.Hex(p.Faint), ui.Hex(p.Warning)
	canvas, windowBG, card, danger = ui.Hex(p.Background), ui.Hex(p.Shell), ui.Hex(p.Card), ui.Hex(p.Danger)
	frost = windowBG
	for key, value := range a.presentation.Colors {
		switch key {
		case "muted":
			muted = ui.Hex(value)
		case "faint":
			faint = ui.Hex(value)
		case "canvas":
			canvas = ui.Hex(value)
		case "frost":
			frost = ui.Hex(value)
		case "window":
			windowBG = ui.Hex(value)
		case "card":
			card = ui.Hex(value)
		case "ink":
			ink = ui.Hex(value)
		case "danger":
			danger = ui.Hex(value)
		case "warning":
			warning = ui.Hex(value)
		}
	}
	wash = ink.Alpha(.08)
	edge = ink.Alpha(.075)
	// Alpha multiplies existing transparency. Overlays need a solid surface
	// even when the window, sky backdrop or imported theme is translucent.
	popoverBG = card
	if color := a.presentation.Colors["popover"]; color != "" {
		popoverBG = ui.Hex(color)
	}
	popoverBG.A = 255
	style.Accent = ui.Hex(p.Accent)
	style.Background = canvas
	style.Surface = card
	style.Text = ink
	style.TextMuted = muted
	style.Border = edge
	if a.lua.Accent != 0x9579BB {
		v := a.lua.Accent
		style.Accent = ui.RGB(byte(v>>16), byte(v>>8), byte(v))
	}
	c.SetTheme(style)
	if a.opts.Frosted && c.Vibrancy() {
		c.Root().Background(ui.Transparent)
		opacity := float32(a.opts.Opacity / 100)
		windowBG = windowBG.Alpha(min(1, opacity+.08))
		canvas = canvas.Alpha(opacity)
		frost = frost.Alpha(min(1, opacity+.06))
	}
	if a.opts.Sky {
		canvas = canvas.Alpha(.36)
	}
}

func (a *app) library() []theme.Family {
	if len(a.custom) == 0 {
		return theme.Builtins
	}
	return append(theme.Builtins[:len(theme.Builtins):len(theme.Builtins)], a.custom...)
}

func (a *app) importTheme() {
	dir, existing := filepath.Join(a.configDir, "themes"), a.custom
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "Import a color theme", Filters: []mygo.FileFilter{{Name: "JSON theme", Extensions: []string{"json", "jsonc"}}}})
		if err == nil && len(paths) == 0 {
			return
		}
		var f theme.Family
		if err == nil {
			f, err = theme.Import(dir, paths[0], existing)
		}
		a.update(func() {
			if err != nil {
				a.themeMessage = err.Error()
				return
			}
			a.custom = append(a.custom, f)
			a.mine = true
			a.themeFilter, a.themeMessage = "", ""
		})
	}()
}

func (a *app) themeTabs(c *ui.Context) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(4).Wrap().Children(func() {
		for i, label := range []string{fmt.Sprintf("Built in  %d", len(theme.Builtins)), fmt.Sprintf("Yours  %d", len(a.custom))} {
			b := flat(c, label)
			if a.mine == (i == 1) {
				b.Background(glass)
			}
			if b.Clicked() {
				a.mine = i == 1
				a.themeFilter = ""
			}
		}
		if flat(c, "Import…").Clicked() {
			a.importTheme()
		}
		ui.Row(c).Grow(1)
		for _, label := range []string{"Light", "Dark"} {
			b := flat(c, label)
			if a.opts.Light == (label == "Light") {
				b.Background(glass)
			}
			if b.Clicked() {
				a.opts.Light = label == "Light"
				a.savePrefs()
			}
		}
	})
	if a.themeMessage != "" {
		ui.Text(c, a.themeMessage).FillWidth().TextColor(danger)
	}
}

func (a *app) themeList(c *ui.Context) {
	items, source := theme.Builtins, "Built in"
	if a.mine {
		items, source = a.custom, "Yours"
	}
	shown := 0
	for _, t := range items {
		if !strings.Contains(strings.ToLower(t.Name), strings.ToLower(a.themeFilter)) {
			continue
		}
		shown++
		ui.Row(c.Key(t.Name)).FillWidth().AlignItems(ui.Center).PaddingLeft(14).Children(func() {
			variants := []*theme.Palette{t.Dark}
			label := "Dark only"
			if t.Dark == nil {
				variants = []*theme.Palette{t.Light}
				label = "Light only"
			} else if t.Light != nil {
				variants = []*theme.Palette{t.Light, t.Dark}
				label = "Light and dark"
			}
			ui.Row(c).Radius(5).Clip().Border(1, edge).Children(func() {
				for _, p := range variants {
					if p == nil {
						continue
					}
					w := float32(46 / len(variants))
					ui.Column(c).Size(w, 32).Background(ui.Hex(p.Background)).Padding(4).Gap(3).Children(func() {
						ui.Row(c).Size(w*.6, 3).Background(ui.Hex(p.Text))
						ui.Row(c).Size(w*.4, 2).Background(ui.Hex(p.Muted))
						ui.Text(c, "●●●").FontSize(7).TextColor(ui.Hex(p.Accent))
					})
				}
			})
			ui.Column(c).Grow(1).Children(func() {
				setting(c, t.Name, source+"  ·  "+label, func() {
					if a.activeTheme() == t.Name {
						ui.Text(c, "In use").TextColor(c.Theme().Accent)
					} else if chip(c, "Use").Clicked() {
						if t.Dark == nil || a.opts.Light && t.Light != nil {
							a.opts.Light = true
							a.opts.LightTheme = t.Name
						} else {
							a.opts.Light = false
							a.opts.Theme = t.Name
						}
						a.opts.Sky = false
						a.savePrefs()
					}
				})
			})
		})
	}
	if shown == 0 {
		setting(c, "No themes found", "Import a Zeron palette or VS Code JSON theme, or change the search.", nil)
	}
}
