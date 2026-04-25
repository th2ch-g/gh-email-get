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
