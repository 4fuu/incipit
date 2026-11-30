package plugins

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/app/jsplugin"
)

// rewriteTransport sends GitHub hosts to a local test server so discovery
// exercises its real URLs without reaching the network.
type rewriteTransport struct {
	target *url.URL
}

func (t rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Scheme = t.target.Scheme
	clone.URL.Host = t.target.Host
	clone.Host = ""
	return http.DefaultTransport.RoundTrip(clone)
}

func githubTestClient(t *testing.T, srv *httptest.Server) *http.Client {
	t.Helper()
	target, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Timeout: 5 * time.Second, Transport: rewriteTransport{target: target}}
}

func TestDiscoverFindsTopicPluginsAndInstalls(t *testing.T) {
	manifest := Manifest{
		ID:          "demo",
		Name:        "Demo Plugin",
		Version:     "1.0.0",
		API:         jsplugin.API,
		Locales:     []string{"en"},
		Description: "A discovered plugin",
		Author:      "Ada",
		License:     "MIT",
		AuthorURL:   "https://ada.example",
		FundingURL:  "https://fund.example/ada",
		Entry:       "index.js",
		Capabilities: Capabilities{
			Network: []string{"api.example.com"},
		},
	}
	bundle := testBundle(t, manifest, map[string]string{"index.js": "export default {}"})

	var searches, demoManifests, brokenManifests, forks atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/search/repositories", func(w http.ResponseWriter, r *http.Request) {
		searches.Add(1)
		query := r.URL.Query()
		if got := query.Get("q"); got != "topic:incipit-plugin fork:false archived:false" {
			t.Errorf("search q = %q", got)
		}
		if query.Get("sort") != "stars" || query.Get("order") != "desc" || query.Get("per_page") != "30" {
			t.Errorf("search parameters = %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"items": []map[string]any{
				{
					"full_name":        "acme/forked",
					"html_url":         "https://github.com/acme/forked",
					"default_branch":   "main",
					"stargazers_count": 100,
					"fork":             true,
				},
				{
					"full_name":        "acme/demo",
					"html_url":         "https://github.com/acme/demo",
					"default_branch":   "main",
					"stargazers_count": 42,
					"pushed_at":        "2026-05-04T03:02:01Z",
					"updated_at":       "2026-05-05T10:00:00Z",
					"fork":             false,
				},
				{
					"full_name":        "acme/broken",
					"html_url":         "https://github.com/acme/broken",
					"default_branch":   "main",
					"stargazers_count": 7,
					"fork":             false,
				},
			},
		})
	})
	mux.HandleFunc("/acme/demo/main/plugin.json", func(w http.ResponseWriter, r *http.Request) {
		demoManifests.Add(1)
		json.NewEncoder(w).Encode(manifest)
	})
	mux.HandleFunc("/acme/broken/main/plugin.json", func(w http.ResponseWriter, r *http.Request) {
		brokenManifests.Add(1)
		w.Write([]byte("{not json"))
	})
	mux.HandleFunc("/acme/forked/main/plugin.json", func(w http.ResponseWriter, r *http.Request) {
		forks.Add(1)
		http.NotFound(w, r)
	})
	mux.HandleFunc("/index.json", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(Index{V: 1, Entries: []Entry{{
			ID:   "curated",
			Name: "Curated",
			Versions: []Version{{
				Version: "0.9.0",
				API:     jsplugin.API,
				URL:     "https://github.com/acme/curated/releases/download/0.9.0/plugin.zip",
			}},
		}}})
	})
	mux.HandleFunc("/acme/demo/releases/download/1.0.0/plugin.zip", func(w http.ResponseWriter, r *http.Request) {
		w.Write(bundle)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	service, _ := newTestService(t, Config{Sources: []string{"https://raw.githubusercontent.com/index.json"}})
	service.client = githubTestClient(t, srv)

	entries, err := service.Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("discovered %#v", entries)
	}
	entry := entries[0]
	if entry.ID != "demo" || entry.Name != "Demo Plugin" || entry.Author != "Ada" ||
		entry.Description != "A discovered plugin" || entry.License != "MIT" {
		t.Fatalf("entry = %#v", entry)
	}
	if entry.Repo != "https://github.com/acme/demo" || entry.Source != SourceGitHub ||
		entry.Origin != "https://github.com/acme/demo" {
		t.Fatalf("entry source = %#v", entry)
	}
	if entry.Stars != 42 || entry.UpdatedAt != "2026-05-04T03:02:01Z" {
		t.Fatalf("entry stats = stars %d, updated %q", entry.Stars, entry.UpdatedAt)
	}
	if entry.AuthorURL != "https://ada.example" || entry.FundingURL != "https://fund.example/ada" {
		t.Fatalf("entry links = %q, %q", entry.AuthorURL, entry.FundingURL)
	}
	if len(entry.Versions) != 1 {
		t.Fatalf("versions = %#v", entry.Versions)
	}
	version := entry.Versions[0]
	if version.Version != "1.0.0" || version.API != jsplugin.API ||
		version.URL != "https://github.com/acme/demo/releases/download/1.0.0/plugin.zip" {
		t.Fatalf("version = %#v", version)
	}
	if len(version.Capabilities.Network) != 1 || version.Capabilities.Network[0] != "api.example.com" {
		t.Fatalf("capabilities = %#v", version.Capabilities)
	}
	if searches.Load() != 1 || demoManifests.Load() != 1 || brokenManifests.Load() != 1 {
		t.Fatalf("requests = search %d, demo %d, broken %d", searches.Load(), demoManifests.Load(), brokenManifests.Load())
	}
	if forks.Load() != 0 {
		t.Fatalf("fork manifest fetched %d times", forks.Load())
	}

	cached, err := service.Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(cached) != 1 || cached[0].ID != "demo" {
		t.Fatalf("cached entries = %#v", cached)
	}
	if searches.Load() != 1 || demoManifests.Load() != 1 {
		t.Fatalf("cache miss: search %d, demo %d", searches.Load(), demoManifests.Load())
	}

	service.mu.Lock()
	service.lastDiscover = time.Now().Add(-discoverTTL - time.Second)
	service.mu.Unlock()
	if _, err := service.Discover(context.Background()); err != nil {
		t.Fatal(err)
	}
	if searches.Load() != 2 {
		t.Fatalf("expired cache did not refresh: search %d", searches.Load())
	}

	browsed, err := service.Browse(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(browsed) != 1 || browsed[0].ID != "curated" {
		t.Fatalf("browsed entries = %#v", browsed)
	}

	installed, err := service.Install(context.Background(), entry, version)
	if err != nil {
		t.Fatal(err)
	}
	if installed.Verified {
		t.Fatalf("discovered install marked verified: %#v", installed)
	}
	if installed.Manifest.ID != "demo" || installed.Enabled {
		t.Fatalf("installed = %#v", installed)
	}
	if installed.Origin != "https://github.com/acme/demo" {
		t.Fatalf("installed origin = %q, want the repository", installed.Origin)
	}
}

func TestDiscoverReportsSearchFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		http.Error(w, "API rate limit exceeded", http.StatusForbidden)
	}))
	t.Cleanup(srv.Close)

	service, _ := newTestService(t, Config{})
	service.client = githubTestClient(t, srv)

	if _, err := service.Discover(context.Background()); err == nil {
		t.Fatal("expected a rate limit error")
	} else {
		wantError(t, err, "403")
	}
}

