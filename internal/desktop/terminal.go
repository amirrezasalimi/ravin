package desktop

import (
	"fmt"
	"image/color"
	"strings"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/egoist/mygo/ui"

	"ravin/internal/terminal"
)

const terminalDock = "ravin.terminal"
const lineHeight = 18
const terminalFont = 12

type terminalView struct {
	session                  *terminal.Session
	frame                    terminal.Frame
	size                     terminal.Size
	exit                     string
	focus, copy, paste, drag bool
	anchor, caret            int
	wheel                    float32
}

type terminalColors struct {
	bg, fg, accent ui.Color
	ansi           [16]ui.Color
}

func (a *app) terminalColors(mode string) terminalColors {
	light := mode == "Paper" || mode == "Auto" && a.opts.Light
	colors := terminalColors{bg: ui.Hex("#111521"), fg: ui.Hex("#d7dfef"), accent: ui.Hex("#85e3cb")}
	base := []string{"#35415a", "#ff8194", "#91dca0", "#f1c678", "#88afff", "#cb9dff", "#65d7db", "#c3cde3", "#8290ab", "#ff9eaa", "#b0efbc", "#ffdd9b", "#abc7ff", "#ddbcff", "#94ecef", "#f7f9ff"}
	if light {
		colors.bg, colors.fg, colors.accent = ui.Hex("#f6f4ee"), ui.Hex("#293243"), ui.Hex("#087b70")
		base = []string{"#202736", "#b33346", "#216c45", "#935903", "#265baa", "#8346ad", "#096f79", "#68717d", "#626d81", "#ca3542", "#188555", "#996406", "#226bd2", "#9652bb", "#067f87", "#adb3bf"}
	}
	p := a.activePalette()
	if mode == "Auto" {
		colors.bg, colors.fg, colors.accent = canvas, ink, ui.Hex(p.Accent)
		if p.Terminal != "" {
			colors.bg = ui.Hex(p.Terminal)
		}
		if s := p.TerminalColors["background"]; s != "" {
			colors.bg = ui.Hex(s)
		}
		if s := p.TerminalColors["foreground"]; s != "" {
			colors.fg = ui.Hex(s)
		}
	}
	for i, s := range base {
		name := "ansi"
		if i >= 8 {
			name += "Bright"
		}
		name += []string{"Black", "Red", "Green", "Yellow", "Blue", "Magenta", "Cyan", "White"}[i%8]
		if override := p.TerminalColors[name]; mode == "Auto" && override != "" {
			s = override
		}
		colors.ansi[i] = ui.Hex(s)
	}
	return colors
}

func (p terminalColors) resolve(c color.Color, fallback ui.Color) ui.Color {
	if c == nil {
		return fallback
	}
	switch n := c.(type) {
	case ansi.BasicColor:
		if n < 16 {
			return p.ansi[n]
		}
	case ansi.IndexedColor:
		if n < 16 {
			return p.ansi[n]
		}
	}
	r, g, b, _ := c.RGBA()
	return ui.RGB(uint8(r>>8), uint8(g>>8), uint8(b>>8))
}

func (a *app) startTerminal(dir string, size terminal.Size) *terminalView {
	t := &terminalView{size: size, focus: true}
	if a.terminals == nil {
		a.terminals = map[string]*terminalView{}
	}
	a.terminals[dir] = t
	t.session = terminal.Start(a.ctx, dir, size, func(frame terminal.Frame) {
		a.update(func() {
			if a.terminals[dir] != t {
				return
			}
			if frame.Size != t.frame.Size || frame.Offset != t.frame.Offset {
				t.anchor, t.caret = 0, 0
			}
			t.frame = frame
		})
	}, func(err error) {
		a.update(func() {
			t.exit = "Exited"
			if err != nil {
				t.exit = err.Error()
			}
		})
	})
	return t
}

