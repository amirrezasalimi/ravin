package acp

import (
	"bytes"
	"encoding/json"
	"slices"
)

type Form struct {
	Source     string
	ToolCallID string
	Message    string
	Fields     []Field
	Reply      func(map[string]any)
}

type FormOption struct {
	Value              string `json:"const"`
	Title, Description string
}

type Field struct {
	Default                                  any
	Key                                      string `json:"-"`
	Required                                 bool   `json:"-"`
	Custom                                   *Field `json:"-"`
	Type, Title, Description, Pattern        string
	MinItems, MaxItems, MinLength, MaxLength *int
	Minimum, Maximum                         *float64
	Options                                  []FormOption `json:"oneOf"`
	Items                                    struct {
		AnyOf []FormOption
		Enum  []string
	}
	Enum, EnumNames []string
}

func parseForm(raw json.RawMessage) *Form {
	var schema struct {
		Type       string
		Properties json.RawMessage
		Required   []string
	}
	if json.Unmarshal(raw, &schema) != nil || schema.Type != "object" {
		return nil
	}
	// Decode in wire order: each property is a step, except OpenCode's
	// companion text inputs, which belong on their choice's page.
	d := json.NewDecoder(bytes.NewReader(schema.Properties))
	if tok, _ := d.Token(); tok != json.Delim('{') {
		return nil
	}
	form := &Form{}
	for d.More() {
		tok, err := d.Token()
		var f Field
		if err != nil || d.Decode(&f) != nil {
			return nil
		}
		f.Key = tok.(string)
		f.Required = slices.Contains(schema.Required, f.Key)
		switch f.Type {
		case "string":
			for i, v := range f.Enum {
				title := v
				if i < len(f.EnumNames) {
					title = f.EnumNames[i]
				}
				f.Options = append(f.Options, FormOption{Value: v, Title: title})
			}
			if n := len(form.Fields); n > 0 && !f.Required && len(f.Options) == 0 {
				prev := &form.Fields[n-1]
				if len(prev.Options) > 0 && f.Key == prev.Key+"_custom" {
					prev.Custom = &f
					continue
				}
			}
		case "array":
			f.Options = f.Items.AnyOf
			for _, v := range f.Items.Enum {
				f.Options = append(f.Options, FormOption{Value: v, Title: v})
			}
			if len(f.Options) == 0 {
				return nil
			}
		case "boolean":
			f.Options = []FormOption{{Value: "true", Title: "Yes"}, {Value: "false", Title: "No"}}
		case "integer", "number":
		default:
			return nil
		}
		form.Fields = append(form.Fields, f)
	}
	if len(form.Fields) == 0 {
		return nil
	}
	return form
}
