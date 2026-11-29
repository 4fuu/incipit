package settings

import (
	"context"
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/app/jsplugin"
	"github.com/caelyreth/incipit/internal/app/manifest"
	"github.com/caelyreth/incipit/internal/app/plugins"
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/locales"
	"github.com/egoist/mygo/ui"
)

type pagePluginHost struct {
	config      plugins.Config
	installed   []plugins.Installed
	entries     []plugins.Entry
	discovered  []plugins.Entry
	preview     plugins.Manifest
	previewErr  error
	browseErr   error
	discoverErr error
	// browseGate holds a fetch open, so a test can draw the page while
	// the network is still out.
	browseGate    chan struct{}
	browseStarted chan struct{}
}

func (f *pagePluginHost) Config() plugins.Config { return f.config }

func (f *pagePluginHost) SetConfig(config plugins.Config) error {
	f.config = config
	return nil
}

func (f *pagePluginHost) List() []plugins.Installed {
	return append([]plugins.Installed(nil), f.installed...)
}

func (f *pagePluginHost) PreviewDir(path string) (plugins.Manifest, error) {
	if f.previewErr != nil {
		return plugins.Manifest{}, f.previewErr
	}
	if f.preview.ID == "" {
		return plugins.Manifest{ID: "loaded", Name: "Loaded from Folder", Version: "0.1.0", API: jsplugin.API}, nil
	}
	return f.preview, nil
}

func (f *pagePluginHost) LoadDir(path string) (plugins.Installed, error) {
	manifest := f.preview
	if manifest.ID == "" {
		manifest = plugins.Manifest{ID: "loaded", Name: "Loaded from Folder", Version: "0.1.0", Author: "Dev"}
	}
	installed := plugins.Installed{
		Manifest: manifest,
		Enabled:  true,
		Dir:      path,
		Granted:  manifest.Capabilities,
	}
	f.installed = f.put(installed)
	return installed, nil
}

func (f *pagePluginHost) Install(_ context.Context, entry plugins.Entry, version plugins.Version) (plugins.Installed, error) {
	installed := plugins.Installed{
		Manifest: plugins.Manifest{ID: entry.ID, Name: entry.Name, Version: version.Version, Author: entry.Author},
		Enabled:  true,
		Verified: true,
		Granted:  version.Capabilities,
		Origin:   entry.Origin,
	}
	f.installed = f.put(installed)
	return installed, nil
}

func (f *pagePluginHost) put(installed plugins.Installed) []plugins.Installed {
	for i := range f.installed {
		if f.installed[i].Manifest.ID == installed.Manifest.ID {
			f.installed[i] = installed
			return f.installed
		}
	}
	return append(f.installed, installed)
}

func (f *pagePluginHost) Remove(id string) error {
	for i := range f.installed {
		if f.installed[i].Manifest.ID == id {
			f.installed = append(f.installed[:i], f.installed[i+1:]...)
			return nil
		}
	}
	return nil
}

func (f *pagePluginHost) SetEnabled(id string, on bool) error {
	for i := range f.installed {
		if f.installed[i].Manifest.ID == id {
			f.installed[i].Enabled = on
		}
	}
	return nil
}

