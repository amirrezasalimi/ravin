package desktop

import (
	"bytes"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"ravin/internal/acp"
)

// Only marker names cross the Lua queue boundary. The payloads belong to
// this tab, including while a queued message is being edited.
type draftFiles struct {
	items          map[string]*draftFile
	active, queued []string
	pending        []acp.Attachment
	previous       string
}

type draftFile struct {
	acp.Attachment
	thumb *ui.Bitmap
}

// Decode off the UI thread. Keep only the thumbnail while composing.
func (f *draftFile) bitmap(size int) *ui.Bitmap {
	data := f.PNG
	if f.Path != "" {
		file, err := os.Open(f.Path)
		if err != nil {
			return nil
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Size() > 32<<20 {
			return nil
		}
		data, err = io.ReadAll(io.LimitReader(file, 32<<20))
		if err != nil {
			return nil
		}
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Height <= 0 || cfg.Width > 40_000_000/cfg.Height {
		return nil
	}
	bm, _ := ui.DecodeBitmapScaled(data, size)
	return bm
}

func (a *app) imageChip(c *ui.Context, f *draftFile, title, tip string) bool {
	remove := false
	ui.Row(c).Height(34).Radius(12).Background(glass).PaddingX(5).AlignItems(ui.Center).Gap(4).Children(func() {
		preview := ui.Row(c.Key("preview")).AlignItems(ui.Center).Gap(6).Focusable().Cursor(ui.CursorPointer).Label("Preview " + title).Tooltip(tip)
		preview.Children(func() {
			ui.Image(c, f.thumb).Size(26, 26).Fit(ui.Cover).Radius(7)
			ui.Text(c, title).FontSize(12).TextColor(ink).MaxWidth(170).MaxLines(1).Ellipsis("…")
		})
		if preview.Clicked() {
			a.previewFile = f
			a.previewImage = f.thumb
			go func() {
				img := f.bitmap(4096)
				a.update(func() {
					if a.previewFile == f && img != nil {
						a.previewImage = img
					}
				})
			}()
		}
		remove = iconAction(c, "close", "Remove "+title, false, 22, 13)
	})
	return remove
}

func (d *draftFiles) prune() {
	for key := range d.items {
		if !slices.Contains(d.active, key) && !slices.Contains(d.queued, key) {
			delete(d.items, key)
		}
	}
	if len(d.active) == 0 {
		d.previous = ""
	}
}

func (d *draftFiles) resolve(keys []string, text string) []acp.Attachment {
	var files []acp.Attachment
	for _, key := range keys {
		if f, ok := d.items[key]; ok && (f.detachedText() || strings.Contains(text, key)) {
			files = append(files, f.Attachment)
		}
	}
	slices.SortStableFunc(files, func(a, b acp.Attachment) int {
		return strings.Index(text, a.Marker) - strings.Index(text, b.Marker)
	})
	return files
}

func (f *draftFile) detachedText() bool { return f.Text != "" && !strings.HasPrefix(f.Marker, "[@") }

func (t *chatTab) promptText(text string) string {
	for _, key := range t.files.active {
		if f := t.files.items[key]; f != nil && f.detachedText() {
			if text != "" {
				text += "\n"
			}
			text += key
		}
	}
	return text
}

func (a *app) hasPrompt() bool {
	return strings.TrimSpace(a.draft) != "" || len(a.tabs[a.current].files.active) > 0
}

func (a *app) chooseAttachments() {
	conn, key, dir := a.connection, a.tabs[a.current].key, a.cwd
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "Attach files", Multiple: true, DefaultPath: dir})
		a.update(func() {
			if a.connection != conn || a.tabs[a.current].key != key {
				return
			}
			if err != nil {
				a.problem = err.Error()
				return
			}
			a.tabs[a.current].files.addPaths(paths)
			a.focusPrompt = true
		})
	}()
}

func (d *draftFiles) addPaths(paths []string) {
	for _, path := range paths {
		d.pending = append(d.pending, acp.Attachment{Path: path, Name: filepath.Base(path)})
	}
}

func (a *app) pasteAttachment(text string) bool {
	d := &a.tabs[a.current].files
	if paths, _ := mygo.Clipboard.ReadFiles(); len(paths) > 0 {
		d.addPaths(paths)
	} else if text == "" {
		png := mygo.Clipboard.ReadImage()
		if len(png) == 0 {
			return false
		}
		if !a.caps.Image {
			a.problem = "This agent doesn't accept pasted images"
			return true
		}
		d.pending = append(d.pending, acp.Attachment{PNG: png})
	} else if strings.Count(text, "\n") >= 20 || utf8.RuneCountInString(text) >= 2000 {
		d.pending = append(d.pending, acp.Attachment{Text: text})
	} else {
		return false
	}
	return true
}

