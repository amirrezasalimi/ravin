package desktop

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"

	"ravin/internal/background"
)

const documentLimit = 4 << 20

type panelDocument struct {
	selected                             []ui.SelectedText
	code                                 *editor.State
	prose                                *ui.TextBuffer
	version                              uint64
	cached, query                        string
	start, end                           int
	find, focusFind, wrap                bool
	zoom                                 float32
	imageBytes                           int
	changed                              bool
	image                                *ui.Bitmap
	video                                bool
	gifData                              []byte
	entries                              []os.DirEntry
	original, problem, filter            string
	preview, loading, saving, confirm    bool
	info                                 os.FileInfo
	nextCheck                            time.Time
	checking, conflict, refresh, missing bool
	diskError                            string
}

func (t *panelTab) dirty() bool {
	d := t.view
	if d == nil {
		return false
	}
	if d.prose != nil && d.version != d.prose.Version() {
		d.text()
	}
	return d.saving || d.changed || d.code != nil && d.code.Buffer.Modified()
}

func (d *panelDocument) text() string {
	if d.prose == nil {
		var out strings.Builder
		d.code.Buffer.WriteTo(&out)
		return out.String()
	}
	if v := d.prose.Version(); v != d.version {
		d.cached, d.version = d.prose.String(), v
		d.changed = d.cached != d.original
	}
	return d.cached
}

func (s *panelSet) dirty() bool {
	return s != nil && (slices.ContainsFunc(s.left.tabs, (*panelTab).dirty) || slices.ContainsFunc(s.right.tabs, (*panelTab).dirty))
}

func (a *app) hasFileEdits() bool {
	check := func(t chatTab) bool { return t.panels.dirty() }
	if slices.ContainsFunc(a.tabs, check) {
		return true
	}
	for _, conn := range a.connections {
		if conn != a.connection && slices.ContainsFunc(conn.tabs, check) {
			return true
		}
	}
	return false
}

func documentIcon(name string) string {
	if strings.EqualFold(filepath.Base(name), "README") {
		return "file-markdown"
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown":
		return "file-markdown"
	case ".txt":
		return "file-text"
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		return "file-image"
	case ".mp4", ".mov", ".m4v", ".webm", ".mkv", ".avi", ".mpg", ".mpeg", ".ogv", ".3gp":
		return "file-video"
	case ".json", ".csv", ".toml", ".yaml":
		return "file-data"
	}
	return "file-code"
}

func (a *app) openDocument(side, path string) {
	a.openDocumentAt(side, path, 0)
}

func (a *app) openDocumentAt(side, path string, line int) {
	t := &panelTab{Kind: "files", Key: path, Icon: documentIcon(path), Title: filepath.Base(path)}
	base, _, _ := strings.Cut(t.Title, ".")
	t.preview = t.Icon == "file-markdown" && strings.EqualFold(base, "README") && line == 0
	if path == a.cwd {
		t.Title, t.Icon = "File viewer", "folder"
	}
	a.openPanel(side, t)
	if t.ID != 0 {
		a.loadDocument(t)
	}
	if line > 0 {
		a.panelSet().side(side).active.line = line
	}
}

func (a *app) invalidateChanges(dir string) {
	for _, tab := range a.tabs {
		if p := tab.panels; p != nil && p.dir == dir {
			for _, stack := range []*panelStack{&p.left, &p.right} {
				for _, t := range stack.tabs {
					if t.Kind == "changes" {
						t.view, t.restore = nil, true
					}
				}
			}
		}
	}
}

