package desktop

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"ravin/internal/acp"
)

func serverDialog(c *ui.Context, card *extensionCard, panel *acp.ServerPanel, send func(string) bool) {
	if panel.Discard {
		ui.Row(c.Key("discard")).FillWidth().AlignItems(ui.Center).Gap(8).Wrap().Children(func() {
			ui.Text(c, "Discard unsaved changes?").FontWeight(600).Grow(1)
			if flat(c.Key("discard"), "Discard changes").Clicked() {
				send("y")
			}
			if chip(c.Key("cancel"), "Keep editing").Clicked() || c.Shortcut(0, ui.KeyEscape) {
				send("\x1b")
			}
		})
		return
	}
	ui.Row(c.Key("title")).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, "MCP servers").FontWeight(600).FontSize(15).TextColor(ink).Grow(1)
		if panel.Info != "" && flat(c.Key("info"), "Details").Clicked() {
			card.details = !card.details
		}
		if panel.CanImport && flat(c.Key("import"), "Import sign-ins").Clicked() {
			send("\x10")
		}
		if flat(c.Key("close"), "Close").Clicked() {
			send("\x1b")
		}
	})
	ui.Row(c.Key("filter")).FillWidth().Gap(8).AlignItems(ui.Center).Background(wash).PaddingX(10).Radius(10).Children(func() {
		glyph(c, "search").Size(15, 15).TextColor(muted)
		ui.TextInput(c.Key("query"), &card.input).AutoFocus().Label("Search servers and visible tools").Placeholder("Search servers and visible tools").FontSize(13).Grow(1).MinWidth(0).Height(35).Background(clear).Border(0, clear).FocusRing(false).OnTextKey(func(k ui.TextKey) bool {
			if k.Key != ui.KeyEscape {
				return false
			}
			if card.input != "" {
				card.input = ""
			} else {
				send("\x1b")
			}
			return true
		})
		if card.input != "" && flat(c.Key("clear"), "Clear").Clicked() {
			card.input = ""
		}
	})
	query := strings.ToLower(strings.TrimSpace(card.input))
	ui.Scroll(c.Key("list")).FillWidth().MaxHeight(300).Children(func() {
		ui.Column(c).FillWidth().Gap(4).Children(func() {
			if card.details {
				ui.Text(c.Key("info"), panel.Info).FontSize(12).TextColor(muted).FillWidth().Selectable()
			}
			if panel.Notice != "" {
				ui.Text(c, panel.Notice).FontSize(12).TextColor(muted).FillWidth().Selectable()
			}
			shown := 0
			for i, r := range panel.Rows {
				if !strings.Contains(strings.ToLower(r.Server+" "+r.Tool+" "+r.Detail), query) {
					continue
				}
				shown++
				action := func(key string) {
					data, _ := json.Marshal([]any{i, r.Server, r.Tool, key})
					send("\x00mcp:" + string(data))
				}
				row := c.Key(i)
				if r.Tool != "" {
					ui.Row(row).FillWidth().Padding(6, 12, 6, 24).AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
							name := r.Tool
							if query != "" {
								name = r.Server + " / " + name
							}
							ui.Text(c, name).FontSize(13).TextColor(ink).SingleLine().FillWidth()
							ui.Text(c, r.Detail).SingleLine().FillWidth().FontSize(12).TextColor(muted).Tooltip(r.Detail)
						})
						direct := r.Direct
						ui.Switch(c.Key("direct"), &direct).Label("Expose " + r.Tool + " directly").OnClick(func() { action(" ") })
					})
					continue
				}
				ui.Column(row).FillWidth().Gap(6).Padding(8, 10).Radius(10).Background(windowBG).Children(func() {
					status := r.Status
					if r.Disabled {
						status = "disabled"
					} else if status == "needs-auth" {
						status = "Sign-in required"
					} else if status == "idle" && !r.Cached {
						status = "Not cached"
					}
					color := muted
					if status == "failed" || status == "blocked" {
						color = ui.Hex("#db7959")
					}
					if status == "connected" {
						color = c.Theme().Accent
					}
					ui.Row(c.Key("server")).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
						label := "▸  " + r.Server
						if r.Expanded {
							label = "▾  " + r.Server
						}
						if flat(c.Key("expand"), label).FontSize(14).FontWeight(550).Disabled(r.Disabled || r.Status == "blocked" || panel.AuthOnly || r.Status == "needs-auth").Clicked() {
							action("\r")
						}
						ui.Text(c, status).TextColor(color).FontSize(11).Background(color.Alpha(.12)).Radius(8).Padding(3, 7)
						ui.Row(c).Grow(1)
						if r.Count > 0 {
							ui.Text(c, fmt.Sprintf("%d of %d direct", r.DirectCount, r.Count)).FontSize(12).TextColor(muted)
						}
					})
					if r.Detail != "" {
						ui.Text(c, r.Detail).FontSize(12).FillWidth().TextColor(muted).Selectable()
					}
					if r.Expanded && r.Count == 0 {
						ui.Text(c, "No tools available. Reconnect to refresh the list.").FontSize(12).TextColor(muted)
					}
					if r.Status != "blocked" {
						ui.Row(c.Key("actions")).FillWidth().AlignItems(ui.Center).Gap(6).Wrap().Children(func() {
							if !r.Disabled {
								if chip(c.Key("connect"), "Reconnect").Disabled(r.Status == "connecting").Clicked() {
									action("\x12")
								}
								if flat(c.Key("sign"), "Sign in").Clicked() {
									action("\x01")
								}
							}
							if !panel.AuthOnly {
								if r.Count > 0 && !r.Disabled {
									label := "Make all direct"
									if r.DirectCount == r.Count {
										label = "Clear direct tools"
									}
									if flat(c.Key("toggle"), label).Clicked() {
										action(" ")
									}
								}
								ui.Row(c).Grow(1)
								label := "Disable"
								if r.Disabled {
									label = "Enable"
								}
								if flat(c.Key("enabled"), label).Clicked() {
									action("\x04")
								}
							}
						})
					}
				})
			}
			if shown == 0 {
				ui.Text(c, "No matching servers or tools").FontSize(13).TextColor(muted).Padding(12)
			}
		})
	})
	if panel.Dirty {
		ui.Row(c.Key("save")).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Unsaved changes").FontSize(12).TextColor(muted).Grow(1)
			if ui.PrimaryButton(c.Key("apply"), "Save changes").Clicked() {
				send("\x13")
			}
		})
	}
}
