package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"ravin/internal/background"
)

type workMenu struct {
	key         int
	page, query string
	trees       []workTree
	branches    []string
}
type workTree struct{ dir, ref string }

func (a *app) loadWork() {
	key, dir := a.tabs[a.current].key, a.cwd
	a.work = workMenu{key: key}
	if a.ctx == nil {
		return
	}
	go func() {
		raw, err := background.CommandContext(a.ctx, "git", "-C", dir, "worktree", "list", "--porcelain", "-z").Output()
		if err != nil {
			return
		}
		var trees []workTree
		for _, record := range strings.Split(string(raw), "\x00\x00") {
			var t workTree
			for _, part := range strings.Split(record, "\x00") {
				if v, ok := strings.CutPrefix(part, "worktree "); ok {
					t.dir = v
				}
				if v, ok := strings.CutPrefix(part, "branch refs/heads/"); ok {
					t.ref = v
				}
			}
			if t.dir != "" {
				trees = append(trees, t)
			}
		}
		refs, _ := background.CommandContext(a.ctx, "git", "-C", dir, "for-each-ref", "--format=%(refname:short)", "refs/heads").Output()
		a.update(func() {
			if a.work.key == key && a.cwd == dir {
				a.work.trees = trees
				a.work.branches = strings.Fields(string(refs))
			}
		})
	}()
}

func (a *app) useWorkDir(dir string, key int) {
	if a.tabs[a.current].key != key || a.sid != "" || a.busy || a.passiveChat {
		return
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		a.problem = "Folder unavailable: " + dir
		return
	}
	a.workOpen = false
	if dir == a.cwd {
		return
	}
	a.tabs[a.current].dir = dir
	a.changeDirectory(dir)
	a.workspaceDirty = true
	a.focusPrompt = true
}

func (a *app) pickWorkFolder() {
	key, dir := a.tabs[a.current].key, a.cwd
	a.workOpen = false
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "Open project", Directory: true, DefaultPath: dir})
		a.update(func() {
			if err != nil {
				a.problem = err.Error()
			} else if len(paths) > 0 {
				a.useWorkDir(paths[0], key)
			}
		})
	}()
}

// A new checkout never switches branches underneath an existing chat or editor.
func (a *app) newWorktree(base string) {
	dir, key := a.cwd, a.tabs[a.current].key
	name := fmt.Sprintf("ravin-%d", time.Now().UnixMilli())
	dest := filepath.Join(filepath.Dir(a.work.trees[0].dir), filepath.Base(a.work.trees[0].dir)+"-"+name)
	a.workOpen = false
	a.taskThen(func() error {
		out, err := background.CommandContext(a.ctx, "git", "-C", dir, "worktree", "add", "-b", name, dest, "refs/heads/"+base).CombinedOutput()
		if err != nil {
			return fmt.Errorf("create worktree: %w: %s", err, out)
		}
		return nil
	}, func() { a.useWorkDir(dest, key) })
}

func (a *app) workPopover(c *ui.Context, anchor ui.Element) {
	if a.passiveChat {
		return
	}
	m := &a.work
	if anchor.Clicked() {
		a.workOpen = !a.workOpen
		if a.workOpen {
			a.loadWork()
		}
	}
	if !a.workOpen {
		return
	}
	if m.key != a.tabs[a.current].key {
		a.workOpen = false
		return
	}
	fixed := a.sid != "" || a.busy
	checkout := "Local checkout"
	for i, t := range m.trees {
		if i > 0 && t.dir == a.cwd {
			checkout = "Worktree"
		}
	}
	ui.PopoverBase(c.Key("work-menu"), anchor, &a.workOpen, func(panel ui.Element) {
		a.pickerSurface(panel.MarginTop(6), 280)
		panel.Padding(5).Children(func() {
			completionHeading(c, "Work in")
			row := func(title, icon, value, tip string, enabled bool) {
				enabled = enabled && !fixed
				r := ui.Row(c.Key(title)).Height(34).FillWidth().AlignItems(ui.Center).PaddingX(9).Radius(7).Gap(7).Tooltip(tip).Label(title)
				if enabled {
					r.Focusable().Cursor(ui.CursorPointer)
					if r.Hovered() || r.FocusVisible() || m.page == title {
						r.Background(wash)
					}
					if r.Clicked() {
						m.page, m.query = title, ""
					}
				}
				r.Children(func() {
					ui.Text(c, title).FontSize(13).TextColor(ink).Shrink(0)
					ui.Row(c).Grow(1)
					glyph(c, icon).Size(14, 14).TextColor(muted)
					ui.Text(c, value).FontSize(12).TextColor(muted).MaxWidth(132).MaxLines(1).Ellipsis("…")
					if enabled {
						glyph(c, "alt-arrow-right").Size(12, 12).TextColor(faint)
					}
				})
				if enabled && m.page == title {
					open := true
					ui.PopoverBase(c.Key("sub:"+title), r, &open, func(sub ui.Element) {
						a.pickerSurface(sub.AttachTo(r, ui.AnchorTopRight, ui.AnchorTopLeft).MarginLeft(7), 280)
						sub.Padding(5).Children(func() { a.workChoices(c, title) })
					})
					if !open {
						m.page = ""
					}
				}
			}
			row("Device", "monitor", a.device, a.device, true)
			row("Project", "folder", filepath.Base(a.cwd), a.cwd, true)
			row("Checkout", "branch", checkout, a.cwd, len(m.trees) > 0)
			ui.Row(c).FillWidth().Height(1).Background(edge).MarginY(4)
			row("Branch", "branch", a.ref, a.ref, len(m.trees) > 0 && len(m.branches) > 0)
		})
	})
}