func (f *pagePluginHost) Browse(ctx context.Context) ([]plugins.Entry, error) {
	if f.browseStarted != nil {
		f.browseStarted <- struct{}{}
	}
	if f.browseGate != nil {
		select {
		case <-f.browseGate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if f.browseErr != nil {
		return nil, f.browseErr
	}
	return f.entries, nil
}

func (f *pagePluginHost) FetchREADME(context.Context, string) (string, error) { return "", nil }

func (f *pagePluginHost) Discover(context.Context) ([]plugins.Entry, error) {
	if f.discoverErr != nil {
		return nil, f.discoverErr
	}
	return f.discovered, nil
}

func (f *pagePluginHost) Policies() ([]*policy.Policy, []error) { return nil, nil }

func (f *pagePluginHost) Data(id string) (*plugins.DataStore, error) {
	return nil, errors.New("page plugin host has no data store")
}

func pluginsPage(t *testing.T, host plugins.Service) (*appsettings.State, *State) {
	t.Helper()
	product := appsettings.DefaultState()
	product.Plugins = host
	state := New()
	state.Animate = false
	state.Data = product.Data()
	state.Apply = func(change appsettings.Change) {
		if _, err := product.Apply(change); err != nil {
			t.Fatal(err)
		}
		state.Data = product.Data()
	}
	return &product, state
}

// shootPlugins keeps the page's picture in INCIPIT_PLUGIN_SHOTS, when set,
// to look at.
func shootPlugins(t *testing.T, tester *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("INCIPIT_PLUGIN_SHOTS")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tester.Image()); err != nil {
		t.Fatal(err)
	}
}

func pageEntry() plugins.Entry {
	return plugins.Entry{
		ID: "focus", Name: "Focus Mode", Author: "Ada", Description: "Dims everything but the paragraph being written.",
		Versions: []plugins.Version{
			{Version: "1.5.0", API: jsplugin.API},
			{Version: "2.0.0", API: jsplugin.API, Yanked: true},
		},
	}
}

func TestPluginsPageMasterInstalledAndRemove(t *testing.T) {
	host := &pagePluginHost{
		config: plugins.Config{Enabled: true, Sources: []string{"https://plugins.example/index.json"}},
		installed: []plugins.Installed{
			{Manifest: plugins.Manifest{ID: "focus", Name: "Focus Mode", Version: "1.5.0", Author: "Ada"}, Enabled: true, Verified: true},
			{Manifest: plugins.Manifest{ID: "scratch", Name: "Scratch", Version: "0.1.0", Author: "Dev"}, Enabled: false},
		},
	}
	product, state := pluginsPage(t, host)
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 1900)
	tester.Frame()
	for _, text := range []string{
		locales.CategoryPlugins(), locales.PluginsEnable(), locales.PluginsInstalled(),
		"Focus Mode", locales.PluginsVerified(), locales.PluginsDeveloper(), "Scratch",
		locales.PluginsBrowse(), locales.PluginsRefresh(), locales.PluginsFolder(), locales.PluginsLoad(),
	} {
		if !tester.HasText(text) {
			t.Fatalf("missing %q in %#v", text, tester.Texts())
		}
	}
	shootPlugins(t, tester, "plugins-installed")

	master, ok := tester.AccessByRole(ui.RoleSwitch, locales.PluginsEnable())
	if !ok {
		t.Fatal("no plugin master switch")
	}
	tester.ClickAt(master.Bounds.X+master.Bounds.W/2, master.Bounds.Y+master.Bounds.H/2)
	tester.Advance(time.Second)
	if host.config.Enabled {
		t.Fatal("the master switch did not reach the host")
	}
	if product.Data().Plugins.Enabled {
		t.Fatal("the page still shows plugins enabled")
	}
	tester.Frame()
	shootPlugins(t, tester, "plugins-disabled")

	master, _ = tester.AccessByRole(ui.RoleSwitch, locales.PluginsEnable())
	tester.ClickAt(master.Bounds.X+master.Bounds.W/2, master.Bounds.Y+master.Bounds.H/2)
	tester.Advance(time.Second)
	if !host.config.Enabled {
		t.Fatal("the master switch did not turn plugins back on")
	}
	tester.Frame()

	toggle, ok := tester.AccessByRole(ui.RoleSwitch, locales.PluginsEnableNamed("Focus Mode"))
	if !ok {
		t.Fatal("no Focus Mode switch")
	}
	tester.ClickAt(toggle.Bounds.X+toggle.Bounds.W/2, toggle.Bounds.Y+toggle.Bounds.H/2)
	tester.Advance(time.Second)
	if host.installed[0].Enabled {
		t.Fatal("the plugin switch did not reach the host")
	}

	remove, ok := tester.AccessByRole(ui.RoleButton, locales.PluginsRemoveNamed("Focus Mode"))
	if !ok {
		t.Fatal("no Focus Mode remove action")
	}
	tester.ClickAt(remove.Bounds.X+remove.Bounds.W/2, remove.Bounds.Y+remove.Bounds.H/2)
	tester.Advance(time.Second)
	tester.Frame()
	if len(host.installed) != 1 || host.installed[0].Manifest.ID != "scratch" {
		t.Fatalf("installed after remove = %#v", host.installed)
	}
	if tester.HasText("Focus Mode") {
		t.Fatalf("the removed plugin still shows: %#v", tester.Texts())
	}
}

