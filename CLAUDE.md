# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project

`gh-email-get` is a [GitHub CLI extension](https://docs.github.com/en/github-cli/github-cli/creating-github-cli-extensions) that resolves the public email addresses a given GitHub user has authored commits with, by walking that user's owned public repositories via the GitHub REST API.

Spec:

- Argument: a GitHub URL (`https://github.com/<user>`) **or** a bare username.
- Output: JSON array on stdout, one entry per unique email observed in commits authored by the target user across their owned public repos.
  ```json
  [
    {"email": "76892059+th2ch-g@users.noreply.github.com", "start_date": "YYYYMMDD", "last_date": "YYYYMMDD"}
  ]
  ```
- `start_date` / `last_date` are the earliest and latest commit dates (UTC, `YYYYMMDD`) on which that email appeared.

Invocation: `gh email-get [flags] <url-or-username>`

Flags:
- `--quiet` — suppress progress messages on stderr.
- `--include-fork` (default `true`) — include forked repositories owned by the user. Set to `false` to skip them.
- `--contributions` (default `false`) — also scan external repos the user has authored commits in, discovered via the GitHub `search/commits` API. Tighter rate limit (30 req/min authenticated) and capped at 1000 results.

## Stack

- Language: **Go** (binary extension; the produced executable must be named `gh-email-get`).
- GitHub access: **`github.com/cli/go-gh/v2`** — inherits the user's `gh auth` token, handles the `api.github.com` base URL, and surfaces `Link` headers for pagination. Do **not** read `GITHUB_TOKEN` directly or shell out to `gh api` from Go.
- No third-party deps beyond `go-gh/v2` and the stdlib unless a clear need arises.

## Architecture

Single-binary CLI. Suggested package layout (when scaffolding):

```
main.go              // arg parsing, JSON marshalling, exit codes
internal/resolver/   // URL or username -> canonical username
internal/github/     // go-gh REST client wrapper (list owned repos, list commits by author)
internal/collect/    // commit stream -> map[email]{first,last time.Time}
```

Data flow:

1. **Resolve input** — accept `<user>`, `https://github.com/<user>`, or `github.com/<user>`. Trim trailing slash. Reject anything that contains a second path segment (we are not handling repo URLs here).
2. **List owned public repos** — `GET /users/{user}/repos?type=owner&per_page=100`, paginate via `Link: rel="next"`. Skip repos where `fork == true && parent.owner != user` only if we want to exclude forks (decision not finalized; default: include forks the user owns, since the user may have added their own commits).
3. **List commits by author per repo** — `GET /repos/{user}/{repo}/commits?author={user}&per_page=100`, paginate. Empty repos return 409 Conflict — treat as empty, not as error.
4. **Aggregate emails** — for each commit, consider `commit.author.email` (the email Git records for the commit's author identity). `commit.committer.email` is intentionally **not** aggregated by default since rebase/squash flows leak GitHub's own committer email; revisit if requirements change.
5. **Emit JSON** — sort entries by `start_date` ascending for deterministic output. Print compact JSON to stdout; logs/errors to stderr.

Constraints to keep in mind:

- Authenticated REST rate limit is 5000 req/h. A user with hundreds of repos and thousands of commits can chew through this — when designing, prefer `per_page=100` and stop early if a repo is empty. Surface remaining quota from `X-RateLimit-Remaining` on failures.
- Many users only ever expose a `noreply` email (`<id>+<user>@users.noreply.github.com`). That is a valid result, not an edge case to filter out.
- Dates from the API are RFC3339 (`commit.author.date`). Convert to UTC before formatting `YYYYMMDD` so the same commit always maps to the same day regardless of the runner's TZ.

## Build / run / test

Once `go.mod` exists:

```bash
go build -o gh-email-get .              # produce the extension binary
./gh-email-get th2ch-g                  # run locally without installing
gh extension install .                  # install from local checkout for end-to-end testing
gh email-get th2ch-g                    # invoke through gh after install
go test ./...                           # run all tests
go test ./internal/collect -run TestX   # single test
go vet ./... && gofmt -l .              # lint / format check
```

Releasing is automated by `.github/workflows/release.yml`, which uses the
`cli/gh-extension-precompile@v2` action. Tag `vX.Y.Z` and push the tag — the
workflow builds per-platform binaries named `gh-email-get_<os>_<arch>` and
attaches them to a GitHub Release. `gh extension install` picks the matching
asset automatically.

## Conventions

- Code/comments in English (per global preference). User-facing CLI output (errors, help text) also in English.
- No silent fallbacks: if repo listing fails midway, propagate the error with the repo name in context rather than returning a partial JSON. Partial output for transient errors is acceptable only behind an explicit `--allow-partial` flag, and only if the user asks for it.
- Stdout = machine-readable JSON only. Anything human-readable (progress, warnings, rate-limit notices) goes to stderr so the output stays pipe-friendly.
