package desktop

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"ravin/internal/acp"
)

type resourceSettingsState struct {
	popular                     bool
	catalog                     *catalog
	market                      bool
	provider, dir, section      string
	project, loading, adding    bool
	list                        acp.ResourceList
	filter, name, body, problem string
	pending, verb               string
}

func (a *app) loadResources(change func() error) {
	s := &a.resources
	if s.loading || a.update == nil {
		return
	}
	cfg := acp.Providers[s.provider].Resources
	dir, project, skills := s.dir, s.project, s.section == "Skills"
	s.loading = true
	s.problem = ""
	s.pending = ""
	go func() {
		var err error
		if change != nil {
			err = change()
		}
		var list acp.ResourceList
		if err == nil {
			list, err = cfg.List(dir, project, skills)
		}
		a.update(func() {
			s.loading = false
			if err != nil {
				s.problem = err.Error()
				return
			}
			s.list = list
			s.adding = false
			s.name = ""
			s.body = ""
		})
	}()
}

func (a *app) resourceSettings(c *ui.Context) {
	s := &a.resources
	selectView := func(provider string, project bool) {
		if s.loading {
			return
		}
		*s = resourceSettingsState{provider: provider, dir: a.cwd, project: project, section: a.section, market: s.market, popular: s.popular && s.section == a.section}
		a.loadResources(nil)
	}
	if s.section != a.section || s.dir != a.cwd {
		key := s.provider
		if key == "" {
			key = a.key
		}
		selectView(key, s.project)
	}
	if s.loading {
		ui.Text(c, "Loading settings…").Padding(16).TextColor(muted)
		return
	}
	list := s.list
	locked := a.busy || len(a.activeTurns) > 0
	ui.Row(c).FillWidth().Padding(14, 16, 12, 16).Gap(5).AlignItems(ui.Center).Children(func() {
		option := func(id, label string, selected bool) bool {
			b := flat(c.Key(id), label)
			if selected {
				b.Background(wash).TextColor(c.Theme().Accent).Bold()
			}
			return b.Clicked() && !selected
		}
		for _, key := range slices.Sorted(maps.Keys(acp.Providers)) {
			label := acp.Providers[key].Name
			b := ui.Row(c.Key(key)).Height(28).PaddingX(7).Gap(6).AlignItems(ui.Center).Radius(7).Focusable().Cursor(ui.CursorPointer).Label(label)
			color := ink
			if b.Hovered() || s.provider == key {
				b.Background(wash)
			}
			if s.provider == key {
				color = c.Theme().Accent
			}
			b.Children(func() {
				glyph(c, a.lua.Adapters[key].Icon).Size(15, 15).TextColor(color)
				t := ui.Text(c, label).FontSize(12).TextColor(color)
				if s.provider == key {
					t.Bold()
				}
			})
			if b.Clicked() && s.provider != key {
				selectView(key, s.project)
			}
		}
		ui.Row(c).Grow(1)
		if option("global", "Global", !s.project) {
			selectView(s.provider, false)
		}
		if option("project", "Project", s.project) {
			selectView(s.provider, true)
		}
		if action(c, "refresh", "Refresh list", false) {
			selectView(s.provider, s.project)
		}
	})
	if s.loading {
		return
	}
	if s.problem != "" {
		ui.Text(c, s.problem).FillWidth().Padding(0, 16, 14, 16).TextColor(danger).Selectable()
	}
	if list.Target == "" {
		return
	}
	noun := "server"
	if list.Skills {
		noun = "skill"
	}
	ui.Column(c).FillWidth().Padding(0, 16, 16, 16).Gap(6).Children(func() {
		ui.Text(c, list.Target).FillWidth().TextColor(muted).FontSize(12).Selectable()
		hint := acp.Providers[s.provider].Resources.Hint
		if list.Skills {
			hint = "Disabling moves a skill outside the skills folder. Shared skills affect other agents too."
		}
		if locked {
			hint = "Wait for active chats to finish before making changes."
		}
		ui.Text(c, hint).FillWidth().TextColor(muted).FontSize(12)
	})
	if s.adding {
		a.resourceForm(c, noun, locked)
		return
	}
	ui.Row(c).FillWidth().Padding(0, 16, 12, 16).Gap(6).AlignItems(ui.Center).Children(func() {
		for i, label := range []string{"Installed", "Marketplace"} {
			b := flat(c.Key(label), label)
			if s.market == (i == 1) {
				b.Background(wash).TextColor(c.Theme().Accent).Bold()
			} else if b.Clicked() {
				s.market = i == 1
				s.catalog = nil
				s.pending = ""
				s.filter = ""
			}
		}
	})
	ui.Row(c).FillWidth().Padding(0, 16, 16, 16).Border(0, edge).BorderWidth(0, 0, 1, 0).Gap(10).AlignItems(ui.Center).Children(func() {
		field := ui.TextInput(c.Key("filter"), &s.filter).Grow(1).MinWidth(0).Placeholder("Search " + noun + "s").Height(30)
		if s.market {
			if chip(c.Key("search"), "Search").Clicked() || field.Submitted() {
				a.searchMarket(false)
			}
		} else if chip(c.Key("add"), "Add "+noun).Disabled(locked).Clicked() {
			s.adding = true
			s.pending = ""
			s.body = list.Example(false)
		}
	})
	if s.market {
		a.marketplace(c.Key("market"), locked)
		return
	}
	shown := 0
	for _, r := range list.Items {
		if !strings.Contains(strings.ToLower(r.Name+" "+r.Detail), strings.ToLower(s.filter)) {
			continue
		}
		shown++
		id := r.Path + "\x00" + r.Name
		row := c.Key(id)
		detail := r.Detail
		if r.Shared {
			detail += " · Shared"
		}
		if !list.Skills {
			detail += " · " + filepath.Base(filepath.Dir(r.Path)) + "/" + filepath.Base(r.Path)
		}
		if !r.Enabled {
			detail += " · Disabled"
		}
		change := func(remove bool) {
			a.loadResources(func() error { return list.Change(r, remove, mygo.Shell.TrashItem) })
		}
		setting(row, r.Name, detail, func() {
			if action(row, "folder", "Reveal "+r.Name, false) {
				go mygo.Shell.ShowItemInFolder(r.Path)
			}
			if action(row, "trash-bin-minimalistic", "Uninstall "+r.Name, locked) {
				s.pending, s.verb = id, "Uninstall"
			}
			on := r.Enabled
			ui.Switch(row.Key("enabled"), &on).Label("Enable " + r.Name).Disabled(locked).OnClick(func() {
				if r.Shared || !r.Enabled && !list.Skills {
					s.pending, s.verb = id, "Enable"
					if r.Enabled {
						s.verb = "Disable"
					}
				} else {
					change(false)
				}
			})
		})
		if s.pending == id {
			msg := "This changes the skill for all agents using this folder."
			if !list.Skills {
				msg = "Enabling this server may run a command or connect to a remote service. Only enable trusted servers."
			}
			if s.verb == "Uninstall" {
				msg = "Remove this server entry only. Installed programs and credentials are kept."
				if list.Skills {
					msg = "Move this skill and its contents to Trash."
					if r.Shared {
						msg += " Other agents will lose access too."
					}
				}
			}
			setting(row.Key("confirm"), s.verb+" "+r.Name+"?", msg+"\n"+r.Path, func() {
				if flat(row.Key("cancel"), "Cancel").Clicked() {
					s.pending = ""
				}
				if chip(row.Key("apply"), s.verb).Disabled(locked).Clicked() {
					change(s.verb == "Uninstall")
				}
			})
		}
	}
	if shown == 0 {
		text := "No " + noun + "s configured here."
		if s.filter != "" {
			text = "No matches."
		}
		ui.Text(c, text).Padding(16).TextColor(muted)
	}
}

