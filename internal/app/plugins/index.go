package plugins

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/caelyreth/incipit/internal/app/jsplugin"
)

const (
	httpTimeout   = 30 * time.Second
	maxIndexBytes = 8 << 20
)

// Bundle and extraction budgets bound what one install writes to disk,
// so a hostile download or a zip bomb cannot fill it. Variables so tests
// can shrink them.
var (
	maxBundleBytes  int64 = 64 << 20
	maxExtractBytes int64 = 256 << 20
)

func newHTTPClient() *http.Client {
	return &http.Client{Timeout: httpTimeout}
}

func (s *ServiceImpl) Browse(ctx context.Context) ([]Entry, error) {
	cfg := s.Config()
	if len(cfg.Sources) == 0 {
		return nil, nil
	}

	merged := make(map[catalogKey]*Entry)
	var errs []error
	for _, source := range cfg.Sources {
		raw, err := fetchIndex(ctx, s.client, source)
		if err != nil {
			errs = append(errs, fmt.Errorf("source %s: %w", source, err))
			continue
		}
		var index Index
		if err := json.Unmarshal(raw, &index); err != nil {
			errs = append(errs, fmt.Errorf("source %s: decoding index: %w", source, err))
			continue
		}
		for _, entry := range index.Entries {
			if !validID(entry.ID) {
				continue
			}
			entry.Source = SourceRegistry
			entry.Origin = source
			key := catalogKey{origin: source, id: entry.ID}
			if existing, ok := merged[key]; ok {
				mergeEntry(existing, entry)
			} else {
				copied := cloneEntry(entry)
				merged[key] = &copied
			}
		}
	}

	s.mu.Lock()
	catalog := make(map[catalogKey]Entry, len(merged))
	for key, entry := range s.catalog {
		if entry.Source == SourceGitHub {
			catalog[key] = cloneEntry(entry)
		}
	}
	for key, entry := range merged {
		catalog[key] = cloneEntry(*entry)
	}
	s.catalog = catalog
	s.mu.Unlock()

	entries := make([]Entry, 0, len(merged))
	for _, entry := range merged {
		entries = append(entries, cloneEntry(*entry))
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].ID != entries[j].ID {
			return entries[i].ID < entries[j].ID
		}
		return entries[i].Origin < entries[j].Origin
	})
	if len(errs) > 0 {
		return entries, errors.Join(errs...)
	}
	return entries, nil
}

