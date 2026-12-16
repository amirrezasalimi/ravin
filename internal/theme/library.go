package theme

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/tidwall/jsonc"
)

var color = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Resolve relative color includes under the selected folder, then persist
// only the flattened palette. A theme must not depend on its source at startup.
func readTheme(path string) ([]byte, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	var doc map[string]json.RawMessage
	var layers []map[string]string
	seen := map[string]bool{}
	name := filepath.Base(path)
	for {
		name = filepath.Clean(name)
		if seen[name] || len(seen) >= 12 {
			return nil, fmt.Errorf("cyclic or too many theme includes: %s", name)
		}
		seen[name] = true
		if ext := strings.ToLower(filepath.Ext(name)); ext != ".json" && ext != ".jsonc" {
			return nil, fmt.Errorf("expected JSON or JSONC: %s", name)
		}
		info, err := root.Stat(name)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() || info.Size() > 4<<20 {
			return nil, fmt.Errorf("invalid theme file: %s", name)
		}
		file, err := root.Open(name)
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(io.LimitReader(file, 4<<20))
		file.Close()
		if err != nil {
			return nil, err
		}
		var layer map[string]json.RawMessage
		if err = json.Unmarshal(jsonc.ToJSONInPlace(b), &layer); err != nil {
			return nil, err
		}
		if doc == nil {
			doc = layer
		} else {
			for _, k := range []string{"type", "tokenColors"} {
				if doc[k] == nil && layer[k] != nil {
					doc[k] = layer[k]
				}
			}
		}
		if raw := layer["colors"]; raw != nil {
			var colors map[string]string
			if err = json.Unmarshal(raw, &colors); err != nil {
				return nil, err
			}
			layers = append(layers, colors)
		}
		if layer["include"] == nil {
			break
		}
		var include string
		if err = json.Unmarshal(layer["include"], &include); err != nil || !filepath.IsLocal(include) {
			return nil, fmt.Errorf("invalid theme include")
		}
		name = filepath.Join(filepath.Dir(name), include)
	}
	if len(layers) > 0 {
		colors := map[string]string{}
		for i := len(layers) - 1; i >= 0; i-- {
			maps.Copy(colors, layers[i])
		}
		doc["colors"], err = json.Marshal(colors)
		if err != nil {
			return nil, err
		}
	}
	return json.Marshal(doc)
}

func rgb(s string) [3]int {
	v, _ := strconv.ParseUint(s[1:], 16, 32)
	return [3]int{int(v >> 16), int(v >> 8 & 255), int(v & 255)}
}
func luminance(v [3]int) float64 {
	var sum float64
	for i, weight := range [...]float64{.2126, .7152, .0722} {
		x := float64(v[i]) / 255
		if x <= .04045 {
			x /= 12.92
		} else {
			x = math.Pow((x+.055)/1.055, 2.4)
		}
		sum += weight * x
	}
	return sum
}
func readable(fg, bg string, ratio float64) string {
	base := rgb(fg)
	back := luminance(rgb(bg)) + .05
	target := 0
	if 1.05/back > back/.05 {
		target = 255
	}
	for step := 0; step <= 100; step++ {
		v := base
		for i, n := range base {
			v[i] = n + (target-n)*step/100
		}
		front := luminance(v) + .05
		if max(front/back, back/front) >= ratio {
			if step == 0 {
				return fg
			}
			return fmt.Sprintf("#%02x%02x%02x", v[0], v[1], v[2])
		}
	}
	return fg
}

