// Package collect aggregates a stream of commits into per-email date ranges.
package collect

import (
	"fmt"
	"io"
	"sort"
	"time"

	"github.com/th2ch-g/gh-email-get/internal/github"
)

// Entry is one row in the final JSON output.
type Entry struct {
	Email     string `json:"email"`
	StartDate string `json:"start_date"` // YYYYMMDD, UTC, the earliest commit date this email was seen on.
	LastDate  string `json:"last_date"`  // YYYYMMDD, UTC, the latest commit date this email was seen on.
}

// record is the running aggregate for one email while we walk the commit stream.
type record struct {
	first time.Time
	last  time.Time
}

// Aggregate consumes commits and returns one Entry per unique author email,
// sorted by start_date ascending (email as a tie-breaker for stable output).
//
// Commits with an empty email or zero-value date are skipped with a warning
// to warnW. Email casing is preserved verbatim — "User@x.com" and "user@x.com"
// produce two separate entries because GitHub treats them as distinct identities.
func Aggregate(commits []github.Commit, warnW io.Writer) []Entry {
	byEmail := make(map[string]*record)

	for _, c := range commits {
		email := c.Commit.Author.Email
		t := c.Commit.Author.Date

		if email == "" || t.IsZero() {
			fmt.Fprintf(warnW, "warning: skipping commit with missing author email or date\n")
			continue
		}

		r, ok := byEmail[email]
		if !ok {
			r = &record{first: t, last: t}
			byEmail[email] = r
			continue
		}
		if t.Before(r.first) {
			r.first = t
		}
		if t.After(r.last) {
			r.last = t
		}
	}

	entries := make([]Entry, 0, len(byEmail))
	for email, r := range byEmail {
		entries = append(entries, Entry{
			Email:     email,
			StartDate: formatDay(r.first),
			LastDate:  formatDay(r.last),
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].StartDate != entries[j].StartDate {
			return entries[i].StartDate < entries[j].StartDate
		}
		return entries[i].Email < entries[j].Email
	})
	return entries
}

// formatDay renders t as YYYYMMDD in UTC so the same calendar day always maps
// to the same string regardless of the runner's local timezone.
func formatDay(t time.Time) string {
	return t.UTC().Format("20060102")
}