// Publish only to the tab that started the read, even after a move or a
// project switch. Superseded reads never replace a new editor.
func (a *app) loadDocument(t *panelTab) {
	pending := &panelDocument{loading: true}
	t.view = pending
	dir, key, kind := a.cwd, t.Key, t.Kind
	go func() {
		d := &panelDocument{}
		var err error
		if kind == "files" {
			err = d.read(dir, key, nil)
		} else {
			err = d.git(a.ctx, dir, kind, key)
		}
		if err != nil {
			d.problem = err.Error()
		}
		a.update(func() {
			if t.view != pending {
				return
			}
			d.preview = t.preview && d.prose != nil && t.Icon == "file-markdown"
			d.refresh = pending.refresh
			if t.restore {
				d.wrap = t.wrap
				if d.code != nil {
					d.code.SoftWrap = t.wrap
				}
				t.restore = false
			}
			t.view = d
			if d.entries != nil {
				t.Icon = "folder"
			}
		})
	}()
}

// Only visible tabs schedule checks. A hidden tab catches up on its next
// frame. Stat the path, not a retained handle: agents often rename over it.
func (a *app) watchDocument(c *ui.Context, t *panelTab) {
	d := t.view
	if d.checking || d.saving {
		return
	}
	now := c.Now()
	if !d.refresh && now.Before(d.nextCheck) {
		c.After(d.nextCheck.Sub(now))
		return
	}
	d.checking = true
	d.nextCheck = now.Add(2 * time.Second)
	a.checkDocument(t)
}

func (a *app) checkDocument(t *panelTab) {
	d := t.view
	dir, path, previous, original := a.cwd, t.Key, d.info, d.original
	identity := previous
	if d.missing {
		identity = nil
	}
	if d.refresh || d.missing || d.conflict && !t.dirty() {
		previous = nil
	}
	d.refresh = false
	go func() {
		fresh := &panelDocument{}
		err := fresh.read(dir, path, previous)
		moved := ""
		if errors.Is(err, os.ErrNotExist) && identity != nil {
			moved = movedDocument(dir, path, identity)
			if moved != "" {
				err = fresh.read(dir, moved, nil)
			}
		}
		a.update(func() {
			d.checking = false
			if t.view != d || t.Key != path || d.saving || d.original != original {
				return
			}
			if moved != "" && err == nil {
				t.Key, t.Title, t.Icon = moved, filepath.Base(moved), documentIcon(moved)
				if fresh.entries != nil {
					t.Icon = "folder"
				}
				a.workspaceDirty = true
			}
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					d.missing = true
					d.diskError = "File deleted or moved."
					if t.dirty() {
						d.diskError += " Your edits are preserved."
					} else if d.info != nil {
						// Release stale buffers and media, keeping only display preferences
						// and the path subscription for a later recreation.
						t.view = &panelDocument{missing: true, refresh: d.refresh, nextCheck: d.nextCheck, diskError: d.diskError,
							preview: d.preview, wrap: d.wrap, zoom: d.zoom, filter: d.filter}
					}
					return
				}
				d.diskError = err.Error()
				return
			}
			wasMissing := d.missing
			d.diskError, d.missing = "", false
			if fresh.info == nil {
				return // unchanged
			}
			d.info = fresh.info
			if moved == "" && (fresh.code != nil || fresh.prose != nil) && (d.code != nil || d.prose != nil) && fresh.original == d.original {
				d.conflict = false
				return
			}
			// The user may have started typing while the read was in flight.
			if t.dirty() {
				d.conflict = fresh.original != d.original || fresh.code == nil && fresh.prose == nil
				return
			}
			fresh.nextCheck, fresh.refresh = d.nextCheck, d.refresh
			fresh.zoom, fresh.filter = d.zoom, d.filter
			if fresh.prose != nil && (d.prose != nil || wasMissing) {
				fresh.preview, fresh.find, fresh.query = d.preview && t.Icon == "file-markdown", d.find, d.query
				fresh.wrap = d.wrap
			}
			if fresh.code != nil && (d.code != nil || wasMissing) {
				fresh.wrap, fresh.code.SoftWrap = d.wrap, d.wrap
			}
			if fresh.code != nil && d.code != nil {
				fresh.code.SetSelections(d.code.Selections()...)
				fresh.code.SetScrollY(d.code.ScrollY())
			}
			t.view = fresh
			t.Icon = documentIcon(t.Key)
			if fresh.entries != nil {
				t.Icon = "folder"
			}
		})
	}()
}

