//go:build preview

package desktop

import (
	"charm.land/cvt"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"ravin/internal/acp"
	"ravin/internal/plugins"
	"ravin/internal/terminal"
)

func Run() {
	if err := os.MkdirAll("build", 0755); err != nil {
		panic(err)
	}
	s, err := plugins.New()
	if err != nil {
		panic(err)
	}
	if err = acp.Register(s); err != nil {
		panic(err)
	}
	a := &app{lua: s, connection: &connection{key: "opencode", cwd: "/workspace/game-dev", name: "OpenCode", sid: "1", settings: map[string][]acp.Selector{"1": {{ID: "model", Category: "model", CurrentValue: "GPT-6.3 Astra"}, {ID: "mode", Name: "Agent", CurrentValue: "Build"}, {ID: "effort", Category: "thought_level", CurrentValue: "High", Options: []acp.Choice{{Value: "Low", Name: "Low"}, {Value: "Medium", Name: "Medium"}, {Value: "High", Name: "High"}, {Value: "Max", Name: "Max"}}}}}}}
	defer s.Close()
	a.caps.List = true
	a.opts.Voice = true
	a.opts.Opacity = 46
	a.opts.Theme = "Zeron"
	a.opts.LightTheme = "Catppuccin"
	a.device = "Local Mac"
	a.ref = "No ref"
	a.section = "General"
	a.sessions = []acp.Session{{SessionID: "1", Title: "Design the game world"}, {SessionID: "2", Cwd: "/workspace/research", Title: "Search for game ideas"}, {SessionID: "3", Title: "Review the current changes"}}
	a.messages = []acp.Event{{Role: "You", Text: "Can you outline the next steps?"}, {Role: "Agent", Text: "Start with the game world. Once the map is ready, add the characters and interactions."}, {Role: "You", Text: "Can you save this in memory?"}, {Role: "Tool", Text: "Saving the design notes"}, {Role: "Agent", Text: "Saved the notes to the project."}}
	a.messages[4].Generation = &acp.Generation{OutputTokens: 125, ElapsedMS: 3200}
	a.commands = map[string][]acp.Command{"1": {{Name: "compact", Description: "Compact the session"}, {Name: "review", Description: "Review the changes"}, {Name: "explain", Description: "Explain the selected code"}, {Name: "init", Description: "Initialize project instructions"}, {Name: "summary", Description: "Summarize this conversation"}, {Name: "translate", Description: "ترجمه متن"}}}
	a.initWorkspace()
	a.caps.Load, a.caps.Fork = true, true
	if mode := os.Getenv("RAVIN_PREVIEW_PANEL"); mode != "" {
		a.device = "Jarvis’s MacBook Air"
		a.sessions[2].Cwd = a.cwd
		a.installList(a.sessions, time.Now())
		a.windowControls = trafficLights(nil)
		doc := &panelDocument{preview: mode == "markdown"}
		doc.setCode("GAME_DESIGN.md", "# Design notes\n\nExplore the valley and record the constellations.\n\n- Map the paths\n- Collect stars\n")
		a.openPanel("right", &panelTab{Kind: "files", Key: a.cwd + "/GAME_DESIGN.md", Title: "GAME_DESIGN.md", Icon: "file-markdown", view: doc})
		switch mode {
		case "links":
			a.cwd, _ = os.Getwd()
			a.tabs[0].dir = a.cwd
			a.messages = []acp.Event{{Role: "You", Text: "Read docs/guide.md:20"}, {Role: "Agent", Text: "See main.go:12 and `internal/desktop/app.go` or [readme](README.md#L10).\n\n```go\n// docs/guide.md\n```"}}
			updates := make(chan func(), 10)
			a.update = func(f func()) { updates <- f }
			w := ui.NewTester(a.view, 1240, 832)
			fmt.Println(w.Texts())
			for _, label := range []string{"main.go:12", "internal/desktop/app.go", "readme", "docs/guide.md:20"} {
				r, ok := w.Find(label)
				fmt.Println("link", label, r, ok)
				if ok {
					w.ClickAt(r.X+r.W/2, r.Y+r.H/2)
				}
				p := a.panelSet().right.active
				if p != nil {
					fmt.Println("active", p.Key, p.line)
				}
			}
			a.draft = "first draft"
			a.newTab()
			a.draft = "second draft"
			a.snapshotWorkspace()
			b, _ := json.Marshal(a.saved)
			fmt.Println(string(b))
			var conn connection
			conn.key = a.key
			a.restoreWorkspace(&conn)
			fmt.Println("restored", conn.draft, conn.tabs[0].draft, conn.tabs[0].panels.right.active)
			a.activate(0)
		case "rtl", "rtl-preview":
			doc.preview = mode == "rtl-preview"
			doc.setCode("GAME_DESIGN.md", "# Design notes\n\nاین یک بخش فارسی است.\n\nExplore the valley.\n\n## بخش بعدی\n\nمرحبا بالعالم!\n\n"+
				"- مسیرها\n  - جنگل\n- ستاره‌ها\n\n1. شروع\n2. پایان\n\n"+
				"| نام | تعداد |\n| --- | --- |\n| ستاره | ۱۲ |\n\n- English item\n\n```go\nfmt.Println(\"سلام\")\n```\n")
		case "splits":
			a.panelSet().right.visible = false
			a.openSide("right", "3")
			a.messages = []acp.Event{{Role: "You", Text: "Review the current changes."}, {Role: "Agent", Text: "The game design notes now cover paths and collectibles."}}
			a.openSide("bottom", "")
		case "home":
			a.panelSet().right.active = nil
		case "plugin":
			if _, err = s.Run(`local z=require("./zeron")("notes")
				z.tab("notes",function(t) return ui.column{ui.text{t.title},ui.text{t.data.body}} end)
				ravin.command("preview",function() z.need("panel").open_tab{kind="notes",title="Notes",data={key="doc",body="Review the design"}} end)`, "preview", ""); err != nil {
				panic(err)
			}
			if _, err = a.frame(s, 1200); err != nil {
				panic(err)
			}
			a.runExtension(nil, props{"command": "preview"})
		}
		img := ui.Render(a.view, 1240, 832, 1)
		if a.scriptError != "" {
			panic(a.scriptError)
		}
		f, err := os.Create("build/panel-" + mode + ".png")
		if err != nil {
			panic(err)
		}
		defer f.Close()
		if err = png.Encode(f, img); err != nil {
			panic(err)
		}
		return
	}
	if os.Getenv("RAVIN_PREVIEW_README") == "1" {
		a.readmePreview()
		return
	}
	a.editor = acp.Providers[a.key].Edit(context.Background(), a.cwd)
	strip := ui.Render(func(c *ui.Context) {
		a.presentation, err = a.frame(a.lua, 640)
		if err != nil {
			panic(err)
		}
		a.applyTheme(c)
		ui.Column(c).Fill().Background(canvas).Padding(16).Children(func() {
			a.message(c.Key("reply"), 4, a.messages[4], false, false)
			a.messageActions(c.Key("actions"), 4, a.messages[4], true)
		})
	}, 640, 100, 2)
	out, err := os.Create("build/response-actions.png")
	if err != nil {
		panic(err)
	}
	if err = png.Encode(out, strip); err != nil {
		panic(err)
	}
	out.Close()
	fmt.Println("response-actions", strip.Bounds())
	gallery := ui.Render(func(c *ui.Context) {
		ui.Column(c).Fill().Background(canvas).Padding(12).Children(func() {
			for i := 0; i < len(iconNames); i += 16 {
				ui.Row(c.Key(i)).Height(36).Children(func() {
					for _, name := range iconNames[i:min(i+16, len(iconNames))] {
						ui.Row(c.Key(name)).Size(36, 36).Center().Children(func() { glyph(c, name).Size(22, 22) })
					}
				})
			}
		})
	}, 600, 24+36*((len(iconNames)+15)/16), 2)
	out, err = os.Create("build/icon-catalog.png")
	if err != nil {
		panic(err)
	}
	if err = png.Encode(out, gallery); err != nil {
		panic(err)
	}
	out.Close()
	fmt.Println("icon-catalog", len(iconNames), "assets", len(icons), "parsed")
	if os.Getenv("RAVIN_PREVIEW_PACKAGES") == "1" {
		p, err := plugins.ApprovedPackages()
		if err != nil {
			panic(err)
		}
		defer p.Close()
		a.reload(p, nil)
		if a.lua != p {
			panic(a.scriptError)
		}
		if len(p.Tabs) > 0 {
			a.tabs = append(a.tabs, chatTab{kind: p.Tabs[0].Kind, key: 1, dir: a.cwd})
			a.activate(1)
		}
		for _, d := range p.Docks {
			if d.Name == terminalDock {
				continue
			}
			if a.opts.Dock == "" {
				a.opts.Dock = d.Name
			} else {
				a.opts.LeftDock = d.Name
				break
			}
		}
		img := ui.Render(a.view, 1280, 720, 1)
		if a.scriptError != "" {
			panic(a.scriptError)
		}
		out, err = os.Create("build/extensions.png")
		if err != nil {
			panic(err)
		}
		if err = png.Encode(out, img); err != nil {
			panic(err)
		}
		out.Close()
		fmt.Println("extensions", len(p.Packages), "packages", len(p.Tabs), "tabs", len(p.Docks), "docks")
		return
	}
	a.tabs[0].usage = acp.Usage{Used: 14820, Size: 128000, Reported: true}
	vt := cvt.NewEmulator(51, 30)
	vt.WriteString("\x1b[1;36mgame-dev\x1b[0m \x1b[35mmain\x1b[0m\r\n\x1b[32m❯\x1b[0m ls\r\n\x1b[34massets   docs   src\x1b[0m   go.mod   README.md\r\n\r\n\x1b[32m❯\x1b[0m go build .\r\n\x1b[32m❯\x1b[0m ")
	_ = a.showDock(terminalDock, "right")
	a.panelSet().right.active.terminal = &terminalView{session: &terminal.Session{Shell: "zsh"}, frame: terminal.Snapshot(vt, 0)}
	vt.Close()
	for _, mode := range []string{"Midnight", "Paper"} {
		a.opts.TerminalTheme = mode
		a.opts.Dock = terminalDock
		img := ui.Render(a.view, 1280, 720, 1)
		if a.scriptError != "" {
			panic(a.scriptError)
		}
		f, err := os.Create("build/terminal-" + strings.ToLower(mode) + ".png")
		if err != nil {
			panic(err)
		}
		if err = png.Encode(f, img); err != nil {
			panic(err)
		}
		f.Close()
	}
	a.opts.Dock = ""
	a.tabs[a.current].panels = nil
	a.opts.TerminalTheme = ""
	a.settings["1"][1].Options = []acp.Choice{{Name: "Build", Value: "Build"}, {Name: "Plan", Value: "Plan"}}
	for _, name := range []string{"chat", "inline-edit", "model", "agent-frosted", "model-list", "model-list-narrow", "context-usage", "work", "general", "themes", "collapsed", "narrow", "projects", "appearance", "light", "commands", "commands-narrow", "commands-filtered", "files", "activity", "activity-live", "activity-expanded", "activity-reference", "loading", "markdown", "commands-empty", "commands-empty-narrow", "home"} {
		a.tabs[a.current].editing = nil
		if name == "inline-edit" {
			a.branchAt(2, true)
		}
		a.sideWidth = 0
		a.files = name == "files"
		a.folder = a.cwd
		a.draft = ""
		a.asking = name == "activity-live"
		if len(a.tabs) > 0 {
			a.tabs[a.current].activity = nil
			a.tabs[a.current].layout = transcriptLayout{}
			a.tabs[a.current].list = nil
		}
		a.loading = nil
		a.busy = name == "loading"
		if name == "loading" {
			a.loading = &chatTab{id: "2", dir: "/workspace/research", messages: a.messages}
		}
		if name == "activity" {
			a.messages = []acp.Event{{Role: "You", Text: "Check the project layout."}, {Role: "Thought", Text: "Reviewing the layout."}, {Role: "Tool", Text: "List project packages", Tool: &acp.Tool{Kind: "execute", Status: "completed", Input: "go list ./..."}}, {Role: "Tool", Text: "Read project documentation", Tool: &acp.Tool{Kind: "read", Status: "completed"}}, {Role: "Agent", Text: "The launcher is in `main.go`. The implementation lives in four packages under `internal/`."}}
		}
		if name == "activity-live" || name == "activity-expanded" {
			a.messages = []acp.Event{{Role: "You", Text: "Check the project layout."}, {Role: "Thought", Text: "I’ll check the **package layout** and compare it with the project documentation."}, {Role: "Tool", Text: "List project packages", Tool: &acp.Tool{Kind: "execute", Status: "completed", Input: "go list ./...", Output: "ravin\nravin/internal/acp\nravin/internal/desktop\nravin/internal/plugins\nravin/internal/theme"}}, {Role: "Tool", Text: "Read project documentation", Tool: &acp.Tool{Kind: "read", Status: "in_progress", Input: "README.md"}}}
			if !a.asking {
				a.messages[2].Tool.Input = `go list -json "./..." | jq '{name: .Name, files: .GoFiles}'`
				a.messages[2].Tool.Output = `{"name":"desktop","files":["app.go","view.go","activity.go","branches.go","chrome.go","composer.go","extensions.go","highlight.go","history.go","messages.go","panels.go","queue.go","themes.go"]}`
				a.messages[3].Tool.Status = "completed"
				a.messages = append(a.messages, acp.Event{Role: "Agent", Text: "The launcher is in `main.go`. The implementation lives in four packages under `internal/`."})
				open := true
				a.tabs[a.current].activity = map[int]*activityState{1: {open: true, chosen: true, details: map[int]*bool{1: &open}}}
			}
		}
		if name == "activity-reference" {
			a.messages = []acp.Event{
				{Role: "You", Text: "Which levels are ready to play?"},
				{Role: "Thought", Text: "Checking the level manifest."},
				{Role: "Tool", Text: "Read levels.json", Tool: &acp.Tool{Kind: "other", Status: "completed"}},
				{Role: "Agent", Text: "**Two levels are ready.** The third still needs a map.\n\n- `forest` — Tutorial\n- `river` — First crossing\n\n### Level status\n\n| Level | Status |\n|---|---|\n| Forest | Ready |\n| River | Ready |\n| Mountain | Draft |"},
			}
		}
		if strings.HasPrefix(name, "commands") {
			a.draft = "/"
			if name == "commands-filtered" {
				a.draft = "/rev"
			}
			if strings.HasPrefix(name, "commands-empty") {
				a.messages = nil
			}
		}
		if name == "markdown" {
			a.messages = []acp.Event{{Role: "You", Text: "مراحل بعدی پروژه چیست؟"}, {Role: "Agent", Text: "برای شروع، **نقشه** را بسازید. سپس شخصیت‌ها را اضافه کنید."}, {Role: "Agent", Text: "### Next steps\n\n- Build the **world map**.\n- Give each character a `position`.\n\n```go\ntype Position struct {\n    X, Y int\n}\n```"}}
			a.draft = "لطفاً ادامه بده"
		}
		a.opts.Light = name == "light"
		a.installList(a.sessions, time.Now())
		a.picker = ""
		a.workOpen = name == "work"
		a.projectOpen = name == "projects"
		a.sourceOpen = a.projectOpen
		a.preferences = name == "general" || name == "themes" || name == "appearance"
		if name == "appearance" {
			a.section = "Appearance"
		}
		if name == "themes" {
			a.section = "Themes"
		}
		a.selectorMenu = ""
		a.opts.Frosted = name == "agent-frosted"
		if a.opts.Frosted {
			a.selectorMenu = "mode"
		}
		if name == "model" || name == "agent-frosted" {
			a.picker = "summary"
		}
		if strings.HasPrefix(name, "model-list") {
			a.picker = "model"
			a.settings["1"][0].Options = nil
			for i, title := range []string{"Big Pickle", "DeepSeek V4.1 Flash 1214 Free", "Flint 1.1 Free", "Hy4 flash Free", "Iceman Free", "MiMo-V2.6-Flash Free", "Muse Hyper 1.1 Free", "Another model"} {
				a.settings["1"][0].Options = append(a.settings["1"][0].Options, acp.Choice{Name: title, Value: fmt.Sprintf("opencode/example-%d", i)})
			}
		}
		a.hidden = name == "collapsed"
		if name == "activity-live" {
			a.busy = true
			for _, text := range []string{"Review the layout on smaller screens", "Check the activity panel and composer"} {
				a.draft = text
				a.queueDo("submit")
			}
			a.queueDo("toggle")
		}
		if name == "home" {
			a.messages = nil
			a.sid = ""
			a.sessions = nil
			a.tabs = nil
		}
		f, err := os.Create("build/" + name + ".png")
		if err != nil {
			panic(err)
		}
		width := 1280
		if name == "activity-reference" {
			a.tabs[a.current].list = &ui.ListState{}
			a.tabs[a.current].list.ScrollTo(0, ui.Start)
		}
		if strings.HasSuffix(name, "narrow") {
			width = 680
		}
		img := ui.Render(func(c *ui.Context) {
			a.view(c)
			if name == "context-usage" {
				a.usageCard(c, ui.Column(c).Absolute().Right(184).Bottom(54))
			}
		}, width, 720, 1)
		if name == "activity-live" {
			a.closeQueue(a.sid)
		}
		if a.scriptError != "" {
			panic(a.scriptError)
		}
		if err = png.Encode(f, img); err != nil {
			panic(err)
		}
		f.Close()
		fmt.Println(name, img.Bounds())
	}
}

