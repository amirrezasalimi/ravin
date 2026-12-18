package desktop

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
	"github.com/egoist/mygo/ui/video"
)

type draggedFile string

// MyGo copies the drag source under the pointer. Keep the full-size media
// outside that source and drag only a small filename badge.
func mediaDrag(c *ui.Context, path string) {
	layer := ui.Box(c.Key("media-drag")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		Focusable().FocusRing(false).Label("Drag " + filepath.Base(path)).Drag(draggedFile(path))
	origin := ui.Local(layer, "origin", func() ui.Point { return ui.Point{} })
	if layer.Dragging() {
		layer.Children(func() {
			ui.Text(c, filepath.Base(path)).Absolute().Top(origin.Y+10).Left(origin.X+10).
				FontSize(12).TextColor(ink).Background(glass).Radius(7).Padding(5, 9).
				MaxWidth(160).MaxLines(1).Ellipsis("…")
		})
	} else if layer.Pressed() {
		origin.X, origin.Y, _ = layer.PointerPosition()
	}
}

func (a *app) copyImage(path string) {
	dir := a.cwd
	go func() {
		data, err := clipboardPNG(dir, path)
		if err == nil {
			err = mygo.Clipboard.WriteImage(data)
		}
		a.update(func() {
			a.notice, a.noticeUntil = "Image copied", time.Now().Add(2*time.Second)
			if err != nil {
				a.notice = "Couldn't copy image: " + err.Error()
			}
		})
	}()
}

// Copy at source resolution, independent of the viewer's zoom and thumbnail.
func clipboardPNG(dir, path string) ([]byte, error) {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return nil, err
	}
	f, err := os.OpenInRoot(dir, rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 32<<20))
	if err != nil {
		return nil, err
	}
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Height <= 0 || cfg.Width > 40_000_000/cfg.Height {
		return nil, fmt.Errorf("image too large")
	}
	if kind == "png" {
		return data, nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	err = png.Encode(&out, img)
	return out.Bytes(), err
}

// MyGo decodes every GIF frame into memory. Count the frame rectangles
// first, keeping stills and oversized animations in the normal image viewer.
func playableGIF(b []byte) bool {
	if len(b) < 13 || string(b[:3]) != "GIF" {
		return false
	}
	pixels := func(p []byte) int64 {
		return int64(binary.LittleEndian.Uint16(p)) * int64(binary.LittleEndian.Uint16(p[2:]))
	}
	if n := pixels(b[6:]); n == 0 || n > 4096*2160 {
		return false
	}
	palette := func(flags byte) int {
		if flags&128 == 0 {
			return 0
		}
		return 6 << (flags & 7)
	}
	var total int64
	frames := 0
	for i := 13 + palette(b[10]); i < len(b); {
		switch b[i] {
		case 0x3b:
			return frames > 1
		case 0x21:
			i += 2
		case 0x2c:
			if i+10 > len(b) {
				return false
			}
			total += pixels(b[i+5:])
			frames++
			if total > 128<<20 || frames > 4096 {
				return false
			}
			i += 11 + palette(b[i+9])
		default:
			return false
		}
		for i < len(b) && b[i] != 0 {
			i += 1 + int(b[i])
		}
		i++
	}
	return false
}

// Player lifetime follows the visible widget, not the open file list.
type localPlayer struct {
	doc *panelDocument
	p   *ui.VideoPlayer
	err error
}

func (v *localPlayer) Close() error {
	v.doc = nil
	if v.p != nil {
		v.p.Close()
		v.p = nil
	}
	return nil
}

