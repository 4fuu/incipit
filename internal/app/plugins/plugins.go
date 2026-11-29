// Package plugins is the plugin host: it owns the installed plugins on
// disk, fetches and verifies registry indexes, and turns enabled
// plugins into editor policies through jsplugin. The registry is a
// signed index of entries pointing at plugin bundles; its URL and the
// public key are configuration, empty until the project settles them.
package plugins

import (
	"context"

	"github.com/caelyreth/incipit/internal/editor/policy"
)

// Capabilities are what a plugin asks to reach beyond the editor. The
// host enforces them, not just discloses them: Network is the exact host
// allowlist its service runtime's fetch may reach — a host, "*.suffix"
// for exactly one subdomain level, or "+.suffix" for any depth, https
// only — and Storage lets its services read notebook snapshots and
// propose edits. The install flow shows them to the user before
// granting; a version that widens them asks again.
type Capabilities struct {
	Network []string `json:"network,omitempty"`
	Storage bool     `json:"storage,omitempty"`
}

// Manifest is a plugin's plugin.json. Locales lists the languages the
// plugin supports, in preference order, the first its default; it is
// required, and the bundle holds a locales/<tag>.json of its keys' words
// for each. The host resolves label keys through them in the app's
// language, falling back to the plugin's default.
type Manifest struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	API         int      `json:"api"`
	Locales     []string `json:"locales"`
	MinApp      string   `json:"minApp,omitempty"`
	Description string   `json:"description,omitempty"`
	Author      string   `json:"author,omitempty"`
	License     string   `json:"license,omitempty"`
	Homepage    string   `json:"homepage,omitempty"`
	Entry       string   `json:"entry"`
	Capabilities Capabilities `json:"capabilities,omitempty"`
}

// Installed is one plugin on disk.
type Installed struct {
	Manifest Manifest
	Enabled  bool
	Dir      string
	// Verified is false for a plugin loaded from a local folder in
	// developer mode, true for one installed through a verified index.
	Verified bool
	// Granted are the capabilities the user approved at install; the
	// service runtime enforces these, not the manifest's asks.
	Granted Capabilities
}

// Entry is one plugin in a registry index.
type Entry struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	Author      string    `json:"author,omitempty"`
	License     string    `json:"license,omitempty"`
	Repo        string    `json:"repo,omitempty"`
	Categories  []string  `json:"categories,omitempty"`
	Versions    []Version `json:"versions"`
	// Source names where the entry came from: SourceRegistry for the
	// curated index, SourceGitHub for topic discovery (unreviewed).
	Source string `json:"source,omitempty"`
}

// Entry sources, from most to least reviewed.
const (
	SourceRegistry = "registry"
	SourceGitHub   = "github"
)

// DefaultRegistryURL is the curated index in the project owner's repo. It
// is the default source; a plain JSON Index, unsigned for now (the owner
// may add signature verification later).
const DefaultRegistryURL = "https://raw.githubusercontent.com/caelyreth/incipit/main/plugins/registry.json"

// GitHubTopic marks a repository as an Incipit plugin for discovery.
const GitHubTopic = "incipit-plugin"

// Version is one downloadable release of an entry.
type Version struct {
	Version string `json:"version"`
	API     int    `json:"api"`
	MinApp  string `json:"minApp,omitempty"`
	URL     string `json:"url"`
	SHA256  string `json:"sha256"`
	Size    int64  `json:"size,omitempty"`
	// Capabilities are what this release asks; the install flow shows
	// them before the user approves, and the bundle must not exceed them.
	Capabilities Capabilities `json:"capabilities,omitempty"`
	// Yanked marks a release withdrawn for cause; clients offer to
	// remove it rather than install it.
	Yanked bool `json:"yanked,omitempty"`
}

// Index is a registry's plugin list, the payload of a signed envelope.
type Index struct {
	V       int     `json:"v"`
	Entries []Entry `json:"entries"`
}

// Config is the host's persisted configuration. Sources and PublicKey
// are empty until the project chooses a registry; with no public key,
// only developer-mode local loads are allowed.
type Config struct {
	Enabled   bool     `json:"enabled"`
	Sources   []string `json:"sources,omitempty"`
	PublicKey string   `json:"publicKey,omitempty"`
}

// Service is what the settings UI and the composition root call.
type Service interface {
	Config() Config
	SetConfig(Config) error
	List() []Installed
	// LoadDir installs or reloads a plugin from a local folder
	// (developer mode). It needs no key.
	LoadDir(path string) (Installed, error)
	// PreviewDir reads a local folder's manifest without installing, so
	// the install flow can show its capabilities before asking.
	PreviewDir(path string) (Manifest, error)
	// Install downloads a version, checks its SHA256, and installs it.
	// It requires a verified index entry.
	Install(ctx context.Context, e Entry, v Version) (Installed, error)
	Remove(id string) error
	SetEnabled(id string, on bool) error
	// Browse fetches every source, verifies its signature when a key is
	// configured, and merges the entries. With no sources it returns nothing.
	Browse(ctx context.Context) ([]Entry, error)
	// Discover scans GitHub for repositories tagged with the plugin topic
	// and returns them as unreviewed entries (SourceGitHub).
	Discover(ctx context.Context) ([]Entry, error)
	// Policies builds the enabled plugins' policies for the manifest.
	// A plugin that fails to build is reported and skipped, never fatal.
	Policies() ([]*policy.Policy, []error)
	// Data returns the plugin's private key-value store, available without
	// a capability grant; it reaches only the plugin's own area.
	Data(id string) (*DataStore, error)
}