func (s *ServiceImpl) CheckUpdate(ctx context.Context, entry Entry) (Entry, error) {
	var refreshed Entry
	if entry.Source != SourceGitHub && slices.Contains(s.Config().Sources, entry.Origin) {
		raw, err := fetchIndex(ctx, s.client, entry.Origin)
		if err != nil {
			return Entry{}, err
		}
		var index Index
		if err := json.Unmarshal(raw, &index); err != nil {
			return Entry{}, err
		}
		for _, candidate := range index.Entries {
			if candidate.ID != entry.ID {
				continue
			}
			if refreshed.ID == "" {
				refreshed = candidate
				refreshed.Origin, refreshed.Source = entry.Origin, SourceRegistry
			} else {
				mergeEntry(&refreshed, candidate)
			}
		}
	} else {
		owner, name, err := parseGitHubRepo(entry.Origin)
		if err != nil || entry.Source == SourceRegistry {
			return Entry{}, fmt.Errorf("plugins: update source is not configured")
		}
		refreshed, err = s.discoverRepo(ctx, githubRepo{
			FullName:      url.PathEscape(owner) + "/" + url.PathEscape(name),
			DefaultBranch: "HEAD", HTMLURL: entry.Origin,
		})
		if err != nil {
			return Entry{}, err
		}
		if refreshed.ID != entry.ID {
			return Entry{}, fmt.Errorf("plugins: source now declares plugin %s, not %s", refreshed.ID, entry.ID)
		}
		refreshed.Stars, refreshed.UpdatedAt = entry.Stars, entry.UpdatedAt
		// The default branch manifest can be bumped before its bundle is published.
		req, err := http.NewRequestWithContext(ctx, http.MethodHead, refreshed.Versions[0].URL, nil)
		if err != nil {
			return Entry{}, err
		}
		resp, err := s.client.Do(req)
		if err != nil {
			return Entry{}, err
		}
		resp.Body.Close()
		switch {
		case resp.StatusCode == http.StatusNotFound:
			return Entry{}, fmt.Errorf("plugins: GitHub release %s has no published plugin.zip", refreshed.Versions[0].Version)
		case resp.StatusCode < 200 || resp.StatusCode >= 300:
			return Entry{}, fmt.Errorf("plugins: GitHub release request failed: %s", resp.Status)
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return Entry{}, err
	}
	key := catalogKey{origin: entry.Origin, id: entry.ID}
	if refreshed.ID == "" {
		delete(s.catalog, key)
	} else {
		if s.catalog == nil {
			s.catalog = make(map[catalogKey]Entry)
		}
		s.catalog[key] = cloneEntry(refreshed)
	}
	if refreshed.Source == SourceGitHub {
		for i, cached := range s.discovered {
			if cached.Origin == entry.Origin && cached.ID == entry.ID {
				s.discovered[i] = cloneEntry(refreshed)
				break
			}
		}
	}
	return refreshed, nil
}

func (s *ServiceImpl) Install(ctx context.Context, entry Entry, version Version) (Installed, error) {
	s.mu.RLock()
	verified, ok := s.catalogEntryLocked(entry)
	s.mu.RUnlock()
	if !validID(entry.ID) {
		return Installed{}, fmt.Errorf("plugins: invalid plugin id %q", entry.ID)
	}
	if !ok {
		return Installed{}, fmt.Errorf("plugins: plugin %s is not in a fetched index", entry.ID)
	}
	release, ok := findVersion(verified.Versions, version.Version)
	if !ok {
		return Installed{}, fmt.Errorf("plugins: plugin %s has no verified version %q", entry.ID, version.Version)
	}
	if release.Yanked {
		return Installed{}, fmt.Errorf("plugins: plugin %s version %s is yanked", entry.ID, release.Version)
	}
	if release.API != jsplugin.API {
		return Installed{}, fmt.Errorf("plugins: plugin %s version %s needs API %d, host supports %d", entry.ID, release.Version, release.API, jsplugin.API)
	}

	tmp, err := os.MkdirTemp(s.root, ".install-")
	if err != nil {
		return Installed{}, fmt.Errorf("plugins: installing %s: %w", entry.ID, err)
	}
	defer os.RemoveAll(tmp)
	bundle := filepath.Join(tmp, "bundle.zip")
	if err := download(ctx, s.client, release.URL, release.SHA256, bundle); err != nil {
		return Installed{}, fmt.Errorf("plugins: installing %s: %w", entry.ID, err)
	}
	staged := filepath.Join(tmp, "plugin")
	if err := extractZip(bundle, staged); err != nil {
		return Installed{}, fmt.Errorf("plugins: installing %s: %w", entry.ID, err)
	}
	manifest, err := readManifest(staged)
	if err != nil {
		return Installed{}, fmt.Errorf("plugins: installing %s: %w", entry.ID, err)
	}
	if manifest.ID != entry.ID {
		return Installed{}, fmt.Errorf("plugins: installing %s: bundle declares plugin %s", entry.ID, manifest.ID)
	}
	if !capabilitiesWithin(manifest.Capabilities, release.Capabilities) {
		return Installed{}, fmt.Errorf("plugins: installing %s: bundle asks for capabilities the verified release does not declare", entry.ID)
	}
	target := s.pluginDir(manifest.ID)
	if err := s.replaceDir(target, staged, filepath.Join(tmp, "old")); err != nil {
		return Installed{}, fmt.Errorf("plugins: installing %s: %w", entry.ID, err)
	}

	reviewed := verified.Source != SourceGitHub
	s.mu.Lock()
	s.installed[manifest.ID] = Installed{
		Manifest: manifest,
		Dir:      target,
		Granted:  cloneCapabilities(manifest.Capabilities),
		Origin:   verified.Origin,
	}
	s.verifiedIDs[manifest.ID] = reviewed
	installed := s.installed[manifest.ID]
	installed.Enabled = s.enabled[manifest.ID]
	installed.Verified = reviewed
	if err := s.saveStateLocked(); err != nil {
		s.mu.Unlock()
		return installed, err
	}
	s.mu.Unlock()
	return installed, nil
}

// catalogEntryLocked returns the fetched entry for entry's origin and ID.
// A caller that names no origin gets the entry only when the ID is
// unambiguous across sources. The caller holds s.mu.
func (s *ServiceImpl) catalogEntryLocked(entry Entry) (Entry, bool) {
	if entry.Origin != "" {
		verified, ok := s.catalog[catalogKey{origin: entry.Origin, id: entry.ID}]
		return verified, ok
	}
	var found Entry
	matches := 0
	for key, candidate := range s.catalog {
		if key.id == entry.ID {
			found = candidate
			matches++
		}
	}
	return found, matches == 1
}

// deleteCatalogIDLocked drops every fetched entry for a plugin ID. The
// caller holds s.mu.
func (s *ServiceImpl) deleteCatalogIDLocked(id string) {
	for key := range s.catalog {
		if key.id == id {
			delete(s.catalog, key)
		}
	}
}

func fetchIndex(ctx context.Context, client *http.Client, source string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("index request failed: %s", resp.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxIndexBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxIndexBytes {
		return nil, fmt.Errorf("index is larger than %d bytes", maxIndexBytes)
	}
	return raw, nil
}

func download(ctx context.Context, client *http.Client, source, checksum, target string) error {
	var want []byte
	if strings.TrimSpace(checksum) != "" {
		var err error
		want, err = hex.DecodeString(strings.TrimSpace(checksum))
		if err != nil || len(want) != sha256.Size {
			return fmt.Errorf("invalid sha256 %q", checksum)
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("bundle request failed: %s", resp.Status)
	}
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	hash := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(out, hash), io.LimitReader(resp.Body, maxBundleBytes+1))
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if n > maxBundleBytes {
		return fmt.Errorf("bundle is larger than %d bytes", maxBundleBytes)
	}
	if want != nil && !bytes.Equal(hash.Sum(nil), want) {
		return fmt.Errorf("sha256 mismatch: got %x, want %x", hash.Sum(nil), want)
	}
	return nil
}

func findVersion(versions []Version, want string) (Version, bool) {
	for _, version := range versions {
		if version.Version == want {
			return version, true
		}
	}
	return Version{}, false
}

func mergeEntry(dst *Entry, src Entry) {
	if dst.Name == "" {
		dst.Name = src.Name
	}
	if dst.Description == "" {
		dst.Description = src.Description
	}
	if dst.Author == "" {
		dst.Author = src.Author
	}
	if dst.License == "" {
		dst.License = src.License
	}
	if dst.Repo == "" {
		dst.Repo = src.Repo
	}
	for _, version := range src.Versions {
		if _, ok := findVersion(dst.Versions, version.Version); !ok {
			dst.Versions = append(dst.Versions, version)
		}
	}
}

func cloneEntry(entry Entry) Entry {
	entry.Versions = append([]Version(nil), entry.Versions...)
	return entry
}
