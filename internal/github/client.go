// Package github wraps go-gh's REST client with the two endpoints we need:
// listing a user's owned repositories and listing the commits a user authored
// in a given repository. Both endpoints paginate via the Link header.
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
type Commit struct {
	Commit struct {
		Author struct {
			Email string    `json:"email"`
			Date  time.Time `json:"date"`
		} `json:"author"`
	} `json:"commit"`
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

// ListCommitsByAuthor returns every commit in repo (owned by owner) authored by user.
// Empty repos return 409 from the API; we treat that as zero commits, not an error.
func (c *Client) ListCommitsByAuthor(owner, repo, user string) ([]Commit, error) {
	path := fmt.Sprintf("repos/%s/%s/commits?author=%s&per_page=100", owner, repo, user)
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
