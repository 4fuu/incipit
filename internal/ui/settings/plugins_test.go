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
	"github.com/caelyreth/incipit/internal/app/plugins"
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/locales"
	"github.com/egoist/mygo/ui"
)

type pagePluginHost struct {
	config    plugins.Config
	installed []plugins.Installed
	entries   []plugins.Entry
	browseErr error
}

func (f *pagePluginHost) Config() plugins.Config { return f.config }

func (f *pagePluginHost) SetConfig(config plugins.Config) error {
	f.config = config
	return nil
}

func (f *pagePluginHost) List() []plugins.Installed {
	return append([]plugins.Installed(nil), f.installed...)
}

func (f *pagePluginHost) LoadDir(path string) (plugins.Installed, error) {
	installed := plugins.Installed{
		Manifest: plugins.Manifest{ID: "loaded", Name: "Loaded from Folder", Version: "0.1.0", Author: "Dev"},
		Enabled:  true,
		Dir:      path,
	}
	f.installed = append(f.installed, installed)
	return installed, nil
}

func (f *pagePluginHost) Install(_ context.Context, entry plugins.Entry, version plugins.Version) (plugins.Installed, error) {
	installed := plugins.Installed{
		Manifest: plugins.Manifest{ID: entry.ID, Name: entry.Name, Version: version.Version, Author: entry.Author},
		Enabled:  true,
		Verified: true,
	}
	f.installed = append(f.installed, installed)
	return installed, nil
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

func (f *pagePluginHost) Browse(context.Context) ([]plugins.Entry, error) {
	if f.browseErr != nil {
		return nil, f.browseErr
	}
	return f.entries, nil
}

func (f *pagePluginHost) Policies() ([]*policy.Policy, []error) { return nil, nil }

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
	host := &pagePluginHost{
		config:  plugins.Config{Enabled: true, Sources: []string{"https://plugins.example/index.json"}},
		entries: []plugins.Entry{pageEntry(), withdrawn},
	}
	_, state := pluginsPage(t, host)
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 1900)
	tester.Frame()
	if !tester.HasText(locales.PluginsBrowseEmpty()) {
		t.Fatalf("browse before a fetch = %#v", tester.Texts())
	}
	if err := tester.Click(locales.PluginsRefresh()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	for _, text := range []string{
		"Focus Mode", locales.PluginsVersion("1.5.0"), "Old Plugin",
		locales.PluginsWithdrawn(), locales.PluginsWithdrawnDescription(), locales.PluginsInstall(),
	} {
		if !tester.HasText(text) {
			t.Fatalf("missing %q in %#v", text, tester.Texts())
		}
	}
	shootPlugins(t, tester, "plugins-browse")

	if err := tester.Click(locales.PluginsInstall()); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
	if len(host.installed) != 1 || host.installed[0].Manifest.ID != "focus" || !host.installed[0].Verified {
		t.Fatalf("installed = %#v", host.installed)
	}
	if !tester.HasText(locales.PluginsInstalledBadge()) {
		t.Fatalf("no installed badge: %#v", tester.Texts())
	}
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
	if tester.HasText(locales.PluginsRefresh()) {
		t.Fatal("a refresh action shows with no sources")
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
