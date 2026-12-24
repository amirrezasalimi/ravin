package desktop

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"golang.org/x/net/html"
	"ravin/internal/acp"
)

type extensionDirectory struct {
	removeTarget, removing, removeError  string
	removeOpen                           bool
	local                                []acp.LocalExtension
	scanning, showLocal                  bool
	localQuery, scanError                string
	pending, installing, notice, failure string
	manager, result                      string
	managers                             []string
	open, details                        bool
	installed                            map[string]bool
	source, order, filter                string
	results                              *catalog
	expires                              time.Time
}

type extension struct {
	listing
	metric, keywords string
	count            int
}

func piPackages(ctx context.Context, q, order, page string, official bool) ([]listing, string, error) {
	params := url.Values{"type": {"extension"}, "sort": {map[string]string{"Downloads": "downloads", "Updated": "recent", "Name": "name"}[order]}}
	if official {
		params.Set("official", "1")
	}
	if q != "" {
		params.Set("q", q)
	}
	if page != "" {
		params.Set("page", page)
	}
	data, err := marketGet(ctx, "https://pi.dev/packages?"+params.Encode(), 3<<20)
	if err != nil {
		return nil, "", err
	}
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, "", err
	}
	attr := func(n *html.Node, key string) string {
		for _, a := range n.Attr {
			if a.Key == key {
				return a.Val
			}
		}
		return ""
	}
	var rows []listing
	next := ""
	for n := range doc.Descendants() {
		if attr(n, "data-elanor") == "load-more" {
			if u, e := url.Parse(attr(n, "href")); e == nil {
				next = u.Query().Get("page")
			}
		}
		if attr(n, "class") != "package_rows_main" {
			continue
		}
		var row listing
		var stats string
		for child := range n.Descendants() {
			switch attr(child, "class") {
			case "package_rows_name":
				href, _, _ := strings.Cut(attr(child, "href"), "?")
				if strings.HasPrefix(href, "/packages/") {
					row.link = "https://pi.dev" + href
					row.title = strings.TrimPrefix(href, "/packages/")
				}
			case "package_bits_downloads":
				digits, _, _ := strings.Cut(attr(child, "title"), " ")
				if count, e := strconv.Atoi(strings.ReplaceAll(digits, ",", "")); e == nil {
					stats = compactCount(count) + " downloads/mo · "
				}
			case "package_rows_description":
				for text := range child.Descendants() {
					if text.Type == html.TextNode {
						row.detail += text.Data
					}
				}
			}
		}
		row.detail = stats + row.detail
		if row.title != "" {
			rows = append(rows, row)
		}
	}
	if len(rows) == 0 && !bytes.Contains(data, []byte("No matching packages")) {
		return nil, "", fmt.Errorf("Cannot read the Pi package directory")
	}
	return rows, next, nil
}

const awesomeTTL = 30 * time.Minute
const awesomeLimit = 24 << 20

// Serialize cold loads across windows, not local filtering of the immutable index.
var awesomeCache struct {
	sync.Mutex
	entries []extension
	expires time.Time
}

func awesomeExtensions(ctx context.Context, force bool) ([]extension, time.Time, error) {
	c := &awesomeCache
	c.Lock()
	defer c.Unlock()
	if !force && time.Now().Before(c.expires) {
		return c.entries, c.expires, nil
	}
	root, err := os.UserCacheDir()
	file := ""
	if err == nil {
		file = filepath.Join(root, "ravin", "awesome-pi.md")
		if !force && c.entries == nil {
			if f, e := os.Open(file); e == nil {
				defer f.Close()
				if info, e := f.Stat(); e == nil && info.Mode().IsRegular() && info.Size() <= awesomeLimit && time.Since(info.ModTime()) >= 0 && time.Since(info.ModTime()) < awesomeTTL {
					if data, e := io.ReadAll(io.LimitReader(f, awesomeLimit)); e == nil {
						if entries, e := parseAwesome(data); e == nil {
							c.entries, c.expires = entries, info.ModTime().Add(awesomeTTL)
							return entries, c.expires, nil
						}
					}
				}
			}
		}
	}
	data, err := marketGet(ctx, "https://raw.githubusercontent.com/shaftoe/awesome-pi-coding-agent/HEAD/README.md", awesomeLimit)
	if err != nil {
		return nil, time.Time{}, err
	}
	entries, err := parseAwesome(data)
	if err != nil {
		return nil, time.Time{}, err
	}
	c.entries, c.expires = entries, time.Now().Add(awesomeTTL)
	if file != "" && os.MkdirAll(filepath.Dir(file), 0700) == nil {
		if f, e := os.CreateTemp(filepath.Dir(file), "awesome-*.tmp"); e == nil {
			defer os.Remove(f.Name())
			_, e = f.Write(data)
			if f.Close() == nil && e == nil {
				_ = os.Rename(f.Name(), file)
			}
		}
	}
	return entries, c.expires, nil
}

