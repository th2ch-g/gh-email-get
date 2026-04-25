package collect

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/th2ch-g/gh-email-get/internal/github"
)

func mkCommit(email string, date time.Time) github.Commit {
	var c github.Commit
	c.Commit.Author.Email = email
	c.Commit.Author.Date = date
	return c
}

func TestAggregate(t *testing.T) {
	d := func(s string) time.Time {
		t.Helper()
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	commits := []github.Commit{
		mkCommit("a@example.com", d("2023-05-10T00:00:00Z")),
		mkCommit("a@example.com", d("2024-01-15T00:00:00Z")),
		mkCommit("a@example.com", d("2022-08-01T00:00:00Z")),
		mkCommit("b@example.com", d("2023-02-02T00:00:00Z")),
		mkCommit("A@example.com", d("2025-06-01T00:00:00Z")), // case sensitive
		mkCommit("", d("2024-01-01T00:00:00Z")),              // skipped
	}

	var warn bytes.Buffer
	got := Aggregate(commits, &warn)

	if !strings.Contains(warn.String(), "warning") {
		t.Errorf("expected warning for empty email, got %q", warn.String())
	}
	if len(got) != 3 {
		t.Fatalf("got %d entries, want 3: %#v", len(got), got)
	}

	// sorted by start_date ascending
	want := []Entry{
		{Email: "a@example.com", StartDate: "20220801", LastDate: "20240115"},
		{Email: "b@example.com", StartDate: "20230202", LastDate: "20230202"},
		{Email: "A@example.com", StartDate: "20250601", LastDate: "20250601"},
	}
	for i, e := range want {
		if got[i] != e {
			t.Errorf("entry %d: got %+v, want %+v", i, got[i], e)
		}
	}
}
