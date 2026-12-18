package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// Targets live only for the current frame. A pointer over another pane takes
// precedence over the keyboard focus left in a composer or editor.
type panelZoom struct {
	hover, focus *int
	delta        int
	reset        bool
}

func (z *panelZoom) target(box ui.Element, level *int) {
	if box.Hovered() {
		z.hover = level
	}
	if box.FocusWithin() {
		z.focus = level
	}
}

// Store steps relative to 100% so old workspaces default to normal size.
func clampZoom(level int) int { return min(10, max(-5, level)) }

func (a *app) applyPanelZoom(c *ui.Context) {
	z := a.zoom
	a.zoom = panelZoom{}
	level := z.hover
	if level == nil {
		level = z.focus
	}
	if level == nil {
		return
	}
	switch {
	case c.Shortcut(ui.Cmd, ui.KeyEqual), c.Shortcut(ui.Cmd|ui.Shift, ui.KeyEqual):
		z.delta++
	case c.Shortcut(ui.Cmd, ui.KeyMinus):
		z.delta--
	case c.Shortcut(ui.Cmd, ui.Key0):
		z.reset = true
	}
	next := clampZoom(*level + z.delta)
	if z.reset {
		next = 0
	}
	if next != *level {
		*level = next
		a.workspaceDirty = true
		c.After(0)
	}
}

func (a *app) zoomReset(c *ui.Context, level *int) {
	if *level != 0 && iconAction(c, "refresh", fmt.Sprintf("Reset zoom (%d%%)", 100+10**level), false, 22, 14) {
		*level = 0
		a.workspaceDirty = true
		c.After(0)
	}
}

func zoomContent(c *ui.Context, level int, draw func()) {
	// Compensate for the paint transform in layout so wrapping, scrolling
	// and hit testing still use the entire available viewport.
	scale := float32(100+level*10) / 100
	ui.Column(c.Key("zoom")).WidthPercent(100/scale).HeightPercent(100/scale).
		Shrink(0).AlignSelf(ui.Start).TransformOrigin(0, 0).Scale(scale, scale).Children(draw)
}
