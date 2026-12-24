package desktop

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"ravin/internal/acp"
)

type providerManager struct {
	open       bool
	items      map[string]*providerStatus
	installing string
}

type providerStatus struct {
	installed, checking               bool
	version, latest, command, problem string
}

func (s *providerStatus) newer() bool {
	current, ok := releaseNumbers(s.version)
	latest, valid := releaseNumbers(s.latest)
	return ok && valid && slices.Compare(latest, current) > 0
}

func (a *app) checkProviders() {
	m := &a.providers
	if m.items == nil {
		m.items = make(map[string]*providerStatus)
	}
	for key, spec := range acp.Providers {
		s := m.items[key]
		if s == nil {
			s = &providerStatus{}
			m.items[key] = s
		}
		if s.checking || m.installing == key {
			continue
		}
		s.checking = true
		pkg := spec.Package
		go func() {
			version, installed := pkg.Installed(a.ctx)
			command := strings.Join(pkg.Installer(installed), " ")
			latest := ""
			if installed {
				latest = pkg.Latest(a.ctx)
			}
			a.update(func() { *s = providerStatus{installed: installed, version: version, latest: latest, command: command} })
		}()
	}
}

func (a *app) installProvider(key string) {
	m := &a.providers
	s := m.items[key]
	if m.installing != "" || s == nil || s.checking || a.busy || len(a.activeTurns) > 0 {
		return
	}
	pkg := acp.Providers[key].Package
	update := s.installed
	m.installing = key
	s.problem = ""
	go func() {
		err := pkg.Install(a.ctx, update)
		version, installed := pkg.Installed(a.ctx)
		command := strings.Join(pkg.Installer(installed), " ")
		a.update(func() {
			m.installing = ""
			s.version, s.installed, s.command = version, installed, command
			switch {
			case err != nil:
				s.problem = err.Error()
			case !installed:
				s.problem = "Not found on PATH. Restart Ravin after checking your installation."
			case update && s.newer():
				s.problem = "Still on the previous version. Check your package manager."
			default:
				if !update && key == a.key && a.h == nil {
					a.problem = ""
				}
				note := " installed. Connect when ready."
				if update {
					note = " updated. Restart Ravin to use the new version."
				}
				a.notice, a.noticeUntil = acp.Providers[key].Name+note, time.Now().Add(5*time.Second)
			}
		})
	}()
}

func (a *app) providerButton(c *ui.Context) {
	m := &a.providers
	icon, tip := "plug-circle", "ACP providers"
	for _, s := range m.items {
		if s.newer() {
			icon, tip = "download", "Provider update available"
			break
		}
		if !s.checking && !s.installed {
			icon, tip = "download", "Install a provider"
		}
	}
	if m.installing != "" {
		icon, tip = "refresh", "Installing provider…"
	}
	anchor := ui.Row(c.Key("acp-providers")).Size(27, 27).Center().Radius(6).Focusable().Cursor(ui.CursorPointer).Label("ACP providers").Tooltip(tip)
	if anchor.Hovered() || m.open {
		anchor.Background(wash)
	}
	color := muted
	if icon != "plug-circle" {
		color = c.Theme().Accent
	}
	anchor.Children(func() { glyph(c, icon).TextColor(color).Size(16, 16) })
	if anchor.Clicked() {
		m.open = !m.open
	}
	ui.PopoverBase(c.Key("acp-menu"), anchor, &m.open, func(panel ui.Element) {
		a.pickerSurface(panel.AttachTo(anchor, ui.AnchorBottomRight, ui.AnchorTopRight).MarginTop(6), 352)
		panel.Padding(6).Children(func() { a.providerList(c.Key("quick"), true) })
	})
}

func (a *app) providerList(c *ui.Context, compact bool) {
	m := &a.providers
	locked := a.busy || len(a.activeTurns) > 0 || m.installing != ""
	ui.Row(c).FillWidth().Padding(4, 10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "ACP providers").Grow(1).Bold().FontSize(13).TextColor(ink)
		if iconAction(c, "refresh", "Check installations and updates", m.installing != "", 25, 15) {
			a.checkProviders()
		}
	})
	for _, key := range slices.Sorted(maps.Keys(acp.Providers)) {
		spec, s := acp.Providers[key], m.items[key]
		if s == nil {
			continue
		}
		active := a.key == key && a.h != nil && !a.disconnected()
		status := "Not installed"
		switch {
		case m.installing == key:
			status = "Installing…"
			if s.installed {
				status = "Updating…"
			}
		case s.checking:
			status = "Checking…"
		case s.installed:
			status = "Installed"
			if s.version != "" {
				status = "v" + s.version
			}
			if s.newer() {
				status += " → v" + s.latest
			} else if s.latest == "" {
				status += " · Check unavailable"
			} else if s.version == s.latest {
				status += " · Up to date"
			}
		}
		ui.Column(c.Key(key)).FillWidth().Padding(10).Gap(6).Border(0, edge).BorderWidth(1, 0, 0, 0).Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				glyph(c, a.lua.Adapters[key].Icon).Size(17, 17).TextColor(ink)
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					title := spec.Name
					if active {
						title += " · Active"
					}
					ui.Text(c, title).TextColor(ink).FontSize(13).Bold()
					ui.Text(c, status).FillWidth().FontSize(11).TextColor(muted)
				})
				if s.checking || m.installing == key {
					return
				}
				if s.installed && (!active || !compact) {
					label := "Connect"
					if active {
						label = "Refresh"
					} else if a.connections[key] != nil {
						label = "Select"
					}
					if flat(c.Key("connect"), label).Disabled(locked).Clicked() {
						m.open = false
						a.connect(key)
					}
				}
				if !s.installed || s.newer() {
					label := "Install"
					if s.installed {
						label = "Update"
					}
					if s.command == "" {
						label = "Setup guide"
					}
					if chip(c.Key("install"), label).Tooltip(s.command).Disabled(locked).Clicked() {
						if s.command == "" {
							go mygo.Shell.OpenExternal(spec.Package.Guide)
						} else {
							a.installProvider(key)
						}
					}
				}
			})
			if s.problem != "" {
				ui.Text(c, s.problem).FillWidth().TextColor(danger).FontSize(11).Selectable()
			}
		})
	}
	if compact && flat(c.Key("settings"), "Provider settings").FillWidth().Clicked() {
		m.open = false
		a.preferences = true
		a.section = "Providers"
		a.page = ""
	}
}
