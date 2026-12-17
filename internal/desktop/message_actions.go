package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"

	"ravin/internal/acp"
)

const actionHeight = 32

func messageButton(c *ui.Context, name, label string, disabled bool) bool {
	b := ui.Row(c.Key(label)).Size(24, 24).Center().Radius(6).Focusable().Label(label).Tooltip(label).Cursor(ui.CursorPointer).Disabled(disabled)
	switch {
	case disabled:
		b.Opacity(.4)
	case b.Pressed():
		b.Background(ink.Alpha(.14))
	case b.Hovered():
		b.Background(wash)
	}
	b.Children(func() {
		glyph(c, name).Size(14, 14).TextColor(muted)
	})
	return b.Clicked() && !disabled
}

func (a *app) messageActions(c *ui.Context, i int, m acp.Event, show bool) {
	mine := m.Role == "You"
	lane := ui.Row(c).FillWidth().Height(actionHeight).PaddingTop(8).AlignItems(ui.Center).Gap(8)
	if mine {
		lane.Justify(ui.End)
	}
	if !show {
		return
	}
	copied := ui.Local(lane, "copied", func() time.Time { return time.Time{} })
	retry := mine && m.FailedPrompt && !a.busy && i < len(a.messages)
	if retry {
		for _, later := range a.messages[i+1:] {
			if later.Role == "You" || later.Role == "Agent" {
				retry = false
				break
			}
		}
	}
	lane.Children(func() {
		ui.Row(c.Key("buttons")).AlignItems(ui.Center).Gap(8).Transition(ui.ElementTransition{Duration: 150 * time.Millisecond, Enter: &ui.Motion{Opacity: 0}}).Children(func() {
			a.component(c, "messageActions", props{"mine": mine, "retry": retry, "role": m.Role, "id": m.MessageID, "text": m.Text, "generation": m.Generation}, parts{
				"time": func(widget) {
					if !m.At.IsZero() {
						local := m.At.Local()
						ui.Text(c, local.Format("15:04")).FontSize(12).TextColor(muted.Alpha(.55)).Tooltip(local.Format("Mon, 2 Jan 2006 · 15:04:05 MST"))
					}
				},
				"copy": func(widget) {
					icon := "copy"
					if c.Now().Before(*copied) {
						icon = "check"
					}
					if messageButton(c, icon, "Copy message", false) {
						c.WriteClipboard(m.Text)
						*copied = c.Now().Add(1200 * time.Millisecond)
						c.After(0)
						c.After(1200 * time.Millisecond)
					}
				},
				"regenerate": func(widget) {
					if (m.Role == "Agent" || retry) && a.editor != nil && a.caps.Load && messageButton(c, "regenerate", "Regenerate response", a.busy) {
						a.regenerate(i)
					}
				},
				"edit": func(widget) {
					if a.editor != nil && a.caps.Load && mine && messageButton(c, "pen", "Edit message", a.busy) {
						a.branchAt(i, true)
						c.After(0)
					}
				},
				"branch": func(widget) {
					if a.editor != nil && a.caps.Load && a.caps.Fork && messageButton(c, "fork", "Fork through this message", a.busy) {
						a.branchAt(i, false)
					}
				},
				"fork": func(widget) {
					if a.caps.Fork && messageButton(c, "fork", "Fork session", a.busy) {
						a.fork(nil, 0, "")
					}
				},
			})
		})
	})
}
