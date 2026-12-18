package desktop

import (
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

var lineRef = regexp.MustCompile(`(?::([0-9]+)(?::[0-9]+)?|#L([0-9]+)(?:-L?[0-9]+)?)$`)
var pathToken = regexp.MustCompile("(?i)(?:https?|file)://[^\\s<>\"`]+|[\\pL\\pN_.@+/\\\\~-]+(?::\\d+(?::\\d+)?|#L\\d+(?:-L?\\d+)?)?")
var markdownLiteral = regexp.MustCompile("(?s)```.*?(?:```|$)|~~~.*?(?:~~~|$)|`+[^`]*`+|!?\\[[^\\]\\n]*\\]\\([^\\n]*?\\)|<[^>\\n]+>")

// Recognize paths without doing filesystem I/O per token or per frame.
// The actual open goes through the viewer's project-rooted read.
func messagePath(dir, raw string) (string, int) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "\n\r\x00") || strings.HasPrefix(raw, "//") {
		return "", 0
	}
	if strings.HasPrefix(raw, "file://") {
		raw = strings.TrimPrefix(raw, "file://")
		if !strings.HasPrefix(raw, "/") {
			return "", 0
		}
	}
	if strings.Contains(raw, "://") {
		return "", 0
	}
	line := 0
	if m := lineRef.FindStringSubmatch(raw); m != nil {
		line, _ = strconv.Atoi(m[1] + m[2])
		raw = strings.TrimSuffix(raw, m[0])
	}
	raw, _, _ = strings.Cut(raw, "#")
	if decoded, err := url.PathUnescape(raw); err == nil {
		raw = decoded
	}
	raw = filepath.FromSlash(strings.ReplaceAll(raw, `\`, "/"))
	if strings.Contains(strings.TrimPrefix(raw, filepath.VolumeName(raw)), ":") {
		return "", 0
	}
	name := filepath.Base(raw)
	ext := strings.ToLower(filepath.Ext(name))
	if !strings.ContainsAny(raw, `/\`) || ext == "" {
		switch strings.ToLower(name) {
		case "makefile", "dockerfile", "license", "readme", "go.mod", "go.sum", ".env", ".gitignore", ".editorconfig":
		default:
			switch ext {
			case ".txt", ".md", ".markdown", ".csv", ".log", ".svg", ".png", ".webp", ".gif", ".jpg", ".jpeg", ".lock", ".ini", ".toml", ".yaml", ".yml", ".json":
			default:
				if documentIcon(name) != "file-video" && editor.LanguageFor(name) == nil {
					return "", 0
				}
			}
		}
	}
	if !filepath.IsAbs(raw) {
		raw = filepath.Join(dir, raw)
	}
	rel, err := filepath.Rel(dir, raw)
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		return "", 0
	}
	return filepath.Clean(raw), line
}

func codePath(dir string) func(string) (string, bool) {
	return func(code string) (string, bool) {
		path, _ := messagePath(dir, code)
		return code, path != ""
	}
}

// Check at click time so stale links leave the current chat and panel intact.
func messageTargetExists(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil || !filepath.IsLocal(rel) {
		return false
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return false
	}
	defer root.Close()
	info, err := root.Stat(rel)
	return err == nil && (info.IsDir() || info.Mode().IsRegular())
}

func (a *app) messageLink(c *ui.Context) func(string) {
	dir, key := a.cwd, a.tabs[a.current].key
	return func(dest string) {
		if ui.SafeToOpen(dest) {
			c.OpenURL(dest)
			return
		}
		path, line := messagePath(dir, dest)
		if path == "" {
			return
		}
		open := func() {
			i := a.chatIndex(key)
			if i < 0 || i != a.current && a.tabsLocked() {
				return
			}
			if !messageTargetExists(dir, path) {
				return
			}
			a.activate(i)
			a.openDocumentAt("right", path, line)
		}
		if a.passiveChat {
			a.splitChange = open
		} else {
			open()
		}
		c.After(0)
	}
}

func eachMessageLink(text, dir string, emit func(int, string, bool)) {
	for _, pos := range pathToken.FindAllStringIndex(text, -1) {
		token := strings.TrimRight(text[pos[0]:pos[1]], ".,;:!?]}")
		if strings.Count(token, ")") > strings.Count(token, "(") {
			token = strings.TrimSuffix(token, ")")
		}
		if ui.SafeToOpen(token) {
			emit(pos[0], token, true)
			continue
		}
		if !strings.ContainsAny(token, "./\\") && token != "Makefile" && token != "Dockerfile" {
			continue
		}
		if path, _ := messagePath(dir, token); path != "" {
			emit(pos[0], token, false)
		}
	}
}

// Leave Markdown code, existing links and link destinations intact. Inline
// code uses the renderer's CodeLink hook, preserving its native styling.
func linkMessagePaths(text, dir string) string {
	if !strings.ContainsAny(text, "./\\") {
		return text
	}
	var b strings.Builder
	at := 0
	plain := func(start, end int) {
		eachMessageLink(text[start:end], dir, func(offset int, token string, web bool) {
			if web {
				return
			}
			i := start + offset
			b.WriteString(text[at:i])
			b.WriteString("[" + token + "](<" + token + ">)")
			at = i + len(token)
		})
	}
	start := 0
	for _, span := range markdownLiteral.FindAllStringIndex(text, -1) {
		plain(start, span[0])
		start = span[1]
	}
	plain(start, len(text))
	if at == 0 {
		return text
	}
	b.WriteString(text[at:])
	return b.String()
}

// Prompt bubbles remain literal, including Markdown punctuation.
func (a *app) promptText(c *ui.Context, text string) ui.Element {
	if !strings.ContainsAny(text, "./\\") {
		return ui.Text(c, text)
	}
	open := a.messageLink(c)
	return ui.RichText(c).Children(func() {
		at := 0
		eachMessageLink(text, a.cwd, func(i int, token string, web bool) {
			if i > at {
				ui.Text(c, text[at:i])
			}
			if ui.Link(c.Key(i), token, "").TextColor(c.Theme().Accent).Underline().Clicked() {
				open(token)
			}
			at = i + len(token)
		})
		if at < len(text) {
			ui.Text(c, text[at:])
		}
	})
}