func parseAwesome(data []byte) ([]extension, error) {
	_, table, _ := strings.Cut(string(data), "\n## Extensions\n")
	table, _, _ = strings.Cut(table, "\n## ")
	var entries []extension
	for line := range strings.SplitSeq(table, "\n") {
		if !strings.HasPrefix(line, "| [") {
			continue
		}
		name, rest, _ := strings.Cut(line[3:], "](")
		link, rest, ok := strings.Cut(rest, ") | ")
		if !ok {
			continue
		}
		u, e := url.Parse(link)
		if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
			continue
		}
		fields := strings.Split(rest, " | ")
		if len(fields) < 3 {
			continue
		}
		desc := strings.ReplaceAll(strings.Join(fields[:len(fields)-2], " | "), `\|`, "|")
		item := extension{listing: listing{title: name, link: link}, keywords: strings.ToLower(name + " " + desc + " " + link)}
		raw := strings.TrimSpace(fields[len(fields)-2])
		stats := ""
		switch {
		case strings.HasSuffix(raw, "/mo"):
			item.metric = "Downloads"
		case strings.HasPrefix(raw, "⭐"):
			item.metric = "Stars"
		}
		if item.metric != "" {
			number := strings.ToLower(strings.Trim(strings.TrimSuffix(raw, "/mo"), "⬇⭐️ "))
			scale := 1
			if strings.HasSuffix(number, "k") {
				scale = 1000
			} else if strings.HasSuffix(number, "m") {
				scale = 1000000
			}
			if value, err := strconv.ParseFloat(strings.TrimRight(number, "km"), 64); err == nil {
				item.count = int(value*float64(scale) + 0.5)
				stats = compactCount(item.count) + " stars · "
				if item.metric == "Downloads" {
					stats = compactCount(item.count) + " downloads/mo · "
				}
			}
		}
		item.detail = stats + u.Hostname() + " · " + desc
		entries = append(entries, item)
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("Cannot read the Awesome Pi extensions table")
	}
	return entries, nil
}

func (a *app) loadExtensions(more, force bool) {
	d := &a.piDirectory
	cat := &catalog{query: strings.TrimSpace(d.filter), busy: true}
	if more {
		*cat = *d.results
		cat.busy = true
		cat.problem = ""
	}
	d.results = cat
	source, order, q, page := d.source, d.order, cat.query, cat.next
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
		defer cancel()
		var rows []listing
		var next string
		var err error
		var expires time.Time
		if source == "Awesome Pi" {
			var cache []extension
			cache, expires, err = awesomeExtensions(ctx, force)
			q = strings.ToLower(q)
			var matches []extension
			for _, item := range cache {
				if (order == "All" || order == item.metric) && strings.Contains(item.keywords, q) {
					matches = append(matches, item)
				}
			}
			if order != "All" {
				slices.SortStableFunc(matches, func(x, y extension) int { return cmp.Compare(y.count, x.count) })
			}
			for _, item := range matches {
				rows = append(rows, item.listing)
			}
		} else {
			rows, next, err = piPackages(ctx, q, order, page, source == "Official only")
		}
		a.update(func() {
			if d.results != cat {
				return
			}
			cat.busy = false
			if err != nil {
				cat.problem = err.Error()
				return
			}
			d.expires = expires
			seen := map[string]bool{}
			for _, r := range cat.items {
				seen[r.link] = true
			}
			for _, r := range rows {
				if !seen[r.link] {
					cat.items = append(cat.items, r)
					seen[r.link] = true
				}
			}
			if next != page {
				cat.next = next
			} else {
				cat.next = ""
			}
			if more && (cat.page+1)*pageSize < len(cat.items) {
				cat.page++
			}
		})
	}()
}

func (a *app) installExtension(source string, install func(context.Context, string, string) error) {
	d := &a.piDirectory
	manager := d.manager
	d.result, d.installing, d.failure, d.notice = source, source, "", ""
	d.details = false
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 3*time.Minute)
		defer cancel()
		err := install(ctx, source, manager)
		a.update(func() {
			d.installing = ""
			if err != nil {
				d.failure = err.Error()
				return
			}
			if d.installed == nil {
				d.installed = map[string]bool{}
			}
			d.installed[source] = true
			a.scanExtensions()
			d.notice = "Installed. Start a new Pi session to load this extension."
		})
	}()
}

