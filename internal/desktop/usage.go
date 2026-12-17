package desktop

import (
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
	style := *c.Theme()
	style.TooltipDelay = 150 * time.Millisecond
	ui.Themed(c.Key("context"), &style).Background(clear).Size(24, 24).Children(func() {
		anchor := ui.Row(c.Key(a.tabs[a.current].key)).Size(24, 24).Center().Radius(8).Focusable().Label("Context usage")
		if anchor.Hovered() {
			anchor.Background(wash)
		}
		shown := fraction
		if !a.reducedMotion {
			shown = anchor.Animate("used", fraction, 160*time.Millisecond)
		}
		drawRing(anchor, shown, color)
		ui.TooltipBase(c, anchor, func(tip ui.Element) {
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

func (a *app) usageCard(c *ui.Context, tip ui.Element) {
	tip.Column().Width(248).Radius(12).Padding(4).Background(popoverBG).Border(1, edge).Shadow(0, 6, 18, 0, ui.RGBA(0, 0, 0, .24)).Children(func() {
		a.surface(c, "usageCard", nil, func() { a.component(c, "contextUsage", nil, nil) })
	})
}
