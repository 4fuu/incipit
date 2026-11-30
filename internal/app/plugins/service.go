package plugins

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/caelyreth/incipit/internal/app/jsplugin"
	"github.com/caelyreth/incipit/internal/app/phrases"
	"github.com/caelyreth/incipit/internal/editor/policy"
)

// catalogKey identifies a fetched entry by its publisher source and
// plugin ID, so the same ID from two sources stays separately
// installable.
type catalogKey struct {
	origin string
	id     string
}

// ServiceImpl is the on-disk plugin host.
type ServiceImpl struct {
	root   string
	client *http.Client

	mu          sync.RWMutex
	cfg         Config
	installed   map[string]Installed
	enabled     map[string]bool
	verifiedIDs map[string]bool
	catalog     map[catalogKey]Entry
	data        map[string]*DataStore

	discovered       []Entry
	lastDiscover     time.Time
	githubRetryAfter map[string]time.Time
}

var _ Service = (*ServiceImpl)(nil)

// New opens the plugin store rooted at root, creating it when missing.
func New(root string) (*ServiceImpl, error) {
	if root == "" {
		return nil, errors.New("plugins: empty store root")
	}
	root = filepath.Clean(root)
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, fmt.Errorf("plugins: creating store: %w", err)
	}
	cfg, err := readConfig(filepath.Join(root, configName))
	if err != nil {
		return nil, err
	}
	if len(cfg.Sources) == 0 {
		cfg.Sources = []string{DefaultRegistryURL}
	}
	state, err := readState(filepath.Join(root, stateName))
	if err != nil {
		return nil, err
	}
	s := &ServiceImpl{
		root:        root,
		client:      newHTTPClient(),
		cfg:         cfg,
		installed:   make(map[string]Installed),
		enabled:     state.Enabled,
		verifiedIDs: state.Verified,
		catalog:     make(map[catalogKey]Entry),
		data:        make(map[string]*DataStore),
	}
	if err := s.scan(state.Granted, state.Origins); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *ServiceImpl) Config() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneConfig(s.cfg)
}

func (s *ServiceImpl) SetConfig(cfg Config) error {
	cfg = cloneConfig(cfg)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := writeJSON(filepath.Join(s.root, configName), cfg); err != nil {
		return fmt.Errorf("plugins: writing config: %w", err)
	}
	s.cfg = cfg
	return nil
}

