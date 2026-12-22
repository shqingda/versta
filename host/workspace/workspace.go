// Package workspace resolves paths the model names against the directory a
// session works in, following symbolic links so that a link cannot lead a
// path outside without the resolver seeing it.
package workspace

import (
	"path/filepath"
	"regexp"
)

var sensitive = regexp.MustCompile(`(?i)(?:^|/)(?:\.git|\.ssh|\.aws|\.gnupg|\.versta|\.env(?:\.[^/]*)?|\.npmrc|\.netrc|[^/]*(?:secret|credential|token|password)[^/]*|[^/]*\.(?:pem|key|p12))(?:/|$)`)

// Sensitive tells whether a path likely holds secrets or version control
// state, which no mode short of full access touches without asking.
func Sensitive(path string) bool {
	return sensitive.MatchString(filepath.ToSlash(path))
}
