// Package github wraps go-gh's REST client with the endpoints we need:
// listing a user's owned repositories, listing the commits a user authored
// in a given repository, and discovering external repositories the user
// has contributed to via the search/commits API. Endpoints paginate via
// the Link header.
package github

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"
)

// Repo is the subset of fields we read from /users/{u}/repos.
type Repo struct {
	Name  string `json:"name"`
	Owner struct {
		Login string `json:"login"`
	} `json:"owner"`
	Fork bool `json:"fork"`
}

// Commit is the subset of fields we read from /repos/{o}/{r}/commits.
//
// Two layers of "author" exist on this payload:
//   - .commit.author.{name,email,date}  — what Git itself recorded.
//   - .author.login                     — the GitHub account the commit was
//     attributed to (may be null when the email isn't tied to a GitHub user).
type Commit struct {
	Commit struct {
		Author struct {
			Name  string    `json:"name"`
			Email string    `json:"email"`
			Date  time.Time `json:"date"`
		} `json:"author"`
	} `json:"commit"`
	Author *struct {
		Login string `json:"login"`
	} `json:"author"`
}

// AuthorLogin returns the GitHub login if attribution exists, else falls back
// to the Git-recorded author name. Some commits (e.g. authored by an email
// not connected to any GitHub account) have a null top-level author.
func (c Commit) AuthorLogin() string {
	if c.Author != nil && c.Author.Login != "" {
		return c.Author.Login
	}
	return c.Commit.Author.Name
}

// Client is a thin wrapper around api.RESTClient that exposes paginated helpers.
type Client struct {
	rest *api.RESTClient
}

// New returns a Client that uses the credentials gh CLI is currently authenticated with.
func New() (*Client, error) {
	rc, err := api.DefaultRESTClient()
	if err != nil {
		return nil, fmt.Errorf("init REST client: %w", err)
	}
	return &Client{rest: rc}, nil
}

// ListOwnedRepos returns every public repository owned by user.
// Forks are included; callers can filter on Repo.Fork.
func (c *Client) ListOwnedRepos(user string) ([]Repo, error) {
	path := fmt.Sprintf("users/%s/repos?type=owner&per_page=100", user)
	var all []Repo
	for path != "" {
		var page []Repo
		next, err := c.getPage(path, &page)
		if err != nil {
			return nil, fmt.Errorf("list repos for %s: %w", user, err)
		}
		all = append(all, page...)
		path = next
	}
	return all, nil
}

// RepoRef is a minimal owner/repo identifier used by the search results.
type RepoRef struct {
	Owner string
	Name  string
}

// searchCommitsResp is the subset of the search/commits payload we read.
type searchCommitsResp struct {
	Items []struct {
		Repository struct {
			Name  string `json:"name"`
			Owner struct {
				Login string `json:"login"`
			} `json:"owner"`
		} `json:"repository"`
	} `json:"items"`
}

// SearchContributedRepos uses the GitHub search/commits API to discover repositories
// (including ones the user does not own) where user has authored at least one commit.
// Note: this endpoint has a tighter rate limit (30 req/min when authenticated) and
// returns at most 1000 results; we de-duplicate by owner/name.
func (c *Client) SearchContributedRepos(user string) ([]RepoRef, error) {
	path := fmt.Sprintf("search/commits?q=author:%s&per_page=100", user)
	seen := make(map[string]struct{})
	var refs []RepoRef
	for path != "" {
		var page searchCommitsResp
		next, err := c.getPage(path, &page)
		if err != nil {
			return nil, fmt.Errorf("search commits for %s: %w", user, err)
		}
		for _, it := range page.Items {
			key := it.Repository.Owner.Login + "/" + it.Repository.Name
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			refs = append(refs, RepoRef{Owner: it.Repository.Owner.Login, Name: it.Repository.Name})
		}
		path = next
	}
	return refs, nil
}

// ListCommitsByAuthor returns every commit in repo (owned by owner) authored by user.
// Empty repos return 409 from the API; we treat that as zero commits, not an error.
func (c *Client) ListCommitsByAuthor(owner, repo, user string) ([]Commit, error) {
	return c.listCommits(fmt.Sprintf("repos/%s/%s/commits?author=%s&per_page=100", owner, repo, user), owner, repo)
}

// ListAllCommits returns every commit in repo regardless of author. Used by
// the repo-scoped mode where we want a user → emails mapping for the whole repo.
func (c *Client) ListAllCommits(owner, repo string) ([]Commit, error) {
	return c.listCommits(fmt.Sprintf("repos/%s/%s/commits?per_page=100", owner, repo), owner, repo)
}

func (c *Client) listCommits(path, owner, repo string) ([]Commit, error) {
	var all []Commit
	for path != "" {
		var page []Commit
		next, err := c.getPage(path, &page)
		if err != nil {
			var httpErr *api.HTTPError
			if errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusConflict {
				return nil, nil
			}
			return nil, fmt.Errorf("list commits for %s/%s: %w", owner, repo, err)
		}
		all = append(all, page...)
		path = next
	}
	return all, nil
}

// getPage performs one GET, decodes JSON into out, and returns the next-page path
// (empty string if there is no next page).
func (c *Client) getPage(path string, out any) (string, error) {
	resp, err := c.rest.Request(http.MethodGet, path, nil)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read body: %w", err)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return "", fmt.Errorf("decode body: %w", err)
	}
	return nextPagePath(resp.Header.Get("Link")), nil
}

// linkRe matches one entry of an RFC 5988 Link header: <url>; rel="next".
var linkRe = regexp.MustCompile(`<([^>]+)>;\s*rel="([^"]+)"`)

// nextPagePath extracts the rel="next" target from a Link header and returns
// the path-with-query portion (relative to api.github.com), since go-gh's
// Request method takes a path, not a full URL.
func nextPagePath(link string) string {
	for _, m := range linkRe.FindAllStringSubmatch(link, -1) {
		if m[2] != "next" {
			continue
		}
		// Strip the API base so we can hand the path back to go-gh.
		const base = "https://api.github.com/"
		return strings.TrimPrefix(m[1], base)
	}
	return ""
}
