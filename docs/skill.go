// Package docs embeds the version of the plugin API shipped with this build.
package docs

import _ "embed"

//go:embed SKILL.md
var Skill string

//go:embed plugins.md
var PluginAPI string
