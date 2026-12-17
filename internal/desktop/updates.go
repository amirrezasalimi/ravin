package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

const releaseRepo = "amirrezasalimi/ravin"

type appRelease struct {
	version, notes, download string
	signed                   *mygo.Update
}

type updateState struct {
	release                 *appRelease
	open, installing, ready bool
	cancel                  context.CancelFunc
	progress                int
	problem                 string
}

// Ravin publishes stable vMAJOR.MINOR.PATCH tags. Skip unversioned dev builds.
func releaseNumbers(version string) ([]int, bool) {
	parts := strings.Split(strings.TrimPrefix(version, "v"), ".")
	if len(parts) != 3 {
		return nil, false
	}
	var numbers []int
	for _, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 || strconv.Itoa(n) != part {
			return nil, false
		}
		numbers = append(numbers, n)
	}
	return numbers, true
}

func releaseTarget() string {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "darwin/arm64", "darwin/amd64":
		return "darwin-universal"
	case "windows/amd64":
		return "windows-amd64"
	case "linux/amd64":
		return "linux-amd64"
	}
	return ""
}

func installerName(version string) string {
	switch runtime.GOOS {
	case "darwin":
		return "ravin-" + version + ".dmg"
	case "windows":
		return "ravin-setup-" + version + "-amd64.exe"
	default:
		if _, err := os.Stat("/etc/debian_version"); err == nil {
			return "ravin_" + version + "_amd64.deb"
		}
		if _, err := os.Stat("/usr/bin/rpm"); err == nil {
			return "ravin-" + version + "-1.x86_64.rpm"
		}
		return "ravin-" + version + "-linux-amd64.tar.gz"
	}
}