func (a *app) terminalView(c *ui.Context, theme string) {
	dir := a.cwd
	t := a.terminals[dir]
	if t == nil {
		if a.update == nil {
			return
		}
		t = a.startTerminal(dir, terminal.Size{Cols: 52, Rows: 30})
	}
	colors := a.terminalColors(theme)
	ui.Column(c.Key("shell:"+dir)).FillWidth().Grow(1).MinHeight(0).Radius(10).Background(colors.bg).Border(1, edge).Padding(7).Gap(6).Clip().Children(func() {
		screen := ui.Box(c.Key("screen")).FillWidth().Grow(1).MinHeight(0).Clip().Focusable().FocusRing(false).Label("Terminal input").Cursor(ui.CursorText)
		cw, _ := c.MeasureText(0, ui.Span{Text: "M", Font: "Menlo", Size: terminalFont})
		cw = max(1, cw)
		r := screen.LayoutBounds()
		if r.W > 0 && r.H > 0 && t.exit == "" {
			size := terminal.Size{Cols: min(400, max(8, int(r.W/cw))), Rows: min(200, max(2, int(r.H/lineHeight)))}
			if size != t.size && t.session.Send(terminal.Input{Size: size}) {
				t.size = size
			}
		}
		if t.focus || a.focusTerminal {
			screen.Focus()
			t.focus = false
			a.focusTerminal = false
		}
		focused := screen.Focused()
		a.terminalFocused = focused
		frame := t.frame
		screen.TextCaret(ui.Rect{X: float32(frame.X) * cw, Y: float32(frame.Y) * lineHeight, W: cw, H: lineHeight})
		screen.HandleInput(func(e ui.InputEvent) bool { return t.input(e, cw) })
		screen.Draw(func(p *ui.Painter, r ui.Rect) { t.paint(p, r, colors, cw, focused) })
		ui.Row(c.Key("status")).FillWidth().AlignItems(ui.Center).Gap(4).Children(func() {
			dot := colors.ansi[2]
			label := t.session.Shell
			if t.exit != "" {
				dot = colors.ansi[1]
				label = t.exit
			}
			ui.Row(c).Size(6, 6).Radius(3).Background(dot)
			ui.Text(c, label).TextColor(colors.fg).FontSize(11).Grow(1).MinWidth(0).MaxLines(1).Ellipsis("…").Tooltip(label)
			if r.W > 230 {
				ui.Text(c, fmt.Sprintf("%d × %d", frame.Cols, frame.Rows)).FontSize(11).TextColor(colors.fg.Alpha(.64))
			}
			if iconAction(c, "copy", "Copy selection or visible screen", false, 22, 13) {
				t.copy = true
			}
			if iconAction(c, "trash-bin-minimalistic", "Clear scrollback and redraw", t.exit != "" || frame.Alt, 22, 14) {
				t.send(terminal.Input{Clear: true})
				t.focus = true
			}
			if iconAction(c, "restart", "Restart shell in "+dir, false, 22, 14) {
				t.session.Stop()
				a.startTerminal(dir, t.size)
				c.After(0)
			}
		})
		if t.copy {
			c.WriteClipboard(t.selection())
			t.copy = false
		}
		if t.paste {
			t.send(terminal.Input{Text: c.ReadClipboard(), Paste: true})
			t.paste = false
		}
	})
}

