package plugins

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
)

func stageAssets(root *os.Root, raw json.RawMessage) (map[string][]byte, error) {
	if raw == nil {
		return nil, nil
	}
	var names []string
	if json.Unmarshal(raw, &names) != nil || len(names) > 16 {
		return nil, fmt.Errorf("expected up to 16 asset paths")
	}
	assets := map[string][]byte{}
	remaining := 2 << 20
	for _, name := range names {
		if !fs.ValidPath(name) || !strings.HasPrefix(name, "assets/") || strings.ContainsAny(name, `\:`) || assets[name] != nil {
			return nil, fmt.Errorf("invalid asset path %q", name)
		}
		info, err := root.Lstat(name)
		if err != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("expected regular image %q", name)
		}
		f, err := root.Open(name)
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(io.LimitReader(f, int64(1+min(remaining, 512<<10))))
		f.Close()
		if err != nil {
			return nil, err
		}
		remaining -= len(b)
		if len(b) > 512<<10 || remaining < 0 {
			return nil, fmt.Errorf("image package exceeds size limits")
		}
		cfg, kind, err := image.DecodeConfig(bytes.NewReader(b))
		if err != nil || (kind != "png" && kind != "jpeg") || cfg.Width > 2048 || cfg.Height > 2048 || cfg.Width*cfg.Height > 4000000 {
			return nil, fmt.Errorf("invalid or oversized PNG/JPEG: %s", name)
		}
		assets[name] = b
	}
	return assets, nil
}

type toolSchema struct {
	Type                 string                 `json:"type"`
	Description          string                 `json:"description,omitempty"`
	Properties           map[string]*toolSchema `json:"properties,omitempty"`
	Required             []string               `json:"required,omitempty"`
	Items                *toolSchema            `json:"items,omitempty"`
	AdditionalProperties bool                   `json:"additionalProperties,omitempty"`
}

func (s *toolSchema) valid(depth int) bool {
	if s == nil || depth > 8 || s.AdditionalProperties {
		return false
	}
	if s.Type != "object" && (s.Properties != nil || s.Required != nil) {
		return false
	}
	if s.Type != "array" && s.Items != nil {
		return false
	}
	switch s.Type {
	case "object":
		seen := map[string]bool{}
		for _, key := range s.Required {
			if seen[key] || s.Properties[key] == nil {
				return false
			}
			seen[key] = true
		}
		for k, v := range s.Properties {
			if k == "" || !v.valid(depth+1) {
				return false
			}
		}
		return true
	case "array":
		return s.Items == nil || s.Items.valid(depth+1)
	default:
		return slices.Contains([]string{"string", "number", "boolean", "integer"}, s.Type)
	}
}

func validateZeronTools(raw json.RawMessage) error {
	var tools []struct {
		Name, Description string
		Input             toolSchema
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&tools); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, t := range tools {
		if seen[t.Name] || !packageName.MatchString(t.Name) || strings.Contains(t.Name, ".") || t.Description == "" || t.Input.Type != "object" || !t.Input.valid(0) {
			return fmt.Errorf("invalid or unsupported tool declaration %q", t.Name)
		}
		seen[t.Name] = true
	}
	return nil
}
