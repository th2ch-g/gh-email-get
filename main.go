// gh-email-get is a `gh` CLI extension that lists the public email addresses
// a target user has authored commits with, by walking their owned public
// repositories on GitHub plus repositories the user has contributed to.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/th2ch-g/gh-email-get/internal/collect"
	"github.com/th2ch-g/gh-email-get/internal/github"
	"github.com/th2ch-g/gh-email-get/internal/resolver"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("gh-email-get", flag.ContinueOnError)
	fs.SetOutput(stderr)
	quiet := fs.Bool("quiet", false, "suppress progress messages on stderr")
	includeFork := fs.Bool("include-fork", true, "include forked repositories owned by the user")
	contributions := fs.Bool("contributions", false, "also scan external repositories the user has contributed to (uses search/commits, stricter rate limit)")
	fs.Usage = func() {
		fmt.Fprintf(stderr, "Usage: gh email-get [flags] <username-or-url|owner/repo>\n\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return fmt.Errorf("expected exactly one argument")
	}

	target, err := resolver.ResolveTarget(fs.Arg(0))
	if err != nil {
		return err
	}

	progress := io.Writer(stderr)
	if *quiet {
		progress = io.Discard
	}

	client, err := github.New()
	if err != nil {
		return err
	}

	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")

	switch target.Kind {
	case resolver.KindRepo:
		return runRepoMode(client, target.User, target.Repo, progress, stderr, enc)
	default:
		return runUserMode(client, target.User, *includeFork, *contributions, progress, stderr, enc)
	}
}

// runUserMode scans every owned (and optionally contributed-to) repo for the
// target user and emits per-email date ranges.
func runUserMode(client *github.Client, user string, includeFork, contributions bool, progress, stderr io.Writer, enc *json.Encoder) error {
	targets, err := collectTargets(client, user, includeFork, contributions, progress)
	if err != nil {
		return err
	}

	var allCommits []github.Commit
	for i, r := range targets {
		fmt.Fprintf(progress, "  [%d/%d] %s/%s\n", i+1, len(targets), r.Owner, r.Name)
		commits, err := client.ListCommitsByAuthor(r.Owner, r.Name, user)
		if err != nil {
			return err
		}
		allCommits = append(allCommits, commits...)
	}
	fmt.Fprintf(progress, "scanned %d commits authored by %s\n", len(allCommits), user)

	return enc.Encode(collect.Aggregate(allCommits, stderr))
}

// runRepoMode scans a single repo and emits one entry per contributor with
// the distinct emails they have authored commits with.
func runRepoMode(client *github.Client, owner, repo string, progress, stderr io.Writer, enc *json.Encoder) error {
	fmt.Fprintf(progress, "fetching commits for %s/%s...\n", owner, repo)
	commits, err := client.ListAllCommits(owner, repo)
	if err != nil {
		return err
	}
	fmt.Fprintf(progress, "scanned %d commits in %s/%s\n", len(commits), owner, repo)

	return enc.Encode(collect.AggregateByUser(commits, stderr))
}

// collectTargets builds the de-duplicated list of repositories to scan.
// Owned repos always come from /users/{u}/repos; if contributions is true,
// search/commits is also queried for external repos.
func collectTargets(client *github.Client, user string, includeFork, contributions bool, progress io.Writer) ([]github.RepoRef, error) {
	fmt.Fprintf(progress, "fetching owned repos for %s...\n", user)
	owned, err := client.ListOwnedRepos(user)
	if err != nil {
		return nil, err
	}

	seen := make(map[string]struct{})
	var refs []github.RepoRef
	for _, r := range owned {
		if !includeFork && r.Fork {
			continue
		}
		key := r.Owner.Login + "/" + r.Name
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		refs = append(refs, github.RepoRef{Owner: r.Owner.Login, Name: r.Name})
	}
	fmt.Fprintf(progress, "  %d owned repos%s\n", len(refs), forkSuffix(includeFork))

	if contributions {
		fmt.Fprintf(progress, "searching external contributions for %s...\n", user)
		extra, err := client.SearchContributedRepos(user)
		if err != nil {
			return nil, err
		}
		added := 0
		for _, r := range extra {
			key := r.Owner + "/" + r.Name
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			refs = append(refs, r)
			added++
		}
		fmt.Fprintf(progress, "  %d additional repos via contributions\n", added)
	}

	return refs, nil
}

func forkSuffix(includeFork bool) string {
	if includeFork {
		return ""
	}
	return " (forks excluded)"
}
