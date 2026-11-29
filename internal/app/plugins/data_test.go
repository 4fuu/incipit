package plugins

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestDataStoreRoundTripAndPersist(t *testing.T) {
	service, root := newTestService(t, Config{})
	ds, err := service.Data("demo")
	if err != nil {
		t.Fatal(err)
	}
	if err := ds.Set("cursor", map[string]any{"sheet": "a", "rev": 3}); err != nil {
		t.Fatal(err)
	}
	if err := ds.Set("token", "secret"); err != nil {
		t.Fatal(err)
	}
	if got := ds.Get("token"); got != "secret" {
		t.Fatalf("get token = %v", got)
	}
	if keys := ds.Keys(); !reflect.DeepEqual(keys, []string{"cursor", "token"}) {
		t.Fatalf("keys = %v", keys)
	}
	if ds.Get("absent") != nil {
		t.Fatal("absent key should be nil")
	}

	restarted, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	ds2, err := restarted.Data("demo")
	if err != nil {
		t.Fatal(err)
	}
	if got := ds2.Get("token"); got != "secret" {
		t.Fatalf("data did not persist: %v", got)
	}
	if err := ds2.Delete("token"); err != nil {
		t.Fatal(err)
	}
	if ds2.Get("token") != nil {
		t.Fatal("delete did not remove the key")
	}
}

func TestDataStoreQuota(t *testing.T) {
	service, _ := newTestService(t, Config{})
	ds, err := service.Data("demo")
	if err != nil {
		t.Fatal(err)
	}
	if err := ds.Set("small", "ok"); err != nil {
		t.Fatal(err)
	}
	huge := strings.Repeat("x", dataQuota+1)
	if err := ds.Set("huge", huge); err == nil || !strings.Contains(err.Error(), "quota") {
		t.Fatalf("oversized write returned %v", err)
	}
	if ds.Get("huge") != nil {
		t.Fatal("a refused write must not store the value")
	}
	if ds.Get("small") != "ok" {
		t.Fatal("a refused write must not disturb existing data")
	}
}

func TestDataRemovedWithPlugin(t *testing.T) {
	service, root := newTestService(t, Config{Enabled: true})
	manifest := testManifest("demo")
	source := writePluginDir(t, manifest, map[string]string{"index.js": "export default {}"})
	if _, err := service.LoadDir(source); err != nil {
		t.Fatal(err)
	}
	ds, err := service.Data("demo")
	if err != nil {
		t.Fatal(err)
	}
	if err := ds.Set("k", "v"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, dataDirName, "demo.json")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("data file should exist: %v", err)
	}
	if err := service.Remove("demo"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("removing the plugin must drop its data file")
	}
}