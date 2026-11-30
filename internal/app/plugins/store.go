package plugins

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/caelyreth/incipit/internal/app/jsplugin"
)

const (
	manifestName = "plugin.json"
	configName   = "config.json"
	stateName    = "state.json"
)

var pluginIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

type storedState struct {
	Enabled  map[string]bool         `json:"enabled,omitempty"`
	Verified map[string]bool         `json:"verified,omitempty"`
	Granted  map[string]Capabilities `json:"granted,omitempty"`
	Origins  map[string]string       `json:"origins,omitempty"`
}

func validID(id string) bool {
	return pluginIDPattern.MatchString(id)
}

func (s *ServiceImpl) pluginDir(id string) string {
	return filepath.Join(s.root, id)
}

func readConfig(path string) (Config, error) {
	var cfg Config
	if err := readJSON(path, &cfg); err != nil {
		return Config{}, fmt.Errorf("plugins: reading config: %w", err)
	}
	return cfg, nil
}

func readState(path string) (storedState, error) {
	var state storedState
	if err := readJSON(path, &state); err != nil {
		return storedState{}, fmt.Errorf("plugins: reading state: %w", err)
	}
	if state.Enabled == nil {
		state.Enabled = make(map[string]bool)
	}
	if state.Verified == nil {
		state.Verified = make(map[string]bool)
	}
	if state.Granted == nil {
		state.Granted = make(map[string]Capabilities)
	}
	if state.Origins == nil {
		state.Origins = make(map[string]string)
	}
	return state, nil
}

func readJSON(path string, dst any) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func writeJSON(path string, src any) error {
	data, err := json.MarshalIndent(src, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func (s *ServiceImpl) saveStateLocked() error {
	enabled := make(map[string]bool, len(s.enabled))
	for id, on := range s.enabled {
		if on {
			enabled[id] = true
		}
	}
	verified := make(map[string]bool, len(s.verifiedIDs))
	for id, ok := range s.verifiedIDs {
		if ok {
			verified[id] = true
		}
	}
	granted := make(map[string]Capabilities, len(s.installed))
	origins := make(map[string]string, len(s.installed))
	for id, installed := range s.installed {
		granted[id] = cloneCapabilities(installed.Granted)
		if installed.Origin != "" {
			origins[id] = installed.Origin
		}
	}
	if err := writeJSON(filepath.Join(s.root, stateName), storedState{Enabled: enabled, Verified: verified, Granted: granted, Origins: origins}); err != nil {
		return fmt.Errorf("plugins: writing state: %w", err)
	}
	return nil
}

func (s *ServiceImpl) scan(granted map[string]Capabilities, origins map[string]string) error {
	entries, err := os.ReadDir(s.root)
	if err != nil {
		return fmt.Errorf("plugins: reading store: %w", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() || !validID(entry.Name()) {
			continue
		}
		dir := filepath.Join(s.root, entry.Name())
		manifest, err := readManifest(dir)
		if err != nil || manifest.ID != entry.Name() {
			continue
		}
		s.installed[manifest.ID] = Installed{
			Manifest: manifest,
			Dir:      dir,
			Granted:  cloneCapabilities(granted[manifest.ID]),
			Origin:   origins[manifest.ID],
		}
	}
	return nil
}

func readManifest(dir string) (Manifest, error) {
	data, err := os.ReadFile(filepath.Join(dir, manifestName))
	if err != nil {
		return Manifest{}, err
	}
	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return Manifest{}, fmt.Errorf("%s: %w", manifestName, err)
	}
	if err := validateManifest(dir, manifest); err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}

func validateManifest(dir string, manifest Manifest) error {
	if !validID(manifest.ID) {
		return fmt.Errorf("%s: invalid plugin id %q", manifestName, manifest.ID)
	}
	if manifest.API != jsplugin.API {
		return fmt.Errorf("%s: plugin API %d, host supports %d", manifestName, manifest.API, jsplugin.API)
	}
	if !manifest.LanguagePack {
		entry, err := containedPath(dir, manifest.Entry)
		if err != nil {
			return fmt.Errorf("%s: entry: %w", manifestName, err)
		}
		info, err := os.Stat(entry)
		if err != nil {
			return fmt.Errorf("%s: entry %q: %w", manifestName, manifest.Entry, err)
		}
		if info.IsDir() {
			return fmt.Errorf("%s: entry %q is a directory", manifestName, manifest.Entry)
		}
	}
	if _, err := readLocales(dir, manifest); err != nil {
		return err
	}
	if err := validateCapabilities(manifest.Capabilities); err != nil {
		return err
	}
	return nil
}

// validateCapabilities checks the network patterns a manifest asks with:
// a lowercase host, optionally prefixed "*." for its subdomains, with no
// scheme, path, port or other wildcard.
func validateCapabilities(caps Capabilities) error {
	for _, pattern := range caps.Network {
		if !validNetworkPattern(pattern) {
			return fmt.Errorf("%s: capabilities: invalid network host %q", manifestName, pattern)
		}
	}
	return nil
}

func validNetworkPattern(pattern string) bool {
	host, _ := strings.CutPrefix(pattern, "*.")
	host, _ = strings.CutPrefix(host, "+.")
	if host == "" || strings.ContainsAny(host, "*+") || len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 {
			return false
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
				continue
			}
			return false
		}
	}
	return true
}

