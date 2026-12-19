package desktop

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"ravin/internal/acp"
	"ravin/internal/background"
	"ravin/internal/plugins"
	"ravin/internal/terminal"
	"ravin/internal/theme"
)

type preferences struct {
	PersistentTerminals                   bool
	TerminalProfile                       terminal.Profile
	TerminalTheme                         string
	Queue                                 string
	Dock                                  string
	DockWidth                             float32
	LeftDock                              string
	LeftDockWidth                         float32
	Opacity                               float64
	SideWidth, FileWidth                  float32
	HideSidebar, ShowFiles                bool
	GroupProjects                         bool
	Compact, Escape, CmdEnter, Sky, Voice bool
	Theme, LightTheme                     string
	Light, Frosted                        bool
}

type savedPreferences struct {
	preferences
	PanelActions    map[string][]string `json:"panelActions,omitempty"`
	TerminalActions map[string][]string `json:"terminalActions,omitempty"`
	Favorites       map[string]bool     `json:"modelFavorites,omitempty"`
	Workspace       savedWorkspace      `json:"workspace"`
}

func (a *app) setup(dir string) {
	a.configDir = dir
	a.section = "General"
	a.opts = preferences{GroupProjects: true, Queue: "Queue", Voice: true, Theme: "Zeron", LightTheme: "Zeron", Opacity: 46}
	var err error
	a.custom, err = theme.Load(filepath.Join(dir, "themes"))
	if err != nil {
		a.themeMessage = err.Error()
	}
	if b, err := os.ReadFile(filepath.Join(dir, "preferences.json")); err == nil {
		saved := savedPreferences{preferences: a.opts}
		if json.Unmarshal(b, &saved) == nil {
			a.opts, a.favorites = saved.preferences, saved.Favorites
			a.saved = saved.Workspace
			a.panelActions = saved.PanelActions
			a.terminalActions = saved.TerminalActions
		}
	}
	a.opts.Opacity = max(10, min(100, a.opts.Opacity))
	a.hidden = a.opts.HideSidebar
	a.sideWidth, a.fileWidth = a.opts.SideWidth, a.opts.FileWidth
	a.sideDragged = a.sideWidth > 0
	if a.opts.ShowFiles {
		a.browse(a.cwd)
	}
	a.lastPrefs = a.opts
	a.device, _ = os.Hostname()
	a.device = strings.TrimSuffix(a.device, ".local")
	if a.device == "" {
		a.device = "This Mac"
	}
	a.ref = "No ref"
	if b, err := background.Command("git", "-C", a.cwd, "branch", "--show-current").Output(); err == nil && len(b) > 1 {
		a.ref = strings.TrimSpace(string(b))
	}
}

func (a *app) savePrefs() {
	if a.configDir == "" {
		return
	}
	a.lastPrefs = a.opts
	a.saveAt = time.Time{}
	if a.h != nil && len(a.tabs) > 0 {
		a.snapshotWorkspace()
	}
	b, _ := json.MarshalIndent(savedPreferences{preferences: a.opts, PanelActions: a.panelActions, TerminalActions: a.terminalActions, Favorites: a.favorites, Workspace: a.saved}, "", "  ")
	if err := writePreferences(a.configDir, b); err != nil {
		a.problem = err.Error()
		return
	}
	a.workspaceDirty = false
}

