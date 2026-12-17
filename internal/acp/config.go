package acp

// The agent owns the option inventory. A model change may replace other
// controls, so publish whole snapshots rather than patching effort locally.
type Choice struct {
	Default                  bool     `json:"-"`
	Effort                   []Choice `json:"-"`
	ContextWindow            int64    `json:"-"`
	Value, Name, Description string
	Options                  []Choice
}
type Selector struct {
	ID, Name, Category, Type, CurrentValue string
	Options                                []Choice
	Legacy                                 string `json:"-"`
}
type configuration struct {
	ConfigOptions []Selector
	Modes         *struct {
		CurrentModeID  string
		AvailableModes []struct{ ID, Name, Description string }
	}
	Models *struct {
		CurrentModelID  string
		AvailableModels []struct{ ModelID, Name, Description string }
	}
}

func (a *acp) publish(id string, r configuration) {
	opts := make([]Selector, 0)
	seen := map[string]bool{}
	for _, s := range r.ConfigOptions {
		if s.Type != "select" {
			continue
		}
		seen[s.Category] = true
		seen[s.ID] = true
		var flat []Choice
		for _, v := range s.Options {
			if v.Options == nil {
				flat = append(flat, v)
				continue
			}
			for _, item := range v.Options {
				item.Name = v.Name + " / " + item.Name
				flat = append(flat, item)
			}
		}
		s.Options = flat
		opts = append(opts, s)
	}
	if m := r.Models; m != nil && !seen["model"] {
		s := Selector{ID: "model", Name: "Model", Category: "model", CurrentValue: m.CurrentModelID, Legacy: "model"}
		for _, v := range m.AvailableModels {
			s.Options = append(s.Options, Choice{Value: v.ModelID, Name: v.Name, Description: v.Description})
		}
		opts = append(opts, s)
	}
	if m := r.Modes; m != nil && !seen["mode"] {
		s := Selector{ID: "mode", Name: "Mode", Category: "mode", CurrentValue: m.CurrentModeID, Legacy: "mode"}
		for _, v := range m.AvailableModes {
			s.Options = append(s.Options, Choice{Value: v.ID, Name: v.Name, Description: v.Description})
		}
		opts = append(opts, s)
	}
	a.emit(Event{SessionID: id, Settings: opts})
}

func (a *acp) Configure(id string, s Selector, value string) error {
	if s.Legacy != "" {
		return a.call("session/set_"+s.Legacy, object{"sessionId": id, s.Legacy + "Id": value}, nil)
	}
	var r configuration
	if err := a.call("session/set_config_option", object{"sessionId": id, "configId": s.ID, "value": value}, &r); err != nil {
		return err
	}
	if r.ConfigOptions != nil {
		a.publish(id, r)
	}
	return nil
}
