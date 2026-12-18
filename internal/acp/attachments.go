package acp

import (
	"fmt"
	"mime"
	"net/url"
	"path/filepath"
	"strings"
)

// Keep originals for previews and retries. Prepare image copies only when
// building the outbound prompt, off the UI thread.
type Attachment struct {
	Marker, Name, Path, Text string
	PNG                      []byte
	prepared                 *imageJob
}

func (a *acp) promptBlocks(text string, files []Attachment) ([]object, error) {
	blocks := []object{{"type": "text", "text": text}}
	for _, f := range files {
		var block object
		switch {
		case len(f.PNG) > 0 || a.caps.Image && imagePath(f.Path):
			data, typ, err := promptImage(f)
			if err != nil {
				return nil, fmt.Errorf("prepare image %s: %w", f.Marker, err)
			}
			block = object{"type": "image", "mimeType": typ, "data": data}
		case f.Path != "":
			path := filepath.ToSlash(f.Path)
			if !strings.HasPrefix(path, "/") {
				path = "/" + path
			}
			uri := (&url.URL{Scheme: "file", Path: path}).String()
			block = object{"type": "resource_link", "uri": uri, "name": f.Name}
			if typ, _, _ := strings.Cut(mime.TypeByExtension(filepath.Ext(path)), ";"); typ != "" {
				block["mimeType"] = typ
			}
		case a.caps.EmbeddedContext:
			block = object{"type": "resource", "resource": object{"uri": "ravin://paste/" + f.Name, "mimeType": "text/plain", "text": f.Text}}
		default:
			block = object{"type": "text", "text": "\n[" + f.Name + "]\n" + f.Text}
		}
		blocks = append(blocks, block)
	}
	return blocks, nil
}
