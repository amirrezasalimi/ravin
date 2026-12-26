package desktop

import (
	"crypto/rand"
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"ravin/internal/acp"
)

type accountDialog struct {
	sid, token, query, id, secret string
	logout                        bool
	event                         acp.AccountEvent
	deadline                      time.Time
	linkCopiedUntil               time.Time
}

func (a *app) accountCommand(text string) func() {
	if !acp.Providers[a.key].AccountCommands {
		return nil
	}
	parts := strings.Fields(text)
	if len(parts) == 0 || parts[0] != "/login" && parts[0] != "/logout" {
		return nil
	}
	return func() {
		if a.busy || a.h == nil || len(a.activeTurns) > 0 {
			a.notice, a.noticeUntil = "Wait for the agent to be idle", time.Now().Add(4*time.Second)
			return
		}
		a.draft = ""
		open := func() {
			d := &accountDialog{sid: a.sid, token: "account:" + rand.Text(), logout: parts[0] == "/logout"}
			if len(parts) == 2 {
				d.query = parts[1]
			}
			a.account = d
			a.sendAccount("list")
		}
		if a.sid == "" {
			a.createSession(selection{}, open)
		} else {
			open()
		}
	}
}

func (a *app) sendAccount(action string) {
	d := a.account
	data, _ := json.Marshal(map[string]string{"action": action, "id": d.id, "value": d.secret})
	d.secret = ""
	d.event = acp.AccountEvent{State: "waiting"}
	d.deadline = time.Now().Add(2 * time.Minute)
	if action == "list" {
		d.deadline = time.Now().Add(10 * time.Second)
	}
	h, ok := a.h.(interface {
		ExtensionInput(string, string, string) bool
	})
	if !ok || !h.ExtensionInput(d.sid, d.token, string(data)) {
		d.event.State = "error"
	}
}

func (a *app) accountUpdate(u acp.ExtensionUpdate) {
	d := a.account
	if d == nil || d.token != u.Token || d.sid != u.Session {
		return
	}
	if u.Account == nil {
		d.event = acp.AccountEvent{State: "error"}
		return
	}
	e := *u.Account
	if e.State == "done" {
		a.account = nil
		a.resourcesChanged(a.key, "", false)
		a.notice, a.noticeUntil = "Provider credentials updated", time.Now().Add(3*time.Second)
		return
	}
	if e.State == "prompt" && d.event.State == "browser" {
		e.URL, e.Code = d.event.URL, d.event.Code
	}
	if e.URL != d.event.URL {
		d.linkCopiedUntil = time.Time{}
	}
	d.event = e
}

func (a *app) accountView(c *ui.Context) {
	d := a.account
	open := a.sid == d.sid
	w, h := c.Size()
	ui.DialogBase(c.Key(d), &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, .44))
		panel.Width(min(480, w-32)).Background(popoverBG.Alpha(1)).Radius(14).Padding(18).Gap(12).Children(func() {
			title := "Connect a provider"
			if d.logout {
				title = "Sign out of a provider"
			}
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, title).FontSize(16).Bold().Grow(1).TextColor(ink)
				if action(c.Key("cancel"), "close", "Cancel", false) {
					open = false
				}
			})
			if d.id != "" {
				ui.Text(c, d.id).FillWidth().Bold().TextColor(ink)
			}
			e := d.event
			if e.State == "waiting" || e.State == "browser" {
				if left := time.Until(d.deadline); left > 0 {
					c.After(left)
				} else {
					e.State = "error"
				}
			}
			if link, err := url.Parse(e.URL); err == nil && link.Scheme == "https" && link.Hostname() != "" && link.User == nil {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					if chip(c.Key("browser"), "Open "+link.Hostname()+" ↗").Grow(1).MinWidth(0).Clicked() {
						go mygo.Shell.OpenExternal(e.URL)
					}
					label := "Copy link"
					if left := d.linkCopiedUntil.Sub(c.Now()); left > 0 {
						label = "Copied"
						c.After(left)
					}
					if chip(c.Key("copy-link"), label).Width(90).Shrink(0).Clicked() {
						c.WriteClipboard(e.URL)
						d.linkCopiedUntil = c.Now().Add(2 * time.Second)
					}
				})
			}
			if e.Code != "" {
				ui.Text(c, e.Code).Selectable().Bold().FontSize(18).TextColor(ink)
			}
			if e.Message != "" {
				ui.Text(c, e.Message).FillWidth().Selectable().TextColor(ink)
			}
			switch e.State {
			case "list":
				ui.TextInput(c.Key("filter"), &d.query).FillWidth().Placeholder("Search providers").Height(32)
				ui.Scroll(c.Key("providers")).FillWidth().MaxHeight(min(360, h-210)).Gap(4).Children(func() {
					count := 0
					for _, p := range e.Providers {
						if d.logout && !p.Saved || !strings.Contains(strings.ToLower(p.ID+" "+p.Name), strings.ToLower(strings.TrimSpace(d.query))) {
							continue
						}
						count++
						row := c.Key(p.ID)
						ui.Row(row).FillWidth().AlignItems(ui.Center).Gap(6).PaddingY(4).Children(func() {
							ui.Column(row).Grow(1).MinWidth(0).Children(func() {
								ui.Text(row, p.ID).Bold().TextColor(ink).FontSize(13)
								label := p.Name
								if p.Saved {
									label = "Saved login"
								}
								if label != "" && label != p.ID {
									ui.Text(row, label).TextColor(muted).FontSize(12)
								}
							})
							if d.logout {
								if flat(row.Key("logout"), "Sign out").Clicked() {
									d.id = p.ID
									d.event.State = "confirm"
								}
								return
							}
							if p.OAuth && chip(row.Key("oauth"), "Sign in").Clicked() {
								d.id = p.ID
								a.sendAccount("oauth")
							}
							if p.APIKey && flat(row.Key("api"), "API key").Clicked() {
								d.id = p.ID
								a.sendAccount("apiKey")
							}
						})
					}
					if count == 0 {
						ui.Text(c, "No matching providers").TextColor(muted)
					}
				})
				ui.Text(c, "Pi manages saved logins. Only connect providers you trust.").FontSize(12).FillWidth().TextColor(muted)
			case "confirm":
				ui.Text(c, "Remove this saved login from Pi and Pi-Bolt? Environment variables and configuration files won’t change.").FillWidth().TextColor(ink)
				if ui.PrimaryButton(c.Key("confirm"), "Confirm sign out").Background(danger).Clicked() {
					a.sendAccount("logout")
				}
			case "select":
				ui.Scroll(c.Key("choices")).FillWidth().MaxHeight(min(320, h-220)).Gap(8).Children(func() {
					for _, option := range e.Options {
						if ui.Button(c.Key(option.ID), option.Label).FillWidth().Height(36).Clicked() {
							d.secret = option.ID
							a.sendAccount("answer")
						}
					}
				})
			case "prompt":
				field := ui.TextInput(c.Key("answer"), &d.secret).Password().FillWidth().Height(34)
				if (ui.PrimaryButton(c.Key("continue"), "Continue").Disabled(d.secret == "").Clicked() || field.Submitted()) && d.secret != "" {
					a.sendAccount("answer")
				}
			case "browser":
				ui.Text(c, "Waiting for browser authorization…").TextColor(muted)
			case "waiting":
				ui.Text(c, "Waiting for Pi…").TextColor(muted)
			default:
				ui.Text(c, "Pi couldn’t complete this request. Close this dialog and try again.").FillWidth().TextColor(danger)
			}
		})
	})
	if !open {
		d.secret = ""
		a.sendAccount("cancel")
		a.account = nil
	}
}
