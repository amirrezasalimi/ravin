package desktop

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Pi custom components expose rendered lines, not a widget tree. Interpret only
// recognizable presentation conventions. Never infer a submit from body text.
type dialogAction struct{ label, code, hint string }
type dialogView struct {
	title, closeLabel, closeKey string
	readOnly                    bool
	lines                       []string
	actions                     []dialogAction
}

var dialogHint = regexp.MustCompile(`(?i)^(esc(?:ape)?|enter|return|⏎|space|tab|ctrl\+[a-z])\s+(?:to\s+)?([a-z][a-z /-]{0,32})$`)
var dialogMeter = regexp.MustCompile(`^([░▒▓█▏▎▍▌▋▊▉━─]{3,})\s*([0-9]+(?:\.[0-9]+)?)%(.*)$`)
var dialogGap = regexp.MustCompile(`\s{2,}`)

func (d *dialogView) footer(line string) bool {
	var actions []dialogAction
	closeLabel := ""
	for _, part := range strings.Split(line, " · ") {
		part = strings.TrimSpace(part)
		switch strings.ToLower(part) {
		case "↑↓ move", "↑↓ navigate", "↑↓ select":
			actions = append(actions, dialogAction{"Previous", "\x1b[A", "↑"}, dialogAction{"Next", "\x1b[B", "↓"})
			continue
		case "pgup/pgdn scroll":
			actions = append(actions, dialogAction{"Page up", "\x1b[5~", "Page up"}, dialogAction{"Page down", "\x1b[6~", "Page down"})
			continue
		}
		m := dialogHint.FindStringSubmatch(part)
		if m == nil {
			return false
		}
		key := strings.ToLower(m[1])
		label := strings.ToUpper(m[2][:1]) + m[2][1:]
		var code string
		switch key {
		case "esc", "escape":
			closeLabel = label
			continue
		case "enter", "return", "⏎":
			code = "\r"
		case "space":
			code = " "
		case "tab":
			code = "\t"
		default:
			code = string(rune(key[5] - 'a' + 1))
		}
		actions = append(actions, dialogAction{label, code, m[1]})
	}
	if closeLabel != "" {
		d.closeLabel = closeLabel
		d.closeKey = "\x1b"
	}
	d.actions = actions
	d.readOnly = closeLabel == "Close" && len(actions) == 0
	return true
}

func parseDialog(text string) dialogView {
	d := dialogView{title: "Extension", closeLabel: "Dismiss"}
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "│") && strings.HasSuffix(line, "│") || strings.HasPrefix(line, "╭") || strings.HasPrefix(line, "┌") || strings.HasPrefix(line, "╰") || strings.HasPrefix(line, "└") || strings.HasPrefix(line, "├") {
			line = strings.Trim(line, "│╭╮╰╯┌┐└┘├┤─ ")
		}
		if line != "" {
			d.lines = append(d.lines, line)
		}
	}
	if n := len(d.lines); n > 1 && d.footer(d.lines[n-1]) {
		d.lines = d.lines[:n-1]
	}
	if len(d.lines) > 1 && len(d.lines[0]) < 100 && !selectedLine(d.lines[0]) {
		d.title = d.lines[0]
		d.lines = d.lines[1:]
	}
	return d
}

func selectedLine(s string) bool {
	return strings.HasPrefix(s, "› ") || strings.HasPrefix(s, "▸ ") || strings.HasPrefix(s, "❯ ") || strings.HasPrefix(s, "> ")
}

func (d dialogView) body(c *ui.Context) {
	ui.Column(c).FillWidth().Gap(6).Padding(2, 4, 6, 4).Children(func() {
		for i, line := range d.lines {
			row := c.Key(i)
			if m := dialogMeter.FindStringSubmatch(line); m != nil {
				value, _ := strconv.ParseFloat(m[2], 64)
				ui.Progress(row, min(1, value/100)).FillWidth()
				ui.Text(c, m[2]+"%"+m[3]).TextColor(muted).FontSize(12).Selectable()
				continue
			}
			if selectedLine(line) {
				ui.Text(row, strings.TrimLeft(line, "›▸❯> ")).FillWidth().Padding(8, 10).Radius(8).Background(c.Theme().Accent.Alpha(.16)).FontWeight(600).TextColor(ink).Selectable()
				continue
			}
			if parts := dialogGap.Split(line, 2); len(parts) == 2 {
				ui.Row(row).FillWidth().Gap(10).Padding(7, 10).Background(wash).Radius(8).Children(func() {
					ui.Text(c, parts[0]).TextColor(muted).FontSize(13).MinWidth(0).Grow(1).Selectable()
					ui.Text(c, parts[1]).TextColor(ink).FontSize(13).FontWeight(550).MaxWidthPercent(65).Selectable()
				})
				continue
			}
			label := ui.Text(row, line).FontSize(13).FillWidth().TextColor(muted).Selectable()
			if i+1 < len(d.lines) && (dialogMeter.MatchString(d.lines[i+1]) || dialogGap.MatchString(d.lines[i+1])) {
				label.FontWeight(600).TextColor(ink).MarginTop(6)
			}
		}
	})
}
