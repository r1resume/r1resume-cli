// Package r1r embeds the agent guide distributed with the CLI.
package r1r

import _ "embed"

//go:embed SKILL.md
var Guide string