func (a *app) resourceForm(c *ui.Context, noun string, locked bool) {
	s := &a.resources
	list := s.list
	ui.Column(c.Key("new")).FillWidth().Gap(12).Padding(0, 16, 16, 16).Children(func() {
		ui.TextInput(c.Key("name"), &s.name).FillWidth().Label("Name").Placeholder("Name").AutoFocus()
		label := "Paste SKILL.md including its name and description. Only install trusted instructions."
		if !list.Skills {
			label = "Paste one server JSON object. Local commands may run immediately. Use environment references for secrets."
			ui.Row(c).Gap(6).Children(func() {
				for i, title := range []string{"Local template", "Remote template"} {
					if flat(c.Key(i), title).Clicked() {
						s.body = list.Example(i == 1)
					}
				}
			})
		}
		ui.Text(c, label).FillWidth().FontSize(12).TextColor(muted)
		ui.TextArea(c.Key("body"), &s.body).Label("Definition").FillWidth().Lines(6, 14)
		ui.Row(c).FillWidth().Gap(6).Children(func() {
			ui.Row(c).Grow(1)
			if flat(c.Key("cancel"), "Cancel").Clicked() {
				s.adding = false
				s.body = ""
				s.name = ""
				s.problem = ""
			}
			if chip(c.Key("install"), "Install "+noun).Disabled(locked || s.name == "" || s.body == "").Clicked() {
				name, body := s.name, s.body
				s.filter = ""
				a.loadResources(func() error { return list.Add(name, body) })
			}
		})
	})
}
