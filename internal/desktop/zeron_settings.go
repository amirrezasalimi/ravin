package desktop

import (
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo/ui"
	"ravin/internal/plugins"
	"strconv"
	"strings"
)

func (a *app) packageSettings(c *ui.Context, p plugins.Package) {
	var statuses map[string]struct{ Badge, Text string }
	if raw, err := a.lua.Run(`return ravin.settingStatus(...)`, "setting status", p.ID); err == nil && raw != "[]" {
		_ = json.Unmarshal([]byte(raw), &statuses)
	}
	section := ""
	for _, s := range p.Settings {
		row := c.Key(s.ID)
		if section != s.Section {
			section = s.Section
			if section != "" {
				ui.Text(row, section).FontSize(12).Bold().TextColor(muted)
			}
		}
		value := p.Values[s.ID]
		save := func(v any) {
			if err := a.lua.SetSetting(a.configDir, p.ID, s.ID, v); err != nil {
				a.scriptError = err.Error()
			}
		}
		desc := s.Description
		if status, ok := statuses[s.ID]; ok {
			desc = strings.TrimSpace(desc + "\n" + status.Badge + " " + status.Text)
		}
		if s.Unit != "" {
			desc = strings.TrimSpace(desc + " " + s.Unit)
		}
		setting(row, s.Label, desc, func() {
			switch s.Kind {
			case "switch":
				on := value.(bool)
				if ui.Switch(row.Key("switch"), &on).Label(s.Label).Changed() {
					save(on)
				}
			case "choice":
				ui.ScrollHorizontal(row.Key("choices")).MaxWidth(280).Height(32).Gap(4).Children(func() {
					for i, o := range s.Options {
						if chip(row.Key(i), o.Label).Tooltip(o.Description).Disabled(value == o.Value).Clicked() {
							save(o.Value)
						}
					}
				})
			case "number", "text":
				box := ui.Row(row.Key("editor")).Width(235).Gap(5).AlignItems(ui.Center)
				initial := fmt.Sprint(value)
				draft := ui.Local(box, "draft", func() string { return initial })
				box.Children(func() {
					field := ui.TextInput(row.Key("field"), draft).Label(s.Label).Placeholder(s.Placeholder).Grow(1).MinWidth(0).Height(28)
					commit := chip(row.Key("save"), "Save").Disabled(initial == *draft).Clicked()
					if commit || field.Submitted() {
						if s.Kind == "number" {
							n, err := strconv.ParseFloat(strings.TrimSpace(*draft), 64)
							if err != nil {
								a.scriptError = "Enter a number for " + s.Label
								return
							}
							save(n)
						} else {
							save(*draft)
						}
					}
				})
			}
		})
	}
}
