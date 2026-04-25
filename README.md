# gh-email-get

A [GitHub CLI](https://cli.github.com/) extension that lists every public email
address a target user has authored commits with, by walking that user's
public repositories on GitHub.

For each email it reports the **earliest** and **latest** commit dates the
email was seen on, in `YYYYMMDD` (UTC) form. Output is JSON on stdout, so it
pipes cleanly into `jq` and friends.

## Installation

```sh
gh extension install th2ch-g/gh-email-get
```

To upgrade later:

```sh
gh extension upgrade email-get
```

## Usage

```sh
gh email-get [flags] <username-or-url>
```

The argument can be a bare username, `github.com/<user>`, or a full profile
URL (`https://github.com/<user>` with or without a trailing slash). Repository
URLs are rejected.

### Example

```sh
$ gh email-get th2ch-g
[
  {
    "email": "76892059+th2ch-g@users.noreply.github.com",
    "start_date": "20221005",
    "last_date":  "20260424"
  }
]
```

Pipe into `jq` to filter, e.g. only entries that include a real (non-noreply)
email:

```sh
gh email-get th2ch-g --quiet | jq '[.[] | select(.email | contains("noreply") | not)]'
```

## Flags

| Flag | Default | Description |
| --- | --- | --- |
| `--quiet` | `false` | Suppress progress messages on stderr. |
| `--include-fork` | `true` | Include forked repositories owned by the user. Pass `--include-fork=false` to skip them. |
| `--contributions` | `false` | Also scan external repositories the user has authored commits in, discovered via the GitHub `search/commits` API. The search endpoint has a tighter rate limit (30 req/min when authenticated) and returns at most 1000 results. |

`--help` prints the usage and exits.

## How it works

1. The argument is normalized to a canonical username.
2. `GET /users/{user}/repos?type=owner` lists the user's owned public repos
   (paginated via the `Link` header). Forks are included unless
   `--include-fork=false`.
3. With `--contributions`, `GET /search/commits?q=author:{user}` discovers
   external repos the user has committed to. Results are de-duplicated against
   the owned set.
4. For each repo, `GET /repos/{owner}/{repo}/commits?author={user}` paginates
   through every commit authored by the user. Empty repositories return HTTP
   409 from the API and are silently treated as having zero commits.
5. Each commit's `commit.author.email` and `commit.author.date` is fed into an
   aggregator that keeps the earliest and latest date per email.
6. The result is sorted by `start_date` ascending (email as tie-breaker) and
   printed as a pretty-printed JSON array.

Only `commit.author.email` is collected; `commit.committer.email` is
intentionally ignored because rebase/squash flows on GitHub leak GitHub's
own committer identity.

## Authentication and rate limits

The extension uses the credentials `gh` is already authenticated with via
[`go-gh`](https://github.com/cli/go-gh) — there is no separate token to
configure. Make sure `gh auth status` succeeds before running.

The authenticated REST limit is 5000 req/h, enough for users with hundreds
of repos and thousands of commits. The search/commits endpoint used by
`--contributions` is limited to 30 req/min, so very active users may hit
that ceiling.

## Output contract

- **stdout**: machine-readable pretty-printed JSON only. Suitable for piping
  into `jq` or other tools.
- **stderr**: human-readable progress messages, warnings, and errors.

A commit with an empty author email or zero-value date is skipped with a
warning on stderr; it does not cause the run to fail.

## Development

Build and test from a checkout:

```sh
make build       # produces ./gh-email-get
make test        # go test ./...
make install     # (re)install as a gh extension from this checkout
make help        # list all targets
```

The CI workflow at `.github/workflows/ci.yml` runs `go vet`, `go test`, and
`go build` on every push to `main` and every pull request.

## Releasing

Release builds are produced by `.github/workflows/release.yml` using the
[`cli/gh-extension-precompile`](https://github.com/cli/gh-extension-precompile)
action. Tag the commit and push the tag — the workflow builds per-platform
binaries named `gh-email-get_<os>_<arch>` and attaches them to a GitHub
Release. `gh extension install` automatically picks the matching asset.

```sh
git tag v0.1.0
git push origin v0.1.0
```

## License

See repository for license details.
