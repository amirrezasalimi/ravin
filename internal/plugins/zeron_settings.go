package plugins

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"unicode/utf8"
)

type Setting struct {
	ID, Kind, Label, Description, Section, Placeholder, Unit string
	Default                                                  any
	Min, Max, Step                                           *float64
	Options                                                  []struct{ Value, Label, Description string }
}

func (s Setting) valid(value any) bool {
	switch s.Kind {
	case "switch":
		_, ok := value.(bool)
		return ok
	case "text":
		v, ok := value.(string)
		return ok && utf8.RuneCountInString(v) <= 2000
	case "number":
		n, ok := value.(float64)
		if !ok || math.IsNaN(n) || math.IsInf(n, 0) || s.Min != nil && n < *s.Min || s.Max != nil && n > *s.Max {
			return false
		}
		if s.Step != nil {
			base := 0.
			if s.Min != nil {
				base = *s.Min
			}
			steps := (n - base) / *s.Step
			return *s.Step > 0 && math.Abs(steps-math.Round(steps)) < 1e-7
		}
		return true
	case "choice":
		for _, opt := range s.Options {
			if opt.Value == value {
				return true
			}
		}
	}
	return false
}

func settingSchema(raw json.RawMessage) ([]Setting, []string) {
	if len(raw) == 0 {
		return nil, nil
	}
	var manifest struct{ Settings []Setting }
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, []string{err.Error()}
	}
	if len(manifest.Settings) > 64 {
		return nil, []string{"at most 64 settings per package"}
	}
	var issues []string
	seen := map[string]bool{}
	for i := range manifest.Settings {
		s := &manifest.Settings[i]
		switch s.Kind {
		case "switch":
			if s.Default == nil {
				s.Default = false
			}
		case "text":
			if s.Default == nil {
				s.Default = ""
			}
		case "number":
			if s.Default == nil {
				s.Default = float64(0)
				if s.Min != nil {
					s.Default = *s.Min
				}
			}
		case "choice":
			options := map[string]bool{}
			for _, o := range s.Options {
				if o.Label == "" || options[o.Value] {
					issues = append(issues, "invalid options: "+s.ID)
					break
				}
				options[o.Value] = true
			}
			if s.Default == nil && len(s.Options) > 0 {
				s.Default = s.Options[0].Value
			}
		default:
			issues = append(issues, "unsupported setting kind: "+s.Kind)
			continue
		}
		if !packageName.MatchString(s.ID) || seen[s.ID] || s.Label == "" || !s.valid(s.Default) {
			issues = append(issues, fmt.Sprintf("invalid setting or default at settings[%d]: %s", i+1, s.ID))
		}
		seen[s.ID] = true
	}
	return manifest.Settings, issues
}

func (p *Package) loadSettings(dir string) error {
	specs, issues := settingSchema(p.Zeron)
	if len(issues) > 0 {
		return fmt.Errorf("%s: %s", p.ID, issues[0])
	}
	if len(specs) == 0 {
		return nil
	}
	p.Settings = specs
	p.Values = map[string]any{}
	b, err := os.ReadFile(filepath.Join(dir, "plugin-settings", p.ID+".json"))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	var saved map[string]any
	if err == nil {
		if err = json.Unmarshal(b, &saved); err != nil {
			return fmt.Errorf("%s settings: %w", p.ID, err)
		}
	}
	for _, s := range specs {
		value := saved[s.ID]
		if !s.valid(value) {
			value = s.Default
		}
		p.Values[s.ID] = value
	}
	return nil
}

// SetSetting is called only for explicit edits in the native preferences UI.
// A listener failure is reported after the accepted value has been committed.
func (r *Runtime) SetSetting(dir, owner, id string, value any) error {
	for _, p := range r.Packages {
		if p.ID != owner || !p.Enabled || p.Blocked != "" {
			continue
		}
		for _, s := range p.Settings {
			if s.ID != id {
				continue
			}
			if !s.valid(value) {
				return fmt.Errorf("invalid value for %s: %s", owner, s.Label)
			}
			old := p.Values[id]
			if old == value {
				return nil
			}
			p.Values[id] = value
			data, err := json.Marshal(p.Values)
			if err == nil {
				err = atomicWrite(filepath.Join(dir, "plugin-settings", owner+".json"), data)
			}
			if err != nil {
				p.Values[id] = old
				return err
			}
			arg, _ := json.Marshal(map[string]any{"owner": owner, "id": id, "value": value})
			_, err = r.Run(`ravin.changeSetting(...)`, "plugin setting", string(arg))
			return err
		}
	}
	return fmt.Errorf("unavailable plugin setting: %s.%s", owner, id)
}