func (s *ServiceImpl) List() []Installed {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := make([]string, 0, len(s.installed))
	for id := range s.installed {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	list := make([]Installed, 0, len(ids))
	for _, id := range ids {
		installed := s.installed[id]
		installed.Enabled = s.enabled[id]
		installed.Verified = s.verifiedIDs[id]
		installed.Granted = cloneCapabilities(installed.Granted)
		list = append(list, installed)
	}
	return list
}

func (s *ServiceImpl) PreviewDir(path string) (Manifest, error) {
	path = filepath.Clean(path)
	info, err := os.Stat(path)
	if err != nil {
		return Manifest{}, fmt.Errorf("plugins: reading %s: %w", path, err)
	}
	if !info.IsDir() {
		return Manifest{}, fmt.Errorf("plugins: reading %s: not a directory", path)
	}
	return readManifest(path)
}

func (s *ServiceImpl) LoadDir(path string) (Installed, error) {
	path = filepath.Clean(path)
	info, err := os.Stat(path)
	if err != nil {
		return Installed{}, fmt.Errorf("plugins: loading %s: %w", path, err)
	}
	if !info.IsDir() {
		return Installed{}, fmt.Errorf("plugins: loading %s: not a directory", path)
	}
	tmp, err := os.MkdirTemp(s.root, ".load-")
	if err != nil {
		return Installed{}, fmt.Errorf("plugins: loading %s: %w", path, err)
	}
	defer os.RemoveAll(tmp)
	staged := filepath.Join(tmp, "plugin")
	if err := copyTree(path, staged); err != nil {
		return Installed{}, fmt.Errorf("plugins: loading %s: %w", path, err)
	}
	manifest, err := readManifest(staged)
	if err != nil {
		return Installed{}, fmt.Errorf("plugins: loading %s: %w", path, err)
	}
	target := s.pluginDir(manifest.ID)
	if err := s.replaceDir(target, staged, filepath.Join(tmp, "old")); err != nil {
		return Installed{}, fmt.Errorf("plugins: loading %s: %w", path, err)
	}

	s.mu.Lock()
	s.installed[manifest.ID] = Installed{
		Manifest: manifest,
		Dir:      target,
		Granted:  cloneCapabilities(manifest.Capabilities),
	}
	delete(s.verifiedIDs, manifest.ID)
	s.deleteCatalogIDLocked(manifest.ID)
	installed := s.installed[manifest.ID]
	installed.Enabled = s.enabled[manifest.ID]
	if err := s.saveStateLocked(); err != nil {
		s.mu.Unlock()
		return installed, err
	}
	s.mu.Unlock()
	return installed, nil
}

func (s *ServiceImpl) Remove(id string) error {
	if !validID(id) {
		return fmt.Errorf("plugins: invalid plugin id %q", id)
	}
	s.mu.Lock()
	if _, ok := s.installed[id]; !ok {
		s.mu.Unlock()
		return fmt.Errorf("plugins: plugin %s is not installed", id)
	}
	delete(s.installed, id)
	delete(s.enabled, id)
	delete(s.verifiedIDs, id)
	s.deleteCatalogIDLocked(id)
	s.mu.Unlock()
	phrases.UnregisterPlugin(pluginPrefix(id))
	if err := os.RemoveAll(s.pluginDir(id)); err != nil {
		return fmt.Errorf("plugins: removing %s: %w", id, err)
	}
	s.mu.Lock()
	delete(s.data, id)
	s.mu.Unlock()
	if err := os.Remove(filepath.Join(s.root, dataDirName, id+".json")); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("plugins: removing %s data: %w", id, err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveStateLocked()
}

func (s *ServiceImpl) SetEnabled(id string, on bool) error {
	if !validID(id) {
		return fmt.Errorf("plugins: invalid plugin id %q", id)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.installed[id]; !ok {
		return fmt.Errorf("plugins: plugin %s is not installed", id)
	}
	had := s.enabled[id]
	s.enabled[id] = on
	if err := s.saveStateLocked(); err != nil {
		if had {
			s.enabled[id] = true
		} else {
			delete(s.enabled, id)
		}
		return err
	}
	if !on {
		delete(s.enabled, id)
		phrases.UnregisterPlugin(pluginPrefix(id))
	}
	return nil
}

func (s *ServiceImpl) Policies() ([]*policy.Policy, []error) {
	s.mu.RLock()
	on := s.cfg.Enabled
	installs := make([]Installed, 0, len(s.installed))
	for _, installed := range s.installed {
		installs = append(installs, installed)
	}
	enabled := make(map[string]bool, len(s.enabled))
	for id, state := range s.enabled {
		enabled[id] = state
	}
	s.mu.RUnlock()

	sort.Slice(installs, func(i, j int) bool { return installs[i].Manifest.ID < installs[j].Manifest.ID })
	list := make([]Installed, 0, len(installs))
	for _, installed := range installs {
		if on && enabled[installed.Manifest.ID] {
			list = append(list, installed)
			continue
		}
		phrases.UnregisterPlugin(pluginPrefix(installed.Manifest.ID))
	}
	if !on {
		return nil, nil
	}

	var policies []*policy.Policy
	var errs []error
	for _, installed := range list {
		id := installed.Manifest.ID
		if installed.Manifest.LanguagePack {
			if err := registerLanguagePack(installed); err != nil {
				errs = append(errs, fmt.Errorf("plugin %s: %w", id, err))
			}
			continue
		}
		words, err := readLocales(installed.Dir, installed.Manifest)
		if err != nil {
			phrases.UnregisterPlugin(pluginPrefix(id))
			errs = append(errs, fmt.Errorf("plugin %s: %w", id, err))
			continue
		}
		phrases.RegisterPlugin(pluginPrefix(id), words, installed.Manifest.Locales)
		path, err := containedPath(installed.Dir, installed.Manifest.Entry)
		if err != nil {
			errs = append(errs, fmt.Errorf("plugin %s: %w", id, err))
			continue
		}
		source, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, fmt.Errorf("plugin %s: reading entry: %w", id, err))
			continue
		}
		built, err := definePlugin(jsplugin.Plugin{
			ID:     id,
			Name:   installed.Manifest.Name,
			Source: string(source),
		})
		if err != nil {
			errs = append(errs, fmt.Errorf("plugin %s: %w", id, err))
			continue
		}
		if built != nil {
			policies = append(policies, built)
		}
	}
	return policies, errs
}

func definePlugin(plugin jsplugin.Plugin) (built *policy.Policy, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("building policy: %v", recovered)
		}
	}()
	return jsplugin.Define(plugin)
}

func cloneConfig(cfg Config) Config {
	cfg.Sources = append([]string(nil), cfg.Sources...)
	return cfg
}