func (a *app) watchReleases() {
	current, ok := releaseNumbers(mygo.App.Version())
	target := releaseTarget()
	if !ok || target == "" || mygo.IsDev() {
		return
	}
	ticker := time.NewTicker(30 * time.Minute)
	defer ticker.Stop()
	var etag string
	for {
		ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
		release, next, changed := latestRelease(ctx, current, target, etag)
		cancel()
		if changed {
			etag = next
			a.update(func() {
				u := &a.updates
				if u.installing || u.ready {
					return
				}
				u.release, u.problem = release, ""
				if release == nil {
					u.open = false
				}
			})
		}
		select {
		case <-a.ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// GitHub supplies the notes and available packages. Only MyGo's signed
// platform feed may supply an in-place update. Keep the last result offline.
func latestRelease(ctx context.Context, current []int, target, etag string) (*appRelease, string, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/repos/"+releaseRepo+"/releases/latest", nil)
	if err != nil {
		return nil, "", false
	}
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, "", false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", false
	}
	var data struct {
		Tag               string `json:"tag_name"`
		Body              string
		Draft, Prerelease bool
		Assets            []struct{ Name string }
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&data) != nil || data.Draft || data.Prerelease {
		return nil, "", false
	}
	next := resp.Header.Get("ETag")
	numbers, ok := releaseNumbers(data.Tag)
	if !ok || slices.Compare(numbers, current) <= 0 {
		return nil, next, true
	}
	version := strings.TrimPrefix(data.Tag, "v")
	r := &appRelease{version: version, notes: strings.TrimSpace(data.Body)}
	installer := installerName(version)
	hasFeed := false
	for _, asset := range data.Assets {
		switch asset.Name {
		case installer:
			r.download = "https://github.com/" + releaseRepo + "/releases/download/" + data.Tag + "/" + installer
		case "update-" + target + ".json":
			hasFeed = true
		}
	}
	if hasFeed && mygo.Updater.Enabled() {
		up, err := mygo.Updater.Check(ctx)
		if err != nil || up == nil || up.Version != version {
			return nil, "", false
		}
		r.signed = up
	}
	if r.download == "" && r.signed == nil {
		return nil, next, true
	}
	return r, next, true
}

func (a *app) installRelease(r *appRelease) {
	u := &a.updates
	u.problem = ""
	if r.signed == nil {
		go func() {
			if err := mygo.Shell.OpenExternal(r.download); err != nil {
				a.update(func() {
					if u.release == r {
						u.problem = "Couldn't open the download."
					}
				})
			}
		}()
		return
	}
	u.installing, u.progress = true, 0
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Minute)
	u.cancel = cancel
	go func() {
		defer cancel()
		last := -1
		err := r.signed.Install(ctx, func(done, total int64) {
			if total <= 0 {
				return
			}
			percent := min(100, int(done*100/total))
			if percent != last {
				last = percent
				a.update(func() { u.progress = percent })
			}
		})
		a.update(func() {
			cancelled := u.cancel == nil
			u.installing, u.cancel = false, nil
			u.ready = err == nil
			if err != nil && !cancelled {
				u.problem = "Couldn't verify or install the update. Please try again."
			}
		})
	}()
}

func (a *app) updateButton(c *ui.Context) {
	u := &a.updates
	if u.release == nil {
		return
	}
	label := "Update to Ravin " + u.release.version
	color := widgetColor("mint")
	switch {
	case u.ready:
		label = "Restart to finish updating"
		color = ui.Hex("#34c759")
		if a.opts.Light {
			color = ui.Hex("#17863b")
		}
	case u.installing:
		label = fmt.Sprintf("Updating Ravin · %d%%", u.progress)
	}
	b := ui.ButtonBase(c.Key("release")).Size(27, 27).Center().Radius(8).Label(label).Tooltip(label)
	if b.Hovered() {
		b.Background(color.Alpha(.12))
	}
	b.Children(func() {
		glyph(c, "download").Size(16, 16).TextColor(color)
		if u.ready {
			ui.Row(c.Key("ready")).Absolute().Top(0).Right(0).Size(12, 12).Radius(6).Center().Background(color).Border(1, frost).Children(func() {
				glyph(c, "check").Size(10, 10).TextColor(ui.Hex("#ffffff"))
			})
		}
	})
	if b.Clicked() {
		u.open = true
	}
}

func (a *app) updateDialog(c *ui.Context) {
	u := &a.updates
	r := u.release
	if !u.open || r == nil {
		return
	}
	ui.DialogBase(c.Key("releaseDialog"), &u.open, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, .48))
		panel.Width(448).Padding(18).Gap(14).Radius(16).Background(popoverBG).Border(1, edge)
		title, button, hint := "Update available", "Update", "Restart when you're ready."
		disabled := false
		switch {
		case u.ready:
			title, button, hint = "Update installed", "Restart", "Ravin will restart to finish updating."
			for _, conn := range a.connections {
				if conn.busy || conn.turn != nil {
					disabled, hint = true, "Wait for the agent to finish."
				}
			}
		case u.installing:
			title, button, hint = "Updating Ravin", "Cancel", fmt.Sprintf("Downloading · %d%%", u.progress)
			if u.cancel == nil {
				disabled, hint = true, "Cancelling…"
			} else if u.progress >= 100 {
				disabled, hint = true, "Verifying and installing…"
			}
		case r.signed == nil:
			button, hint = "Download update", "Open the package to finish installing."
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(4).Children(func() {
				ui.Text(c, title).FontSize(17).Bold().TextColor(ink)
				ui.Text(c, "Ravin "+mygo.App.Version()+"  →  "+r.version).FontSize(12).TextColor(muted)
			})
			if iconAction(c, "close", "Close update details", false, 24, 14) {
				u.open = false
			}
		})
		if r.notes != "" {
			ui.Scroll(c.Key(r.version)).FillWidth().MaxHeight(248).Padding(12).Radius(10).Background(canvas).Children(func() {
				markdown.View(c, r.notes, &markdown.Options{Theme: &markdown.Theme{Font: contentFont(r.notes)}}).FillWidth().Selectable()
			})
		}
		if u.installing {
			ui.Progress(c, float64(u.progress)/100).FillWidth()
		}
		if u.problem != "" {
			ui.Text(c, u.problem).FontSize(12).TextColor(danger).FillWidth()
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, hint).FontSize(12).TextColor(muted).Grow(1).MinWidth(0)
			if chip(c.Key("apply"), button).Background(ink).TextColor(canvas).Disabled(disabled).Clicked() && !disabled {
				switch {
				case u.ready:
					mygo.App.Relaunch()
				case u.installing:
					u.cancel()
					u.cancel = nil
				default:
					a.installRelease(r)
				}
			}
		})
	})
}
