package desktop

import (
	"regexp"
	"strings"

	"github.com/egoist/mygo/ui"
)

type noticeReport struct {
	text, title string
	lines       []reportLine
	copied      bool
}

type reportLine struct {
	text, duration, status string
	heading, space         bool
}

var reportTiming = regexp.MustCompile(`^(.+?)\s+(\d+(?:\.\d+)?(?:ms|s))\s+(ok|error|failed|timeout|skipped)$`)

func newNoticeReport(text string) *noticeReport {
	r := &noticeReport{text: text, title: "Agent report"}
	body := strings.TrimSpace(text)
	if title, rest, ok := strings.Cut(body, "\n"); ok && len(title) <= 64 && !reportTiming.MatchString(title) {
		r.title = strings.TrimSpace(title)
		body = rest
	}
	space := false
	for raw := range strings.SplitSeq(body, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			space = true
			continue
		}
		row := reportLine{text: strings.TrimRight(raw, "\r"), space: space, heading: strings.HasSuffix(line, ":")}
		if m := reportTiming.FindStringSubmatch(line); m != nil {
			row.text, row.duration, row.status = m[1], m[2], m[3]
		}
		r.lines = append(r.lines, row)
		space = false
	}
	return r
}

func (a *app) reportPanel(c *ui.Context) {
	r := a.report
	w, h := c.Size()
	ui.Column(c.Key("notice-report")).Absolute().Right(18).Bottom(18).Width(min(w-36, 620)).ZIndex(209).Background(popoverBG.Alpha(1)).Radius(12).Border(1, edge).Children(func() {
		ui.Row(c).FillWidth().Padding(10, 14).Gap(8).AlignItems(ui.Center).Border(0, edge).BorderWidth(0, 0, 1, 0).Children(func() {
			ui.Text(c, r.title).Grow(1).MinWidth(0).MaxLines(1).Ellipsis("…").Tooltip(r.title).FontSize(15).Bold().TextColor(ink)
			label := "Copy"
			if r.copied {
				label = "Copied"
			}
			if flat(c.Key("copy-report"), label).Clicked() {
				c.WriteClipboard(r.text)
				r.copied = true
			}
			if action(c.Key("dismiss-report"), "close", "Dismiss report", false) {
				a.report = nil
			}
		})
		ui.Scroll(c.Key(r)).FillWidth().MaxHeight(min(h-118, 500)).Padding(14, 18).Gap(6).Children(func() {
			for _, line := range r.lines {
				if line.space {
					ui.Row(c).Height(6)
				}
				if line.duration == "" {
					t := ui.Text(c, line.text).FillWidth().FontSize(13).TextColor(ink).Selectable()
					if line.heading {
						t.Bold().TextColor(c.Theme().Accent)
					}
					continue
				}
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Text(c, line.text).Grow(1).MinWidth(0).FontSize(13).TextColor(ink).Selectable()
					ui.Row(c).Width(76).Justify(ui.End).Children(func() { ui.Text(c, line.duration).FontSize(12).TextColor(muted) })
					tone := muted
					switch line.status {
					case "ok":
						tone = ui.Hex("#58BB90")
						if !c.Theme().Dark {
							tone = ui.Hex("#14724A")
						}
					case "error", "failed", "timeout":
						tone = danger
					}
					ui.Text(c, line.status).Width(54).FontSize(12).Bold().TextColor(tone)
				})
			}
		})
	})
}