func (a *app) readmePreview() {
	a.cwd, a.ref = "/workspace/relay", "main"
	a.tabs[0].access = accessState{id: a.sid, mode: "supervised"}
	a.sourceOpen = true
	a.draft = "Add a test for duplicate events in " + a.tabs[0].inlineLabel(completion{section: 1, label: "events.test.ts", icon: documentIcon("events.test.ts"), text: "@src/events.test.ts"})
	a.tabs[0].dir = a.cwd
	a.tabs[0].usage = acp.Usage{Used: 32800, Size: 128000, Reported: true}
	a.pinned["1"], a.pinned["2"] = true, true
	rows := []struct {
		project, title string
		minutes        int
	}{
		{"relay", "Duplicate events", 2},
		{"atlas", "Map search", 14},
		{"orbit", "Usage dashboard", 42},
		{"atlas", "Offline tiles", 87},
		{"atlas", "Route planner", 160},
		{"prism", "Color tokens", 240},
		{"relay", "Rate limits", 390},
		{"orbit", "Export as CSV", 510},
		{"prism", "Dark mode", 670},
		{"atlas", "Elevation profile", 840},
		{"relay", "API changelog", 1320},
	}
	var sessions []acp.Session
	for i, row := range rows {
		stamp := time.Now().Add(-time.Duration(row.minutes) * time.Minute)
		id, dir := fmt.Sprint(i+1), "/workspace/"+row.project
		sessions = append(sessions, acp.Session{SessionID: id, Title: row.title, Cwd: dir, UpdatedAt: stamp.Format(time.RFC3339)})
		if i == 1 || i == 2 {
			a.tabs = append(a.tabs, chatTab{key: i, dir: dir, id: id})
		}
	}
	a.installList(sessions, time.Now())
	a.settings["1"][1].Options = []acp.Choice{{Name: "Build", Value: "Build"}, {Name: "Plan", Value: "Plan"}}
	a.messages = []acp.Event{
		{Role: "You", Text: "Some events appear twice in the activity feed. Can you fix that?"},
		{Role: "Tool", Text: "Read events.ts", Tool: &acp.Tool{Kind: "read", Status: "completed"}},
		{Role: "Tool", Text: "Filter duplicate events", Tool: &acp.Tool{Kind: "edit", Status: "completed"}},
		{Role: "Tool", Text: "Run feed tests", Tool: &acp.Tool{Kind: "execute", Input: "bun test events", Status: "completed"}},
		{Role: "Agent", Text: "The last event on each page also appeared at the start of the next one.\n\nI updated `events.ts` to **keep the first copy** of each event without changing the order of the feed.\n\n```ts\nfunction uniqueEvents(events: FeedEvent[]) {\n  const seen = new Set<string>()\n  return events.filter(({ id }) => {\n    if (seen.has(id)) return false\n    seen.add(id)\n    return true\n  })\n}\n```\n\n**All 12 feed tests passed.**"},
	}
	a.windowControls = trafficLights(nil)
	img := ui.Render(a.view, 1120, 740, 2)
	if a.scriptError != "" {
		panic(a.scriptError)
	}
	f, err := os.Create("build/readme.png")
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		panic(err)
	}
}