func TestPluginsPageBrowseInstallAndWithdrawn(t *testing.T) {
	withdrawn := plugins.Entry{
		ID: "old", Name: "Old Plugin", Author: "Ola",
		Versions: []plugins.Version{{Version: "0.9.0", API: jsplugin.API, Yanked: true}},
	}
	community := plugins.Entry{
		ID: "canvas", Name: "Canvas Bridge", Author: "Nia", Source: plugins.SourceGitHub,
		Repo:        "https://github.com/nia/canvas-bridge",
		Description: "Draws a canvas beside the page.",
		Versions:    []plugins.Version{{Version: "0.3.0", API: jsplugin.API}},
	}
	host := &pagePluginHost{
		config: plugins.Config{Enabled: true, Sources: []string{"https://plugins.example/index.json"}},
		installed: []plugins.Installed{{
			Manifest: plugins.Manifest{ID: "focus", Name: "Focus Mode", Version: "1.0.0", Author: "Ada"},
			Enabled:  true,
			Verified: true,
		}},
		entries:    []plugins.Entry{pageEntry(), withdrawn},
		discovered: []plugins.Entry{community},
	}
	_, state := pluginsPage(t, host)
	var opened []string
	state.UpdateOpenURL = func(url string) { opened = append(opened, url) }
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 1900)
	tester.Frame()
	if !tester.HasText(locales.PluginsBrowseEmpty()) {
		t.Fatalf("browse before a fetch = %#v", tester.Texts())
	}
	if !tester.HasText(locales.PluginsDiscoverEmpty()) {
		t.Fatalf("community before a scan = %#v", tester.Texts())
	}
	if err := tester.Click(locales.PluginsRefresh()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	for _, text := range []string{
		"Focus Mode", locales.PluginsVersion("1.5.0"), locales.PluginsUpdate(), "Old Plugin",
		locales.PluginsWithdrawn(), locales.PluginsWithdrawnDescription(),
		locales.PluginsDiscovered(), locales.PluginsDiscoveredDescription(),
		"Canvas Bridge", locales.PluginsUnreviewed(), "github.com/nia/canvas-bridge",
		locales.PluginsInstall(),
	} {
		if !tester.HasText(text) {
			t.Fatalf("missing %q in %#v", text, tester.Texts())
		}
	}
	if tester.HasText(locales.PluginsDiscoverNothing()) {
		t.Fatalf("a discovered entry still shows the empty state: %#v", tester.Texts())
	}
	shootPlugins(t, tester, "plugins-browse")

	if err := tester.Click("github.com/nia/canvas-bridge"); err != nil {
		t.Fatal(err)
	}
	if len(opened) != 1 || opened[0] != community.Repo {
		t.Fatalf("repository opened %#v", opened)
	}

	if err := tester.Click(locales.PluginsUpdate()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	if len(host.installed) != 1 || host.installed[0].Manifest.Version != "1.5.0" {
		t.Fatalf("installed = %#v", host.installed)
	}
	if tester.HasText(locales.PluginsUpdate()) {
		t.Fatalf("the update action survives the update: %#v", tester.Texts())
	}

	if err := tester.Click(locales.PluginsInstall()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	if len(host.installed) != 2 || host.installed[1].Manifest.ID != "canvas" ||
		!host.installed[1].Verified {
		t.Fatalf("installed = %#v", host.installed)
	}
	if !tester.HasText(locales.PluginsInstalledBadge()) {
		t.Fatalf("no installed badge: %#v", tester.Texts())
	}
	shootPlugins(t, tester, "plugins-browse-installed")
}

func TestPluginsPageEmptyAndErrorStates(t *testing.T) {
	host := &pagePluginHost{config: plugins.Config{Enabled: true}}
	_, state := pluginsPage(t, host)
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 1600)
	tester.Frame()
	for _, text := range []string{locales.PluginsNoSources(), locales.PluginsNoSourcesDescription(), locales.PluginsNone()} {
		if !tester.HasText(text) {
			t.Fatalf("missing %q in %#v", text, tester.Texts())
		}
	}
	if !tester.HasText(locales.PluginsRefresh()) {
		t.Fatal("no refresh action, so discovery cannot run without a curated source")
	}
	shootPlugins(t, tester, "plugins-empty")

	host.config.Sources = []string{"https://plugins.example/index.json"}
	host.entries = nil
	_, state = pluginsPage(t, host)
	tester = ui.NewTester(state.cards(appsettings.Plugins), 640, 1600)
	tester.Frame()
	if err := tester.Click(locales.PluginsRefresh()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !tester.HasText(locales.PluginsBrowseNothing()) {
		t.Fatalf("empty browse = %#v", tester.Texts())
	}
	if !tester.HasText(locales.PluginsDiscoverNothing()) {
		t.Fatalf("empty discovery = %#v", tester.Texts())
	}

	host.browseErr = errors.New("bad signature: the index is not signed by the configured key")
	tester.Frame()
	if err := tester.Click(locales.PluginsRefresh()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !tester.HasText(locales.PluginsBrowseFailed()) || !tester.HasText(host.browseErr.Error()) {
		t.Fatalf("browse error = %#v", tester.Texts())
	}
	shootPlugins(t, tester, "plugins-browse-error")
}

func TestPluginsPageDiscoveryEmptyAndErrorStates(t *testing.T) {
	host := &pagePluginHost{
		config: plugins.Config{Enabled: true, Sources: []string{"https://plugins.example/index.json"}},
		entries: []plugins.Entry{{
			ID: "focus", Name: "Focus Mode", Author: "Ada",
			Versions: []plugins.Version{{Version: "1.5.0", API: jsplugin.API}},
		}},
	}
	_, state := pluginsPage(t, host)
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 1900)
	tester.Frame()
	if !tester.HasText(locales.PluginsDiscoverEmpty()) ||
		!tester.HasText(locales.PluginsDiscoverEmptyDescription()) {
		t.Fatalf("community before a scan = %#v", tester.Texts())
	}
	if err := tester.Click(locales.PluginsRefresh()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !tester.HasText(locales.PluginsDiscoverNothing()) {
		t.Fatalf("empty discovery = %#v", tester.Texts())
	}

	host.discoverErr = errors.New("GitHub rate limit reached")
	tester.Frame()
	if err := tester.Click(locales.PluginsRefresh()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	for _, text := range []string{
		"Focus Mode", locales.PluginsDiscoverFailed(), host.discoverErr.Error(),
	} {
		if !tester.HasText(text) {
			t.Fatalf("missing %q in %#v", text, tester.Texts())
		}
	}
	shootPlugins(t, tester, "plugins-discovery-error")
}

func TestPluginsPageCommunityInstallAsksForCapabilities(t *testing.T) {
	host := &pagePluginHost{
		config: plugins.Config{Enabled: true, Sources: []string{"https://plugins.example/index.json"}},
		discovered: []plugins.Entry{{
			ID: "canvas", Name: "Canvas Bridge", Author: "Nia", Source: plugins.SourceGitHub,
			Repo:        "https://github.com/nia/canvas-bridge",
			Description: "Draws a canvas beside the page.",
			Versions: []plugins.Version{{
				Version: "0.3.0", API: jsplugin.API,
				Capabilities: plugins.Capabilities{Storage: true},
			}},
		}},
	}
	_, state := pluginsPage(t, host)
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 1900)
	tester.Frame()
	if err := tester.Click(locales.PluginsRefresh()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	if err := tester.Click(locales.PluginsInstall()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	for _, text := range []string{
		"Canvas Bridge", locales.PluginsAccessStorage(), locales.PluginsConfirm(), locales.Cancel(),
	} {
		if !tester.HasText(text) {
			t.Fatalf("missing %q in %#v", text, tester.Texts())
		}
	}
	community, ok := tester.Find(locales.PluginsDiscovered())
	if !ok {
		t.Fatal("no community heading")
	}
	disclosure, ok := tester.Find(locales.PluginsAccessStorage())
	if !ok {
		t.Fatal("no capability disclosure")
	}
	if disclosure.Y <= community.Y {
		t.Fatalf("the approval sits above the community heading: disclosure %#v, heading %#v",
			disclosure, community)
	}
	shootPlugins(t, tester, "plugins-community-approval")

	if err := tester.Click(locales.PluginsConfirm()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	if len(host.installed) != 1 || host.installed[0].Manifest.ID != "canvas" ||
		!host.installed[0].Granted.Storage {
		t.Fatalf("installed = %#v", host.installed)
	}
}

func TestPluginsPageDeveloperLoad(t *testing.T) {
	host := &pagePluginHost{config: plugins.Config{Enabled: true}}
	_, state := pluginsPage(t, host)
	state.pluginPath = "/tmp/focus-plugin"
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 1600)
	tester.Frame()
	if err := tester.Click(locales.PluginsLoad()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if len(host.installed) != 1 || host.installed[0].Manifest.ID != "loaded" {
		t.Fatalf("installed = %#v", host.installed)
	}
	if !tester.HasText("Loaded from Folder") || !tester.HasText(locales.PluginsDeveloper()) {
		t.Fatalf("loaded plugin = %#v", tester.Texts())
	}
}

func TestPluginsPageInstallAsksForCapabilities(t *testing.T) {
	entry := pageEntry()
	entry.Versions[0].Capabilities = plugins.Capabilities{
		Network: []string{"api.example.com", "*.example.com"},
		Storage: true,
	}
	host := &pagePluginHost{
		config:  plugins.Config{Enabled: true, Sources: []string{"https://plugins.example/index.json"}},
		entries: []plugins.Entry{entry},
	}
	_, state := pluginsPage(t, host)
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 2200)
	tester.Frame()
	if err := tester.Click(locales.PluginsRefresh()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	if tester.HasText(locales.PluginsAccess()) {
		t.Fatal("the page asks for access before an install is chosen")
	}
	if err := tester.Click(locales.PluginsInstall()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	if len(host.installed) != 0 {
		t.Fatalf("installed before approval: %#v", host.installed)
	}
	hosts := "api.example.com, *.example.com"
	for _, text := range []string{
		locales.PluginsAccess(),
		locales.PluginsAccessNetwork(hosts),
		locales.PluginsAccessStorage(),
		locales.PluginsConfirm(),
		locales.Cancel(),
	} {
		if !tester.HasText(text) {
			t.Fatalf("missing %q in %#v", text, tester.Texts())
		}
	}
	shootPlugins(t, tester, "plugins-approval-install")

	if err := tester.Click(locales.PluginsConfirm()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	if len(host.installed) != 1 || host.installed[0].Manifest.ID != "focus" {
		t.Fatalf("installed = %#v", host.installed)
	}
	if tester.HasText(locales.PluginsAccessNetwork(hosts)) {
		t.Fatalf("the approval survives the install: %#v", tester.Texts())
	}
	for _, text := range []string{
		locales.PluginsGrantedNetwork(hosts),
		locales.PluginsGrantedStorage(),
	} {
		if !tester.HasText(text) {
			t.Fatalf("missing %q in %#v", text, tester.Texts())
		}
	}
	shootPlugins(t, tester, "plugins-installed-access")
}

func TestPluginsPageCancelApprovalKeepsThePluginOut(t *testing.T) {
	entry := pageEntry()
	entry.Versions[0].Capabilities = plugins.Capabilities{Network: []string{"api.example.com"}}
	host := &pagePluginHost{
		config:  plugins.Config{Enabled: true, Sources: []string{"https://plugins.example/index.json"}},
		entries: []plugins.Entry{entry},
	}
	_, state := pluginsPage(t, host)
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 2200)
	tester.Frame()
	if err := tester.Click(locales.PluginsRefresh()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	if err := tester.Click(locales.PluginsInstall()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	if err := tester.Click(locales.Cancel()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	if len(host.installed) != 0 {
		t.Fatalf("cancel installed the plugin: %#v", host.installed)
	}
	if tester.HasText(locales.PluginsAccessNetwork("api.example.com")) {
		t.Fatalf("the approval survives the cancel: %#v", tester.Texts())
	}
	shootPlugins(t, tester, "plugins-approval-cancelled")
}

func TestPluginsPageDeveloperLoadAsksForCapabilities(t *testing.T) {
	host := &pagePluginHost{
		config: plugins.Config{Enabled: true},
		preview: plugins.Manifest{
			ID: "local", Name: "Local Tool", Version: "0.2.0", Author: "Dev", API: jsplugin.API,
			Capabilities: plugins.Capabilities{Storage: true},
		},
	}
	_, state := pluginsPage(t, host)
	state.pluginPath = "/tmp/local-tool"
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 2200)
	tester.Frame()
	if err := tester.Click(locales.PluginsLoad()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	if len(host.installed) != 0 {
		t.Fatalf("loaded before approval: %#v", host.installed)
	}
	for _, text := range []string{
		"Local Tool", locales.PluginsAccess(), locales.PluginsAccessStorage(),
		locales.PluginsConfirm(), locales.Cancel(),
	} {
		if !tester.HasText(text) {
			t.Fatalf("missing %q in %#v", text, tester.Texts())
		}
	}
	shootPlugins(t, tester, "plugins-approval-load")

	if err := tester.Click(locales.PluginsConfirm()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	if len(host.installed) != 1 || host.installed[0].Manifest.ID != "local" || !host.installed[0].Granted.Storage {
		t.Fatalf("installed = %#v", host.installed)
	}
	if !tester.HasText(locales.PluginsGrantedStorage()) {
		t.Fatalf("granted storage is not shown: %#v", tester.Texts())
	}
}

func TestPluginsPageWithoutHost(t *testing.T) {
	state := New()
	state.Animate = false
	state.Data = appsettings.DefaultState().Data()
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 900)
	tester.Frame()
	if !tester.HasText(locales.PluginsUnavailable()) || !tester.HasText(locales.PluginsUnavailableDescription()) {
		t.Fatalf("unavailable page = %#v", tester.Texts())
	}
	if tester.HasText(locales.PluginsEnable()) {
		t.Fatal("the unavailable page offers the master switch")
	}
	shootPlugins(t, tester, "plugins-unavailable")
}

func focusPagePolicy() *policy.Policy {
	return policy.Define("js.focus", func(p *policy.P) {
		mode := policy.Bool("mode", true, policy.Label("Mode"), policy.Description("Focus mode"))
		policy.Get(p, mode)
		p.Showcase(time.Second, policy.Types("Focus"))
	}, policy.Label("Focus"), policy.Description("Focus mode"))
}

func TestPluginsPagePanelShowsMetadataOptionsAndReturns(t *testing.T) {
	before := manifest.Plugins
	manifest.Plugins = []*policy.Policy{focusPagePolicy()}
	t.Cleanup(func() { manifest.Plugins = before })

	dir := t.TempDir()
	source := `export function build(host) {
  host.service({ handler: "sync", everyMs: 1000, whileHidden: true });
}
export async function sync() {}`
	if err := os.WriteFile(filepath.Join(dir, "index.js"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	homepage := "https://example.com/focus"
	host := &pagePluginHost{
		config: plugins.Config{Enabled: true},
		installed: []plugins.Installed{{
			Manifest: plugins.Manifest{
				ID: "focus", Name: "Focus Mode", Version: "1.5.0", Author: "Ada",
				License: "MIT", Homepage: homepage,
				Description: "Dims everything but the paragraph being written.",
				Entry:       "index.js",
			},
			Enabled:  true,
			Verified: true,
			Dir:      dir,
			Granted:  plugins.Capabilities{Network: []string{"api.example.com"}, Storage: true},
		}},
	}
	product, state := pluginsPage(t, host)
	var opened []string
	state.UpdateOpenURL = func(url string) { opened = append(opened, url) }
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 3200)
	tester.Frame()
	for _, text := range []string{locales.PluginsEnable(), locales.PluginsBrowse(), locales.PluginsDeveloper()} {
		if !tester.HasText(text) {
			t.Fatalf("missing list section %q in %#v", text, tester.Texts())
		}
	}
	if err := tester.Click(locales.PluginsOpenNamed("Focus Mode")); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	for _, text := range []string{
		"Focus Mode", "by Ada · v1.5.0 · MIT", locales.PluginsOpenHomepage(),
		"Dims everything but the paragraph being written.",
		"api.example.com", locales.PluginsAccess(), locales.PluginsOptions(),
		locales.PluginsBackToList(), "Mode", "Focus mode",
	} {
		if !tester.HasText(text) {
			t.Fatalf("missing panel text %q in %#v", text, tester.Texts())
		}
	}
	if tester.HasText(locales.PluginsHomepage(homepage)) {
		t.Fatalf("the homepage is still buried in the meta line: %#v", tester.Texts())
	}
	homepageButton, ok := tester.Find(locales.PluginsOpenHomepage())
	if !ok {
		t.Fatal("no homepage button in the panel")
	}
	description, ok := tester.Find("Dims everything but the paragraph being written.")
	if !ok {
		t.Fatal("no description in the panel")
	}
	if homepageButton.Y <= description.Y {
		t.Fatalf("the homepage button sits above the description: button %#v, description %#v",
			homepageButton, description)
	}
	if _, ok := tester.AccessByRole(ui.RoleLink, locales.PluginsOpenHomepage()); !ok {
		t.Fatal("the homepage button is not a link")
	}
	for _, text := range []string{locales.PluginsEnable(), locales.PluginsBrowse(), locales.PluginsDeveloper()} {
		if tester.HasText(text) {
			t.Fatalf("list section %q shows in the panel: %#v", text, tester.Texts())
		}
	}
	if !tester.HasText(locales.PluginsRemoveNamed("Focus Mode")) {
		t.Fatal("no remove overflow action in the panel")
	}
	if err := tester.Click(locales.PluginsOpenHomepage()); err != nil {
		t.Fatal(err)
	}
	if len(opened) != 1 || opened[0] != homepage {
		t.Fatalf("homepage opened %#v", opened)
	}
	shootPlugins(t, tester, "plugin-panel")

	access, ok := tester.AccessByRole(ui.RoleButton, locales.PluginsAccess())
	if !ok {
		t.Fatal("no navigable access row in the panel")
	}
	tester.ClickAt(access.Bounds.X+access.Bounds.W/2, access.Bounds.Y+access.Bounds.H/2)
	tester.Advance(time.Second)
	tester.Frame()
	for _, text := range []string{
		locales.PluginsGrantedNetwork("api.example.com"), locales.PluginsGrantedStorage(),
		locales.PluginsRunsWhileHidden(),
	} {
		if !tester.HasText(text) {
			t.Fatalf("missing access subpage text %q in %#v", text, tester.Texts())
		}
	}
	shootPlugins(t, tester, "plugin-access")
	back, ok := tester.AccessByRole(ui.RoleButton, "Focus Mode")
	if !ok {
		t.Fatal("no back action in the access subpage")
	}
	tester.ClickAt(back.Bounds.X+back.Bounds.W/2, back.Bounds.Y+back.Bounds.H/2)
	tester.Advance(time.Second)
	tester.Frame()
	if !tester.HasText(locales.PluginsOptions()) {
		t.Fatalf("access back did not return to the panel: %#v", tester.Texts())
	}

	option, ok := tester.AccessByRole(ui.RoleSwitch, "Mode")
	if !ok {
		t.Fatal("no option switch in the panel")
	}
	tester.ClickAt(option.Bounds.X+option.Bounds.W/2, option.Bounds.Y+option.Bounds.H/2)
	tester.Advance(time.Second)
	tester.Frame()
	if product.Policy["js.focus.mode"] != false {
		t.Fatalf("option change did not reach the policy: %#v", product.Policy)
	}
	if detail := product.Data().Plugins.Detail; detail == nil || len(detail.Options) != 1 ||
		detail.Options[0].Value != false {
		t.Fatalf("panel option = %#v", detail)
	}

	if err := tester.Click(locales.PluginsBackToList()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	for _, text := range []string{locales.PluginsEnable(), locales.PluginsBrowse(), locales.PluginsDeveloper()} {
		if !tester.HasText(text) {
			t.Fatalf("missing list section %q after back: %#v", text, tester.Texts())
		}
	}
	if tester.HasText(locales.PluginsBackToList()) {
		t.Fatalf("the panel survives the back action: %#v", tester.Texts())
	}
}

func TestPluginsPageUpdateApproval(t *testing.T) {
	host := &pagePluginHost{
		config: plugins.Config{Enabled: true, Sources: []string{"https://plugins.example/index.json"}},
		installed: []plugins.Installed{{
			Manifest: plugins.Manifest{ID: "focus", Name: "Focus Mode", Version: "1.0.0", Author: "Ada"},
			Enabled:  true,
			Verified: true,
			Granted:  plugins.Capabilities{Network: []string{"api.example.com"}},
		}},
		entries: []plugins.Entry{{
			ID: "focus", Name: "Focus Mode", Author: "Ada",
			Versions: []plugins.Version{
				{Version: "1.0.0", API: jsplugin.API,
					Capabilities: plugins.Capabilities{Network: []string{"api.example.com"}}},
				{Version: "2.0.0", API: jsplugin.API,
					Capabilities: plugins.Capabilities{Network: []string{"api.example.com", "*.other.com"}, Storage: true}},
			},
		}},
	}
	_, state := pluginsPage(t, host)
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 2400)
	tester.Frame()
	if !tester.HasText(locales.PluginsBrowseEmpty()) {
		t.Fatalf("no not-fetched hint: %#v", tester.Texts())
	}
	if tester.HasText(locales.PluginsUpdate()) {
		t.Fatal("an update shows before a fetch")
	}
	if err := tester.Click(locales.PluginsRefresh()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	if !tester.HasText(locales.PluginsUpdate()) {
		t.Fatalf("no update action: %#v", tester.Texts())
	}
	if err := tester.Click(locales.PluginsUpdate()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	added := "*.other.com"
	for _, text := range []string{
		locales.PluginsUpdateAccessNetwork(added), locales.PluginsUpdateAccessStorage(),
		locales.PluginsConfirm(), locales.Cancel(),
	} {
		if !tester.HasText(text) {
			t.Fatalf("missing update disclosure %q in %#v", text, tester.Texts())
		}
	}
	if tester.HasText(locales.PluginsAccessNetwork("api.example.com, *.other.com")) ||
		tester.HasText(locales.PluginsAccessNetwork("api.example.com")) {
		t.Fatalf("the update discloses the whole grant: %#v", tester.Texts())
	}
	shootPlugins(t, tester, "plugin-update-approval")

	if err := tester.Click(locales.Cancel()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	if len(host.installed) != 1 || host.installed[0].Manifest.Version != "1.0.0" {
		t.Fatalf("cancel installed the update: %#v", host.installed)
	}
	if tester.HasText(locales.PluginsUpdateAccessNetwork(added)) {
		t.Fatalf("the approval survives the cancel: %#v", tester.Texts())
	}

	if err := tester.Click(locales.PluginsUpdate()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	if err := tester.Click(locales.PluginsConfirm()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	if len(host.installed) != 1 || host.installed[0].Manifest.Version != "2.0.0" ||
		!host.installed[0].Granted.Storage {
		t.Fatalf("installed = %#v", host.installed)
	}
	if tester.HasText(locales.PluginsUpdate()) {
		t.Fatalf("the update action survives the update: %#v", tester.Texts())
	}
	if !tester.HasText(locales.PluginsInstalledBadge()) {
		t.Fatalf("the installed badge is missing: %#v", tester.Texts())
	}
}

// A fetch in flight shows on the plugin page as a stopped refresh and a
// way to stop it, and the page takes the cancel.
func TestPluginsPageShowsAFetchInFlight(t *testing.T) {
	host := &pagePluginHost{
		config:        plugins.Config{Enabled: true, Sources: []string{"https://plugins.example/index.json"}},
		entries:       []plugins.Entry{pageEntry()},
		browseGate:    make(chan struct{}),
		browseStarted: make(chan struct{}, 1),
	}
	product, state := pluginsPage(t, host)
	delivered := make(chan appsettings.Change, 1)
	product.Deliver = func(change appsettings.Change) { delivered <- change }

	state.Apply(appsettings.BrowsePlugins())
	select {
	case <-host.browseStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("the fetch never reached the host")
	}
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 1900)
	tester.Frame()
	if !tester.HasText(locales.Cancel()) {
		t.Fatalf("no way to stop the fetch: %#v", tester.Texts())
	}
	shootPlugins(t, tester, "plugins-fetching")
	refresh, ok := tester.AccessByRole(ui.RoleButton, locales.PluginsRefresh())
	if !ok || !refresh.Disabled {
		t.Fatalf("refresh while fetching = %+v", refresh)
	}
	if err := tester.Click(locales.Cancel()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if product.Data().Plugins.Loading {
		t.Fatal("the cancel did not stop the fetch")
	}
	if tester.HasText(locales.Cancel()) {
		t.Fatalf("the cancel survives the fetch: %#v", tester.Texts())
	}
	close(host.browseGate)
	select {
	case <-delivered:
	case <-time.After(2 * time.Second):
		t.Fatal("the cancelled fetch never returned")
	}
}

// Two sources may publish the same id: both are listed as themselves, and
// only the installed copy's own publisher offers its update.
func TestPluginsPageListsTheSameIDFromTwoSources(t *testing.T) {
	const curated = "https://plugins.example/index.json"
	const other = "https://other.example/index.json"
	host := &pagePluginHost{
		config: plugins.Config{Enabled: true, Sources: []string{curated}},
		installed: []plugins.Installed{{
			Manifest: plugins.Manifest{ID: "focus", Name: "Focus", Version: "1.0.0", Author: "Ada"},
			Enabled:  true,
			Verified: true,
			Origin:   curated,
		}},
		entries: []plugins.Entry{
			{
				ID: "focus", Name: "Focus", Author: "Ada", Origin: curated,
				Versions: []plugins.Version{{Version: "2.0.0", API: jsplugin.API}},
			},
			{
				ID: "focus", Name: "Focus", Author: "Ola", Origin: other,
				Versions: []plugins.Version{{Version: "3.0.0", API: jsplugin.API}},
			},
		},
	}
	_, state := pluginsPage(t, host)
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 1900)
	tester.Frame()
	if err := tester.Click(locales.PluginsRefresh()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	for _, text := range []string{locales.PluginsInstalledBadge(), locales.PluginsUpdate(), locales.PluginsInstall()} {
		if !tester.HasText(text) {
			t.Fatalf("missing %q in %#v", text, tester.Texts())
		}
	}
	shootPlugins(t, tester, "plugins-two-sources")
	if err := tester.Click(locales.PluginsUpdate()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	if len(host.installed) != 1 || host.installed[0].Manifest.Version != "2.0.0" || host.installed[0].Origin != curated {
		t.Fatalf("the update came from another publisher: %#v", host.installed)
	}
	if !tester.HasText(locales.PluginsInstall()) {
		t.Fatalf("the other publisher's entry lost its install: %#v", tester.Texts())
	}
}