func (d *panelDocument) read(dir, path string, previous os.FileInfo) error {
	return d.readMedia(dir, path, previous, false)
}

func (d *panelDocument) readMedia(dir, path string, previous os.FileInfo, thumbnail bool) error {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	info, err := root.Stat(rel)
	if err != nil {
		return err
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return fmt.Errorf("Not a regular file")
	}
	if previous != nil && os.SameFile(previous, info) && previous.Size() == info.Size() && previous.ModTime().Equal(info.ModTime()) {
		return nil
	}
	f, err := root.Open(rel)
	if err != nil {
		return err
	}
	defer f.Close()
	d.info, err = f.Stat()
	if err != nil {
		return err
	}
	if info.IsDir() {
		if thumbnail {
			return fmt.Errorf("Not a media file")
		}
		d.entries, err = f.ReadDir(-1)
		slices.SortFunc(d.entries, func(x, y os.DirEntry) int {
			if x.IsDir() != y.IsDir() {
				if x.IsDir() {
					return -1
				}
				return 1
			}
			return strings.Compare(strings.ToLower(x.Name()), strings.ToLower(y.Name()))
		})
		return err
	}
	if documentIcon(path) == "file-video" {
		// The system decoder streams from disk, independent of the editor limit.
		d.video = true
		return nil
	}
	if documentIcon(path) == "file-image" {
		if info.Size() > 32<<20 {
			return fmt.Errorf("Image exceeds 32 MiB")
		}
		data, err := io.ReadAll(io.LimitReader(f, 32<<20))
		if err != nil {
			return err
		}
		img := draftFile{}
		img.PNG = data
		d.imageBytes = len(data)
		imageSize := 3000
		if thumbnail {
			imageSize = 480
		}
		d.image = img.bitmap(imageSize)
		if d.image == nil {
			return fmt.Errorf("Unsupported or oversized image")
		}
		if !thumbnail && strings.EqualFold(filepath.Ext(path), ".gif") && playableGIF(data) {
			d.gifData, d.video = data, true
			d.image = nil
		}
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(f, documentLimit+1))
	if err != nil {
		return err
	}
	if len(data) > documentLimit {
		return fmt.Errorf("File exceeds 4 MiB")
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return fmt.Errorf("Binary file")
	}
	d.setCode(path, string(data))
	return nil
}

func (d *panelDocument) setCode(name, text string) {
	d.original = text
	if icon := documentIcon(name); icon == "file-markdown" || icon == "file-text" {
		d.prose = ui.NewTextBuffer(text)
		d.cached, d.version, d.wrap = text, d.prose.Version(), true
		return
	}
	b := editor.NewBuffer(text)
	b.SetLanguage(editor.LanguageForText(name, text))
	d.code = &editor.State{Buffer: b, Label: filepath.Base(name), NoScrollPastEnd: true}
}