func (a *app) scanExtensions() {
	d := &a.piDirectory
	scan := acp.Providers["pi-bolt"].Extensions
	if d.scanning || scan == nil {
		return
	}
	d.scanning = true
	d.scanError = ""
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 12*time.Second)
		defer cancel()
		local, err := scan(ctx)
		a.update(func() {
			d.scanning = false
			d.local = local
			if err != nil {
				d.scanError = "Package list unavailable: " + err.Error()
			} else {
				d.installed = map[string]bool{}
			}
			if d.installed == nil {
				d.installed = map[string]bool{}
			}
			for _, item := range local {
				d.installed[item.Source] = true
			}
		})
	}()
}

func (a *app) uninstallButton(c *ui.Context, source string) {
	d := &a.piDirectory
	remove := acp.Providers["pi-bolt"].RemoveExtension
	if remove == nil {
		return
	}
	locked := a.busy || len(a.activeTurns) > 0 || d.scanning || d.installing != ""
	label := "Uninstall"
	if d.removing == source {
		label = "Removing…"
	}
	trigger := chip(c.Key("uninstall"), label).Width(92).Disabled(locked && d.removing != source)
	if trigger.Clicked() {
		d.removeOpen = true
		d.removeTarget = source
		d.removeError = ""
		d.open = false
	}
	if !d.removeOpen || d.removeTarget != source {
		return
	}
	ui.PopoverBase(c.Key("remove-confirm"), trigger, &d.removeOpen, func(panel ui.Element) {
		w, _ := c.Size()
		a.pickerSurface(panel, min(348, w-16))
		panel.Background(popoverBG.Alpha(1)).Padding(16).Gap(10).Children(func() {
			ui.Text(c, "Uninstall extension?").FontSize(15).Bold().TextColor(ink)
			ui.Text(c, source).FillWidth().FontSize(13).Selectable()
			if d.removing == source {
				ui.Text(c, "Uninstalling…").TextColor(muted)
				return
			}
			ui.Text(c, "Removes this global package from Pi and Pi-Bolt. Start a new session for changes to take effect.").FillWidth().FontSize(12).TextColor(muted)
			if d.removeError != "" {
				ui.Scroll(c.Key("error")).FillWidth().MaxHeight(100).Children(func() { ui.Text(c, d.removeError).FillWidth().TextColor(danger).Selectable() })
			}
			ui.Row(c.Key("actions")).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Grow(1)
				if flat(c.Key("cancel"), "Cancel").Clicked() {
					d.removeOpen = false
				}
				if ui.PrimaryButton(c.Key("confirm"), "Confirm uninstall").Background(danger).Disabled(locked).Clicked() {
					d.installing, d.removing, d.removeError = source, source, ""
					go func() {
						ctx, cancel := context.WithTimeout(a.ctx, 3*time.Minute)
						defer cancel()
						err := remove(ctx, source)
						a.update(func() {
							d.installing, d.removing = "", ""
							if err != nil {
								d.removeError = err.Error()
								d.removeOpen = true
								return
							}
							d.removeOpen = false
							delete(d.installed, source)
							if d.result == source {
								d.result, d.failure, d.notice = "", "", ""
							}
							a.scanExtensions()
						})
					}()
				}
			})
		})
	})
}