func writePreferences(dir string, b []byte) error {
	f, err := os.CreateTemp(dir, ".preferences-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), filepath.Join(dir, "preferences.json"))
}

func (a *app) trackLayout(c *ui.Context) {
	if a.configDir == "" {
		return
	}
	a.opts.HideSidebar, a.opts.ShowFiles = a.hidden, a.files
	t := &a.tabs[a.current]
	if a.lastDraft != a.draft || !slices.Equal(a.lastChips, t.chips) || !slices.Equal(a.lastAttachments, t.files.active) {
		a.lastDraft, a.lastChips, a.lastAttachments = a.draft, slices.Clone(t.chips), slices.Clone(t.files.active)
		a.workspaceDirty = true
		a.saveAt = c.Now().Add(350 * time.Millisecond)
	}
	if a.workspaceDirty && a.saveAt.IsZero() {
		a.saveAt = c.Now().Add(150 * time.Millisecond)
	}
	if a.opts != a.lastPrefs {
		a.lastPrefs = a.opts
		a.saveAt = c.Now().Add(300 * time.Millisecond)
	}
	if !a.saveAt.IsZero() {
		if d := a.saveAt.Sub(c.Now()); d > 0 {
			c.After(d)
		} else {
			a.savePrefs()
		}
	}
}

func (a *app) settingsNav(c *ui.Context) {
	if nav(c, "prev", "Back to chats", false) {
		a.preferences = false
	}
	ui.TextInput(c.Key("settings"), &a.settingsFilter).Placeholder("Search settings").FillWidth().Height(29)
	ui.Scroll(c).Grow(1).MinHeight(0).FillWidth().Children(func() {
		for _, group := range a.lua.Sections {
			ui.Text(c, group[0]).Padding(16, 8, 3).TextColor(muted).FontSize(11)
			for _, name := range group[1:] {
				if !strings.Contains(strings.ToLower(name), strings.ToLower(a.settingsFilter)) {
					continue
				}
				icon := map[string]string{"General": "gear", "Appearance": "gear", "Activity": "pulse", "Voice": "mic", "Files": "folder", "Terminal": "terminal", "Projects": "folder", "Devices": "monitor", "Plugins": "grid", "Themes": "grid", "Templates": "left"}[name]
				if icon == "" {
					icon = "grid"
				}
				if nav(c, icon, name, name == a.section) {
					a.section = name
				}
			}
		}
	})
}

func setting(c *ui.Context, title, desc string, fn func()) {
	ui.Row(c).FillWidth().MinHeight(61).Padding(12, 16).Gap(14).AlignItems(ui.Center).Border(0, edge).BorderWidth(0, 0, 1, 0).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			ui.Text(c, title).TextColor(ink).FontSize(13).Bold()
			if desc != "" {
				ui.Text(c, desc).FillWidth().TextColor(muted).FontSize(12)
			}
		})
		if fn != nil {
			fn()
		}
	})
}

func (a *app) settingsView(c *ui.Context) {
	ui.Scroll(c.Key(a.section)).Fill().MaxWidth(640).PaddingY(9).Gap(16).Children(func() {
		a.component(c, "settings", props{"section": a.section}, parts{
			"extensions": func(widget) { a.panel(c, "settings") },
			"themeSearch": func(widget) {
				ui.Text(c, "Colours for Ravin. Your theme is worn with any template.").TextColor(muted).PaddingX(16)
				a.themeTabs(c)
				ui.TextInput(c, &a.themeFilter).Placeholder("Search themes").FillWidth()
			},
			"controls": func(widget) { a.settingsControls(c) },
		})
	})
}

func (a *app) settingsControls(c *ui.Context) {
	ui.Column(c).FillWidth().Background(ui.RGBA(255, 255, 255, .04)).Radius(12).Border(1, edge).Children(func() {
		a.component(c, "settingsControls", props{"section": a.section}, parts{
			"section": func(widget) { a.nativeSection(c) },
		})
	})
}