func (d *panelDocument) git(parent context.Context, dir, kind, key string) error {
	ctx, cancel := context.WithTimeout(parent, 12*time.Second)
	defer cancel()
	args := []string{"--no-pager", "-C", dir}
	switch kind {
	case "history":
		args = append(args, "log", "-100", "--format=%H %s")
	case "commit":
		args = append(args, "show", "--no-ext-diff", "--no-textconv", "--color=never", key, "--")
	case "changes":
		args = append(args, "diff", "--no-ext-diff", "--no-textconv", "--color=never", "HEAD", "--")
	}
	cmd := background.CommandContext(ctx, "git", args...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err = cmd.Start(); err != nil {
		return err
	}
	data, err := io.ReadAll(io.LimitReader(out, documentLimit+1))
	if err != nil || len(data) > documentLimit {
		cancel()
	}
	wait := cmd.Wait()
	if err != nil {
		return err
	}
	if len(data) > documentLimit {
		return fmt.Errorf("Git output exceeds 4 MiB")
	}
	if wait != nil {
		return fmt.Errorf("%v: %s", wait, strings.TrimSpace(stderr.String()))
	}
	if len(data) == 0 {
		return fmt.Errorf("No tracked changes")
	}
	d.setCode("changes.diff", strings.ToValidUTF8(string(data), "�"))
	d.code.ReadOnly = true
	return nil
}

func (a *app) documentPanel(c *ui.Context, side string, t *panelTab) {
	d := t.view
	if d == nil {
		a.loadDocument(t)
		d = t.view
	}
	if d.loading {
		ui.Box(c.Key("loading")).Fill().Center().Children(func() {
			ui.Spinner(c).Size(18, 18).Label("Loading")
		})
		return
	}
	if t.Kind == "files" && a.update != nil {
		a.watchDocument(c, t)
	}
	if d.missing && !t.dirty() {
		ui.Column(c.Key("missing")).Fill().Center().Gap(8).Children(func() {
			glyph(c, "file").Size(28, 28).TextColor(muted)
			ui.Text(c, "Deleted or moved: "+t.Title).TextColor(muted).MaxLines(1).Ellipsis("…")
			if t.Key != a.cwd && flat(c, "Open parent folder").Clicked() {
				a.openDocument(side, filepath.Dir(t.Key))
			}
		})
		return
	}
	if t.line > 0 {
		d.preview = false
	}
	defer func() {
		if d.preview != t.preview || d.wrap != t.wrap {
			t.preview, t.wrap = d.preview, d.wrap
			a.workspaceDirty = true
		}
	}()
	rel, _ := filepath.Rel(a.cwd, t.Key)
	imageFile := d.image != nil || d.gifData != nil
	if imageFile && side == "right" && !a.terminalFocused && a.dialog == "" && !a.palette && !a.preferences && a.previewImage == nil && a.lightbox == "" {
		if (c.Shortcut(ui.Ctrl, ui.KeyC) || c.Shortcut(ui.Super, ui.KeyC)) && !c.ShortcutRepeated() {
			a.copyImage(t.Key)
		}
	}
	data := props{"path": t.Key, "relative": rel, "side": side, "kind": t.Kind, "dirty": t.dirty()}
	a.surface(c, "fileViewerHeader", data, func() {
		bar := ui.Row(c.Key("tools")).FillWidth().Height(40).PaddingX(4).Gap(2).AlignItems(ui.Center)
		width := bar.Bounds().W
		bar.Children(func() {
			if t.Kind == "files" && t.Key != a.cwd {
				fadingTitle(c, rel, muted)
			} else {
				fadingTitle(c, filepath.Base(a.cwd), muted)
			}
			if t.dirty() && flat(c, "Save").Disabled(d.saving).Tooltip("Save  ⌘S").Clicked() {
				a.saveDocument(t)
			}
			if (d.code != nil || d.prose != nil) && t.Kind != "history" {
				if !d.preview {
					if action(c, "search", "Find  ⌘F", false) {
						d.toggleFind()
					}
					if width >= 440 && action(c, "wrap-text", "Wrap lines  ⌥Z", false) {
						d.toggleWrap()
					}
				}
				if t.Icon == "file-markdown" {
					if width >= 440 {
						ui.Row(c.Key("format")).Radius(7).Padding(2).Background(wash).Children(func() {
							for _, mode := range []struct {
								icon, label string
								preview     bool
							}{{"eye", "Preview", true}, {"file-code", "Code", false}} {
								b := ui.Row(c.Key(mode.label)).Size(26, 24).Center().Radius(5).Focusable().Cursor(ui.CursorPointer).Label(mode.label).Tooltip(mode.label)
								tabStyle(b, d.preview == mode.preview, a.opts.Light)
								b.Children(func() { glyph(c, mode.icon).Size(16, 16).TextColor(ink) })
								if b.Clicked() {
									d.preview = mode.preview
								}
							}
						})
					} else {
						icon, label := "eye", "Preview"
						if d.preview {
							icon, label = "file-code", "Code"
						}
						if action(c, icon, label, false) {
							d.preview = !d.preview
						}
					}
				}
			}
			if d.image != nil {
				z := d.zoom
				if z == 0 {
					z = 1
				}
				if action(c, "minus", "Zoom out", false) {
					d.zoom = max(.02, z/1.25)
				}
				label := "Fit"
				if d.zoom != 0 {
					label = fmt.Sprintf("%.0f%%", 100*d.zoom)
				}
				if flat(c, label).Clicked() {
					if d.zoom == 0 {
						d.zoom = 1
					} else {
						d.zoom = 0
					}
				}
				if action(c, "plus", "Zoom in", false) {
					d.zoom = min(32, z*1.25)
				}
			}
			file := t.Kind == "files" && t.Key != a.cwd
			if file && width >= 640 {
				if action(c, "copy", "Copy path", false) {
					c.WriteClipboard(t.Key)
				}
				if action(c, "folder", "Reveal in folder", false) {
					go mygo.Shell.ShowItemInFolder(t.Key)
				}
				if action(c, "arrow-up-right", "Open externally", false) {
					a.openExternalFile(t.Key)
				}
			}
			more := ui.ButtonBase(c.Key("more")).Size(28, 28).Radius(6).Center().Label("More file actions").Tooltip("More")
			if more.Hovered() {
				more.Background(wash)
			}
			more.Children(func() { glyph(c, "more-horizontal").TextColor(muted) })
			more.Menu(func(m *ui.Menu) {
				if file {
					if imageFile && m.Item("Copy image").Icon(menuIcon("copy")).Chosen() {
						a.copyImage(t.Key)
					}
					if m.Item("Parent folder").Icon(menuIcon("folder")).Chosen() {
						a.openDocument(side, filepath.Dir(t.Key))
					}
					if m.Item("Copy relative path").Icon(menuIcon("copy")).Chosen() {
						c.WriteClipboard(rel)
					}
					if m.Item("Copy path").Chosen() {
						c.WriteClipboard(t.Key)
					}
					if m.Item("Reveal in folder").Chosen() {
						go mygo.Shell.ShowItemInFolder(t.Key)
					}
					if m.Item("Open externally").Chosen() {
						a.openExternalFile(t.Key)
					}
					if m.Item("Add to chat").Icon(menuIcon("clip")).Chosen() {
						a.attachDocument(c, side, t, rel)
					}
					if !d.preview && (d.prose != nil || d.code != nil) && m.Item("Wrap lines").Icon(menuIcon("wrap-text")).Chosen() {
						d.toggleWrap()
					}
				}
				if m.Item("Reload").Icon(menuIcon("refresh")).Disabled(d.saving).Chosen() {
					if t.dirty() {
						d.confirm = true
					} else {
						a.loadDocument(t)
					}
				}
			})
		})
	})
	if d.confirm {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			if flat(c, "Discard changes").Clicked() {
				a.loadDocument(t)
			}
			if flat(c, "Keep editing").Clicked() {
				d.confirm = false
			}
		})
	}
	if d.diskError != "" {
		ui.Text(c, d.diskError).FillWidth().FontSize(12).TextColor(muted).Selectable()
	} else if d.conflict {
		ui.Text(c, "File changed on disk. Your edits are preserved. Reload to discard them.").FillWidth().FontSize(12).TextColor(warning)
	} else if d.problem != "" {
		ui.Text(c, d.problem).FillWidth().FontSize(12).TextColor(muted).Selectable()
	}
	a.surface(c, "fileViewer", data, func() {
		switch {
		case d.entries != nil:
			ui.TextInput(c.Key("filter"), &d.filter).Placeholder("Filter files…").FillWidth()
			ui.Scroll(c.Key(t.Key)).Grow(1).MinHeight(0).FillWidth().Children(func() {
				for _, e := range d.entries {
					if !strings.Contains(strings.ToLower(e.Name()), strings.ToLower(d.filter)) {
						continue
					}
					path := filepath.Join(t.Key, e.Name())
					icon := documentIcon(path)
					if e.IsDir() {
						icon = "folder"
					}
					row := props{"name": e.Name(), "path": path, "directory": e.IsDir()}
					r := ui.Column(c.Key(path)).FillWidth()
					if !e.IsDir() {
						r.Drag(draggedFile(path))
					}
					r.ContextMenu(func(m *ui.Menu) {
						if m.Item("Open in other split").Chosen() {
							other := "left"
							if side == "left" {
								other = "right"
							}
							a.openDocument(other, path)
						}
						if m.Item("Copy path").Chosen() {
							c.WriteClipboard(path)
						}
						if m.Item("Add to chat").Chosen() {
							a.addPath(path)
						}
						a.pluginMenu(c, m, "file", row)
					})
					r.Children(func() {
						a.surface(c, "fileRow", row, func() {
							if nav(c, icon, e.Name(), false) {
								a.openDocument(side, path)
							}
						})
					})
				}
			})
		case d.video:
			a.videoPanel(c, t.Key, d)
		case d.image != nil:
			draw := func() {
				ui.Image(c.Key(t.Key), d.image).Fill().Fit(ui.Contain).Label("Image " + t.Title)
				mediaDrag(c, t.Key)
			}
			if d.zoom == 0 {
				ui.Box(c.Key("fit")).Fill().Children(draw)
				return
			}
			w, h := d.image.Size()
			ui.ScrollBoth(c.Key("zoom")).Fill().Children(func() {
				ui.Box(c.Key("scaled")).Size(float32(w)*d.zoom, float32(h)*d.zoom).Children(draw)
			})
		case d.code == nil && d.prose == nil:
			return
		case t.Kind == "history":
			ui.Scroll(c.Key("commits")).Fill().Children(func() {
				for line := range strings.SplitSeq(d.original, "\n") {
					sha, subject, ok := strings.Cut(line, " ")
					if !ok || len(sha) < 7 {
						continue
					}
					a.surface(c, "gitCommit", props{"sha": sha, "subject": subject}, func() {
						if nav(c.Key(sha), "git-commit", subject, false) {
							commit := &panelTab{Kind: "commit", Key: sha, Title: sha[:7], Icon: "git-commit"}
							a.openPanel(side, commit)
							if commit.ID != 0 {
								a.loadDocument(commit)
							}
						}
					})
				}
			})
		case d.preview:
			box := ui.Column(c.Key("preview-selection")).Fill().Clip()
			box.Children(func() {
				ui.Scroll(c.Key("rendered")).Fill().Children(func() {
					d.selected = a.markdownPreview(c, d.text())
				})
				a.selectionChat(c, box, side, t, rel)
			})
		default:
			box := ui.Column(c.Key("source-selection")).Fill().Clip()
			box.Children(func() {
				var view ui.Element
				if d.prose != nil {
					view = d.proseView(c, t.Title)
					if t.line > 0 {
						s := d.prose.Snapshot()
						start, end := s.LineRange(min(t.line, s.LineCount()) - 1)
						view.SetTextSelection(start, end)
					}
				} else {
					d.code.Theme = a.codeColors(c)
					if t.line > 0 {
						d.code.GoTo(editor.Pos{Line: min(t.line, d.code.Buffer.LineCount()) - 1})
					}
					view = editor.View(c.Key("source"), d.code).Fill()
				}
				t.line = 0
				if view.Focused() && view.Shortcut(ui.Alt, ui.KeyZ) {
					d.toggleWrap()
				}
				if view.Focused() && view.Shortcut(ui.Super, ui.KeyS) && t.dirty() && !d.saving {
					a.saveDocument(t)
				}
				a.selectionChat(c, box, side, t, rel)
			})
		}
	})
	if t.Kind == "files" && (d.prose != nil || d.code != nil || d.image != nil) {
		ui.Row(c.Key("status")).Height(26).Shrink(0).FillWidth().PaddingX(4).AlignItems(ui.Center).Children(func() {
			ui.Text(c, d.status(t)).Grow(1).MinWidth(0).TextColor(faint).FontSize(11).MaxLines(1).Ellipsis("…")
		})
	}
}