func (a *app) attachmentChips(c *ui.Context, tab *chatTab) {
	d := &tab.files
	if !slices.ContainsFunc(d.active, func(key string) bool { return !strings.HasPrefix(key, "[@") }) {
		return
	}
	ui.Row(c.Key("attachments")).FillWidth().Wrap().Gap(4).Children(func() {
		for i, key := range d.active {
			f := d.items[key]
			if f == nil || strings.HasPrefix(key, "[@") {
				continue
			}
			title, tip := f.Name, f.Path
			if f.Text != "" {
				tip = fmt.Sprintf("%d lines · %d bytes", strings.Count(f.Text, "\n")+1, len(f.Text))
			} else {
				title = strings.Trim(key, "[]")
				if f.Path != "" {
					title += " · " + f.Name
				}
			}
			if r := []rune(title); len(r) > 36 {
				title = string(r[:26]) + "…" + string(r[len(r)-9:])
			}
			var remove bool
			if f.thumb != nil {
				remove = a.imageChip(c.Key(key), f, title, tip)
			} else {
				remove = chip(c.Key(key), title+"  ×").Tooltip(tip).Label("Remove " + title).Clicked()
			}
			if remove {
				if f.Text == "" {
					before := []rune(a.draft)
					pos := min(tab.selectionEnd, len(before))
					tab.selectionStart = utf8.RuneCountInString(strings.ReplaceAll(string(before[:pos]), key, ""))
					tab.selectionEnd = tab.selectionStart
					a.draft = strings.ReplaceAll(a.draft, key, "")
					tab.restoreCaret = true
				}
				d.active = slices.Delete(d.active, i, i+1)
				d.prune()
				if tab.pages != nil {
					tab.pages.queued = ""
				}
				a.focusPrompt = true
				break
			}
		}
	})
}

func (a *app) attachmentInput(input ui.Element, tab *chatTab) {
	d := &tab.files
	input.OnPaste(a.pasteAttachment)
	if len(d.pending) > 0 {
		if d.items == nil {
			d.items = make(map[string]*draftFile)
		}
		var insert []string
		for _, f := range d.pending {
			kind := "File"
			switch strings.ToLower(filepath.Ext(f.Name)) {
			case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".avif", ".heic", ".bmp", ".tiff":
				kind = "Image"
			}
			if len(f.PNG) > 0 {
				kind = "Image"
			}
			for n := 1; ; n++ {
				f.Marker = fmt.Sprintf("[%s %d]", kind, n)
				if f.Text != "" {
					f.Name = fmt.Sprintf("pasted-%d.txt", n)
					f.Marker = "[" + f.Name + "]"
				}
				if _, used := d.items[f.Marker]; !used && !strings.Contains(a.draft, f.Marker) {
					break
				}
			}
			item := &draftFile{Attachment: f}
			d.items[f.Marker] = item
			if kind == "Image" {
				if a.caps.Image {
					item.PrepareImage()
				}
				go func() {
					thumb := item.bitmap(96)
					a.update(func() { item.thumb = thumb })
				}()
			}
			d.active = append(d.active, f.Marker)
			if f.Text == "" {
				insert = append(insert, f.Marker)
			}
		}
		d.pending = nil
		if len(insert) > 0 {
			start, end := input.TextSelection()
			input.ReplaceText(start, end, strings.Join(insert, " ")).Focus()
		}
		if tab.pages != nil {
			tab.pages.queued = ""
		}
	}
	if len(d.active) == 0 {
		return
	}
	// Backspace or Delete on a marker removes the entire token. Selections,
	// cut and other edits that remove a marker also release its attachment.
	d.active = slices.DeleteFunc(d.active, func(key string) bool {
		if d.items[key] == nil {
			return true
		}
		if d.items[key].detachedText() || strings.Contains(a.draft, key) || slices.ContainsFunc(tab.chips, func(ch draftChip) bool { return ch.Inline == key && strings.Contains(a.draft, ch.Mention) }) {
			return false
		}
		if at := strings.Index(d.previous, key); at >= 0 && len(d.previous) == len(a.draft)+1 && utf8.RuneCountInString(key) == len(key) {
			end := at + len(key) - 1
			if a.draft[:at] == d.previous[:at] && a.draft[end:] == d.previous[end+1:] {
				pos := utf8.RuneCountInString(a.draft[:at])
				input.ReplaceText(pos, pos+len(key)-1, "")
			}
		}
		return true
	})
	d.previous = a.draft
	d.prune()
}