func (a *app) nativeSection(c *ui.Context) {
	switch a.section {
	case "Terminal":
		profile := &a.opts.TerminalProfile
		setting(c, "Keep new terminals running", "Use local tmux. Closing a tab detaches; type exit to end the shell.", func() {
			ui.Switch(c.Key("persistent"), &a.opts.PersistentTerminals).Label("Keep new terminals running")
		})
		ui.Column(c.Key("terminal-profile")).Padding(16).FillWidth().Gap(10).Children(func() {
			ui.Text(c, "Shell executable").TextColor(ink).Bold()
			ui.TextInput(c.Key("shell"), &profile.Shell).FillWidth().Label("Shell executable").Placeholder("System default")
			ui.Text(c, "Environment variables").TextColor(ink).Bold()
			ui.TextArea(c.Key("env"), &profile.Environment).FillWidth().Lines(3, 8).Label("Environment variables").Placeholder("NAME=value")
			ui.Text(c, "One variable per line. Values are saved in plain text. Changes apply to new or restarted terminals.").TextColor(muted).FillWidth().FontSize(12)
			if err := profile.Validate(); err != nil {
				ui.Text(c, err.Error()).TextColor(danger).FillWidth()
			}
			if chip(c.Key("reset"), "Use system defaults").Clicked() {
				*profile = terminal.Profile{}
			}
		})
	case "About & updates":
		a.aboutSettings(c)
	case "Themes":
		a.themeList(c)
	case "Activity":
		for _, m := range a.messages {
			if m.Role == "Tool" {
				setting(c, "Tool", m.Text, nil)
			}
		}
	case "Files":
		setting(c, "Project files", a.cwd, func() {
			if chip(c, "Browse").Clicked() {
				a.preferences = false
				a.browse(a.cwd)
			}
		})
	case "Shortcuts":
		for _, s := range [][2]string{{"New chat", "⌘N"}, {"New tab", "⌘T"}, {"Close tab", "⌘W"}, {"Search", "⌘K"}, {"Sidebar", "⌘B"}, {"Files", "⇧⌘B"}, {"Refresh", "⌘R"}} {
			setting(c, s[0], s[1], nil)
		}
	case "Devices":
		setting(c, a.device, "Local device", nil)
	case "Projects":
		setting(c, filepath.Base(a.cwd), a.cwd+"  ·  "+a.ref, func() {
			if chip(c, "Open folder…").Disabled(a.busy || !a.caps.List).Clicked() {
				a.chooseFolder()
			}
		})
		for _, dir := range a.projects {
			setting(c.Key(dir), filepath.Base(dir), dir, func() {
				if chip(c, "Show chats").Disabled(a.busy).Clicked() {
					a.selectScope(dir)
				}
			})
		}
	case "Providers":
		for _, key := range slices.Sorted(maps.Keys(acp.Providers)) {
			status := "ACP agent"
			if key == a.key && a.h != nil {
				status = fmt.Sprintf("Active · %d sessions in this view", len(a.sessions))
			}
			setting(c.Key(key), acp.Providers[key].Name, status, func() {
				label := "Connect"
				if a.connections[key] != nil {
					label = "Select"
					if key == a.key {
						label = "Refresh"
					}
				}
				if chip(c, label).Disabled(a.busy).Clicked() {
					a.connect(key)
				}
			})
		}
		if a.problem != "" {
			ui.Text(c, a.problem).TextColor(danger).FillWidth().Padding(12)
		}
	case "MCP":
		setting(c, "Managed by "+a.name, "This workspace uses the agent’s configured MCP servers and skills.", nil)
	case "Plugins":
		if a.proposal != nil {
			a.proposalView(c.Key("proposal:"+a.proposal.ID), a.proposal)
		}
		setting(c, "Local packages", "Choose a Ravin package or a LuaJIT-compatible Zeron panel plugin.", func() {
			if chip(c.Key("install"), "Install…").Clicked() {
				a.managePackage("", false)
			}
		})
		if a.scriptError != "" {
			ui.Text(c, a.scriptError).TextColor(danger).Selectable()
		}
		packages := a.lua.Packages
		if a.reviewID != "" {
			if i := slices.IndexFunc(packages, func(p plugins.Package) bool { return p.ID == a.reviewID }); i > 0 {
				packages = slices.Clone(packages)
				packages[0], packages[i] = packages[i], packages[0]
			}
		}
		for _, pkg := range packages {
			if a.grantDrafts == nil {
				a.grantDrafts = map[string][]string{}
			}
			selected, edited := a.grantDrafts[pkg.Digest]
			if !edited {
				selected = pkg.Permissions
				if pkg.Enabled {
					selected = pkg.Granted
				}
			}
			label := "Enable trusted package"
			if pkg.ID == a.reviewID && a.proposal == nil {
				desc := ""
				if a.reviewAction == "delete" {
					desc = "Permanently remove the installed folder and grants. Previous archives and settings are kept."
				}
				setting(c.Key("request:"+pkg.ID), "Request · "+a.reviewAction+" · "+pkg.ID, desc, func() {
					if a.reviewAction == "delete" && chip(c.Key("delete:"+pkg.ID), "Delete permanently").Disabled(a.installing).Clicked() {
						a.installing = true
						dir := a.configDir
						go func() {
							err := plugins.Delete(dir, pkg.ID)
							a.update(func() {
								a.installing = false
								a.reviewID = ""
								delete(a.grantDrafts, pkg.Digest)
								if err != nil {
									a.scriptError = err.Error()
								}
							})
						}()
					}
					if chip(c.Key("dismiss-request"), "Dismiss").Disabled(a.installing).Clicked() {
						a.reviewID = ""
					}
				})
			}
			if pkg.Enabled {
				label = "Disable"
			}
			setting(c.Key("package:"+pkg.ID), pkg.ID+" "+pkg.Version, strings.Join([]string{pkg.Author, pkg.Origin, "Trusted Lua · SHA-256 " + pkg.Digest[:12], pkg.Blocked}, "\n"), func() {
				if chip(c.Key(pkg.ID), label).Clicked() {
					var err error
					if pkg.Enabled {
						err = pkg.Approve(a.configDir, false)
					} else {
						err = pkg.Grant(a.configDir, selected)
					}
					if err != nil {
						a.scriptError = err.Error()
					} else {
						delete(a.grantDrafts, pkg.Digest)
						if pkg.ID == a.reviewID {
							a.reviewID = ""
						}
					}
				}
				if action(c.Key(pkg.ID+":update"), "download", "Update "+pkg.ID, false) {
					a.reviewID = ""
					a.managePackage(pkg.ID, false)
				}
				if action(c.Key(pkg.ID+":archive"), "archive-minimalistic", "Archive "+pkg.ID, false) {
					a.reviewID = ""
					a.managePackage(pkg.ID, true)
				}
			})
			if pkg.Enabled && pkg.Blocked == "" && len(pkg.Settings) > 0 {
				a.packageSettings(c.Key("settings:"+pkg.Digest), pkg)
			}
			for _, permission := range pkg.Permissions {
				allowed := slices.Contains(selected, permission)
				setting(c.Key(pkg.ID+":"+permission), permission, "", func() {
					if ui.Switch(c.Key("grant"), &allowed).Label(pkg.ID + " · " + permission).Changed() {
						next := slices.Clone(selected)
						if allowed {
							next = append(next, permission)
						} else {
							next = slices.DeleteFunc(next, func(s string) bool { return s == permission })
						}
						if pkg.Enabled {
							if err := pkg.Grant(a.configDir, next); err != nil {
								a.scriptError = err.Error()
							}
						} else {
							a.grantDrafts[pkg.Digest] = next
						}
					}
				})
			}
		}
		setting(c, "LuaJIT", "Trusted scripts reload on save. They have full local access.", func() {
			if chip(c, "Open folder").Clicked() {
				exec.Command("open", filepath.Join(a.configDir, "plugins")).Start()
			}
		})
		for _, name := range a.lua.Commands {
			setting(c, name, "Composer command", nil)
		}
	default:
		setting(c, strings.TrimSpace("Ravin "+mygo.App.Version()), "Native desktop client for ACP agents.", nil)
	}
}

