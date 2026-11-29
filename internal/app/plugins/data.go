package plugins

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// dataDirName holds plugin-private data outside the bundle directories,
// so replacing a bundle on update keeps it and removing the plugin drops
// it. The leading dot keeps scan() from reading it as a plugin.
const dataDirName = ".data"

// dataQuota bounds one plugin's stored data, so a runaway service cannot
// fill the disk. It is checked on write against the marshaled size.
const dataQuota = 64 << 20

// DataStore is one plugin's private key-value store: JSON values under
// string keys, persisted atomically to a file of its own. It is available
// to every plugin without a capability grant — it reaches only the
// plugin's own area, never the notebook or another plugin.
type DataStore struct {
	mu     sync.Mutex
	path   string
	values map[string]any
}

func newDataStore(path string) (*DataStore, error) {
	d := &DataStore{path: path, values: map[string]any{}}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return d, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &d.values); err != nil {
		return nil, fmt.Errorf("plugins: reading data %s: %w", path, err)
	}
	if d.values == nil {
		d.values = map[string]any{}
	}
	return d, nil
}

// Get returns the value under key, or nil when absent.
func (d *DataStore) Get(key string) any {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.values[key]
}

// Keys returns the stored keys in order.
func (d *DataStore) Keys() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	keys := make([]string, 0, len(d.values))
	for k := range d.values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Set stores value under key and persists, refusing a write that would
// push the store past its quota.
func (d *DataStore) Set(key string, value any) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	prev, had := d.values[key]
	d.values[key] = value
	data, err := json.Marshal(d.values)
	if err != nil {
		d.restore(key, prev, had)
		return fmt.Errorf("plugins: data value for %q is not storable: %w", key, err)
	}
	if len(data) > dataQuota {
		d.restore(key, prev, had)
		return fmt.Errorf("plugins: data exceeds the %d byte quota", dataQuota)
	}
	if err := d.write(data); err != nil {
		d.restore(key, prev, had)
		return err
	}
	return nil
}

// Delete removes key and persists.
func (d *DataStore) Delete(key string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	prev, had := d.values[key]
	if !had {
		return nil
	}
	delete(d.values, key)
	data, err := json.Marshal(d.values)
	if err != nil {
		d.restore(key, prev, had)
		return err
	}
	if err := d.write(data); err != nil {
		d.restore(key, prev, had)
		return err
	}
	return nil
}

func (d *DataStore) restore(key string, prev any, had bool) {
	if had {
		d.values[key] = prev
	} else {
		delete(d.values, key)
	}
}

func (d *DataStore) write(data []byte) error {
	if err := os.MkdirAll(filepath.Dir(d.path), 0o755); err != nil {
		return err
	}
	return writeJSON(d.path, json.RawMessage(data))
}

// Data returns the plugin's private store, loading it on first use.
func (s *ServiceImpl) Data(id string) (*DataStore, error) {
	if !validID(id) {
		return nil, fmt.Errorf("plugins: invalid plugin id %q", id)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if d, ok := s.data[id]; ok {
		return d, nil
	}
	d, err := newDataStore(filepath.Join(s.root, dataDirName, id+".json"))
	if err != nil {
		return nil, err
	}
	s.data[id] = d
	return d, nil
}