func (a *app) openExternalFile(path string) {
	go func() {
		if err := mygo.Shell.OpenPath(path); err != nil {
			a.update(func() { a.problem = err.Error() })
		}
	}()
}

func (d *panelDocument) status(t *panelTab) string {
	var parts []string
	size := len(d.original)
	if d.image != nil {
		w, h := d.image.Size()
		parts = append(parts, fmt.Sprintf("%d × %d", w, h), strings.ToUpper(strings.TrimPrefix(filepath.Ext(t.Key), ".")))
		size = d.imageBytes
	} else {
		var lines int
		if d.prose != nil {
			lines = d.prose.LineCount()
			size = d.prose.ByteLen()
			if t.Icon == "file-markdown" {
				parts = append(parts, "Markdown")
			} else {
				parts = append(parts, "Plain text")
			}
		} else {
			lines = d.code.Buffer.LineCount()
			size = d.code.Buffer.Len()
			if lang := d.code.Buffer.Language(); lang != nil {
				parts = append(parts, lang.Name)
			}
		}
		if lines == 1 {
			parts = append(parts, "1 line")
		} else {
			parts = append(parts, fmt.Sprintf("%d lines", lines))
		}
	}
	switch {
	case size < 1024:
		parts = append(parts, fmt.Sprintf("%d B", size))
	case size < 1<<20:
		parts = append(parts, fmt.Sprintf("%.0f KB", float64(size)/1024))
	default:
		parts = append(parts, fmt.Sprintf("%.1f MB", float64(size)/(1<<20)))
	}
	return strings.Join(parts, "  ·  ")
}

