// Package yakrelay exposes the same release notes embedded from the Git changelog.
package yakrelay

import _ "embed"

//go:embed CHANGELOG.md
var Changelog string