func (a *app) installedExtensions(c *ui.Context) {
	d := &a.piDirectory
	ui.Row(c).FillWidth().Padding(0, 16, 12, 16).Gap(8).Children(func() {
		ui.TextInput(c.Key("local-search"), &d.localQuery).Placeholder("Find a package, command or feature").Grow(1).MinWidth(0).Height(30)
		if flat(c.Key("scan"), "Refresh").Disabled(d.scanning || d.installing != "").Clicked() {
			a.scanExtensions()
		}
	})
	if d.scanning {
		ui.Text(c, "Checking installed extensions…").Padding(16).TextColor(muted)
		return
	}
	if d.scanError != "" {
		ui.Text(c, d.scanError).FillWidth().Padding(16).TextColor(danger)
	}
	available := map[string]bool{}
	if acp.Providers[a.key].Extensions != nil {
		for _, cmd := range a.commands[a.sid] {
			available[cmd.Name] = true
		}
	}
	ui.Text(c, "Global packages and local scripts. Features are inferred from source. Only commands reported by this chat can be inserted.").FillWidth().Padding(0, 16, 12, 16).FontSize(12).TextColor(muted)
	shown := 0
	for i, item := range d.local {
		detail := item.Source
		if len(item.Features) > 0 {
			detail += " · " + strings.Join(item.Features, " · ")
		}
		if !strings.Contains(strings.ToLower(item.Name+" "+detail+" /"+strings.Join(item.Commands, " /")), strings.ToLower(strings.TrimSpace(d.localQuery))) {
			continue
		}
		shown++
		row := c.Key(i)
		setting(row, item.Name, detail, func() {
			if item.Removable {
				a.uninstallButton(row, item.Source)
			}
		})
		if len(item.Commands) > 0 {
			ui.Row(c.Key("commands:"+item.Source+":"+item.Name)).FillWidth().Wrap().Padding(0, 16, 12, 16).Gap(5).Children(func() {
				for _, name := range item.Commands {
					hint := "Insert into chat without sending"
					if !available[name] {
						hint = "Not advertised by this chat"
					} else if a.draft != "" {
						hint = "Clear the current draft to insert a command"
					}
					if flat(row.Key(name), "/"+name).Tooltip(hint).Disabled(!available[name] || a.draft != "" || a.busy).Clicked() {
						a.draft = "/" + name + " "
						a.preferences = false
						a.focusPrompt = true
					}
				}
			})
		}
	}
	if shown == 0 {
		ui.Text(c, "No matching extensions.").Padding(16).TextColor(muted)
	}
}

