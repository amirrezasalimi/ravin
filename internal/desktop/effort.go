package desktop

import (
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"ravin/internal/acp"
)

// A 6x8 pixel grid with increasing density up to the selected stop.
var patterns = [][7]byte{{0, 0, 0, 4, 0, 0, 0}, {0, 0, 0, 31, 0, 0, 0}, {0, 4, 4, 31, 4, 4, 0}, {17, 10, 4, 31, 4, 10, 17}, {10, 31, 10, 10, 31, 10, 0}, {14, 17, 17, 14, 17, 17, 14}, {31, 21, 31, 21, 31, 21, 31}}

func (a *app) effortSlider(c *ui.Context, s acp.Selector) {
	n := len(s.Options)
	idx := 0
	for i, v := range s.Options {
		if v.Value == s.CurrentValue {
			idx = i
		}
	}
	ui.Text(c, "REASONING").TextColor(faint).FontSize(11)
	idxShown := idx
	if a.dragEffort {
		idxShown = min(n-1, max(0, int(math.Round(a.effort))))
	}
	ui.Text(c, s.Options[idxShown].Name).TextColor(ink).FontWeight(500).FontSize(12)
	if n < 2 {
		return
	}
	slider := ui.SliderBase(c.Key(s.ID), &a.effort, 0, float64(n-1)).Step(1).FillWidth().Height(24).PaddingX(11).Label("Reasoning").Disabled(a.busy)
	// Changed applies pending input to the binding. Sync from ACP only when idle.
	changed := slider.Changed() || a.dragEffort
	if !changed && !a.busy {
		a.effort = float64(idx)
	}
	a.dragEffort = slider.Pressed() || slider.Dragging()
	current := min(n-1, max(0, int(math.Round(a.effort))))
	if changed && !a.dragEffort && current != idx && !a.busy {
		a.configure(s, s.Options[current])
	}
	fraction := slider.Animate("effort", float32(current)/float32(n-1), 140*time.Millisecond)
	level := strings.ToLower(s.Options[current].Value)
	col := ui.RGB(193, 139, 220)
	switch level {
	case "low", "minimal":
		col = ui.RGB(104, 204, 180)
	case "medium":
		col = ui.RGB(132, 164, 237)
	case "max", "xhigh":
		col = ui.RGB(242, 140, 175)
	}
	now := c.Now().UnixMilli()
	c.After(time.Second / 12)
	slider.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, ui.RGB(8, 8, 10), 3)
		x := r.X + 11 + fraction*(r.W-22)
		for j := 0; j < 3; j++ {
			for i := 0; float32(i*6)+r.X < x; i++ {
				u := float64(i*6) / float64(x-r.X)
				noise := math.Sin(float64(i)*.72 + float64(j)*3 - float64(now)*.002)
				k := min(6, max(0, int((u+.1*noise)*(3.4+float64(fraction)*3))))
				for y, row := range patterns[k] {
					for b := 0; b < 5; b++ {
						if row&(1<<b) != 0 {
							p.Fill(ui.Rect{X: r.X + float32(i*6+b), Y: r.Y + float32(j*8+y), W: 1, H: 1}, col.Alpha(.42+float32(u)*.48), 0)
						}
					}
				}
			}
		}
		p.Fill(ui.Rect{X: x - 9, Y: r.Y, W: 18, H: 24}, col, 3)
		p.Fill(ui.Rect{X: x - 7, Y: r.Y + 2, W: 14, H: 20}, ui.RGB(235, 232, 240), 2)
		p.Fill(ui.Rect{X: x - 1, Y: r.Y + 7, W: 2, H: 10}, ui.RGB(28, 26, 31), 1)
	})
}
