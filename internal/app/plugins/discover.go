package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/caelyreth/incipit/internal/app/jsplugin"
)

const (
	githubAPIBase = "https://api.github.com"
	githubRawBase = "https://raw.githubusercontent.com"
	githubSearch  = githubAPIBase + "/search/repositories?q=topic:" + GitHubTopic +
		"+fork:false+archived:false&sort=stars&order=desc&per_page=30"

	// discoverTTL keeps repeated Browse/Discover calls from spending the
	// unauthenticated GitHub search quota.
	discoverTTL = 10 * time.Minute
	// discoverFanout bounds the manifest requests one discovery run makes
	// at once, well under GitHub's secondary rate limits.
	discoverFanout = 8
)

type githubRepo struct {
	FullName        string `json:"full_name"`
	HTMLURL         string `json:"html_url"`
	DefaultBranch   string `json:"default_branch"`
	Fork            bool   `json:"fork"`
	Archived        bool   `json:"archived"`
	StargazersCount int    `json:"stargazers_count"`
	PushedAt        string `json:"pushed_at"`
	UpdatedAt       string `json:"updated_at"`
}

// repoUpdatedAt returns the repository's last push in RFC3339, falling
// back to its last update when the search result has no push time.
func repoUpdatedAt(repo githubRepo) string {
	for _, stamp := range []string{repo.PushedAt, repo.UpdatedAt} {
		if stamp == "" {
			continue
		}
		if at, err := time.Parse(time.RFC3339, stamp); err == nil {
			return at.UTC().Format(time.RFC3339)
		}
	}
	return ""
}

type githubSearchResult struct {
	Items      []githubRepo `json:"items"`
	Total      int          `json:"total_count"`
	Incomplete bool         `json:"incomplete_results"`
}

// ErrDiscoveryIncomplete accompanies usable results from a partial scan.
var ErrDiscoveryIncomplete = errors.New("GitHub discovery results are incomplete")
var errInvalidManifest = errors.New("invalid plugin manifest")

// Discover scans GitHub for repositories tagged with the plugin topic and
// returns them as unreviewed entries. Successful results are cached and
// merged into the catalog so Install accepts them without a registry.
func (s *ServiceImpl) Discover(ctx context.Context, refresh bool) ([]Entry, error) {
	s.mu.RLock()
	if !refresh && !s.lastDiscover.IsZero() && time.Since(s.lastDiscover) < discoverTTL {
		cached := cloneEntries(s.discovered)
		s.mu.RUnlock()
		return cached, nil
	}
	s.mu.RUnlock()

	entries, err := s.discover(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil && !errors.Is(err, ErrDiscoveryIncomplete) {
		s.lastDiscover = time.Time{}
		return nil, err
	}
	if err == nil {
		s.lastDiscover = time.Now()
		for _, old := range s.discovered {
			key := catalogKey{origin: old.Origin, id: old.ID}
			if s.catalog[key].Source == SourceGitHub {
				delete(s.catalog, key)
			}
		}
	} else {
		s.lastDiscover = time.Time{}
		seen := make(map[catalogKey]bool, len(entries))
		for _, entry := range entries {
			seen[catalogKey{origin: entry.Origin, id: entry.ID}] = true
		}
		for _, old := range s.discovered {
			if !seen[catalogKey{origin: old.Origin, id: old.ID}] {
				entries = append(entries, old)
			}
		}
	}
	s.discovered = cloneEntries(entries)
	if s.catalog == nil {
		s.catalog = make(map[catalogKey]Entry, len(entries))
	}
	for _, entry := range entries {
		key := catalogKey{origin: entry.Origin, id: entry.ID}
		if current, ok := s.catalog[key]; !ok || current.Source == SourceGitHub {
			s.catalog[key] = cloneEntry(entry)
		}
	}

	return cloneEntries(entries), err
}

func (s *ServiceImpl) discover(ctx context.Context) ([]Entry, error) {
	raw, err := s.fetchGitHub(ctx, githubSearch)
	if err != nil {
		return nil, fmt.Errorf("github: searching repositories: %w", err)
	}
	var result githubSearchResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, fmt.Errorf("github: decoding search results: %w", err)
	}

	repos := make([]githubRepo, 0, len(result.Items))
	for _, repo := range result.Items {
		if repo.Fork || repo.Archived || repo.FullName == "" || repo.DefaultBranch == "" {
			continue
		}
		repos = append(repos, repo)
	}

	found := make([]Entry, len(repos))
	failures := make([]error, len(repos))
	sem := make(chan struct{}, discoverFanout)
	var wg sync.WaitGroup
	for i, repo := range repos {
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()
			entry, err := s.discoverRepo(ctx, repo)
			if err != nil {
				var status *githubHTTPError
				if !errors.Is(err, errInvalidManifest) && !(errors.As(err, &status) && status.code == http.StatusNotFound) {
					failures[i] = fmt.Errorf("%s: %w", repo.FullName, err)
				}
				return
			}
			if entry.Versions[0].API != jsplugin.API {
				return
			}
			found[i] = entry
		}()
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	seen := make(map[string]bool, len(found))
	entries := make([]Entry, 0, len(found))
	for _, entry := range found {
		if entry.ID == "" || seen[entry.ID] {
			continue
		}
		seen[entry.ID] = true
		entries = append(entries, entry)
	}
	if result.Incomplete || result.Total > len(result.Items) {
		return entries, fmt.Errorf("%w: GitHub returned only part of the search results", ErrDiscoveryIncomplete)
	}
	for _, err := range failures {
		if err != nil {
			return entries, fmt.Errorf("%w: %v", ErrDiscoveryIncomplete, err)
		}
	}
	return entries, nil
}

