package desktop

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"ravin/internal/acp"
)

type questionStep struct {
	text  string
	picks []string
}

func (s *questionStep) toggle(f acp.Field, value string) {
	if i := slices.Index(s.picks, value); i >= 0 {
		s.picks = slices.Delete(s.picks, i, i+1)
	} else if f.Type == "array" {
		s.picks = append(s.picks, value)
	} else {
		s.picks = []string{value}
		s.text = ""
	}
}

func (s *questionStep) answer(f acp.Field, out map[string]any) string {
	text := strings.TrimSpace(s.text)
	if f.Type == "string" && len(f.Options) == 0 {
		text = s.text
	}
	if len(s.picks) == 0 && text == "" {
		return "Choose or type an answer"
	}
	if f.Type == "array" {
		if f.MinItems != nil && len(s.picks) < *f.MinItems {
			return fmt.Sprintf("Select at least %d", *f.MinItems)
		}
		if f.MaxItems != nil && len(s.picks) > *f.MaxItems {
			return fmt.Sprintf("Select up to %d", *f.MaxItems)
		}
		if len(s.picks) > 0 {
			out[f.Key] = s.picks
		}
	} else if len(s.picks) > 0 {
		if f.Type == "boolean" {
			out[f.Key] = s.picks[0] == "true"
		} else {
			out[f.Key] = s.picks[0]
		}
	}
	if text == "" {
		return ""
	}
	if f.Custom != nil {
		f = *f.Custom
	}
	if f.Type == "integer" || f.Type == "number" {
		n, err := strconv.ParseFloat(text, 64)
		if err != nil || math.IsInf(n, 0) || math.IsNaN(n) {
			return "Enter a number"
		}
		if f.Type == "integer" && math.Trunc(n) != n {
			return "Enter a whole number"
		}
		if f.Minimum != nil && n < *f.Minimum {
			return fmt.Sprintf("Minimum: %g", *f.Minimum)
		}
		if f.Maximum != nil && n > *f.Maximum {
			return fmt.Sprintf("Maximum: %g", *f.Maximum)
		}
		out[f.Key] = n
		return ""
	}
	length := utf8.RuneCountInString(text)
	if f.MinLength != nil && length < *f.MinLength {
		return fmt.Sprintf("Enter at least %d characters", *f.MinLength)
	}
	if f.MaxLength != nil && length > *f.MaxLength {
		return fmt.Sprintf("Enter up to %d characters", *f.MaxLength)
	}
	if f.Pattern != "" {
		if ok, err := regexp.MatchString(f.Pattern, text); err == nil && !ok {
			return "Check the answer format"
		}
	}
	out[f.Key] = text
	return ""
}

func (a *app) questionPanel(c *ui.Context, form *acp.Form) {
	panel := ui.Column(c).FillWidth().MarginBottom(6).Radius(20).Border(1, edge).Background(windowBG.Alpha(.55)).Transition(appear)
	page := ui.Local(panel, "page", func() int { return 0 })
	steps := ui.Local(panel, "steps", func() []questionStep {
		initial := make([]questionStep, len(form.Fields))
		for j, field := range form.Fields {
			if field.Type == "string" && len(field.Options) == 0 {
				initial[j].text, _ = field.Default.(string)
			}
		}
		return initial
	})
	i := *page
	f, s := form.Fields[i], &(*steps)[i]
	last := i == len(form.Fields)-1
	closeForm, back, next, skip, typing := false, false, false, false, false
	issue := s.answer(f, map[string]any{})
	data := props{"source": form.Source, "toolCallId": form.ToolCallID, "message": form.Message, "title": f.Title, "description": f.Description,
		"step": i + 1, "total": len(form.Fields), "multiple": f.Type == "array", "required": f.Required,
		"custom": f.Custom != nil, "count": len(f.Options), "valid": issue == "", "pending": len(a.permissions)}
	if len(s.picks) > 0 || s.text != "" {
		data["issue"] = issue
	}
	panel.Children(func() {
		a.component(c, "questionPanel", data, parts{
			"close": func(widget) { closeForm = iconAction(c, "close", "Dismiss questions", false, 22, 14) },
			"choices": func(w widget) {
				for j, opt := range f.Options {
					label := opt.Title
					if label == "" {
						label = opt.Value
					}
					selected := slices.Contains(s.picks, opt.Value)
					row := w.style(ui.Row(c.Key(fmt.Sprint(j)))).FillWidth().AlignItems(ui.Center).Focusable().Cursor(ui.CursorPointer).Label(label)
					switch {
					case selected:
						row.Background(ink.Alpha(.11)).Border(1, ink.Alpha(.3))
					case row.Hovered():
						row.Background(wash)
					default:
						row.Background(ink.Alpha(.035))
					}
					row.Children(func() {
						a.component(c, "questionOption", props{"index": j + 1, "label": label, "description": opt.Description, "selected": selected, "multiple": f.Type == "array", "source": form.Source}, nil)
					})
					if row.Clicked() {
						s.toggle(f, opt.Value)
						c.After(0)
					}
				}
			},
			"answer": func(w widget) {
				if f.Custom == nil && len(f.Options) > 0 {
					return
				}
				var input ui.Element
				if f.Type == "string" && len(f.Options) == 0 && (f.Default != nil || acp.Providers[a.key].Extensions != nil) {
					input = ui.TextArea(c.Key("answer:"+f.Key), &s.text).Lines(2, 7)
				} else {
					input = ui.TextInput(c.Key("answer:"+f.Key), &s.text)
				}
				input = w.style(input.FillWidth().Label("Your answer").Placeholder(w.Text).PlaceholderColor(muted).FontSize(13).TextColor(ink).Background(clear).Border(0, clear).FocusRing(false))
				if len(f.Options) == 0 {
					input.AutoFocus()
				}
				if input.Changed() {
					if f.Type != "array" && strings.TrimSpace(s.text) != "" {
						s.picks = nil
					}
					c.After(0)
				}
				typing, next = input.Focused(), next || input.Submitted()
			},
			"back": func(w widget) { back = i > 0 && w.style(flat(c, w.Text)).Clicked() },
			"skip": func(w widget) { skip = !f.Required && w.style(flat(c, w.Text)).Clicked() },
			"next": func(w widget) {
				b := w.style(chip(c.Key("next"), w.Text).TextColor(widgetColor(w.Color))).Disabled(issue != "")
				if issue != "" {
					b.Opacity(.38)
				}
				next = next || b.Clicked()
			},
		})
		if !typing && a.picker == "" && !a.workOpen {
			for j, opt := range f.Options[:min(9, len(f.Options))] {
				if c.Shortcut(0, ui.Key1+ui.Key(j)) {
					s.toggle(f, opt.Value)
					c.After(0)
				}
			}
		}
	})
	switch {
	case closeForm || a.picker == "" && !a.workOpen && c.Shortcut(0, ui.KeyEscape):
		go form.Reply(nil)
	case back:
		*page--
		c.After(0)
		return
	case skip || next && s.answer(f, map[string]any{}) == "":
		if skip {
			*s = questionStep{}
		}
		if !last {
			*page++
			c.After(0)
			return
		}
		content := map[string]any{}
		for j, field := range form.Fields {
			(*steps)[j].answer(field, content)
		}
		go form.Reply(content)
	default:
		return
	}
	a.permissions = a.permissions[1:]
	a.focusPrompt = true
	c.After(0)
}
