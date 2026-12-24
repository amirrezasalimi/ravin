package acp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"ravin/internal/background"
)

// Package commands are bundled, never derived from project files or release metadata.
type Package struct {
	command, npm, brew, upgrade, Guide string
}

func (p Package) Installed(ctx context.Context) (string, bool) {
	path, err := exec.LookPath(p.command)
	if err != nil {
		return "", false
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := background.CommandContext(ctx, path, "--version")
	cmd.Dir, _ = os.UserHomeDir()
	out, err := cmd.Output()
	if err == nil {
		for _, word := range strings.Fields(string(out)) {
			v := strings.TrimPrefix(word, "v")
			if len(v) > 0 && v[0] >= '0' && v[0] <= '9' && strings.Contains(v, ".") {
				return v, true
			}
		}
	}
	return "", true
}

func (p Package) Latest(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://registry.npmjs.org/"+p.npm+"/latest", nil)
	if err != nil {
		return ""
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	var meta struct{ Version string }
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&meta) != nil {
		return ""
	}
	return meta.Version
}

func (p Package) Installer(update bool) []string {
	if update {
		return []string{p.command, p.upgrade}
	}
	if _, err := exec.LookPath("brew"); err == nil {
		return []string{"brew", "install", p.brew}
	}
	if _, err := exec.LookPath("npm"); err == nil {
		return []string{"npm", "install", "-g", "--allow-scripts=" + p.npm, p.npm}
	}
	return nil
}

func (p Package) Install(ctx context.Context, update bool) error {
	args := p.Installer(update)
	if len(args) == 0 {
		return fmt.Errorf("Install Homebrew or npm, or use the setup guide.")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cmd := background.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = home
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%s failed (%v). Try it in a terminal.", strings.Join(args, " "), err)
	}
	return nil
}
