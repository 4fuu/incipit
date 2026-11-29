package plugins

import (
	"context"
	"reflect"
	"testing"

	"github.com/caelyreth/incipit/internal/app/jsplugin"
)

func TestManifestCapabilitiesValidation(t *testing.T) {
	service, _ := newTestService(t, Config{})
	for _, tc := range []struct {
		name    string
		network []string
		ok      bool
	}{
		{"none", nil, true},
		{"host", []string{"api.openai.com"}, true},
		{"subdomains", []string{"*.example.com"}, true},
		{"single label", []string{"localhost"}, true},
		{"hyphens", []string{"a-b.example.co.uk"}, true},
		{"numbers", []string{"127.0.0.1"}, true},
		{"scheme", []string{"https://api.example.com"}, false},
		{"uppercase scheme", []string{"HTTPS://api.example.com"}, false},
		{"path", []string{"api.example.com/v1"}, false},
		{"port", []string{"api.example.com:443"}, false},
		{"leading wildcard", []string{"*api.example.com"}, false},
		{"inner wildcard", []string{"api.*.com"}, false},
		{"double wildcard", []string{"*.*.example.com"}, false},
		{"bare wildcard", []string{"*"}, false},
		{"empty pattern", []string{""}, false},
		{"trailing dot", []string{"api.example.com."}, false},
		{"leading dot", []string{".example.com"}, false},
		{"empty label", []string{"api..example.com"}, false},
		{"uppercase host", []string{"API.example.com"}, false},
		{"leading hyphen", []string{"-api.example.com"}, false},
		{"trailing hyphen", []string{"api-.example.com"}, false},
		{"underscore", []string{"api_example.com"}, false},
		{"space", []string{"api example.com"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			manifest := testManifest("demo")
			manifest.Capabilities = Capabilities{Network: tc.network}
			source := writePluginDir(t, manifest, map[string]string{"index.js": "export default {}"})
			preview, err := service.PreviewDir(source)
			if !tc.ok {
				wantError(t, err, "capabilities")
				return
			}
			if err != nil {
				t.Fatalf("PreviewDir: %v", err)
			}
			if !reflect.DeepEqual(preview.Capabilities.Network, tc.network) {
				t.Fatalf("capabilities = %#v, want %#v", preview.Capabilities.Network, tc.network)
			}
		})
	}

	manifest := testManifest("demo")
	manifest.Capabilities = Capabilities{Storage: true}
	source := writePluginDir(t, manifest, map[string]string{"index.js": "export default {}"})
	preview, err := service.PreviewDir(source)
	if err != nil || !preview.Capabilities.Storage {
		t.Fatalf("storage-only capabilities = %#v, %v", preview.Capabilities, err)
	}
}