func (a *app) managePackage(id string, archive bool) {
	dir := a.configDir
	go func() {
		var err error
		if archive {
			_, err = plugins.Archive(dir, id)
		} else {
			var paths []string
			paths, err = mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "Select trusted plugin folder", Directory: true})
			if err == nil && len(paths) > 0 {
				err = plugins.Install(dir, paths[0], id)
			}
		}
		if err != nil {
			a.update(func() { a.scriptError = err.Error() })
		}
	}()
}

func (a *app) workspacePage(c *ui.Context) {
	ui.Column(c).Fill().MaxWidth(660).PaddingY(16).Gap(14).Children(func() {
		a.component(c, "workspacePage", props{"page": a.page}, parts{
			"header": func(widget) {
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					ui.Text(c, a.page).Bold().FontSize(21).Grow(1).TextColor(ink)
					if action(c, "close", "Back to chat", false) {
						a.page = ""
					}
				})
			},
			"page": func(widget) {
				if i := slices.Index(a.lua.Pages, a.page); i >= 0 {
					ui.Scroll(c.Key(a.page)).FillWidth().Grow(1).MinHeight(0).Children(func() { a.panel(c, fmt.Sprintf("page%d", i+1)) })
				} else {
					a.page = ""
				}
			},
		})
	})
}