func (d *panelDocument) toggleWrap() {
	d.wrap = !d.wrap
	if d.code != nil {
		d.code.SoftWrap = d.wrap
	}
}

func (d *panelDocument) toggleFind() {
	if d.code != nil {
		d.code.Find("")
		return
	}
	d.find = !d.find
	d.focusFind = d.find
}

func (a *app) markdownPreview(c *ui.Context, text string) []ui.SelectedText {
	// GitHub-style document sizes, independent of the compact desktop theme.
	theme := &markdown.Theme{Font: contentFont(text), FontSize: 16, LineHeight: 1.5,
		CodeSize: .875, Text: ink, Strong: ink, CodeColors: a.codeColors(c)}
	for i, size := range [...]float32{32, 24, 20, 16, 14, 13.6} {
		theme.Headings[i].Size = size / theme.FontSize
		theme.Headings[i].Weight = 600
	}
	code, plugin := a.codeRenderer(), a.blockRenderer()
	opts := &markdown.Options{Theme: theme, CodeBlock: code}
	// A Latin project name often precedes RTL lists and tables. Give those
	// blocks their own layout direction while keeping native Markdown styling.
	opts.Block = func(c *ui.Context, doc *parser.Document, i int) bool {
		if plugin != nil && plugin(c, doc, i) {
			return true
		}
		b := doc.Block(i)
		if b.Parent != 0 || (b.Kind != parser.List && b.Kind != parser.Table) {
			return false
		}
		dir := blockDirection(doc, i, c.Direction())
		if dir == c.Direction() {
			return false
		}
		ui.Column(c).Direction(dir).FillWidth().Children(func() {
			markdown.View(c, doc.Source()[b.Start:b.End], &markdown.Options{
				Theme: theme, CodeBlock: code, Block: plugin, ShareSelection: true,
			}).FillWidth()
		})
		return true
	}
	var parts []ui.SelectedText
	ui.Column(c).Direction(textDirection(text)).FillWidth().Children(func() {
		parts = markdown.View(c, text, opts).FillWidth().Selectable().SelectedTexts()
	})
	return parts
}