func TestFetchREADME(t *testing.T) {
	const readme = "# Demo\n\nA plugin for tests.\n"
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/acme/demo/HEAD/README.md":
			w.Write([]byte(readme))
		case "/acme/missing/HEAD/README.md":
			http.NotFound(w, r)
		case "/acme/broken/HEAD/README.md":
			http.Error(w, "boom", http.StatusInternalServerError)
		default:
			http.Error(w, "unexpected path "+r.URL.Path, http.StatusTeapot)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	service, _ := newTestService(t, Config{})
	service.client = githubTestClient(t, srv)

	for _, repo := range []string{
		"https://github.com/acme/demo",
		"https://github.com/acme/demo/",
		"https://github.com/acme/demo.git",
		"https://github.com/acme/demo.git/",
	} {
		got, err := service.FetchREADME(context.Background(), repo)
		if err != nil {
			t.Fatalf("FetchREADME(%q): %v", repo, err)
		}
		if got != readme {
			t.Fatalf("FetchREADME(%q) = %q, want %q", repo, got, readme)
		}
	}

	if got, err := service.FetchREADME(context.Background(), "https://github.com/acme/missing"); err != nil || got != "" {
		t.Fatalf("missing README = %q, %v; want empty and no error", got, err)
	}

	if _, err := service.FetchREADME(context.Background(), "https://github.com/acme/broken"); err == nil {
		t.Fatal("expected an error for a failed README request")
	} else {
		wantError(t, err, "500")
	}

	for _, repo := range []string{
		"https://gitlab.com/acme/demo",
		"https://github.com/acme/demo/tree/main",
		"",
	} {
		if _, err := service.FetchREADME(context.Background(), repo); err == nil {
			t.Fatalf("FetchREADME(%q) succeeded, want an error", repo)
		}
	}
}

func TestFetchReadmeImageDoesNotReachLocalServices(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	for _, host := range []string{srv.URL, "http://localhost:" + srv.URL[strings.LastIndex(srv.URL, ":")+1:]} {
		if _, err := FetchReadmeImage(t.Context(), host+"/badge.svg"); err == nil {
			t.Fatalf("fetched an image from the local service at %s", host)
		}
	}
	if n := requests.Load(); n != 0 {
		t.Fatalf("local service received %d requests", n)
	}
}