func decode(data []byte) (Family, error) {
	var doc struct {
		Family
		Type        string
		Colors      map[string]string
		TokenColors json.RawMessage
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return Family{}, err
	}
	f := doc.Family
	f.Name = strings.TrimSpace(f.Name)
	if f.Name == "" {
		return Family{}, fmt.Errorf("theme needs a name")
	}
	if doc.Colors != nil {
		c := doc.Colors
		light := doc.Type == "light" || doc.Type == "hcLight"
		base := Builtins[0].Dark
		if light {
			base = Builtins[0].Light
		}
		p := *base
		p.Syntax = nil
		p.TerminalColors, p.Scopes = map[string]string{}, map[string]string{}
		for key, value := range c {
			if strings.HasPrefix(key, "terminal.") && color.MatchString(value) {
				p.TerminalColors[strings.TrimPrefix(key, "terminal.")] = value
			}
		}
		var rules []struct {
			Scope    any
			Settings struct{ Foreground string }
		}
		if len(doc.TokenColors) > 0 && doc.TokenColors[0] == '[' {
			if err := json.Unmarshal(doc.TokenColors, &rules); err != nil {
				return Family{}, err
			}
			for _, rule := range rules {
				if !color.MatchString(rule.Settings.Foreground) {
					continue
				}
				scopes, ok := rule.Scope.([]any)
				if !ok {
					scopes = []any{rule.Scope}
				}
				for _, raw := range scopes {
					if text, ok := raw.(string); ok {
						for _, key := range strings.Split(text, ",") {
							p.Scopes[strings.TrimSpace(key)] = rule.Settings.Foreground
						}
					}
				}
			}
		}
		if c["editor.background"] == "" || c["editor.foreground"] == "" {
			return Family{}, fmt.Errorf("VS Code theme needs editor.background and editor.foreground")
		}
		for key, dst := range map[string]*string{
			"editor.background": &p.Background, "editor.foreground": &p.Text,
			"sideBar.background": &p.Shell, "editorWidget.background": &p.Card,
			"input.background": &p.Raised, "descriptionForeground": &p.Muted,
			"focusBorder": &p.Accent, "errorForeground": &p.Danger,
		} {
			if v := c[key]; v != "" {
				if len(v) == 9 {
					v = v[:7]
				}
				*dst = v
			}
		}
		if light {
			f.Light = &p
		} else {
			f.Dark = &p
		}
	}
	if f.Light == nil && f.Dark == nil {
		return Family{}, fmt.Errorf("theme needs a light or dark palette")
	}
	for _, p := range []*Palette{f.Light, f.Dark} {
		if p == nil {
			continue
		}
		if p.Shell == "" {
			p.Shell = p.Background
		}
		if p.Card == "" {
			p.Card = p.Background
		}
		if !color.MatchString(p.Faint) {
			p.Faint = p.Muted
		}
		if !color.MatchString(p.Warning) {
			p.Warning = "#d99a32"
		}
		for _, v := range []string{p.Background, p.Shell, p.Card, p.Raised, p.Text, p.Muted, p.Accent, p.Danger} {
			if !color.MatchString(v) {
				return Family{}, fmt.Errorf("%s: missing or invalid #RRGGBB color", f.Name)
			}
		}
		p.Text = readable(p.Text, p.Background, 4.5)
		p.Muted = readable(p.Muted, p.Background, 4.5)
		p.Faint = readable(p.Faint, p.Background, 3)
		if !color.MatchString(p.Terminal) {
			p.Terminal = ""
		}
		for i, value := range p.Syntax {
			if !color.MatchString(value) {
				return Family{}, fmt.Errorf("invalid syntax color %d", i)
			}
			ratio := 4.5
			if i == 0 || i == 8 {
				ratio = 3
			}
			p.Syntax[i] = readable(value, p.Background, ratio)
		}
		for _, tokens := range []map[string]string{p.Scopes, p.TerminalColors} {
			for key, value := range tokens {
				if !color.MatchString(value) {
					delete(tokens, key)
				}
			}
		}
	}
	return f, nil
}

func Load(dir string) ([]Family, error) {
	var out []Family
	files, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		if file.IsDir() || !strings.EqualFold(filepath.Ext(file.Name()), ".json") && !strings.EqualFold(filepath.Ext(file.Name()), ".jsonc") {
			continue
		}
		data, err := readTheme(filepath.Join(dir, file.Name()))
		if err != nil {
			return out, err
		}
		f, err := decode(data)
		if err != nil {
			return out, fmt.Errorf("%s: %w", file.Name(), err)
		}
		out = append(out, f)
	}
	return out, nil
}

func Import(dir, path string, existing []Family) (Family, error) {
	data, err := readTheme(path)
	if err != nil {
		return Family{}, err
	}
	f, err := decode(data)
	if err != nil {
		return Family{}, err
	}
	for _, set := range [][]Family{Builtins, existing} {
		for _, other := range set {
			if strings.EqualFold(f.Name, other.Name) {
				return Family{}, fmt.Errorf("%s already exists", f.Name)
			}
		}
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return Family{}, err
	}
	data, err = json.Marshal(f)
	if err != nil {
		return Family{}, err
	}
	file, err := os.OpenFile(filepath.Join(dir, filepath.Base(path)), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return Family{}, err
	}
	_, err = file.Write(data)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(file.Name())
		return Family{}, err
	}
	return f, nil
}