func (t *terminalView) selection() string {
	first, last := min(t.anchor, t.caret), max(t.anchor, t.caret)
	if first == last {
		first, last = 0, len(t.frame.Cells)
	}
	var lines []string
	for first < last {
		end := min(last, (first/t.frame.Cols+1)*t.frame.Cols)
		var line strings.Builder
		for _, cell := range t.frame.Cells[first:end] {
			if cell.Style.Attrs&uv.AttrConceal == 0 {
				line.WriteString(cell.Content)
			}
		}
		lines = append(lines, strings.TrimRight(line.String(), " "))
		first = end
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

func (t *terminalView) send(in terminal.Input) bool {
	if t.exit != "" {
		return false
	}
	t.anchor, t.caret = 0, 0
	return t.session.Send(in)
}

var terminalKeys = map[ui.Key]rune{
	ui.KeyEnter: cvt.KeyEnter, ui.KeyBackspace: cvt.KeyBackspace, ui.KeyEscape: cvt.KeyEscape, ui.KeyTab: cvt.KeyTab,
	ui.KeyUp: cvt.KeyUp, ui.KeyDown: cvt.KeyDown, ui.KeyLeft: cvt.KeyLeft, ui.KeyRight: cvt.KeyRight,
	ui.KeyHome: cvt.KeyHome, ui.KeyEnd: cvt.KeyEnd, ui.KeyPageUp: cvt.KeyPgUp, ui.KeyPageDown: cvt.KeyPgDown, ui.KeyDelete: cvt.KeyDelete,
}

func (t *terminalView) input(e ui.InputEvent, cw float32) bool {
	f := t.frame
	switch e.Kind {
	case ui.InputPointerDown, ui.InputPointerMove, ui.InputPointerUp:
		if e.Kind == ui.InputPointerDown && e.Button == 0 {
			t.focus, t.drag = true, true
		}
		if !t.drag {
			return false
		}
		x := min(f.Cols, max(0, int(e.X/cw+.5)))
		y := min(max(0, f.Rows-1), max(0, int(e.Y/lineHeight)))
		t.caret = y*f.Cols + x
		if e.Kind == ui.InputPointerDown {
			t.anchor = t.caret
		}
		if e.Kind == ui.InputPointerUp {
			t.drag = false
		}
		return true
	case ui.InputScroll:
		t.wheel -= e.DY
		n := int(t.wheel / lineHeight)
		t.wheel -= float32(n * lineHeight)
		if f.Alt && n != 0 {
			key := cvt.KeyUp
			if n < 0 {
				key = cvt.KeyDown
			}
			return t.send(terminal.Input{Key: cvt.KeyPressEvent{Code: key}})
		}
		if n != 0 {
			return t.send(terminal.Input{Scroll: n})
		}
		return true
	case ui.InputCommand:
		switch e.Text {
		case "copy":
			t.copy = true
		case "paste", "pasteAndMatchStyle":
			t.paste = true
		case "selectAll":
			t.anchor, t.caret = 0, len(f.Cells)
		default:
			return false
		}
		return true
	case ui.InputText:
		if e.Text == "" || e.Text[0] < 32 || e.Text == "\x7f" {
			return true
		}
		return t.send(terminal.Input{Text: e.Text})
	case ui.InputKeyDown:
		if e.Mods&ui.Super != 0 {
			switch e.Key {
			case ui.KeyC:
				t.copy = true
			case ui.KeyV:
				t.paste = true
			case ui.KeyA:
				t.anchor, t.caret = 0, len(f.Cells)
			default:
				return false
			}
			return true
		}
		key := cvt.KeyPressEvent{Code: terminalKeys[e.Key]}
		if e.Mods&ui.Ctrl != 0 {
			key.Mod |= cvt.ModCtrl
			if e.Key >= ui.KeyA && e.Key <= ui.KeyZ {
				key.Code = 'a' + rune(e.Key-ui.KeyA)
			}
		}
		if key.Code == 0 {
			return false
		}
		if e.Mods&ui.Shift != 0 {
			key.Mod |= cvt.ModShift
		}
		if e.Mods&ui.Alt != 0 {
			key.Mod |= cvt.ModAlt
		}
		return t.send(terminal.Input{Key: key})
	}
	return false
}

func (t *terminalView) paint(p *ui.Painter, r ui.Rect, pal terminalColors, cw float32, focused bool) {
	f := t.frame
	first, last := min(t.anchor, t.caret), max(t.anchor, t.caret)
	for i, cell := range f.Cells {
		x, y := i%f.Cols, i/f.Cols
		if cell.Width == 0 {
			continue
		}
		box := ui.Rect{X: r.X + float32(x)*cw, Y: r.Y + float32(y)*lineHeight, W: cw * float32(cell.Width), H: lineHeight}
		st := cell.Style
		fg, bg := pal.resolve(st.Fg, pal.fg), pal.resolve(st.Bg, pal.bg)
		if st.Attrs&uv.AttrReverse != 0 {
			fg, bg = bg, fg
		}
		if i >= first && i < last {
			bg = bg.Mix(pal.accent, .4)
		}
		if f.Cursor && x == f.X && y == f.Y && t.exit == "" {
			if focused {
				bg, fg = pal.accent, pal.bg
			} else {
				bg = bg.Mix(pal.accent, .35)
			}
		}
		if bg != pal.bg {
			p.Fill(box, bg, 0)
		}
		if cell.Content == "" || cell.Content == " " || st.Attrs&uv.AttrConceal != 0 {
			continue
		}
		if st.Attrs&uv.AttrFaint != 0 {
			fg = fg.Mix(bg, .4)
		}
		span := ui.Span{Text: cell.Content, Size: terminalFont, Font: "Menlo", Color: fg, Underline: st.Underline != 0, Italic: st.Attrs&uv.AttrItalic != 0, Strikethrough: st.Attrs&uv.AttrStrikethrough != 0}
		if st.Attrs&uv.AttrBold != 0 {
			span.Weight = 700
		}
		p.RichText(box.X, box.Y, 0, span)
	}
	if f.Offset > 0 {
		h := max(float32(12), r.H*float32(f.Rows)/float32(f.History+f.Rows))
		p.Fill(ui.Rect{X: r.X + r.W - 3, Y: r.Y + (r.H-h)*(1-float32(f.Offset)/float32(f.History)), W: 3, H: h}, pal.accent.Alpha(.65), 2)
	}
}
