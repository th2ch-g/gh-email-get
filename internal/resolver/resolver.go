// Package resolver normalizes the CLI argument into a canonical GitHub username.
package resolver

import (
	"errors"
	"regexp"
	"strings"
)

// GitHub username rule: 1-39 chars, alphanumeric and hyphens, no leading/trailing hyphen,
// no consecutive hyphens. Go's RE2 has no lookahead so the consecutive-hyphen check
// is done separately below.
var usernameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}$`)

// Resolve accepts either a bare username or a GitHub profile URL and returns the username.
// Examples of accepted input:
//
//	th2ch-g
//	github.com/th2ch-g
//	https://github.com/th2ch-g
//	https://github.com/th2ch-g/
//
// Repo URLs (containing a second path segment) are rejected.
func Resolve(arg string) (string, error) {
	s := strings.TrimSpace(arg)
	if s == "" {
		return "", errors.New("empty argument")
	}

	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	s = strings.TrimPrefix(s, "github.com/")
	s = strings.TrimSuffix(s, "/")

	if strings.Contains(s, "/") {
		return "", errors.New("expected a username or profile URL, got a path with multiple segments")
	}
	if !usernameRe.MatchString(s) || strings.HasSuffix(s, "-") || strings.Contains(s, "--") {
		return "", errors.New("not a valid GitHub username: " + s)
	}
	return s, nil
}
