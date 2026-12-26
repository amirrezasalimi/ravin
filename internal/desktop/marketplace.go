package desktop

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type listing struct {
	downloads                                 *int
	skill                                     bool
	stars                                     *int
	name, title, detail, link, endpoint, repo string
	installs                                  int
}

const pageSize = 10

type catalog struct {
	page                 int
	items                []listing
	query, next, problem string
	busy                 bool
}

func marketGet(ctx context.Context, address string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("%s: %s", req.URL.Host, res.Status)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("Response from %s is too large", req.URL.Host)
	}
	return b, err
}

const mcpRegistryURL = "https://registry.modelcontextprotocol.io/v0.1/servers"

var marketSlug = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,99}$`)

func installLabel(n int) string {
	if n == 1 {
		return "1 install"
	}
	return compactCount(n) + " installs"
}

func compactCount(n int) string {
	if n < 1000 {
		return strconv.Itoa(n)
	}
	unit, suffix := 1000, "K"
	if n >= 999950000 {
		unit, suffix = 1000000000, "B"
	} else if n >= 999950 {
		unit, suffix = 1000000, "M"
	}
	count := fmt.Sprintf("%.1f", float64(n)/float64(unit))
	return strings.TrimSuffix(count, ".0") + suffix
}

func marketPage(ctx context.Context, skills bool, q, cursor string) ([]listing, string, error) {
	var rows []listing
	if skills {
		page, _ := strconv.Atoi(cursor)
		address := "https://skills.sh/api/skills/all-time/" + strconv.Itoa(page)
		if q != "" {
			address = "https://skills.sh/api/search?limit=200&q=" + url.QueryEscape(q)
		}
		b, err := marketGet(ctx, address, 2<<20)
		if err != nil {
			return nil, "", err
		}
		var data struct {
			Skills []struct {
				Source, SkillID string
				Installs        int
			}
			HasMore bool
		}
		if json.Unmarshal(b, &data) != nil || data.Skills == nil {
			return nil, "", fmt.Errorf("Unexpected skills.sh response")
		}
		for _, s := range data.Skills {
			owner, repo, ok := strings.Cut(s.Source, "/")
			if !marketSlug.MatchString(s.SkillID) {
				continue
			}
			item := listing{name: s.SkillID, title: s.SkillID, installs: s.Installs, detail: s.Source, skill: true}
			if !marketSlug.MatchString(owner) {
				continue
			}
			if ok {
				if !marketSlug.MatchString(repo) {
					continue
				}
				item.repo = s.Source
			}
			item.link = "https://skills.sh/" + s.Source + "/" + s.SkillID
			rows = append(rows, item)
		}
		next := ""
		if q == "" && data.HasMore {
			next = strconv.Itoa(page + 1)
		}
		return rows, next, nil
	}
	params := url.Values{"version": {"latest"}, "limit": {"30"}}
	if q != "" {
		params.Set("search", q)
	}
	if cursor != "" {
		params.Set("cursor", cursor)
	}
	b, err := marketGet(ctx, mcpRegistryURL+"?"+params.Encode(), 4<<20)
	if err != nil {
		return nil, "", err
	}
	var data struct {
		Servers []struct {
			Server struct {
				Name, Description, Version string
				Remotes                    []struct {
					Type, URL string
					Headers   []json.RawMessage
				}
			}
			Meta map[string]struct{ Status string } `json:"_meta"`
		}
		Metadata struct{ NextCursor string }
	}
	if json.Unmarshal(b, &data) != nil || data.Servers == nil {
		return nil, "", fmt.Errorf("Unexpected MCP registry response")
	}
	for _, entry := range data.Servers {
		s := entry.Server
		if status := entry.Meta["io.modelcontextprotocol.registry/official"].Status; status != "" && status != "active" {
			continue
		}
		name := path.Base(s.Name)
		if !marketSlug.MatchString(name) {
			continue
		}
		item := listing{name: name, title: s.Name, detail: s.Description, link: mcpRegistryURL + "/" + url.PathEscape(s.Name) + "/versions/" + url.PathEscape(s.Version)}
		for _, r := range s.Remotes {
			u, e := url.Parse(r.URL)
			if e == nil && r.Type == "streamable-http" && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && !strings.ContainsAny(r.URL, "{}") && len(r.Headers) == 0 {
				item.endpoint = r.URL
				break
			}
		}
		if item.endpoint == "" {
			item.detail = "Manual setup · " + item.detail
		}
		rows = append(rows, item)
	}
	return rows, data.Metadata.NextCursor, nil
}

// The directory on GitHub can differ from the public skill ID. Resolve it at
// a single revision, and never import executable files from the repository.
func skillMarkdown(ctx context.Context, item listing) (string, error) {
	b, err := marketGet(ctx, "https://api.github.com/repos/"+item.repo+"/git/trees/HEAD?recursive=1", 6<<20)
	if err != nil {
		return "", err
	}
	var tree struct {
		SHA  string
		Tree []struct{ Path, Mode string }
	}
	if json.Unmarshal(b, &tree) != nil || !marketSlug.MatchString(tree.SHA) {
		return "", fmt.Errorf("Cannot resolve GitHub repository")
	}
	best := 0
	file := ""
	for _, node := range tree.Tree {
		if node.Mode != "100644" || path.Base(node.Path) != "SKILL.md" || path.Clean(node.Path) != node.Path || strings.HasPrefix(node.Path, "../") {
			continue
		}
		dir := path.Base(path.Dir(node.Path))
		score := 0
		switch {
		case dir == item.name:
			score = 1000
		case strings.HasSuffix(item.name, "-"+dir):
			score = len(dir)
		case node.Path == "SKILL.md":
			score = 1
		}
		if score > best {
			best, file = score, node.Path
		} else if score == best {
			file = ""
		}
	}
	if file == "" {
		return "", fmt.Errorf("No unique SKILL.md found. Open the source for manual setup.")
	}
	address := url.URL{Scheme: "https", Host: "raw.githubusercontent.com", Path: "/" + item.repo + "/" + tree.SHA + "/" + file}
	b, err = marketGet(ctx, address.String(), 256<<10)
	if err != nil {
		return "", err
	}
	body := strings.ReplaceAll(string(b), "\r\n", "\n")
	header, _, ok := strings.Cut(body, "\n---\n")
	if ok && strings.HasPrefix(header, "---\n") {
		for line := range strings.SplitSeq(header, "\n") {
			if strings.HasPrefix(line, "name:") && strings.Trim(strings.TrimSpace(line[5:]), "\"'") == item.name {
				return body, nil
			}
		}
	}
	return "", fmt.Errorf("SKILL.md name does not match this listing. Check the source.")
}

func popularServers(ctx context.Context, q, cursor string) ([]listing, string, error) {
	page, _ := strconv.Atoi(cursor)
	page = max(page, 1)
	params := url.Values{"q": {strings.TrimSpace(q + " topic:mcp-server archived:false")}, "sort": {"stars"}, "order": {"desc"}, "per_page": {"30"}, "page": {strconv.Itoa(page)}}
	b, err := marketGet(ctx, "https://api.github.com/search/repositories?"+params.Encode(), 2<<20)
	if err != nil {
		return nil, "", err
	}
	var data struct {
		Total int `json:"total_count"`
		Items []struct {
			FullName    string `json:"full_name"`
			Stars       int    `json:"stargazers_count"`
			Description string
		}
	}
	if json.Unmarshal(b, &data) != nil || data.Items == nil {
		return nil, "", fmt.Errorf("Unexpected GitHub response")
	}
	var rows []listing
	for _, r := range data.Items {
		rows = append(rows, listing{title: r.FullName, stars: &r.Stars, detail: r.Description, link: "https://github.com/" + r.FullName})
	}
	next := ""
	if page*30 < min(data.Total, 1000) && len(rows) > 0 {
		next = strconv.Itoa(page + 1)
	}
	return rows, next, nil
}

func (a *app) searchMarket(more bool) {
	s := &a.resources
	cat := &catalog{query: strings.TrimSpace(s.filter), busy: true}
	if more {
		cat.page = s.catalog.page
		cat.items, cat.next, cat.query = s.catalog.items, s.catalog.next, s.catalog.query
	}
	s.catalog = cat
	q, next, skills := cat.query, cat.next, s.list.Skills
	popular := s.popular
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
		defer cancel()
		var items []listing
		var cursor string
		var err error
		if popular && !skills {
			items, cursor, err = popularServers(ctx, q, next)
		} else {
			items, cursor, err = marketPage(ctx, skills, q, next)
		}
		a.update(func() {
			if s.catalog != cat {
				return
			}
			cat.busy = false
			if err != nil {
				cat.problem = err.Error()
				return
			}
			seen := map[string]bool{}
			for _, r := range cat.items {
				seen[r.link] = true
			}
			for _, r := range items {
				if !seen[r.link] {
					cat.items = append(cat.items, r)
					seen[r.link] = true
				}
			}
			if popular && skills {
				slices.SortStableFunc(cat.items, func(x, y listing) int { return cmp.Compare(y.installs, x.installs) })
			}
			if more && (cat.page+1)*pageSize < len(cat.items) {
				cat.page++
			}
			if cursor == next {
				cursor = ""
			}
			cat.next = cursor
		})
	}()
}

func (a *app) reviewSkill(item listing) {
	s := &a.resources
	cat := s.catalog
	cat.busy = true
	cat.problem = ""
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
		defer cancel()
		body, err := skillMarkdown(ctx, item)
		a.update(func() {
			if cat != s.catalog {
				return
			}
			cat.busy = false
			if err != nil {
				cat.problem = err.Error()
				return
			}
			if s.market {
				s.name, s.body, s.adding = item.name, body, true
			}
		})
	}()
}

func (item listing) render(c *ui.Context, actions func()) {
	ui.Row(c).FillWidth().MinHeight(61).Padding(12, 16).Gap(12).AlignItems(ui.Center).Border(0, edge).BorderWidth(0, 0, 1, 0).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			ui.Text(c, item.title).FillWidth().TextColor(ink).FontSize(13).Bold().MaxLines(1).Ellipsis("…").Tooltip(item.title)
			if item.detail != "" {
				ui.Text(c, item.detail).FillWidth().TextColor(muted).FontSize(12).MaxLines(2).Ellipsis("…").Tooltip(item.detail)
			}
		})
		ui.Column(c).Width(84).Shrink(0).AlignItems(ui.Center).Children(func() {
			if item.stars != nil {
				gold := ui.Hex("#895700")
				if c.Theme().Dark {
					gold = ui.Hex("#F5C451")
				}
				ui.Text(c, "★ "+compactCount(*item.stars)).Shrink(0).FontSize(12).FontWeight(600).TextColor(gold).Tooltip(fmt.Sprintf("%d GitHub stars", *item.stars))
			}
			if item.skill {
				ui.Text(c, installLabel(item.installs)).FontSize(11).TextColor(muted).Tooltip(fmt.Sprintf("%d installs", item.installs))
			} else if item.downloads != nil {
				ui.Text(c, "↓ "+compactCount(*item.downloads)+"/mo").FontSize(11).TextColor(muted).Tooltip(fmt.Sprintf("%d monthly downloads", *item.downloads))
			}
			if flat(c.Key("source"), "Source ↗").Clicked() {
				go mygo.Shell.OpenExternal(item.link)
			}
		})
		actions()
	})
}

func (a *app) marketOptions(c *ui.Context) {
	s := &a.resources
	labels := []string{"Registry", "GitHub stars"}
	if s.list.Skills {
		labels = []string{"Default", "Most installed"}
	}
	popular := resourceSelect(c, "Marketplace source or order", labels, boolIndex(s.popular), 140) == 1
	if popular != s.popular {
		s.popular = popular
		a.searchMarket(false)
	}
}

func (a *app) marketplace(c *ui.Context, locked bool) {
	s := &a.resources
	if s.catalog == nil {
		a.searchMarket(false)
	}
	cat := s.catalog
	heading := "Review HTTPS endpoints before connecting."
	if s.list.Skills {
		heading = "Only SKILL.md is imported from skills.sh."
	} else if s.popular {
		heading = ""
	}
	if locked && heading != "" {
		heading = "Wait for active chats to finish before making changes."
	}
	if heading != "" {
		ui.Text(c, heading).FillWidth().Padding(10, 16, 0, 16).FontSize(12).TextColor(muted)
	}
	if cat.problem != "" {
		ui.Text(c, cat.problem).FillWidth().Padding(12, 16).TextColor(danger)
	}
	if cat.busy {
		ui.Text(c, "Loading…").Padding(12, 16).TextColor(muted)
	} else if len(cat.items) == 0 && cat.problem == "" {
		ui.Text(c, "No results.").Padding(16).TextColor(muted)
	}
	installed := map[string]bool{}
	for _, r := range s.list.Items {
		installed[r.Name] = true
	}
	cat.results(c, func() { a.searchMarket(true) }, func(row *ui.Context, item listing) {
		item.render(row, func() {
			if installed[item.name] {
				ui.Text(row, "Name in use").FontSize(12).TextColor(muted)
				return
			}
			if item.endpoint == "" && item.repo == "" {
				return
			}
			if chip(row.Key("review"), "Review").Disabled(locked || cat.busy).Clicked() {
				if s.list.Skills {
					a.reviewSkill(item)
				} else {
					s.name, s.body, s.adding = item.name, s.list.RemoteDefinition(item.endpoint), true
				}
			}
		})
	})
}

func (cat *catalog) results(c *ui.Context, more func(), show func(*ui.Context, listing)) {
	start := cat.page * pageSize
	end := min(start+pageSize, len(cat.items))
	pages := (len(cat.items) + pageSize - 1) / pageSize
	pager := func(id string) {
		p := c.Key(id)
		ui.Row(p).FillWidth().Padding(10, 16).Gap(4).AlignItems(ui.Center).Children(func() {
			ui.Text(p, fmt.Sprintf("%d–%d", start+1, end)).Grow(1).FontSize(12).TextColor(muted)
			if flat(p.Key("prev"), "Previous").Disabled(cat.busy || cat.page == 0).Clicked() {
				cat.page--
			}
			first := max(0, min(cat.page-2, pages-5))
			for i := first; i < min(first+5, pages); i++ {
				b := flat(p.Key(i), strconv.Itoa(i+1)).Disabled(cat.busy)
				if i == cat.page {
					b.Background(wash).TextColor(c.Theme().Accent).Bold()
				} else if b.Clicked() {
					cat.page = i
				}
			}
			if flat(p.Key("next"), "Next").Disabled(cat.busy || end == len(cat.items) && cat.next == "").Clicked() {
				if end < len(cat.items) {
					cat.page++
				} else {
					more()
				}
			}
		})
	}
	for _, item := range cat.items[start:end] {
		show(c.Key(item.link), item)
	}
	if pages > 1 || pages == 1 && cat.next != "" {
		pager("bottom")
	}
	if pages == 0 && cat.next != "" && !cat.busy && chip(c.Key("more"), "Next").Clicked() {
		more()
	}
}
