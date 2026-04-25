// gh-email-get is a `gh` CLI extension that lists the public email addresses
// a target user has authored commits with, by walking their owned public
// repositories on GitHub.
package main

import (
	"encoding/json"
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
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("gh-email-get", flag.ContinueOnError)
	fs.SetOutput(stderr)
	quiet := fs.Bool("quiet", false, "suppress progress messages on stderr")
	fs.Usage = func() {
		fmt.Fprintf(stderr, "Usage: gh email-get [flags] <username-or-url>\n\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return fmt.Errorf("expected exactly one argument")
	}

	user, err := resolver.Resolve(fs.Arg(0))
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

	fmt.Fprintf(progress, "fetching repos for %s...\n", user)
	repos, err := client.ListOwnedRepos(user)
	if err != nil {
		return err
	}
	fmt.Fprintf(progress, "found %d owned repos\n", len(repos))

	var allCommits []github.Commit
	for i, r := range repos {
		fmt.Fprintf(progress, "  [%d/%d] %s/%s\n", i+1, len(repos), r.Owner.Login, r.Name)
		commits, err := client.ListCommitsByAuthor(r.Owner.Login, r.Name, user)
		if err != nil {
			return err
		}
		allCommits = append(allCommits, commits...)
	}
	fmt.Fprintf(progress, "scanned %d commits authored by %s\n", len(allCommits), user)

	entries := collect.Aggregate(allCommits, stderr)

	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(entries)
}