func (a *app) extensionSettings(c *ui.Context) {
	d := &a.piDirectory
	install := acp.Providers["pi-bolt"].InstallExtension
	locked := a.busy || len(a.activeTurns) > 0 || d.installing != ""
	if d.installed == nil && !d.scanning {
		a.scanExtensions()
	}
	ui.Row(c.Key("views")).FillWidth().Padding(14, 16).Gap(6).Children(func() {
		for i, label := range []string{"Marketplace", "Installed"} {
			b := flat(c.Key(label), label)
			if d.showLocal == (i == 1) {
				b.Background(wash).TextColor(c.Theme().Accent).Bold()
			} else if b.Clicked() {
				d.showLocal = i == 1
				d.pending = ""
				d.open, d.removeOpen = false, false
				if d.showLocal {
					a.scanExtensions()
				}
			}
		}
	})
	if d.showLocal {
		a.installedExtensions(c.Key("local"))
		return
	}
	if d.results == nil {
		d.source, d.order = "Pi.dev", "Downloads"
		a.loadExtensions(false, false)
	} else if d.source == "Awesome Pi" && !d.results.busy && d.results.problem == "" && !time.Now().Before(d.expires) {
		a.loadExtensions(false, false)
	}
	ui.Column(c.Key("extension-filters")).FillWidth().Padding(16).Gap(12).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			glyph(c, a.lua.Adapters["pi-bolt"].Icon).Size(16, 16)
			ui.Text(c, "Pi / Pi-Bolt").Bold()
		})
		options := func(key string, current *string, labels ...string) {
			ui.Row(c.Key(key)).Gap(4).Children(func() {
				for _, label := range labels {
					b := flat(c.Key(label), label)
					if *current == label {
						b.Background(wash).TextColor(c.Theme().Accent).Bold()
					} else if b.Clicked() {
						*current = label
						if key == "source" {
							d.order = "Downloads"
							if label == "Awesome Pi" {
								d.order = "All"
							}
						}
						a.loadExtensions(false, false)
					}
				}
			})
		}
		options("source", &d.source, "Pi.dev", "Official only", "Awesome Pi")
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			field := ui.TextInput(c.Key("query"), &d.filter).Placeholder("Search extensions").Grow(1).MinWidth(0).Height(30)
			if chip(c.Key("search"), "Search").Clicked() || field.Submitted() {
				a.loadExtensions(false, false)
			}
			if flat(c.Key("refresh"), "Refresh").Disabled(d.results.busy).Clicked() {
				a.loadExtensions(false, true)
			}
		})
		if d.source == "Awesome Pi" {
			options("order", &d.order, "All", "Downloads", "Stars")
		} else {
			options("order", &d.order, "Downloads", "Updated", "Name")
		}
		message := "Pi-Bolt installs globally for Pi and Pi-Bolt. Only install trusted packages."
		if locked && d.installing == "" {
			message = "Wait for active chats to finish before installing."
		}
		ui.Text(c, message).FillWidth().FontSize(12).TextColor(muted)
	})
	cat := d.results
	if cat.busy {
		ui.Text(c, "Loading extensions…").Padding(16).TextColor(muted)
	} else if cat.problem != "" {
		ui.Text(c, cat.problem).FillWidth().Padding(16).TextColor(danger)
	} else if len(cat.items) == 0 {
		ui.Text(c, "No matching extensions.").Padding(16).TextColor(muted)
	}
	cat.results(c.Key("extensions"), func() { a.loadExtensions(true, false) }, func(row *ui.Context, item listing) {
		source := acp.PiExtensionSource(item.link)
		setting(row, item.title, item.detail, func() {
			if flat(row.Key("source"), "Source ↗").Clicked() {
				go mygo.Shell.OpenExternal(item.link)
			}
			if source == "" || install == nil {
				return
			}
			if d.installed[source] && !(d.open && d.pending == source && d.result == source && d.notice != "") {
				a.uninstallButton(row, source)
				return
			}
			label := "Install"
			switch {
			case d.installing == source:
				label = "Installing…"
			case d.installed[source]:
				label = "Installed"
			case d.result == source && d.failure != "":
				label = "Retry"
			}
			trigger := chip(row.Key("install"), label).Width(92).Disabled((locked || d.scanning || d.installed[source]) && d.result != source)
			if trigger.Clicked() {
				d.removeOpen = false
				d.open, d.pending, d.details = true, source, false
				if d.installing == "" {
					d.managers = nil
					if strings.HasPrefix(source, "npm:") {
						d.managers = acp.PiManagers()
					}
					if d.result != source || !slices.Contains(d.managers, d.manager) {
						d.manager = ""
						if len(d.managers) > 0 {
							d.manager = d.managers[0]
						}
					}
				}
			}
			if d.open && d.pending == source {
				ui.PopoverBase(row.Key("confirm"), trigger, &d.open, func(panel ui.Element) {
					w, _ := row.Size()
					a.pickerSurface(panel, min(348, w-16))
					panel.Background(popoverBG.Alpha(1)).Padding(16).Gap(10).Children(func() {
						ui.Text(row, "Install extension").FontSize(15).Bold().TextColor(ink)
						ui.Text(row, strings.TrimPrefix(source, "npm:")).FillWidth().FontSize(13).Selectable()
						if d.installing == source {
							ui.Row(row).AlignItems(ui.Center).Gap(8).Children(func() { ui.Spinner(row).Size(14, 14); ui.Text(row, "Installing…").TextColor(muted) })
							return
						}
						if d.result == source && d.notice != "" {
							ui.Text(row, d.notice).FillWidth().FontSize(13)
							if chip(row.Key("done"), "Done").Clicked() {
								d.open = false
							}
							return
						}
						if len(d.managers) > 0 {
							ui.Row(row.Key("managers")).AlignItems(ui.Center).Gap(6).Wrap().Children(func() {
								ui.Text(row, "Install with").TextColor(muted).FontSize(12)
								for _, manager := range d.managers {
									name := manager
									if name == "bun" {
										name = "Bun"
									}
									b := flat(row.Key(manager), name)
									if manager == d.manager {
										b.Background(wash).TextColor(row.Theme().Accent).Bold()
									} else if b.Clicked() {
										d.manager = manager
									}
								}
							})
						}
						ui.Text(row, "Installs globally for Pi and Pi-Bolt. Only install packages you trust. They can run code on your computer.").FillWidth().TextColor(muted).FontSize(12)
						if d.result == source && d.failure != "" {
							ui.Row(row.Key("error")).AlignItems(ui.Center).Gap(8).Children(func() {
								ui.Text(row, "Installation failed").TextColor(danger).Grow(1)
								if flat(row.Key("details"), "Details").Clicked() {
									d.details = !d.details
								}
							})
							if d.details {
								ui.Scroll(row.Key("log")).FillWidth().MaxHeight(100).Children(func() { ui.Text(row, d.failure).FontSize(12).FillWidth().Selectable() })
							}
						}
						ui.Row(row.Key("actions")).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Row(row).Grow(1)
							if flat(row.Key("cancel"), "Cancel").Clicked() {
								d.open = false
							}
							if ui.PrimaryButton(row.Key("confirm-install"), "Confirm install").Disabled(locked || d.scanning || d.installed[source]).Clicked() {
								a.installExtension(source, install)
							}
						})
					})
				})
			}
		})
	})
}