// capabilitiesWithin reports whether requested asks nothing beyond
// allowed.
func capabilitiesWithin(requested, allowed Capabilities) bool {
	for _, host := range requested.Network {
		if !hostCovered(host, allowed.Network) {
			return false
		}
	}
	return !requested.Storage || allowed.Storage
}

// hostCovered reports whether an allowed pattern reaches host, as the
// runtime's fetch allowlist reads it: exact, "*.suffix" over one more
// label, "+.suffix" over any depth.
func hostCovered(host string, allowed []string) bool {
	return jsplugin.HostCovered(host, allowed)
}

func cloneCapabilities(caps Capabilities) Capabilities {
	caps.Network = append([]string(nil), caps.Network...)
	return caps
}

func containedPath(dir, name string) (string, error) {
	if name == "" || strings.ContainsRune(name, 0) {
		return "", fmt.Errorf("invalid path %q", name)
	}
	name = strings.ReplaceAll(name, `\`, "/")
	cleaned := filepath.Clean(filepath.FromSlash(name))
	if cleaned == "." || cleaned == ".." || filepath.IsAbs(cleaned) || filepath.VolumeName(cleaned) != "" {
		return "", fmt.Errorf("path %q escapes its directory", name)
	}
	target := filepath.Join(dir, cleaned)
	rel, err := filepath.Rel(dir, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("path %q escapes its directory", name)
	}
	return target, nil
}

func extractZip(src, dst string) error {
	archive, err := zip.OpenReader(src)
	if err != nil {
		return fmt.Errorf("opening bundle: %w", err)
	}
	defer archive.Close()
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	var total int64
	for _, file := range archive.File {
		target, err := containedPath(dst, file.Name)
		if err != nil {
			return fmt.Errorf("bundle entry %q: %w", file.Name, err)
		}
		mode := file.Mode()
		switch {
		case mode&os.ModeSymlink != 0:
			return fmt.Errorf("bundle entry %q is a symlink", file.Name)
		case file.FileInfo().IsDir():
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		case !mode.IsRegular():
			return fmt.Errorf("bundle entry %q has unsupported type", file.Name)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		n, err := extractFile(file, target, maxExtractBytes-total)
		if err != nil {
			return err
		}
		total += n
		if total > maxExtractBytes {
			return fmt.Errorf("bundle extracts to more than %d bytes", maxExtractBytes)
		}
	}
	return nil
}

func extractFile(file *zip.File, target string, budget int64) (int64, error) {
	src, err := file.Open()
	if err != nil {
		return 0, err
	}
	defer src.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return 0, err
	}
	n, copyErr := io.Copy(out, io.LimitReader(src, budget+1))
	closeErr := out.Close()
	if copyErr != nil {
		return n, copyErr
	}
	return n, closeErr
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return os.MkdirAll(dst, 0o755)
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("loading %s: symlink %q", src, path)
		}
		target, err := containedPath(dst, rel)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("loading %s: %q is not a regular file", src, path)
		}
		return copyFile(path, target, info.Mode().Perm())
	})
}

func copyFile(src, dst string, mode fs.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func (s *ServiceImpl) replaceDir(target, staged, backup string) error {
	if _, err := os.Stat(target); err == nil {
		if err := os.Rename(target, backup); err != nil {
			return err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.Rename(staged, target); err != nil {
		if _, backupErr := os.Stat(backup); backupErr == nil {
			os.Rename(backup, target)
		}
		return err
	}
	return nil
}