func (s *ServiceImpl) discoverRepo(ctx context.Context, repo githubRepo) (Entry, error) {
	manifestURL := githubRawBase + "/" + repo.FullName + "/" + repo.DefaultBranch + "/" + manifestName
	raw, err := s.fetchGitHub(ctx, manifestURL)
	if err != nil {
		return Entry{}, err
	}
	var manifest Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return Entry{}, fmt.Errorf("%s: %w: %v", repo.FullName, errInvalidManifest, err)
	}
	if !validID(manifest.ID) || strings.TrimSpace(manifest.Version) == "" {
		return Entry{}, fmt.Errorf("%s: %s: %w", repo.FullName, manifestName, errInvalidManifest)
	}

	// Discovery uses one release convention: the release tagged with the
	// manifest version carries the installable bundle as plugin.zip.
	bundleURL := "https://github.com/" + repo.FullName + "/releases/download/" +
		url.PathEscape(manifest.Version) + "/plugin.zip"
	repoURL := repo.HTMLURL
	if repoURL == "" {
		repoURL = "https://github.com/" + repo.FullName
	}

	return Entry{
		ID:          manifest.ID,
		Name:        manifest.Name,
		Description: manifest.Description,
		Author:      manifest.Author,
		License:     manifest.License,
		Repo:        repoURL,
		Source:      SourceGitHub,
		Origin:      repoURL,
		AuthorURL:   manifest.AuthorURL,
		FundingURL:  manifest.FundingURL,
		Stars:       repo.StargazersCount,
		UpdatedAt:   repoUpdatedAt(repo),
		Versions: []Version{{
			Version:      manifest.Version,
			API:          manifest.API,
			MinApp:       manifest.MinApp,
			URL:          bundleURL,
			Capabilities: manifest.Capabilities,
		}},
	}, nil
}

type githubHTTPError struct {
	code   int
	status string
}

func (e *githubHTTPError) Error() string { return "request failed: " + e.status }

