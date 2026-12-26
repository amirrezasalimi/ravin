package desktop

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"ravin/internal/acp"
)

// ACP updates win over a slower provider snapshot, including after tab changes.
func (a *app) refreshUsage(response *acp.Generation, updateContext bool) {
	read := acp.Providers[a.key].Usage
	if read == nil || a.sid == "" {
		return
	}
	conn, id, dir := a.connection, a.sid, a.cwd
	tab := &a.tabs[a.current]
	if updateContext {
		tab.usageRevision++
	}
	key, revision := tab.key, tab.usageRevision
	go func() {
		u, err := read(a.ctx, dir, id)
		if err != nil || !u.Reported {
			return
		}
		a.update(func() {
			// The event keeps this pointer across page prepends and queued turns.
			if response != nil && u.Generation != nil {
				*response = *u.Generation
			}
			if !updateContext {
				return
			}
			for i := range conn.tabs {
				t := &conn.tabs[i]
				if t.key == key && t.id == id && t.usageRevision == revision {
					t.usage = u
					return
				}
			}
		})
	}()
}

func (a *app) contextUsage() acp.Usage {
	u := a.tabs[a.current].usage
	if l := a.contextLengths[a.sid]; l.CacheInput > 0 {
		u.CacheRead, u.CacheInput = l.CacheRead, l.CacheInput
	}
	model := u.Model
	for _, s := range a.settings[a.sid] {
		if a.role(s) == "model" && s.CurrentValue != "" {
			model = s.CurrentValue
			break
		}
	}
	if u.Size > 0 && (model == u.Model || u.Model == "") {
		return u
	}
	if model != u.Model {
		u.Model = model
		u.Size = 0
	}
	if model != "" {
		for _, choice := range a.models[a.cwd] {
			if choice.Value == model {
				u.Size = choice.ContextWindow
				break
			}
		}
	}
	return u
}

func (a *app) contextRing(c *ui.Context) {
	u := a.contextUsage()
	known := u.Reported && u.Size > 0
	var fraction float32
	if known {
		fraction = min(1, max(0, float32(u.Used)/float32(u.Size)))
	}
	color := muted
	if fraction >= .90 {
		color = danger
	} else if fraction >= .75 {
		color = warning
	}
	tab := &a.tabs[a.current]
	ui.Row(c.Key("context")).Size(24, 24).Children(func() {
		anchor := ui.Row(c.Key(tab.key)).Size(24, 24).Center().Radius(8).Focusable().Label("Context usage")
		if anchor.Hovered() || tab.usageOpen {
			anchor.Background(wash)
		}
		shown := fraction
		if !a.reducedMotion {
			shown = anchor.Animate("used", fraction, 160*time.Millisecond)
		}
		drawRing(anchor, shown, color)
		if a.passiveChat {
			return
		}
		if anchor.Clicked() {
			tab.usageOpen = !tab.usageOpen
		}
		ui.PopoverBase(c.Key("usage"), anchor, &tab.usageOpen, func(tip ui.Element) {
			tip.AttachTo(anchor, ui.AnchorTopRight, ui.AnchorBottomRight).MarginBottom(8)
			a.usageCard(c, tip)
		})
	})
}

func drawRing(anchor ui.Element, shown float32, color ui.Color) {
	anchor.Draw(func(p *ui.Painter, r ui.Rect) {
		x, y := r.X+r.W/2, r.Y+r.H/2
		p.Stroke(ui.Rect{X: x - 6, Y: y - 6, W: 12, H: 12}, ink.Alpha(.17), 6, 1.5)
		if shown <= 0 {
			return
		}
		var points [49][2]float32
		n := max(1, int(math.Ceil(48*float64(shown))))
		for i := 0; i <= n; i++ {
			s, cos := math.Sincos(2 * math.Pi * float64(shown) * float64(i) / float64(n))
			points[i] = [2]float32{x + 5.25*float32(s), y - 5.25*float32(cos)}
		}
		p.StrokePolyline(points[:n+1], 1.5, color)
		for _, i := range []int{0, n} {
			p.Fill(ui.Rect{X: points[i][0] - .75, Y: points[i][1] - .75, W: 1.5, H: 1.5}, color, .75)
		}
	})
}

type contextPart struct {
	name   string
	tint   ui.Color
	tokens int64
}