func blockDirection(doc *parser.Document, i int, fallback ui.Direction) ui.Direction {
	end := doc.Block(i).Next
	for j := i + 1; j < end; j++ {
		if kind := doc.Block(j).Kind; kind != parser.Paragraph && kind != parser.TableCell {
			continue
		}
		for _, in := range doc.Inlines(j) {
			if in.Kind == parser.Text {
				if dir, ok := strongDirection(in.Text); ok {
					return dir
				}
			}
		}
	}
	return fallback
}

func (d *panelDocument) proseView(c *ui.Context, title string) ui.Element {
	next, closeFind := false, false
	if d.find {
		ui.Row(c.Key("find")).FillWidth().AlignItems(ui.Center).Children(func() {
			field := ui.TextInput(c.Key("query"), &d.query).Grow(1).MinWidth(0).Placeholder("Find")
			if d.focusFind {
				field.Focus()
				d.focusFind = false
			}
			next = action(c, "arrow-right", "Find next", false) || field.Submitted()
			closeFind = action(c, "close", "Close find", false) || field.Shortcut(0, ui.KeyEscape)
		})
	}
	// MyGo's Start alignment resolves the first strong character separately
	// for each paragraph. Forcing RTL on the container would pin every line
	// to the right, including English paragraphs in a Persian document.
	view := ui.TextAreaBufferBase(c.Key(d.prose), d.prose).Label(title).Fill().Padding(8).Font("Ravin Vazir UI, ui-monospace").FontSize(14).FixedLineHeight(21).TextColor(ink).Direction(ui.LeftToRight).ReadOnly(d.saving).FocusRing(false)
	if !d.wrap {
		view.NoWrap()
	}
	if view.Focused() && view.Shortcut(ui.Super, ui.KeyF) {
		d.toggleFind()
		c.After(0)
	}
	if closeFind {
		d.find = false
		view.Focus()
	}
	if next && d.query != "" {
		text := d.text()
		offset := len(d.prose.Slice(0, max(d.start, d.end)))
		at := strings.Index(text[offset:], d.query)
		if at < 0 {
			at = strings.Index(text, d.query)
		} else {
			at += offset
		}
		if at >= 0 {
			start := utf8.RuneCountInString(text[:at])
			view.SetTextSelection(start, start+utf8.RuneCountInString(d.query))
		}
	}
	d.start, d.end = view.TextSelection()
	return view
}

