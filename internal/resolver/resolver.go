// Package resolver normalizes the CLI argument into a canonical GitHub
// target — either a user (profile) or a single repository.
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

// GitHub repo name rule: 1-100 chars, ASCII alphanumeric plus . _ -.
// Loose on purpose — the API will reject anything truly invalid.
var repoNameRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)

// Kind discriminates between a user-scoped run (scan all owned repos) and
// a repo-scoped run (scan one repository's commits).
type Kind int

const (
	KindUser Kind = iota
	KindRepo
)

// Target is the parsed and normalized CLI argument. For KindUser only User is
// populated; for KindRepo both User (owner) and Repo are populated.
type Target struct {
	Kind Kind
	User string
	Repo string
}

// Resolve accepts either a bare username or a GitHub profile URL and returns the username.
// Kept for callers that only handle the user-scoped case (e.g. existing tests).
func Resolve(arg string) (string, error) {
	t, err := ResolveTarget(arg)
	if err != nil {
		return "", err
	}
	if t.Kind != KindUser {
		return "", errors.New("expected a username or profile URL, got a repository reference")
	}
	return t.User, nil
}

// ResolveTarget accepts:
//
//	th2ch-g
//	github.com/th2ch-g
//	https://github.com/th2ch-g
//	th2ch-g/dotfiles
//	github.com/th2ch-g/dotfiles
//	https://github.com/th2ch-g/dotfiles(.git)
//
// and returns the target classified as user or repo. Trailing slashes and an
// optional .git suffix on repo URLs are stripped.
func ResolveTarget(arg string) (Target, error) {
	s := strings.TrimSpace(arg)
	if s == "" {
		return Target{}, errors.New("empty argument")
	}

	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	s = strings.TrimPrefix(s, "github.com/")
	s = strings.TrimSuffix(s, "/")
	s = strings.TrimSuffix(s, ".git")

	parts := strings.Split(s, "/")
	switch len(parts) {
	case 1:
		if !validUser(parts[0]) {
			return Target{}, errors.New("not a valid GitHub username: " + parts[0])
		}
		return Target{Kind: KindUser, User: parts[0]}, nil
	case 2:
		if !validUser(parts[0]) {
			return Target{}, errors.New("not a valid GitHub username: " + parts[0])
		}
		if !repoNameRe.MatchString(parts[1]) {
			return Target{}, errors.New("not a valid GitHub repo name: " + parts[1])
		}
		return Target{Kind: KindRepo, User: parts[0], Repo: parts[1]}, nil
	default:
		return Target{}, errors.New("expected <user> or <user>/<repo>, got a path with too many segments")
	}
}

func validUser(s string) bool {
	return usernameRe.MatchString(s) && !strings.HasSuffix(s, "-") && !strings.Contains(s, "--")
}
