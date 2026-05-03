package resolver

import "testing"

func TestResolve(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"th2ch-g", "th2ch-g", true},
		{"github.com/th2ch-g", "th2ch-g", true},
		{"https://github.com/th2ch-g", "th2ch-g", true},
		{"https://github.com/th2ch-g/", "th2ch-g", true},
		{"http://github.com/th2ch-g", "th2ch-g", true},
		{"  th2ch-g  ", "th2ch-g", true},
		{"https://github.com/th2ch-g/some-repo", "", false},
		{"-bad", "", false},
		{"bad-", "", false},
		{"a--b", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		got, err := Resolve(c.in)
		if c.ok && err != nil {
			t.Errorf("Resolve(%q) unexpected error: %v", c.in, err)
			continue
		}
		if !c.ok && err == nil {
			t.Errorf("Resolve(%q) expected error, got %q", c.in, got)
			continue
		}
		if c.ok && got != c.want {
			t.Errorf("Resolve(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestResolveTarget(t *testing.T) {
	cases := []struct {
		in       string
		wantKind Kind
		wantUser string
		wantRepo string
		ok       bool
	}{
		{"th2ch-g", KindUser, "th2ch-g", "", true},
		{"https://github.com/th2ch-g", KindUser, "th2ch-g", "", true},
		{"th2ch-g/dotfiles", KindRepo, "th2ch-g", "dotfiles", true},
		{"github.com/th2ch-g/dotfiles", KindRepo, "th2ch-g", "dotfiles", true},
		{"https://github.com/th2ch-g/dotfiles", KindRepo, "th2ch-g", "dotfiles", true},
		{"https://github.com/th2ch-g/dotfiles/", KindRepo, "th2ch-g", "dotfiles", true},
		{"https://github.com/th2ch-g/dotfiles.git", KindRepo, "th2ch-g", "dotfiles", true},
		{"th2ch-g/dotfiles/extra", 0, "", "", false},
		{"-bad/repo", 0, "", "", false},
		{"th2ch-g/", KindUser, "th2ch-g", "", true}, // trailing slash trimmed -> user
		{"", 0, "", "", false},
	}
	for _, c := range cases {
		got, err := ResolveTarget(c.in)
		if c.ok && err != nil {
			t.Errorf("ResolveTarget(%q) unexpected error: %v", c.in, err)
			continue
		}
		if !c.ok && err == nil {
			t.Errorf("ResolveTarget(%q) expected error, got %+v", c.in, got)
			continue
		}
		if !c.ok {
			continue
		}
		if got.Kind != c.wantKind || got.User != c.wantUser || got.Repo != c.wantRepo {
			t.Errorf("ResolveTarget(%q) = %+v, want kind=%d user=%q repo=%q",
				c.in, got, c.wantKind, c.wantUser, c.wantRepo)
		}
	}
}
