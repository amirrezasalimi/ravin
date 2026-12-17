package acp

import (
	"mime"
	"net/url"
	"path/filepath"
	"strings"
)

// Files are referenced by URI so the agent handles access. Clipboard data
// has no path and stays in memory until it is sent.
type Attachment struct {
	Marker, Name, Path, Text string
	PNG                      []byte
}

func (a *acp) promptBlocks(text string, files []Attachment) []object {
	blocks := []object{{"type": "text", "text": text}}
	for _, f := range files {
		var block object
		switch {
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
		case len(f.PNG) > 0:
			// encoding/json encodes []byte as base64.
			block = object{"type": "image", "mimeType": "image/png", "data": f.PNG}
		case a.caps.EmbeddedContext:
			block = object{"type": "resource", "resource": object{"uri": "ravin://paste/" + f.Name, "mimeType": "text/plain", "text": f.Text}}
		default:
			block = object{"type": "text", "text": "\n[" + f.Name + "]\n" + f.Text}
		}
		blocks = append(blocks, block)
	}
	return blocks
}
