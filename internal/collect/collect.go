// Package collect aggregates a stream of commits into per-email date ranges
// (user mode) or into a per-user list of emails (repo mode).
package collect

import (
	"fmt"
	"io"
	"sort"
	"time"

	"github.com/th2ch-g/gh-email-get/internal/github"
)

// UserEntry is one row of the repo-mode JSON output: a contributor and the
// distinct emails they have authored commits with in the scanned repository.
type UserEntry struct {
	User   string   `json:"user"`
	Emails []string `json:"emails"`
}

// AggregateByUser groups commits by author (GitHub login when known, Git
// author name as fallback) and returns one entry per user with their distinct
// emails. Commits with an empty user or email are skipped with a warning.
//
// Both users and emails are de-duplicated case-sensitively (matching Aggregate)
// and sorted alphabetically for deterministic output.
func AggregateByUser(commits []github.Commit, warnW io.Writer) []UserEntry {
	byUser := make(map[string]map[string]struct{})

	for _, c := range commits {
		user := c.AuthorLogin()
		email := c.Commit.Author.Email
		if user == "" || email == "" {
			fmt.Fprintf(warnW, "warning: skipping commit with missing author login or email\n")
			continue
		}
		emails, ok := byUser[user]
		if !ok {
			emails = make(map[string]struct{})
			byUser[user] = emails
		}
		emails[email] = struct{}{}
	}

	entries := make([]UserEntry, 0, len(byUser))
	for user, emails := range byUser {
		list := make([]string, 0, len(emails))
		for e := range emails {
			list = append(list, e)
		}
		sort.Strings(list)
		entries = append(entries, UserEntry{User: user, Emails: list})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].User < entries[j].User })
	return entries
}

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
