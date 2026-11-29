package plugins

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/caelyreth/incipit/internal/app/jsplugin"
	"github.com/caelyreth/incipit/internal/app/phrases"
	"github.com/egoist/mygo/i18n"
)

type testKey struct {
	private ed25519.PrivateKey
	public  string
}

func newTestKey(t *testing.T) testKey {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return testKey{private: private, public: base64.StdEncoding.EncodeToString(public)}
}

func testManifest(id string) Manifest {
	return Manifest{
		ID:      id,
		Name:    "Plugin " + id,
		Version: "1.0.0",
		API:     jsplugin.API,
		Locales: []string{"en"},
		Entry:   "index.js",
	}
}

// testLocaleFiles gives every declared locale a title key, unless the
// test writes its own words for that file.
func testLocaleFiles(manifest Manifest) map[string]string {
	files := make(map[string]string, len(manifest.Locales))
	for _, tag := range manifest.Locales {
		files["locales/"+tag+".json"] = fmt.Sprintf(`{"%s.title":%q}`, pluginPrefix(manifest.ID)+".", "Plugin "+manifest.ID)
	}
	return files
}

func testBundle(t *testing.T, manifest Manifest, files map[string]string) []byte {
	t.Helper()
	manifestJSON, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	archive := zip.NewWriter(&buf)
	write := func(name, body string) {
		t.Helper()
		file, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	write(manifestName, string(manifestJSON))
	all := testLocaleFiles(manifest)
	for name, body := range files {
		all[name] = body
	}
	for name, body := range all {
		write(name, body)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func writePluginDir(t *testing.T, manifest Manifest, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	manifestJSON, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, manifestName), manifestJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	all := testLocaleFiles(manifest)
	for name, body := range files {
		all[name] = body
	}
	for name, body := range all {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// signedServer serves whatever index points at when asked, signed by signer.
func signedServer(t *testing.T, signer ed25519.PrivateKey, index *Index, bundle []byte) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/index.json", func(w http.ResponseWriter, r *http.Request) {
		payload, err := json.Marshal(*index)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		sig := ed25519.Sign(signer, payload)
		envelope := map[string]any{
			"v":       1,
			"payload": payload,
			"signatures": []map[string]string{{
				"kid": "test",
				"sig": base64.StdEncoding.EncodeToString(sig),
			}},
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(envelope); err != nil {
			t.Error(err)
		}
	})
	mux.HandleFunc("/plugin.zip", func(w http.ResponseWriter, r *http.Request) {
		if bundle == nil {
			http.NotFound(w, r)
			return
		}
		w.Write(bundle)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func newTestService(t *testing.T, cfg Config) (*ServiceImpl, string) {
	t.Helper()
	root := t.TempDir()
	service, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.SetConfig(cfg); err != nil {
		t.Fatal(err)
	}
	return service, root
}

func findEntry(t *testing.T, entries []Entry, id string) Entry {
	t.Helper()
	for _, entry := range entries {
		if entry.ID == id {
			return entry
		}
	}
	t.Fatalf("entry %s not found in %#v", id, entries)
	return Entry{}
}

func wantError(t *testing.T, err error, contains string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected an error containing %q", contains)
	}
	if !strings.Contains(err.Error(), contains) {
		t.Fatalf("error %q does not contain %q", err, contains)
	}
}

func TestInstallFromSignedIndex(t *testing.T) {
	key := newTestKey(t)
	manifest := testManifest("demo")
	bundle := testBundle(t, manifest, map[string]string{
		"index.js":        "export default {}",
		"assets/note.txt": "an asset",
	})
	var index Index
	srv := signedServer(t, key.private, &index, bundle)
	index = Index{V: 1, Entries: []Entry{{
		ID:   "demo",
		Name: "Demo",
		Versions: []Version{{
			Version: "1.0.0",
			API:     jsplugin.API,
			URL:     srv.URL + "/plugin.zip",
			SHA256:  sha256Hex(bundle),
			Size:    int64(len(bundle)),
		}},
	}}}
	service, root := newTestService(t, Config{
		Enabled:   true,
		Sources:   []string{srv.URL + "/index.json"},
		PublicKey: key.public,
	})

	entries, err := service.Browse(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	entry := findEntry(t, entries, "demo")
	installed, err := service.Install(context.Background(), entry, entry.Versions[0])
	if err != nil {
		t.Fatal(err)
	}
	if installed.Manifest.ID != "demo" || !installed.Verified || installed.Enabled {
		t.Fatalf("installed = %#v", installed)
	}
	if installed.Dir != filepath.Join(root, "demo") {
		t.Fatalf("dir = %q, want %q", installed.Dir, filepath.Join(root, "demo"))
	}
	for name, want := range map[string]string{
		"plugin.json":     "",
		"index.js":        "export default {}",
		"assets/note.txt": "an asset",
	} {
		data, err := os.ReadFile(filepath.Join(root, "demo", filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		if want != "" && string(data) != want {
			t.Fatalf("%s = %q, want %q", name, data, want)
		}
	}

	restarted, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	list := restarted.List()
	if len(list) != 1 || list[0].Manifest.ID != "demo" || !list[0].Verified || list[0].Enabled {
		t.Fatalf("list after restart = %#v", list)
	}
	if err := restarted.SetEnabled("demo", true); err != nil {
		t.Fatal(err)
	}
	restarted, err = New(root)
	if err != nil {
		t.Fatal(err)
	}
	list = restarted.List()
	if len(list) != 1 || !list[0].Enabled {
		t.Fatalf("enabled list after restart = %#v", list)
	}
	policies, errs := restarted.Policies()
	if len(policies)+len(errs) != 1 {
		t.Fatalf("policies = %d, errors = %d, want one plugin handled", len(policies), len(errs))
	}
	cfg := restarted.Config()
	cfg.Enabled = false
	if err := restarted.SetConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if policies, errs := restarted.Policies(); len(policies) != 0 || len(errs) != 0 {
		t.Fatalf("disabled host returned %d policies and %d errors", len(policies), len(errs))
	}
}

func TestInstallRejectsChecksumMismatch(t *testing.T) {
	key := newTestKey(t)
	bundle := testBundle(t, testManifest("demo"), map[string]string{"index.js": "export default {}"})
	var index Index
	srv := signedServer(t, key.private, &index, bundle)
	index = Index{V: 1, Entries: []Entry{{
		ID:   "demo",
		Name: "Demo",
		Versions: []Version{{
			Version: "1.0.0",
			API:     jsplugin.API,
			URL:     srv.URL + "/plugin.zip",
			SHA256:  strings.Repeat("0", 64),
		}},
	}}}
	service, root := newTestService(t, Config{
		Sources:   []string{srv.URL + "/index.json"},
		PublicKey: key.public,
	})
	entries, err := service.Browse(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	entry := findEntry(t, entries, "demo")
	_, err = service.Install(context.Background(), entry, entry.Versions[0])
	wantError(t, err, "sha256")
	if _, err := os.Stat(filepath.Join(root, "demo")); !os.IsNotExist(err) {
		t.Fatalf("plugin was installed: %v", err)
	}
}

func TestInstallRejectsZipSlip(t *testing.T) {
	key := newTestKey(t)
	bundle := testBundle(t, testManifest("demo"), map[string]string{
		"index.js":          "export default {}",
		"../../escaped.txt": "escaped",
	})
	var index Index
	srv := signedServer(t, key.private, &index, bundle)
	index = Index{V: 1, Entries: []Entry{{
		ID:   "demo",
		Name: "Demo",
		Versions: []Version{{
			Version: "1.0.0",
			API:     jsplugin.API,
			URL:     srv.URL + "/plugin.zip",
			SHA256:  sha256Hex(bundle),
		}},
	}}}
	service, root := newTestService(t, Config{
		Sources:   []string{srv.URL + "/index.json"},
		PublicKey: key.public,
	})
	entries, err := service.Browse(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	entry := findEntry(t, entries, "demo")
	_, err = service.Install(context.Background(), entry, entry.Versions[0])
	wantError(t, err, "escapes")
	if _, err := os.Stat(filepath.Join(root, "escaped.txt")); !os.IsNotExist(err) {
		t.Fatalf("zip entry escaped the target: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "demo")); !os.IsNotExist(err) {
		t.Fatalf("plugin was installed: %v", err)
	}
}

func TestBrowseRejectsBadSignature(t *testing.T) {
	key := newTestKey(t)
	other := newTestKey(t)
	bundle := testBundle(t, testManifest("demo"), map[string]string{"index.js": "export default {}"})
	var index Index
	srv := signedServer(t, other.private, &index, bundle)
	index = Index{V: 1, Entries: []Entry{{
		ID:   "demo",
		Name: "Demo",
		Versions: []Version{{
			Version: "1.0.0",
			API:     jsplugin.API,
			URL:     srv.URL + "/plugin.zip",
			SHA256:  sha256Hex(bundle),
		}},
	}}}
	service, _ := newTestService(t, Config{
		Sources:   []string{srv.URL + "/index.json"},
		PublicKey: key.public,
	})
	entries, err := service.Browse(context.Background())
	wantError(t, err, "signature")
	if len(entries) != 0 {
		t.Fatalf("browse returned entries from an unverified index: %#v", entries)
	}
	_, err = service.Install(context.Background(), index.Entries[0], index.Entries[0].Versions[0])
	wantError(t, err, "fetched index")
}

func TestNoKeyAllowsPlainRegistryAndLoadDir(t *testing.T) {
	bundle := testBundle(t, testManifest("demo"), map[string]string{"index.js": "export default {}"})
	index := Index{V: 1, Entries: []Entry{{
		ID:   "demo",
		Name: "Demo",
		Versions: []Version{{
			Version: "1.0.0",
			API:     jsplugin.API,
			URL:     "",
			SHA256:  sha256Hex(bundle),
		}},
	}}}
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	index.Entries[0].Versions[0].URL = srv.URL + "/plugin.zip"
	mux.HandleFunc("/index.json", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(index)
	})
	mux.HandleFunc("/plugin.zip", func(w http.ResponseWriter, r *http.Request) { w.Write(bundle) })

	root := t.TempDir()
	service, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.SetConfig(Config{Sources: []string{srv.URL + "/index.json"}}); err != nil {
		t.Fatal(err)
	}
	entries, err := service.Browse(context.Background())
	if err != nil || len(entries) != 1 {
		t.Fatalf("plain registry browse with no key = %#v, %v", entries, err)
	}
	if _, err := service.Install(context.Background(), entries[0], entries[0].Versions[0]); err != nil {
		t.Fatalf("install from plain registry with no key: %v", err)
	}

	source := writePluginDir(t, testManifest("local"), map[string]string{
		"index.js":        "export default {}",
		"assets/local.js": "// asset",
	})
	installed, err := service.LoadDir(source)
	if err != nil {
		t.Fatal(err)
	}
	if installed.Verified || installed.Enabled || installed.Manifest.ID != "local" {
		t.Fatalf("loaded = %#v", installed)
	}
	data, err := os.ReadFile(filepath.Join(root, "local", "assets", "local.js"))
	if err != nil || string(data) != "// asset" {
		t.Fatalf("copied asset = %q, %v", data, err)
	}
	if list := service.List(); len(list) != 2 {
		t.Fatalf("list = %#v", list)
	}
}

func TestLoadDirValidatesManifest(t *testing.T) {
	service, root := newTestService(t, Config{})
	invalidID := testManifest("Bad_ID")
	invalidAPI := testManifest("wrong-api")
	invalidAPI.API = jsplugin.API + 1
	missingEntry := testManifest("missing-entry")
	for _, tc := range []struct {
		name     string
		manifest Manifest
		files    map[string]string
	}{
		{"id", invalidID, map[string]string{"index.js": "export default {}"}},
		{"api", invalidAPI, map[string]string{"index.js": "export default {}"}},
		{"entry", missingEntry, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := writePluginDir(t, tc.manifest, tc.files)
			if _, err := service.LoadDir(source); err == nil {
				t.Fatal("loaded an invalid plugin")
			}
			if list := service.List(); len(list) != 0 {
				t.Fatalf("invalid plugin was listed: %#v", list)
			}
			if _, err := os.Stat(filepath.Join(root, tc.manifest.ID)); !os.IsNotExist(err) {
				t.Fatalf("invalid plugin was stored: %v", err)
			}
		})
	}
}

func TestEnablePersists(t *testing.T) {
	root := t.TempDir()
	service, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	source := writePluginDir(t, testManifest("local"), map[string]string{"index.js": "export default {}"})
	if _, err := service.LoadDir(source); err != nil {
		t.Fatal(err)
	}
	if err := service.SetEnabled("local", true); err != nil {
		t.Fatal(err)
	}
	restarted, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	list := restarted.List()
	if len(list) != 1 || !list[0].Enabled {
		t.Fatalf("enabled state was not preserved: %#v", list)
	}
	if err := restarted.SetEnabled("local", false); err != nil {
		t.Fatal(err)
	}
	restarted, err = New(root)
	if err != nil {
		t.Fatal(err)
	}
	list = restarted.List()
	if len(list) != 1 || list[0].Enabled {
		t.Fatalf("disabled state was not preserved: %#v", list)
	}
	if err := restarted.SetEnabled("missing", true); err == nil {
		t.Fatal("enabled an unknown plugin")
	}
	if _, err := os.Stat(filepath.Join(root, stateName)); err != nil {
		t.Fatal(err)
	}
}

func TestInstallRejectsYankedAndIncompatibleVersions(t *testing.T) {
	key := newTestKey(t)
	bundle := testBundle(t, testManifest("demo"), map[string]string{"index.js": "export default {}"})
	var index Index
	srv := signedServer(t, key.private, &index, bundle)
	index = Index{V: 1, Entries: []Entry{
		{
			ID:   "demo",
			Name: "Demo",
			Versions: []Version{{
				Version: "1.0.0",
				API:     jsplugin.API,
				URL:     srv.URL + "/plugin.zip",
				SHA256:  sha256Hex(bundle),
				Yanked:  true,
			}},
		},
		{
			ID:   "future",
			Name: "Future",
			Versions: []Version{{
				Version: "2.0.0",
				API:     jsplugin.API + 1,
				URL:     srv.URL + "/plugin.zip",
				SHA256:  sha256Hex(bundle),
			}},
		},
	}}
	service, root := newTestService(t, Config{
		Sources:   []string{srv.URL + "/index.json"},
		PublicKey: key.public,
	})
	entries, err := service.Browse(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	yanked := findEntry(t, entries, "demo")
	_, err = service.Install(context.Background(), yanked, yanked.Versions[0])
	wantError(t, err, "yanked")
	future := findEntry(t, entries, "future")
	_, err = service.Install(context.Background(), future, future.Versions[0])
	wantError(t, err, "API")
	for _, id := range []string{"demo", "future"} {
		if _, err := os.Stat(filepath.Join(root, id)); !os.IsNotExist(err) {
			t.Fatalf("%s was installed: %v", id, err)
		}
	}
}

func TestBrowseMergesSourcesAroundDeadSource(t *testing.T) {
	key := newTestKey(t)
	firstManifest := testManifest("one")
	firstBundle := testBundle(t, firstManifest, map[string]string{"index.js": "first"})
	secondManifest := testManifest("one")
	secondManifest.Version = "2.0.0"
	secondBundle := testBundle(t, secondManifest, map[string]string{"index.js": "second"})

	var firstIndex Index
	first := signedServer(t, key.private, &firstIndex, firstBundle)
	firstIndex = Index{V: 1, Entries: []Entry{{
		ID:   "one",
		Name: "One",
		Versions: []Version{{
			Version: "1.0.0",
			API:     jsplugin.API,
			URL:     first.URL + "/plugin.zip",
			SHA256:  sha256Hex(firstBundle),
		}},
	}}}

	var secondIndex Index
	second := signedServer(t, key.private, &secondIndex, secondBundle)
	secondIndex = Index{V: 1, Entries: []Entry{
		{
			ID:   "one",
			Name: "One",
			Versions: []Version{{
				Version: "2.0.0",
				API:     jsplugin.API,
				URL:     second.URL + "/plugin.zip",
				SHA256:  sha256Hex(secondBundle),
			}},
		},
		{
			ID:   "two",
			Name: "Two",
			Versions: []Version{{
				Version: "1.0.0",
				API:     jsplugin.API,
				URL:     second.URL + "/plugin.zip",
				SHA256:  sha256Hex(secondBundle),
			}},
		},
	}}

	dead := httptest.NewServer(http.NotFoundHandler())
	dead.Close()
	service, root := newTestService(t, Config{
		Sources:   []string{first.URL + "/index.json", dead.URL, second.URL + "/index.json"},
		PublicKey: key.public,
	})

	entries, err := service.Browse(context.Background())
	wantError(t, err, dead.URL)
	if len(entries) != 2 {
		t.Fatalf("entries = %#v, want one and two", entries)
	}
	one := findEntry(t, entries, "one")
	if len(one.Versions) != 2 {
		t.Fatalf("merged versions = %#v, want both", one.Versions)
	}
	findEntry(t, entries, "two")

	installed, err := service.Install(context.Background(), one, one.Versions[1])
	if err != nil {
		t.Fatal(err)
	}
	if installed.Manifest.ID != "one" || installed.Manifest.Version != "2.0.0" {
		t.Fatalf("installed = %#v", installed)
	}
	if data, err := os.ReadFile(filepath.Join(root, "one", "index.js")); err != nil || string(data) != "second" {
		t.Fatalf("installed entry = %q, %v", data, err)
	}
}

func TestInstallRejectsOversizedBundle(t *testing.T) {
	old := maxBundleBytes
	maxBundleBytes = 64
	t.Cleanup(func() { maxBundleBytes = old })

	key := newTestKey(t)
	manifest := testManifest("demo")
	bundle := testBundle(t, manifest, map[string]string{"index.js": "export default {}"})
	var index Index
	srv := signedServer(t, key.private, &index, bundle)
	index = Index{V: 1, Entries: []Entry{{ID: "demo", Versions: []Version{{
		Version: "1.0.0", API: jsplugin.API, URL: srv.URL + "/plugin.zip", SHA256: sha256Hex(bundle),
	}}}}}
	service, _ := newTestService(t, Config{Enabled: true, Sources: []string{srv.URL + "/index.json"}, PublicKey: key.public})
	entries, err := service.Browse(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	entry := findEntry(t, entries, "demo")
	_, err = service.Install(context.Background(), entry, entry.Versions[0])
	wantError(t, err, "larger than")
}

func TestInstallRejectsExtractionBomb(t *testing.T) {
	old := maxExtractBytes
	maxExtractBytes = 128
	t.Cleanup(func() { maxExtractBytes = old })

	key := newTestKey(t)
	manifest := testManifest("demo")
	bundle := testBundle(t, manifest, map[string]string{
		"index.js": "export default {}",
		"bomb.txt": strings.Repeat("a", 4096),
	})
	var index Index
	srv := signedServer(t, key.private, &index, bundle)
	index = Index{V: 1, Entries: []Entry{{ID: "demo", Versions: []Version{{
		Version: "1.0.0", API: jsplugin.API, URL: srv.URL + "/plugin.zip", SHA256: sha256Hex(bundle),
	}}}}}
	service, _ := newTestService(t, Config{Enabled: true, Sources: []string{srv.URL + "/index.json"}, PublicKey: key.public})
	entries, err := service.Browse(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	entry := findEntry(t, entries, "demo")
	_, err = service.Install(context.Background(), entry, entry.Versions[0])
	wantError(t, err, "extracts to more than")
}

func withLocale(t *testing.T, tag string) {
	t.Helper()
	i18n.SetLocaleFunc(func() string { return tag })
	t.Cleanup(func() { i18n.SetLocaleFunc(nil) })
}

func TestLoadDirValidatesLocales(t *testing.T) {
	noLocales := testManifest("demo")
	noLocales.Locales = nil
	badTag := testManifest("demo")
	badTag.Locales = []string{"english"}
	for _, tc := range []struct {
		name     string
		manifest Manifest
		files    map[string]string
		prepare  func(t *testing.T, dir string)
		want     string
	}{
		{
			name:     "no locales",
			manifest: noLocales,
			files:    map[string]string{"index.js": "export default {}"},
			want:     "at least one locale",
		},
		{
			name:     "missing file",
			manifest: testManifest("demo"),
			files:    map[string]string{"index.js": "export default {}"},
			prepare: func(t *testing.T, dir string) {
				t.Helper()
				if err := os.Remove(filepath.Join(dir, "locales", "en.json")); err != nil {
					t.Fatal(err)
				}
			},
			want: "no such file",
		},
		{
			name:     "bad tag",
			manifest: badTag,
			files:    map[string]string{"index.js": "export default {}"},
			want:     "invalid locale",
		},
		{
			name:     "not flat",
			manifest: testManifest("demo"),
			files: map[string]string{
				"index.js":        "export default {}",
				"locales/en.json": `{"js.demo.title":{"nested":"no"}}`,
			},
			want: "not a string",
		},
		{
			name:     "foreign key",
			manifest: testManifest("demo"),
			files: map[string]string{
				"index.js":        "export default {}",
				"locales/en.json": `{"js.other.title":"Other"}`,
			},
			want: "not under",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, root := newTestService(t, Config{})
			source := writePluginDir(t, tc.manifest, tc.files)
			if tc.prepare != nil {
				tc.prepare(t, source)
			}
			_, err := service.LoadDir(source)
			wantError(t, err, tc.want)
			if list := service.List(); len(list) != 0 {
				t.Fatalf("invalid plugin was listed: %#v", list)
			}
			if _, err := os.Stat(filepath.Join(root, tc.manifest.ID)); !os.IsNotExist(err) {
				t.Fatalf("invalid plugin was stored: %v", err)
			}
		})
	}
}

func TestPoliciesRegisterPluginLocales(t *testing.T) {
	withLocale(t, "en")
	t.Cleanup(func() { phrases.UnregisterPlugin("js.say") })
	service, _ := newTestService(t, Config{Enabled: true})
	manifest := testManifest("say")
	manifest.Locales = []string{"en", "zh-Hans"}
	source := writePluginDir(t, manifest, map[string]string{
		"index.js":             "export default {}",
		"locales/en.json":      `{"js.say.title":"Say it","js.say.commands.say":"Say"}`,
		"locales/zh-Hans.json": `{"js.say.title":"说出来","js.say.commands.say":"说"}`,
	})
	if _, err := service.LoadDir(source); err != nil {
		t.Fatal(err)
	}
	if err := service.SetEnabled("say", true); err != nil {
		t.Fatal(err)
	}
	service.Policies()
	if got := phrases.Text("js.say.title"); got != "Say it" {
		t.Fatalf("js.say.title = %q, want %q", got, "Say it")
	}
	if got := phrases.Text("js.say.commands.say"); got != "Say" {
		t.Fatalf("js.say.commands.say = %q, want %q", got, "Say")
	}

	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
	if got := phrases.Text("js.say.title"); got != "说出来" {
		t.Fatalf("js.say.title in zh-Hans = %q, want %q", got, "说出来")
	}
}

func TestPluginLocalesFallBackToTheDefault(t *testing.T) {
	withLocale(t, "en")
	t.Cleanup(func() { phrases.UnregisterPlugin("js.say") })
	service, _ := newTestService(t, Config{Enabled: true})
	manifest := testManifest("say")
	manifest.Locales = []string{"zh-Hans"}
	source := writePluginDir(t, manifest, map[string]string{
		"index.js":             "export default {}",
		"locales/zh-Hans.json": `{"js.say.title":"说出来"}`,
	})
	if _, err := service.LoadDir(source); err != nil {
		t.Fatal(err)
	}
	if err := service.SetEnabled("say", true); err != nil {
		t.Fatal(err)
	}
	service.Policies()
	if got := phrases.Text("js.say.title"); got != "说出来" {
		t.Fatalf("js.say.title = %q, want the plugin's default %q", got, "说出来")
	}
}

func TestPluginWordsFollowDisableRemoveAndTheHostSwitch(t *testing.T) {
	withLocale(t, "en")
	t.Cleanup(func() { phrases.UnregisterPlugin("js.say") })
	service, _ := newTestService(t, Config{Enabled: true})
	source := writePluginDir(t, testManifest("say"), map[string]string{
		"index.js":        "export default {}",
		"locales/en.json": `{"js.say.title":"Say it"}`,
	})
	if _, err := service.LoadDir(source); err != nil {
		t.Fatal(err)
	}
	if err := service.SetEnabled("say", true); err != nil {
		t.Fatal(err)
	}
	service.Policies()
	if got := phrases.Text("js.say.title"); got != "Say it" {
		t.Fatalf("enabled plugin title = %q, want %q", got, "Say it")
	}

	if err := service.SetEnabled("say", false); err != nil {
		t.Fatal(err)
	}
	if got := phrases.Text("js.say.title"); got != "js.say.title" {
		t.Fatalf("disabled plugin title = %q, want the key", got)
	}

	if err := service.SetEnabled("say", true); err != nil {
		t.Fatal(err)
	}
	service.Policies()
	if got := phrases.Text("js.say.title"); got != "Say it" {
		t.Fatalf("re-enabled plugin title = %q, want %q", got, "Say it")
	}

	if err := service.SetConfig(Config{Enabled: false}); err != nil {
		t.Fatal(err)
	}
	policies, errs := service.Policies()
	if len(policies) != 0 || len(errs) != 0 {
		t.Fatalf("disabled host returned %d policies and %d errors", len(policies), len(errs))
	}
	if got := phrases.Text("js.say.title"); got != "js.say.title" {
		t.Fatalf("host-disabled plugin title = %q, want the key", got)
	}

	if err := service.SetConfig(Config{Enabled: true}); err != nil {
		t.Fatal(err)
	}
	service.Policies()
	if got := phrases.Text("js.say.title"); got != "Say it" {
		t.Fatalf("restored plugin title = %q, want %q", got, "Say it")
	}

	if err := service.Remove("say"); err != nil {
		t.Fatal(err)
	}
	if got := phrases.Text("js.say.title"); got != "js.say.title" {
		t.Fatalf("removed plugin title = %q, want the key", got)
	}
}