func TestInstallBoundsBundleCapabilitiesToTheRelease(t *testing.T) {
	key := newTestKey(t)
	manifest := testManifest("demo")
	manifest.Capabilities = Capabilities{Network: []string{"api.example.com", "*.example.com"}}
	bundle := testBundle(t, manifest, map[string]string{"index.js": "export default {}"})
	var index Index
	srv := signedServer(t, key.private, &index, bundle)
	entry := Entry{ID: "demo", Name: "Demo"}
	release := Version{
		Version:      "1.0.0",
		API:          jsplugin.API,
		URL:          srv.URL + "/plugin.zip",
		SHA256:       sha256Hex(bundle),
		Capabilities: Capabilities{Network: []string{"api.example.com"}},
	}
	index = Index{V: 1, Entries: []Entry{entry}}
	index.Entries[0].Versions = []Version{release}
	service, root := newTestService(t, Config{
		Sources:   []string{srv.URL + "/index.json"},
		PublicKey: key.public,
	})
	if _, err := service.Browse(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Install(context.Background(), index.Entries[0], release); err == nil {
		t.Fatal("installed a bundle asking for capabilities the release does not declare")
	}
	if list := service.List(); len(list) != 0 {
		t.Fatalf("refused install left a plugin: %#v", list)
	}

	release.Capabilities = Capabilities{
		Network: []string{"api.example.com", "*.example.com", "cdn.example.com"},
		Storage: true,
	}
	index.Entries[0].Versions[0] = release
	if _, err := service.Browse(context.Background()); err != nil {
		t.Fatal(err)
	}
	installed, err := service.Install(context.Background(), index.Entries[0], release)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(installed.Granted, manifest.Capabilities) {
		t.Fatalf("granted = %#v, want the bundle's asks %#v", installed.Granted, manifest.Capabilities)
	}

	list := service.List()
	if len(list) != 1 || !reflect.DeepEqual(list[0].Granted, manifest.Capabilities) {
		t.Fatalf("listed = %#v", list)
	}
	restarted, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	list = restarted.List()
	if len(list) != 1 || !reflect.DeepEqual(list[0].Granted, manifest.Capabilities) {
		t.Fatalf("granted did not persist: %#v", list)
	}
}

func TestInstallRefusesStorageTheReleaseDoesNotDeclare(t *testing.T) {
	key := newTestKey(t)
	manifest := testManifest("demo")
	manifest.Capabilities = Capabilities{Storage: true}
	bundle := testBundle(t, manifest, map[string]string{"index.js": "export default {}"})
	var index Index
	srv := signedServer(t, key.private, &index, bundle)
	entry := Entry{ID: "demo", Name: "Demo"}
	release := Version{
		Version:      "1.0.0",
		API:          jsplugin.API,
		URL:          srv.URL + "/plugin.zip",
		SHA256:       sha256Hex(bundle),
		Capabilities: Capabilities{Network: []string{"api.example.com"}},
	}
	index = Index{V: 1, Entries: []Entry{entry}}
	index.Entries[0].Versions = []Version{release}
	service, _ := newTestService(t, Config{
		Sources:   []string{srv.URL + "/index.json"},
		PublicKey: key.public,
	})
	if _, err := service.Browse(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Install(context.Background(), index.Entries[0], release); err == nil {
		t.Fatal("installed a bundle asking for notebook access the release does not declare")
	}
	if list := service.List(); len(list) != 0 {
		t.Fatalf("refused install left a plugin: %#v", list)
	}
}

func TestLoadDirGrantsTheManifestsCapabilities(t *testing.T) {
	root := t.TempDir()
	service, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	manifest := testManifest("local")
	manifest.Capabilities = Capabilities{Network: []string{"*.example.com"}, Storage: true}
	source := writePluginDir(t, manifest, map[string]string{"index.js": "export default {}"})
	preview, err := service.PreviewDir(source)
	if err != nil || !reflect.DeepEqual(preview.Capabilities, manifest.Capabilities) {
		t.Fatalf("preview = %#v, %v", preview.Capabilities, err)
	}
	installed, err := service.LoadDir(source)
	if err != nil {
		t.Fatal(err)
	}
	if installed.Verified || !reflect.DeepEqual(installed.Granted, manifest.Capabilities) {
		t.Fatalf("loaded = %#v", installed)
	}
	restarted, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	list := restarted.List()
	if len(list) != 1 || !reflect.DeepEqual(list[0].Granted, manifest.Capabilities) {
		t.Fatalf("granted did not persist: %#v", list)
	}
}

func TestCapabilitiesWithinWildcardCoversSubdomain(t *testing.T) {
	allowed := Capabilities{Network: []string{"*.example.com", "exact.org"}}
	for _, host := range []string{"api.example.com", "a.example.com", "exact.org"} {
		if !capabilitiesWithin(Capabilities{Network: []string{host}}, allowed) {
			t.Errorf("%q should be covered by %v", host, allowed.Network)
		}
	}
	for _, host := range []string{"example.com", "a.b.example.com", "evil.example.com.attacker.net", "other.org"} {
		if capabilitiesWithin(Capabilities{Network: []string{host}}, allowed) {
			t.Errorf("%q should NOT be covered by %v", host, allowed.Network)
		}
	}
	if capabilitiesWithin(Capabilities{Network: []string{"*.example.com"}}, Capabilities{Network: []string{"api.example.com"}}) {
		t.Error("a wildcard ask is not covered by a single-host grant")
	}
	if !capabilitiesWithin(Capabilities{Storage: true}, Capabilities{Storage: true}) {
		t.Error("storage within storage")
	}
}

func TestCapabilitiesWithinPlusCoversAnyDepth(t *testing.T) {
	allowed := Capabilities{Network: []string{"+.example.com"}}
	for _, host := range []string{"api.example.com", "a.b.example.com", "v2.api.example.com"} {
		if !capabilitiesWithin(Capabilities{Network: []string{host}}, allowed) {
			t.Errorf("%q should be covered by +.example.com", host)
		}
	}
	for _, host := range []string{"example.com", "example.com.evil.net"} {
		if capabilitiesWithin(Capabilities{Network: []string{host}}, allowed) {
			t.Errorf("%q should NOT be covered by +.example.com", host)
		}
	}
	if !validNetworkPattern("+.example.com") || validNetworkPattern("+.example.*.com") || validNetworkPattern("+.") {
		t.Error("+. pattern validation")
	}
}