func (s *ServiceImpl) fetchGitHub(ctx context.Context, target string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "incipit-plugin-discovery")
	for attempt := 0; ; attempt++ {
		s.mu.RLock()
		until := s.githubRetryAfter[req.URL.Host]
		s.mu.RUnlock()
		if time.Now().Before(until) {
			return nil, fmt.Errorf("GitHub rate limit: retry after %s", until.UTC().Format(time.RFC3339))
		}
		raw, retry, err := s.fetchGitHubOnce(req)
		if !retry || attempt == 1 || ctx.Err() != nil {
			return raw, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
}

func (s *ServiceImpl) fetchGitHubOnce(req *http.Request) ([]byte, bool, error) {
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if resp.StatusCode == http.StatusTooManyRequests ||
			(resp.StatusCode == http.StatusForbidden && (resp.Header.Get("X-RateLimit-Remaining") == "0" || resp.Header.Get("Retry-After") != "")) {
			now := time.Now()
			until := now.Add(time.Minute)
			if seconds, err := strconv.ParseInt(resp.Header.Get("Retry-After"), 10, 32); err == nil && seconds > 0 {
				until = now.Add(time.Duration(seconds) * time.Second)
			} else if date, err := http.ParseTime(resp.Header.Get("Retry-After")); err == nil && date.After(now) {
				until = date
			} else if reset, err := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil && time.Unix(reset, 0).After(now) {
				until = time.Unix(reset, 0)
			}
			s.mu.Lock()
			if s.githubRetryAfter == nil {
				s.githubRetryAfter = make(map[string]time.Time)
			}
			if until.After(s.githubRetryAfter[req.URL.Host]) {
				s.githubRetryAfter[req.URL.Host] = until
			}
			s.mu.Unlock()
			return nil, false, fmt.Errorf("request failed: %s; retry after %s", resp.Status, until.UTC().Format(time.RFC3339))
		}
		return nil, resp.StatusCode >= 500 || resp.StatusCode == http.StatusRequestTimeout, &githubHTTPError{code: resp.StatusCode, status: resp.Status}
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxIndexBytes+1))
	if err != nil {
		return nil, true, err
	}
	if len(raw) > maxIndexBytes {
		return nil, false, fmt.Errorf("response is larger than %d bytes", maxIndexBytes)
	}
	return raw, false, nil
}

func cloneEntries(entries []Entry) []Entry {
	out := make([]Entry, len(entries))
	for i, entry := range entries {
		out[i] = cloneEntry(entry)
	}
	return out
}

// FetchREADME returns the repository's README markdown. A repository
// without one yields an empty string, not an error.
func (s *ServiceImpl) FetchREADME(ctx context.Context, repo string) (string, error) {
	owner, name, err := parseGitHubRepo(repo)
	if err != nil {
		return "", err
	}
	target := githubRawBase + "/" + url.PathEscape(owner) + "/" + url.PathEscape(name) + "/HEAD/README.md"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "incipit-plugin-discovery")
	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("github: fetching README for %s/%s: %w", owner, name, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return "", nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("github: fetching README for %s/%s: %s", owner, name, resp.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxIndexBytes+1))
	if err != nil {
		return "", fmt.Errorf("github: reading README for %s/%s: %w", owner, name, err)
	}
	if len(raw) > maxIndexBytes {
		return "", fmt.Errorf("github: README for %s/%s is larger than %d bytes", owner, name, maxIndexBytes)
	}
	return string(raw), nil
}

// parseGitHubRepo extracts the owner and repository from a GitHub web
// URL, accepting a trailing slash or .git suffix.
func parseGitHubRepo(repo string) (string, string, error) {
	parsed, err := url.Parse(strings.TrimSpace(repo))
	if err != nil {
		return "", "", fmt.Errorf("plugins: parsing repository %q: %w", repo, err)
	}
	host := parsed.Hostname()
	if !strings.EqualFold(host, "github.com") && !strings.EqualFold(host, "www.github.com") {
		return "", "", fmt.Errorf("plugins: %q is not a GitHub repository", repo)
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) != 2 {
		return "", "", fmt.Errorf("plugins: %q is not a GitHub repository", repo)
	}
	owner, name := parts[0], strings.TrimSuffix(parts[1], ".git")
	if owner == "" || name == "" || owner == "." || owner == ".." || name == "." || name == ".." {
		return "", "", fmt.Errorf("plugins: %q is not a GitHub repository", repo)
	}
	return owner, name, nil
}
