package desktop

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"ravin/internal/acp"
)

type quotaState struct {
	key, dir, model      string
	data                 acp.Quota
	open, loading, focus bool
	edit, label, problem string
	updated              time.Time
}

// Only native account controls can initiate mutations. Never expose credential
// identifiers or connection labels to the UI scripting VM.
func (a *app) loadQuota(q *quotaState, change func(context.Context) error) {
	if q.loading {
		return
	}
	read := acp.Providers[q.key].Quota
	q.loading, q.problem = true, ""
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 35*time.Second)
		defer cancel()
		var err error
		if change != nil {
			err = change(ctx)
		}
		var data acp.Quota
		changed := change != nil && err == nil
		if err == nil {
			data, err = read(ctx, q.dir, q.model)
			// Providers may put the active account first. Keep rows stable
			// across switches and renames without changing the active flag.
			slices.SortStableFunc(data.Accounts, func(a, b acp.Account) int {
				return strings.Compare(a.ID, b.ID)
			})
		}
		a.update(func() {
			if a.quota != q {
				if changed && a.quota != nil {
					a.quota.updated = time.Time{}
				}
				return
			}
			q.loading, q.updated = false, time.Now()
			if changed {
				q.edit = ""
			}
			if err != nil {
				if change != nil && !changed {
					q.problem = "Account update failed. " + err.Error()
				} else {
					q.data = acp.Quota{}
					q.problem = "Could not refresh quota. " + err.Error()
				}
				return
			}
			q.data = data
		})
	}()
}

func (a *app) quotaRing(c *ui.Context) {
	spec := acp.Providers[a.key]
	if spec.Quota == nil || a.h == nil {
		return
	}
	model := a.contextUsage().Model
	if a.sid == "" {
		model = a.newChatModel().Value
	}
	q := a.quota
	if q == nil || q.key != a.key || q.model != model || q.dir != a.cwd {
		q = &quotaState{key: a.key, model: model, dir: a.cwd}
		// A passive split can have a different project or model. Drawing its
		// ring must not replace the focused chat's pending request or editor.
		if !a.passiveChat {
			a.quota = q
		}
	}
	if !a.passiveChat && model != "" && q.edit == "" && !q.loading && time.Since(q.updated) > time.Minute && a.focused && !a.busy {
		a.loadQuota(q, nil)
	}
	left := 100.0
	for _, m := range q.data.Meters {
		left = min(left, max(0, m.Remaining))
	}
	color := widgetColor("mint")
	tip := "Provider quota"
	if len(q.data.Meters) == 0 {
		left = 0
	} else {
		tip = fmt.Sprintf("%.0f%% quota remaining", left)
		if left <= 10 {
			color = danger
		} else if left <= 25 {
			color = warning
		}
	}
	anchor := ui.Row(c.Key("ring")).Size(24, 24).Center().Radius(8).Focusable().Cursor(ui.CursorPointer).Label("Provider quota").Tooltip(tip)
	if anchor.Hovered() || (!a.passiveChat && q.open) {
		anchor.Background(wash)
	}
	shown := float32(left / 100)
	if !a.reducedMotion {
		shown = anchor.Animate("quota", shown, 180*time.Millisecond)
	}
	drawRing(anchor, shown, color)
	if len(q.data.Meters) == 0 {
		anchor.Children(func() { ui.Text(c, "·").FontSize(13).TextColor(muted) })
	} else if left == 0 {
		anchor.Children(func() { ui.Text(c, "!").FontSize(10).TextColor(danger) })
	}
	if a.passiveChat {
		return
	}
	if anchor.Clicked() {
		q.open = !q.open
		if q.open && time.Since(q.updated) > 15*time.Second {
			a.loadQuota(q, nil)
		}
	}
	if !q.open {
		q.edit = ""
		return
	}
	ui.PopoverBase(c.Key("panel"), anchor, &q.open, func(panel ui.Element) {
		panel.AttachTo(anchor, ui.AnchorTopRight, ui.AnchorBottomRight).MarginBottom(7).Column().Width(298).Padding(14).Radius(15).Gap(10).Background(popoverBG).Border(1, edge).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, .26)).Children(func() {
			meters := make([]props, 0, len(q.data.Meters))
			for _, m := range q.data.Meters {
				reset := ""
				if m.ResetsAt > 0 {
					reset = time.UnixMilli(m.ResetsAt).Local().Format("Jan 2 · 15:04")
				}
				meters = append(meters, props{"label": m.Label, "remaining": m.Remaining, "reset": reset})
			}
			data := props{"provider": q.data.Provider, "model": q.model, "meters": meters, "loading": q.loading, "note": q.data.Note}
			a.surface(c, "quotaCard", data, func() {
				a.component(c, "providerQuota", data, parts{
					"refresh": func(widget) {
						if iconAction(c.Key("reload"), "refresh", "Refresh quota", q.loading, 22, 14) {
							a.loadQuota(q, nil)
						}
					},
					"accounts": func(widget) { a.quotaAccounts(c.Key("accounts"), q, spec) },
				})
			})
			if q.problem != "" {
				ui.Text(c, q.problem).FillWidth().MaxLines(4).FontSize(12).TextColor(danger).Selectable()
			}
		})
	})
}