func (a *app) workChoices(c *ui.Context, title string) {
	m := &a.work
	type choice struct {
		icon, name, hint string
		checked          bool
		action           func()
	}
	var items []choice
	switch title {
	case "Device":
		items = append(items, choice{"monitor", a.device, "You", true, func() { a.workOpen = false }})
	case "Project":
		dirs := append([]string{a.cwd}, a.projects...)
		for i, d := range dirs {
			if i > 0 && d == a.cwd {
				continue
			}
			items = append(items, choice{"folder", filepath.Base(d), d, d == a.cwd, func() { a.useWorkDir(d, m.key) }})
		}
	case "Checkout":
		for i, t := range m.trees {
			name, hint := "Worktree · "+t.ref, t.dir
			if i == 0 {
				name, hint = "Local checkout", "Work in the project's own folder."
			}
			items = append(items, choice{"branch", name, hint, t.dir == a.cwd, func() { a.useWorkDir(t.dir, m.key) }})
		}
		if slices.Contains(m.branches, a.ref) {
			items = append(items, choice{"plus", "New worktree", "Create an isolated branch from " + a.ref, false, func() { a.newWorktree(a.ref) }})
		}
	case "Branch":
		for _, b := range m.branches {
			dir, hint := "", "Create a new worktree from this branch"
			for _, t := range m.trees {
				if t.ref == b {
					dir, hint = t.dir, t.dir
					break
				}
			}
			items = append(items, choice{"branch", b, hint, b == a.ref, func() {
				if dir != "" {
					a.useWorkDir(dir, m.key)
				} else {
					a.newWorktree(b)
				}
			}})
		}
	}
	if title != "Checkout" {
		placeholder := "Search " + strings.ToLower(title) + "s…"
		if title == "Branch" {
			placeholder = "Search branches…"
		}
		ui.TextInput(c.Key(title+"-query"), &m.query).AutoFocus().FillWidth().Placeholder(placeholder)
	}
	ui.Scroll(c.Key(title + m.query)).FillWidth().MaxHeight(252).Children(func() {
		n := 0
		for i, item := range items {
			if !strings.Contains(strings.ToLower(item.name+" "+item.hint), strings.ToLower(m.query)) {
				continue
			}
			n++
			r := ui.Row(c.Key(i)).Height(44).Shrink(0).FillWidth().AlignItems(ui.Center).PaddingX(8).Gap(8).Radius(7).Focusable().Cursor(ui.CursorPointer).Tooltip(item.hint).Label(item.name)
			if r.Hovered() || r.FocusVisible() {
				r.Background(wash)
			}
			r.Children(func() {
				glyph(c, item.icon).Size(15, 15).TextColor(muted)
				ui.Column(c).MinWidth(0).Grow(1).Children(func() {
					ui.Text(c, item.name).FontSize(13).TextColor(ink).MaxLines(1).Ellipsis("…")
					ui.Text(c, item.hint).FontSize(11).TextColor(muted).MaxLines(1).Ellipsis("…")
				})
				if item.checked {
					glyph(c, "check").Size(14, 14).TextColor(ink)
				}
			})
			if r.Clicked() {
				item.action()
				return
			}
		}
		if n == 0 {
			completionHeading(c, "No results")
		}
	})
	if title == "Project" {
		ui.Row(c).FillWidth().Height(1).Background(edge)
		if nav(c, "plus", "New project", false) {
			a.pickWorkFolder()
		}
	}
}