func (a *app) contextParts(u acp.Usage) []contextPart {
	l := a.contextLengths[a.sid]
	var user, agent, tools int64
	for _, m := range a.messages {
		if m.Compaction == "completed" {
			user, agent, tools = 0, 0, 0
			continue
		}
		switch {
		case m.Tool != nil:
			tools += int64(len(m.Tool.Input) + len(m.Tool.Output))
		case m.Role == "You":
			user += int64(len(m.Text))
		case m.Role == "Agent":
			agent += int64(len(m.Text))
		}
	}
	// ACP supplies only the total. Estimate visible text at four bytes per
	// token, scaling down proportionally if the transcript exceeds the window.
	parts := []contextPart{
		{"System prompt", ui.RGBA(164, 132, 238, 1), l.System},
		{"Tool definitions", ui.RGBA(238, 170, 72, 1), l.Schemas},
		{"Your messages", ui.RGBA(78, 158, 238, 1), user},
		{"Agent replies", ui.RGBA(53, 188, 154, 1), agent},
		{"Tool calls & results", ui.RGBA(233, 119, 155, 1), tools},
	}
	used := max(0, min(u.Size, u.Used))
	var total float64
	for _, p := range parts {
		total += float64(max(0, p.tokens))
	}
	scale := min(.25, float64(used)/max(1, total))
	left := used
	for i, p := range parts {
		parts[i].tokens = min(left, int64(math.Round(float64(max(0, p.tokens))*scale)))
		left -= parts[i].tokens
	}
	return append(parts, contextPart{"Other context", ui.RGBA(99, 190, 207, 1), left}, contextPart{"Unused", ink.Alpha(.13), u.Size - used})
}

func (a *app) capacityGrid(c *ui.Context) {
	u := a.contextUsage()
	if u.Size <= 0 || !u.Reported {
		return
	}
	parts := a.contextParts(u)
	const cols, rows = 25, 8
	grid := ui.Row(c.Key("blocks")).FillWidth().Height(78)
	hot := -1
	if x, y, over := grid.PointerPosition(); over {
		r := grid.Bounds()
		dx, dy := (r.W+2)/cols, (r.H+2)/rows
		col, row := int(x/dx), int(y/dy)
		fraction := min(.999999, float64(x-float32(col)*dx)/float64(dx-2))
		pos := (float64(row*cols+col) + fraction) / (rows * cols)
		for i, p := range parts {
			pos -= float64(p.tokens) / float64(u.Size)
			if pos < 0 {
				hot = i
				grid.Tooltip(p.name)
				break
			}
		}
	}
	ui.Column(c).FillWidth().Gap(2).Children(func() {
		for i, p := range parts {
			if p.tokens == 0 {
				continue
			}
			row := ui.Row(c.Key(p.name)).FillWidth().Height(18).Radius(4).AlignItems(ui.Center).Gap(7).PaddingX(3)
			if row.Hovered() {
				hot = i
			}
			if hot == i {
				row.Background(wash)
			}
			row.Children(func() {
				ui.Row(c).Size(9, 9).Radius(2).Background(p.tint)
				ui.Text(c, p.name).FontSize(12).Grow(1).TextColor(ink)
				prefix := "≈ "
				if i == len(parts)-1 && !u.Estimated {
					prefix = ""
				}
				ui.Text(c, fmt.Sprintf("%s%d tokens", prefix, p.tokens)).FontSize(11).TextColor(muted)
			})
		}
	})
	grid.Draw(func(p *ui.Painter, r ui.Rect) {
		dx, dy := (r.W+2)/cols, (r.H+2)/rows
		var sum int64
		start := 0.0
		for i, part := range parts {
			sum += part.tokens
			end := float64(sum) * cols * rows / float64(u.Size)
			if end <= start {
				continue
			}
			tint := part.tint
			if hot >= 0 && hot != i {
				if i == len(parts)-1 {
					tint = ink.Alpha(.08)
				} else {
					tint = tint.Alpha(.58)
				}
			}
			for j := int(start); float64(j) < end; j++ {
				lo := float32(max(0, start-float64(j)))
				hi := float32(min(1, end-float64(j)))
				cell := ui.Rect{X: r.X + float32(j%cols)*dx + lo*(dx-2), Y: r.Y + float32(j/cols)*dy, W: (hi - lo) * (dx - 2), H: dy - 2}
				p.Fill(cell, tint, min(1.5, cell.W/2))
			}
			start = end
		}
	})
}

func (a *app) usageCard(c *ui.Context, tip ui.Element) {
	tip.Column().Width(292).Radius(14).Padding(8).Background(popoverBG).Border(1, edge).Shadow(0, 6, 18, 0, ui.RGBA(0, 0, 0, .24)).Children(func() {
		a.surface(c, "usageCard", nil, func() { a.component(c, "contextUsage", nil, nil) })
	})
}