func (a *app) showVideo(c *ui.Context, path string, d *panelDocument, poster bool) *localPlayer {
	box := ui.Box(c.Key(path)).Fill().Center().Background(ui.RGB(18, 18, 20))
	v := ui.Local(box, "player", func() localPlayer { return localPlayer{} })
	if v.doc != d {
		v.Close()
		v.doc, v.err = d, nil
		if d.gifData != nil {
			update := a.update
			go func() {
				decoder, err := ui.NewGIFDecoder(d.gifData)
				var player *ui.VideoPlayer
				if err == nil {
					player, err = ui.NewVideoPlayer(decoder)
				}
				update(func() {
					if v.doc != d {
						if player != nil {
							player.Close()
						}
						return
					}
					v.p, v.err = player, err
					if player != nil {
						player.SetLoop(true)
					}
				})
			}()
		} else {
			v.p, v.err = video.Open(path)
			if v.p != nil {
				v.p.Pause()
				v.p.SetMuted(poster)
			}
		}
	}
	p := v.p
	box.Children(func() {
		if v.err != nil || p != nil && p.Err() != nil {
			ui.Text(c, "Video unavailable").FontSize(12).TextColor(ui.RGB(220, 220, 220))
			return
		}
		if p == nil {
			ui.Spinner(c).Size(18, 18)
			return
		}
		ui.Video(c.Key("video"), p).Fill().Fit(ui.Contain).Label(filepath.Base(path))
		if !p.Ready() || p.Buffering() {
			ui.Box(c.Key("buffering")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Children(func() {
				ui.Spinner(c).Size(18, 18).Label("Loading video")
			})
		} else if poster {
			ui.Text(c, "▶  "+mediaTime(p.Duration())).Absolute().Bottom(6).Left(6).FontSize(12).
				TextColor(ui.RGB(255, 255, 255)).Background(ui.RGBA(0, 0, 0, 180)).Padding(4, 7).Radius(5)
		}
	})
	return v
}

func mediaTime(t time.Duration) string {
	s := int(t.Seconds())
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

func (a *app) videoPanel(c *ui.Context, path string, d *panelDocument) {
	ui.Column(c.Key("player")).Fill().Gap(6).Children(func() {
		var v *localPlayer
		ui.Box(c.Key("screen")).FillWidth().Grow(1).MinHeight(0).Children(func() {
			v = a.showVideo(c, path, d, false)
			mediaDrag(c, path)
		})
		ui.Row(c.Key("controls")).FillWidth().Height(34).Shrink(0).Gap(6).AlignItems(ui.Center).Children(func() {
			p := v.p
			if v.err != nil || p != nil && p.Err() != nil {
				if flat(c, "Open externally").Clicked() {
					a.openExternalFile(path)
				}
				return
			}
			if p == nil {
				return
			}
			icon, play := "action-play", "Play"
			if p.Playing() {
				icon, play = "pause", "Pause"
			}
			if action(c, icon, play, false) {
				if p.Playing() {
					p.Pause()
				} else {
					p.Play()
				}
			}
			pos := p.Position().Seconds()
			if ui.Slider(c.Key("seek"), &pos, 0, max(.001, p.Duration().Seconds())).Grow(1).MinWidth(0).Label("Seek").Changed() {
				p.Seek(time.Duration(pos * float64(time.Second)))
			}
			ui.Text(c, mediaTime(p.Position())+" / "+mediaTime(p.Duration())).FontSize(11).TextColor(muted).FontFeatures("tnum")
			if d.gifData != nil {
				return
			}
			icon, mute := "volume-loud", "Mute"
			if p.Muted() {
				icon, mute = "volume-muted", "Unmute"
			}
			if action(c, icon, mute, false) {
				p.SetMuted(!p.Muted())
			}
		})
	})
}

type messageMedia struct {
	seen, trailing []string
}

type markdownBlock = func(*ui.Context, *parser.Document, int) bool

// Replace standalone media with a card. Preserve prose around inline links
// and put their cards after the text. Never interpret fenced examples.
func (m *messageMedia) renderer(a *app, plugin markdownBlock) markdownBlock {
	return func(c *ui.Context, d *parser.Document, i int) bool {
		if plugin != nil && plugin(c, d, i) {
			return true
		}
		if d.Block(i).Kind != parser.Paragraph || len(m.seen) >= 4 {
			return false
		}
		in := d.Inlines(i)
		for k := 0; k < len(in) && len(m.seen) < 4; k++ {
			n := in[k]
			if n.Pending || n.Kind != parser.Link && n.Kind != parser.Image && n.Kind != parser.Code {
				continue
			}
			raw := n.Dest
			if n.Kind == parser.Code {
				raw = n.Text
			}
			path, _ := messagePath(a.cwd, raw)
			icon := documentIcon(path)
			if icon != "file-video" && icon != "file-image" || slices.Contains(m.seen, path) {
				continue
			}
			m.seen = append(m.seen, path)
			if k == 0 && n.Next == len(in) && n.Kind != parser.Code {
				a.mediaCard(c, path)
				return true
			}
			m.trailing = append(m.trailing, path)
		}
		return false
	}
}

func (a *app) mediaCard(c *ui.Context, path string) {
	dir, update := a.cwd, a.update
	name := filepath.Base(path)
	card := ui.Column(c.Key(path)).Width(240).MaxWidthPercent(100).Gap(4).
		Cursor(ui.CursorPointer).Focusable().Drag(draggedFile(path)).Label("Open " + name).Tooltip(path)
	doc := ui.Local(card, "preview", func() *panelDocument {
		pending := &panelDocument{loading: true}
		if update != nil {
			go func() {
				d := &panelDocument{}
				err := d.readMedia(dir, path, nil, true)
				update(func() {
					if err == nil {
						*pending = *d
					} else {
						pending.loading = false
					}
				})
			}()
		}
		return pending
	})
	card.Children(func() {
		if d := *doc; d.loading || d.video || d.image != nil {
			ui.Box(c).FillWidth().Height(134).Children(func() {
				if d.video {
					a.showVideo(c, path, d, true)
				} else if d.image != nil {
					ui.Image(c, d.image).Fill().Fit(ui.Contain).Radius(6)
				}
			})
		}
		ui.Text(c, name).FontSize(12).TextColor(muted).AlignSelf(ui.Center).MaxLines(1).Ellipsis("…")
	})
	if card.Clicked() {
		rel, _ := filepath.Rel(dir, path)
		a.messageLink(c)(url.PathEscape(filepath.ToSlash(rel)))
	}
}
