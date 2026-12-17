package acp

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"

	"github.com/tailscale/hujson"
)

//go:embed ravin-quota/*
var quotaPlugin embed.FS

// Install the bundled server extension once. An existing directory without a
// config entry means the user removed it; don't silently enable it again.
func InstallQuotaPlugin() error {
	path, err := openCodeConfigPath()
	if err != nil {
		return err
	}
	root := filepath.Join(filepath.Dir(path), "ravin-quota")
	if _, err = os.Lstat(root); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	old, err := os.ReadFile(path)
	missing := errors.Is(err, os.ErrNotExist)
	if missing {
		old = []byte("{}\n")
	} else if err != nil {
		return err
	}
	doc, err := hujson.Parse(old)
	if err != nil {
		return err
	}
	uri := (&url.URL{Scheme: "file", Path: root}).String()
	patch := object{"op": "add", "path": "/plugins", "value": []string{uri}}
	if plugins := doc.Find("/plugins"); plugins != nil {
		if bytes.Contains(plugins.Pack(), []byte("ravin-quota")) {
			return nil
		}
		patch["path"], patch["value"] = "/plugins/-", uri
	}
	data, _ := json.Marshal([]any{patch})
	if err = doc.Patch(data); err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(root), 0700); err != nil {
		return err
	}
	files, err := fs.Sub(quotaPlugin, "ravin-quota")
	if err != nil {
		return err
	}
	if err = os.Mkdir(root, 0700); err != nil {
		return err
	}
	if err = os.CopyFS(root, files); err == nil {
		err = writeOpenCodeConfig(path, old, missing, doc)
	}
	if err != nil {
		os.Remove(filepath.Join(root, "package.json"))
		os.Remove(filepath.Join(root, "ravin-quota.js"))
		os.Remove(root)
	}
	return err
}