func (a *app) switchAccount(q *quotaState, spec acp.Provider, accountID string) {
	conn, h := a.connection, a.h
	a.cancelLatest()
	a.taskThen(func() error {
		if err := spec.ActivateAccount(a.ctx, q.dir, accountID, q.model); err != nil {
			return fmt.Errorf("account update failed: %w", err)
		}
		// ACP caches the model catalog per directory. Credential changes
		// don't necessarily publish a catalog update to the running client.
		h.Close()
		return nil
	}, func() {
		// Never reuse the closed transport, even for adapters without Disconnected.
		conn.h = nil
		conn.models = make(map[string][]acp.Choice)
		conn.settings, conn.commands = nil, nil
		conn.compactModel = nil
		for i := range conn.tabs {
			t := &conn.tabs[i]
			if t.id == "" || t.kind != "" {
				continue
			}
			// Resume from the provider's session selection, not cached IDs.
			t.choice = selection{}
			if t.problem == t.promptProblem {
				t.problem = ""
			}
			t.promptProblem = ""
			if conn.caps.Resume && spec.History != nil && !t.cold {
				// Preserve local failed prompts, queue and drafts across rebind.
				if t.pages == nil {
					t.pages = &historyPages{loaded: true}
				}
				t.pages.ready, t.pages.queued, t.pages.resumeError = false, "", ""
			} else {
				t.cold = true
			}
		}
		a.quota, a.picker = nil, ""
		a.notice, a.noticeUntil = "Account switched. Reconnecting…", time.Now().Add(3*time.Second)
		a.connect(conn.key)
	})
}

func (a *app) quotaAccounts(c *ui.Context, q *quotaState, spec acp.Provider) {
	if len(q.data.Accounts) == 0 {
		return
	}
	ui.Divider(c)
	ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
		ui.Text(c, "Accounts").Grow(1).FontSize(11).TextColor(muted)
		if url := q.data.UsageURL; strings.HasPrefix(url, "https://") {
			link := ui.Row(c.Key("usage-link")).Focusable().Cursor(ui.CursorPointer).Label("Open usage dashboard").Tooltip(url)
			link.Children(func() {
				ui.Text(c, "View usage ↗").FontSize(11).TextColor(widgetColor("azure"))
			})
			if link.Clicked() {
				go mygo.Shell.OpenExternal(url)
			}
		}
	})
	disabled := a.busy || q.loading || a.resuming != nil || a.loading != nil || len(a.activeTurns) != 0
	draw := func() {
		for i, account := range q.data.Accounts {
			row := c.Key(i)
			ui.Row(row).FillWidth().Height(30).Shrink(0).Gap(5).AlignItems(ui.Center).Children(func() {
				if q.edit != "" && q.edit == account.ID {
					field := ui.TextInput(row.Key("name"), &q.label).Grow(1).MinWidth(0).Height(27).FontSize(12).Label("Account name").Disabled(q.loading)
					if q.focus {
						field.Focus().SetTextSelection(0, len([]rune(q.label)))
						q.focus = false
					}
					label := strings.TrimSpace(q.label)
					blocked := disabled || label == "" || label == account.Label
					save := iconAction(row, "check", "Save account name", blocked, 22, 13)
					if (field.Submitted() || save) && !blocked {
						a.loadQuota(q, func(ctx context.Context) error { return spec.RenameAccount(ctx, q.dir, account.ID, label) })
					}
					if iconAction(row, "close", "Cancel rename", q.loading, 22, 13) {
						q.edit = ""
					}
					return
				}
				canSwitch := !disabled && !account.ReadOnly && !account.Active && account.ID != "" && spec.ActivateAccount != nil
				button := ui.Row(row.Key("activate")).Grow(1).MinWidth(0).Height(28).Radius(7).AlignItems(ui.Center).PaddingX(6).Gap(5).Label(account.Label).Tooltip(account.Label)
				if canSwitch {
					button.Focusable().Cursor(ui.CursorPointer).Tooltip("Make active for this provider")
					if button.Hovered() {
						button.Background(wash)
					}
				}
				if account.Active {
					button.Background(widgetColor("mint").Alpha(.11))
				}
				button.Children(func() {
					ui.Text(row, account.Label).Grow(1).MinWidth(0).FontSize(12).TextColor(ink).MaxLines(1).Ellipsis("…")
					if account.Active {
						ui.Text(row, "Active").FontSize(11).TextColor(widgetColor("mint"))
					}
				})
				if canSwitch && button.Clicked() {
					q.edit = ""
					a.switchAccount(q, spec, account.ID)
				}
				if !account.ReadOnly && account.ID != "" && spec.RenameAccount != nil && iconAction(row, "pen", "Rename account", disabled, 22, 13) {
					q.edit, q.label, q.focus = account.ID, account.Label, true
				}
			})
			if len(account.Meters) == 0 && account.Note != "" {
				ui.Text(row, account.Note).PaddingX(6).Height(18).Shrink(0).FontSize(11).TextColor(muted)
			}
			for j, m := range account.Meters {
				color := widgetColor("mint")
				if m.Remaining <= 10 {
					color = danger
				} else if m.Remaining <= 25 {
					color = warning
				}
				ui.Row(row.Key(fmt.Sprintf("meter-%d", j))).FillWidth().Height(18).Shrink(0).PaddingX(6).Children(func() {
					ui.Text(row, fmt.Sprintf("%s · %.0f%% left", m.Label, m.Remaining)).Grow(1).FontSize(11).TextColor(color)
					if m.ResetsAt > 0 {
						ui.Text(row, time.UnixMilli(m.ResetsAt).Local().Format("Resets Jan 2 15:04")).FontSize(11).TextColor(muted)
					}
				})
			}
		}
	}
	height := 0
	for _, account := range q.data.Accounts {
		height += 32 + 18*len(account.Meters)
		if len(account.Meters) == 0 && account.Note != "" {
			height += 18
		}
	}
	if height > 160 {
		ui.Scroll(c.Key("list")).FillWidth().Height(158).Children(draw)
	} else {
		ui.Column(c).FillWidth().Gap(2).Children(draw)
	}
}