func (a *app) saveDocument(t *panelTab) {
	d := t.view
	dir, path, original, text := a.cwd, t.Key, d.original, d.text()
	d.saving = true
	if d.code != nil {
		d.code.ReadOnly = true
	}
	go func() {
		err := writeDocument(dir, path, original, text)
		a.update(func() {
			d.saving = false
			if d.code != nil {
				d.code.ReadOnly = false
			}
			if err != nil {
				d.problem = err.Error()
				return
			}
			if d.code != nil {
				d.code.Buffer.MarkSaved()
			}
			d.original, d.problem, d.confirm, d.changed = text, "", false, false
			d.info, d.conflict, d.diskError = nil, false, ""
			a.notify("file.saved", props{"path": path, "cwd": dir})
		})
	}()
}

func writeDocument(dir, path, original, text string) error {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	info, err := root.Lstat(rel)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != int64(len(original)) {
		return fmt.Errorf("File changed on disk. Reload before saving.")
	}
	current, err := root.ReadFile(rel)
	if err != nil {
		return err
	}
	if string(current) != original {
		return fmt.Errorf("File changed on disk. Reload before saving.")
	}
	tmp := filepath.Join(filepath.Dir(rel), fmt.Sprintf(".ravin-%d", time.Now().UnixNano()))
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	_, err = f.WriteString(text)
	if err == nil {
		err = f.Chmod(info.Mode().Perm())
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return root.Rename(tmp, rel)
}
