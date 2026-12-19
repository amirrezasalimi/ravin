package plugins

import (
	"encoding/json"
	"fmt"
	"slices"
)

type Tool struct {
	Schema                   map[string]any
	Owner, Name, Description string
	Input                    []struct{ Name, Kind string }
}

func (s *Runtime) loadTools() error {
	raw, err := s.Run(`return ravin.toolCatalog()`, "tool catalog", "")
	if err != nil {
		return err
	}
	var catalog []Tool
	if err = json.Unmarshal([]byte(raw), &catalog); err != nil {
		return err
	}
	for _, tool := range catalog {
		for _, p := range s.Packages {
			if p.ID == tool.Owner && p.Enabled && p.Blocked == "" && slices.Contains(p.Granted, "tools") {
				if len(p.Zeron) > 0 {
					var m struct {
						Tools []struct {
							Name  string
							Input map[string]any
						}
					}
					if err := json.Unmarshal(p.Zeron, &m); err != nil {
						return err
					}
					for _, spec := range m.Tools {
						if tool.Name == p.ID+"__"+spec.Name {
							tool.Schema = spec.Input
						}
					}
					if tool.Schema == nil {
						return fmt.Errorf("missing schema for %s", tool.Name)
					}
					tool.Schema["additionalProperties"] = false
				}
				s.Tools = append(s.Tools, tool)
			}
		}
	}
	return nil
}

func (s *Runtime) CallTool(name string, args map[string]any, snapshot json.RawMessage, apply func(string) error) (json.RawMessage, error) {
	if !slices.ContainsFunc(s.Tools, func(t Tool) bool { return t.Name == name }) {
		return nil, fmt.Errorf("unavailable tool: %s", name)
	}
	if args == nil {
		args = map[string]any{}
	}
	input, err := json.Marshal(map[string]any{"name": name, "args": args, "context": snapshot})
	if err != nil {
		return nil, err
	}
	raw, err := s.Run(`return ravin.callTool(...)`, "tool", string(input))
	if err != nil {
		return nil, err
	}
	var result struct{ Value, Action json.RawMessage }
	if err = json.Unmarshal([]byte(raw), &result); err != nil {
		return nil, err
	}
	if len(result.Action) > 0 {
		if err = apply(string(result.Action)); err != nil {
			return nil, err
		}
	}
	if len(result.Value) == 0 {
		return json.RawMessage(`{"ok":true}`), nil
	}
	return result.Value, nil
}
