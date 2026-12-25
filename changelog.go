// Package baldur – changelogs embedded in the program (go:embed cannot reach outside its own directory).
package baldur

import _ "embed"

//go:embed CHANGELOG.md
var Changelog string

//go:embed CHANGELOG.pl.md
var ChangelogPL string
