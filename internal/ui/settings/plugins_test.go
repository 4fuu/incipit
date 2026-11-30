package settings

import (
	"context"
	"errors"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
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
	readme      string
	readmes     map[string]string
	readmeErr   error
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

func (f *pagePluginHost) FetchREADME(_ context.Context, repo string) (string, error) {
	if f.readmes != nil {
		return f.readmes[repo], f.readmeErr
	}
	return f.readme, f.readmeErr
}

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
		ID: "focus", Name: "Focus Mode", Author: "Ada",
		Repo:        "https://github.com/ada/focus",
		Description: "Dims everything but the paragraph being written.",
		Stars:       1200, UpdatedAt: "2026-11-20T10:00:00Z",
		Versions: []plugins.Version{
			{Version: "1.5.0", API: jsplugin.API},
			{Version: "2.0.0", API: jsplugin.API, Yanked: true},
		},
	}
}

func pageCanvas() plugins.Entry {
	return plugins.Entry{
		ID: "canvas", Name: "Canvas Bridge", Author: "Nia", Source: plugins.SourceGitHub,
		Repo: "https://github.com/nia/canvas-bridge",
		Description: "Draws a canvas beside the page, with shapes and notes that follow the " +
			"writing. This description is deliberately longer than two hundred characters so the " +
			"card has to truncate it: it keeps going and going and going and going and going and going and going.",
		Stars: 40, UpdatedAt: "2026-11-10T10:00:00Z",
		Versions: []plugins.Version{{Version: "0.3.0", API: jsplugin.API}},
	}
}

func openPagePlugin(t *testing.T, tester *ui.Tester, name string) {
	t.Helper()
	if err := tester.Click(locales.PluginsOpenNamed(name)); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
}

// clickPluginButton clicks the button with the label, whatever text shares
// it.
func clickPluginButton(t *testing.T, tester *ui.Tester, label string) {
	t.Helper()
	button, ok := tester.AccessByRole(ui.RoleButton, label)
	if !ok {
		t.Fatalf("no button %q: %#v", label, tester.AccessAll())
	}
	tester.ClickAt(button.Bounds.X+button.Bounds.W/2, button.Bounds.Y+button.Bounds.H/2)
	tester.Frame()
}

func openPageMarket(t *testing.T, tester *ui.Tester) {
	t.Helper()
	clickPluginButton(t, tester, locales.PluginsMarketBrowse())
}

func closePageMarket(t *testing.T, tester *ui.Tester) {
	t.Helper()
	clickPluginButton(t, tester, locales.CategoryPlugins())
}

// pluginSectionsOf is the Plugins category's cards as the words find them.
func pluginSectionsOf(state *State, words string) []Section {
	var out []Section
	for _, sec := range state.Sections(words) {
		if sec.Category == appsettings.Plugins {
			out = append(out, sec)
		}
	}
	return out
}

// The Plugins category expands into management: the master card, one card
// per installed plugin, the developer card, and the market entry. The
// market lists what can be installed, with its own install actions.
func TestPluginsPageNativeCards(t *testing.T) {
	host := &pagePluginHost{
		config: plugins.Config{Enabled: true, Sources: []string{"https://plugins.example/index.json"}},
		installed: []plugins.Installed{{
			Manifest: plugins.Manifest{ID: "focus", Name: "Focus Mode", Version: "1.0.0", Author: "Ada"},
			Enabled:  true,
			Verified: true,
		}},
		entries:    []plugins.Entry{pageEntry(), pageCanvas()},
		discovered: []plugins.Entry{{ID: "outline", Name: "Outline", Author: "Lin", Stars: 3, UpdatedAt: "2026-11-01T10:00:00Z", Versions: []plugins.Version{{Version: "0.2.0", API: jsplugin.API}}}},
	}
	_, state := pluginsPage(t, host)
	if err := testerRefresh(t, state); err != nil {
		t.Fatal(err)
	}
	sections := pluginSectionsOf(state, "")
	if len(sections) != 4 {
		t.Fatalf("Plugins sections = %#v, want the master, the installed plugin, the developer and the market", sections)
	}
	want := []struct{ key, title string }{
		{pluginsKey, locales.PluginsEnable()},
		{"plugin-focus@", "Focus Mode"},
		{pluginsDeveloperKey, locales.PluginsLoadFromFolder()},
		{pluginsMarketKey, locales.PluginsMarket()},
	}
	for i, w := range want {
		if sections[i].Key != w.key || sections[i].Title != w.title {
			t.Fatalf("section %d = %#v, want %q %q", i, sections[i], w.key, w.title)
		}
	}
	if sections[1].Description != "" {
		t.Fatalf("the installed card repeats its description in the header: %q", sections[1].Description)
	}

	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 3000)
	tester.Frame()
	for _, text := range []string{
		locales.PluginsEnable(), locales.PluginsEnableDescription(),
		"Focus Mode", pageEntry().Description,
		locales.PluginsBy("Ada"), locales.PluginsStars(1200),
		locales.PluginsVersion("1.5.0"), locales.PluginsInstalledVersion("1.0.0"),
		locales.PluginsUpdate(), locales.PluginsDetails(),
		locales.PluginsLoadFromFolder(), locales.PluginsMarket(),
		locales.PluginsMarketDescription(), locales.PluginsMarketBrowse(),
	} {
		if !tester.HasText(text) {
			t.Fatalf("missing %q in %#v", text, tester.Texts())
		}
	}
	for _, hidden := range []string{"Canvas Bridge", "Outline"} {
		if tester.HasText(hidden) {
			t.Fatalf("the management cards show the market's %q: %#v", hidden, tester.Texts())
		}
	}
	if _, ok := tester.AccessByRole(ui.RoleButton, locales.PluginsInstall()); ok {
		t.Fatal("the management cards offer an install action")
	}
	if _, ok := tester.AccessByRole(ui.RoleButton, locales.PluginsRefresh()); ok {
		t.Fatal("the management cards offer refresh")
	}
	if _, ok := tester.AccessByRole(ui.RoleSwitch, locales.PluginsEnableNamed("Focus Mode")); !ok {
		t.Fatalf("the installed card has no switch: %#v", tester.AccessAll())
	}
	headings := 0
	for _, item := range tester.AccessAll() {
		if item.Role == ui.RoleHeading && item.Name == "Focus Mode" {
			headings++
		}
	}
	if headings != 1 {
		t.Fatalf("Focus Mode is not one heading over its card body: %d headings", headings)
	}
	if _, ok := tester.AccessByRole(ui.RoleHeading, "Focus Mode"); !ok {
		t.Fatalf("Focus Mode is not its own heading card: %#v", tester.AccessAll())
	}
	fields, menus := 0, 0
	for _, item := range tester.AccessAll() {
		switch item.Role {
		case ui.RoleTextField:
			fields++
		case ui.RoleMenuButton:
			menus++
		}
	}
	if fields != 1 || menus != 0 {
		t.Fatalf("the page still draws a custom search or sort: %d fields, %d menus", fields, menus)
	}
	shootPlugins(t, tester, "plugins-management")

	openPageMarket(t, tester)
	for _, text := range []string{
		locales.PluginsMarket(), locales.PluginsMarketDescription(),
		"Focus Mode", "Canvas Bridge", "Outline",
		locales.PluginsInstalledBadge(), locales.PluginsUpdate(),
		locales.PluginsUnreviewed(), locales.PluginsInstall(),
		locales.PluginsDetails(), locales.PluginsRefresh(),
	} {
		if !tester.HasText(text) {
			t.Fatalf("the market is missing %q in %#v", text, tester.Texts())
		}
	}
	for _, name := range []string{"Focus Mode", "Canvas Bridge", "Outline"} {
		if _, ok := tester.AccessByRole(ui.RoleHeading, name); !ok {
			t.Fatalf("%s is not its own heading card in the market: %#v", name, tester.AccessAll())
		}
	}
	for _, hidden := range []string{locales.PluginsEnable(), locales.PluginsLoadFromFolder(), locales.PluginsMarketBrowse()} {
		if tester.HasText(hidden) {
			t.Fatalf("the market still shows the category's %q: %#v", hidden, tester.Texts())
		}
	}
	if _, ok := tester.AccessByRole(ui.RoleTextField, locales.PluginsFolder()); ok {
		t.Fatal("the market draws the developer folder field")
	}
	shootPlugins(t, tester, "plugins-market")
}

func testerRefresh(t *testing.T, state *State) error {
	t.Helper()
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 2200)
	tester.Frame()
	openPageMarket(t, tester)
	if err := tester.Click(locales.PluginsRefresh()); err != nil {
		return err
	}
	tester.Advance(time.Second)
	tester.Frame()
	closePageMarket(t, tester)
	return nil
}

// The field's own words narrow the management cards, and the same words
// narrow the market's available plugins.
func TestPluginsPageNativeSearchNarrowsCards(t *testing.T) {
	host := &pagePluginHost{
		config: plugins.Config{Enabled: true, Sources: []string{"https://plugins.example/index.json"}},
		installed: []plugins.Installed{{
			Manifest: plugins.Manifest{ID: "focus", Name: "Focus Mode", Version: "1.0.0", Author: "Ada"},
			Enabled:  true,
			Verified: true,
		}},
		entries: []plugins.Entry{pageEntry(), pageCanvas(), {
			ID: "outline", Name: "Outline", Author: "Lin", Stars: 500, UpdatedAt: "2026-11-01T10:00:00Z",
			Versions: []plugins.Version{{Version: "0.2.0", API: jsplugin.API}},
		}},
	}
	_, state := pluginsPage(t, host)
	if err := testerRefresh(t, state); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		words string
		want  []string
	}{
		{"ada", []string{"Focus Mode"}},
		{"paragraph", []string{"Focus Mode"}},
		{"plugins", []string{locales.PluginsEnable(), locales.PluginsLoadFromFolder(), locales.PluginsMarket()}},
		{"canvas", nil},
		{"nothing here", nil},
	} {
		var titles []string
		for _, sec := range pluginSectionsOf(state, tc.words) {
			titles = append(titles, sec.Title)
		}
		if !slices.Equal(titles, tc.want) {
			t.Fatalf("%q found %v, want %v", tc.words, titles, tc.want)
		}
	}

	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 2400)
	tester.Frame()
	openPageMarket(t, tester)
	state.Query = "canvas"
	tester.Frame()
	if !tester.HasText("Canvas Bridge") {
		t.Fatalf("the canvas card is missing: %#v", tester.Texts())
	}
	for _, hidden := range []string{"Focus Mode", "Outline", locales.PluginsEnable(), locales.PluginsLoadFromFolder()} {
		if tester.HasText(hidden) {
			t.Fatalf("the query did not narrow %q: %#v", hidden, tester.Texts())
		}
	}
	shootPlugins(t, tester, "plugins-market-search")

	state.Query = "nothing here"
	tester.Frame()
	if !tester.HasText(locales.PluginsMarketNoMatches()) {
		t.Fatalf("no empty result for the words: %#v", tester.Texts())
	}
}

// The first enable asks before it runs any plugin code. Until it is
// confirmed, the category is only the master switch: no plugin, developer
// or market card, and no refresh.
func TestPluginsPageRiskGate(t *testing.T) {
	host := &pagePluginHost{
		config: plugins.Config{Enabled: false, Sources: []string{"https://plugins.example/index.json"}},
		installed: []plugins.Installed{{
			Manifest: plugins.Manifest{ID: "focus", Name: "Focus Mode", Version: "1.0.0", Author: "Ada"},
			Enabled:  true,
			Verified: true,
		}},
	}
	_, state := pluginsPage(t, host)
	if sections := pluginSectionsOf(state, ""); len(sections) != 1 || sections[0].Key != pluginsKey {
		t.Fatalf("disabled sections = %#v, want the master alone", sections)
	}
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 2400)
	tester.Frame()
	for _, hidden := range []string{
		"Focus Mode", locales.PluginsEnableNamed("Focus Mode"),
		locales.PluginsLoadFromFolder(), locales.PluginsMarket(),
		locales.PluginsMarketBrowse(), locales.PluginsRefresh(),
	} {
		if tester.HasText(hidden) {
			t.Fatalf("the disabled category shows %q: %#v", hidden, tester.Texts())
		}
	}
	if _, ok := tester.AccessByRole(ui.RoleSwitch, locales.PluginsEnableNamed("Focus Mode")); ok {
		t.Fatal("the plugin switch is offered while plugins are off")
	}

	master, ok := tester.AccessByRole(ui.RoleSwitch, locales.PluginsEnable())
	if !ok {
		t.Fatalf("no master switch: %#v", tester.AccessAll())
	}
	tester.ClickAt(master.Bounds.X+master.Bounds.W/2, master.Bounds.Y+master.Bounds.H/2)
	tester.Frame()
	if !tester.HasText(locales.PluginsRiskTitle()) || !tester.HasText(locales.PluginsRiskBody()) {
		t.Fatalf("no risk warning: %#v", tester.Texts())
	}
	if host.config.Enabled {
		t.Fatal("the host ran before the risk was confirmed")
	}
	shootPlugins(t, tester, "plugins-risk")
	if err := tester.Click(locales.Cancel()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if tester.HasText(locales.PluginsRiskTitle()) || host.config.Enabled {
		t.Fatal("cancel kept the risk or enabled the host")
	}
	if sections := pluginSectionsOf(state, ""); len(sections) != 1 || sections[0].Key != pluginsKey {
		t.Fatalf("cancel showed more than the master: %#v", sections)
	}

	tester.ClickAt(master.Bounds.X+master.Bounds.W/2, master.Bounds.Y+master.Bounds.H/2)
	tester.Frame()
	if err := tester.Click(locales.PluginsRiskConfirm()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !host.config.Enabled || !state.Data.Plugins.Enabled {
		t.Fatal("the confirmation did not enable the host")
	}
	if tester.HasText(locales.PluginsRiskTitle()) {
		t.Fatalf("the risk survives the confirmation: %#v", tester.Texts())
	}
	if _, ok := tester.AccessByRole(ui.RoleSwitch, locales.PluginsEnableNamed("Focus Mode")); !ok {
		t.Fatalf("the plugin switch is missing once plugins are on: %#v", tester.AccessAll())
	}
	if !tester.HasText(locales.PluginsLoadFromFolder()) || !tester.HasText(locales.PluginsMarket()) {
		t.Fatalf("the management cards are missing once plugins are on: %#v", tester.Texts())
	}
	shootPlugins(t, tester, "plugins-risk-confirmed")
}

func TestPluginsPageDetailNavigationAndSelection(t *testing.T) {
	before := manifest.Plugins
	manifest.Plugins = []*policy.Policy{focusPagePolicy()}
	t.Cleanup(func() { manifest.Plugins = before })

	homepage := "https://example.com/focus"
	host := &pagePluginHost{
		config: plugins.Config{Enabled: true, Sources: []string{"https://plugins.example/index.json"}},
		installed: []plugins.Installed{{
			Manifest: plugins.Manifest{
				ID: "focus", Name: "Focus Mode", Version: "1.0.0", Author: "Ada",
				License: "MIT", Homepage: homepage,
				Description: "Dims everything but the paragraph being written.",
				AuthorURL:   "https://ada.example", FundingURL: "https://fund.example/ada",
			},
			Enabled:  true,
			Verified: true,
			Granted:  plugins.Capabilities{Network: []string{"api.example.com"}, Storage: true},
		}},
		entries: []plugins.Entry{pageEntry()},
	}
	_, state := pluginsPage(t, host)
	var opened []string
	state.UpdateOpenURL = func(url string) { opened = append(opened, url) }
	if err := testerRefresh(t, state); err != nil {
		t.Fatal(err)
	}
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 3000)
	tester.Frame()
	openPagePlugin(t, tester, "Focus Mode")
	for _, text := range []string{
		"Focus Mode", locales.PluginsInstalledBadge(), locales.PluginsStars(1200),
		locales.PluginsVersion("1.5.0"), locales.PluginsInstalledVersion("1.0.0"),
		locales.PluginsUpdate(), locales.PluginsDisableAction(), locales.PluginsUninstall(),
		locales.PluginsAccess(), locales.PluginsOptions(), locales.PluginsBackToList(),
		locales.PluginsReadmeEmpty(), locales.PluginsDonate(),
	} {
		if !tester.HasText(text) {
			t.Fatalf("missing detail text %q in %#v", text, tester.Texts())
		}
	}
	for _, text := range []string{locales.PluginsEnable(), locales.PluginsDetails()} {
		if tester.HasText(text) {
			t.Fatalf("the list survived in the detail: %q in %#v", text, tester.Texts())
		}
	}
	if !tester.HasText(locales.PluginsBy("Ada")) {
		t.Fatalf("no linked author: %#v", tester.Texts())
	}
	if _, ok := tester.AccessByRole(ui.RoleLink, locales.PluginsBy("Ada")); !ok {
		t.Fatal("the author link is not a link")
	}
	if repo, ok := tester.AccessByRole(ui.RoleLink, "github.com/ada/focus"); ok {
		tester.ClickAt(repo.Bounds.X+repo.Bounds.W/2, repo.Bounds.Y+repo.Bounds.H/2)
	} else {
		t.Fatal("no repository link")
	}
	if len(opened) != 1 || opened[0] != "https://github.com/ada/focus" {
		t.Fatalf("repo opened %#v", opened)
	}
	donate, ok := tester.AccessByRole(ui.RoleLink, locales.PluginsDonate())
	if !ok {
		t.Fatal("no donate link")
	}
	tester.ClickAt(donate.Bounds.X+donate.Bounds.W/2, donate.Bounds.Y+donate.Bounds.H/2)
	if len(opened) != 2 || opened[1] != "https://fund.example/ada" {
		t.Fatalf("donate opened %#v", opened)
	}
	shootPlugins(t, tester, "plugin-detail")

	access, ok := tester.AccessByRole(ui.RoleButton, locales.PluginsAccess())
	if !ok {
		t.Fatalf("no access action: %#v", tester.AccessAll())
	}
	tester.ClickAt(access.Bounds.X+access.Bounds.W/2, access.Bounds.Y+access.Bounds.H/2)
	tester.Frame()
	if !tester.HasText(locales.PluginsGrantedNetwork("api.example.com")) || !tester.HasText(locales.PluginsGrantedStorage()) {
		t.Fatalf("access subpage = %#v", tester.Texts())
	}
	shootPlugins(t, tester, "plugin-access")
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if !tester.HasText(locales.PluginsReadmeEmpty()) {
		t.Fatalf("Escape did not return to the detail: %#v", tester.Texts())
	}

	options, ok := tester.AccessByRole(ui.RoleButton, locales.PluginsOptions())
	if !ok {
		t.Fatalf("no options action: %#v", tester.AccessAll())
	}
	tester.ClickAt(options.Bounds.X+options.Bounds.W/2, options.Bounds.Y+options.Bounds.H/2)
	tester.Frame()
	if !tester.HasText("Mode") || !tester.HasText("Focus mode") {
		t.Fatalf("options subpage = %#v", tester.Texts())
	}
	shootPlugins(t, tester, "plugin-options")
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if !tester.HasText(locales.PluginsReadmeEmpty()) {
		t.Fatalf("Escape did not return from options: %#v", tester.Texts())
	}

	if err := tester.Click(locales.PluginsBackToList()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !tester.HasText(locales.PluginsDetails()) || tester.HasText(locales.PluginsReadmeEmpty()) {
		t.Fatalf("back did not return to the cards: %#v", tester.Texts())
	}
	if !tester.Focused(locales.PluginsOpenNamed("Focus Mode")) {
		t.Fatal("back did not restore the selection")
	}
	openPagePlugin(t, tester, "Focus Mode")
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if !tester.HasText(locales.PluginsDetails()) || tester.HasText(locales.PluginsReadmeEmpty()) {
		t.Fatalf("Escape did not return from the detail: %#v", tester.Texts())
	}
}

func focusPagePolicy() *policy.Policy {
	return policy.Define("js.focus", func(p *policy.P) {
		mode := policy.Bool("mode", true, policy.Label("Mode"), policy.Description("Focus mode"))
		policy.Get(p, mode)
		p.Showcase(time.Second, policy.Types("Focus"))
	}, policy.Label("Focus"), policy.Description("Focus mode"))
}

// The market opens a plugin's full page as level four; back and Escape
// return to the market, and the market's back returns to the category with
// the selection kept.
func TestPluginsPageMarketDetailAndBack(t *testing.T) {
	host := &pagePluginHost{
		config: plugins.Config{Enabled: true, Sources: []string{"https://plugins.example/index.json"}},
		installed: []plugins.Installed{{
			Manifest: plugins.Manifest{ID: "focus", Name: "Focus Mode", Version: "1.0.0", Author: "Ada"},
			Enabled:  true,
			Verified: true,
		}},
		entries: []plugins.Entry{pageEntry(), pageCanvas()},
	}
	_, state := pluginsPage(t, host)
	if err := testerRefresh(t, state); err != nil {
		t.Fatal(err)
	}
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 3000)
	tester.Frame()
	openPageMarket(t, tester)
	openPagePlugin(t, tester, "Canvas Bridge")
	for _, text := range []string{"Canvas Bridge", locales.PluginsMarket(), locales.PluginsInstall()} {
		if !tester.HasText(text) {
			t.Fatalf("the market detail is missing %q: %#v", text, tester.Texts())
		}
	}
	if tester.HasText(locales.PluginsBackToList()) {
		t.Fatalf("the market detail returns to the category: %#v", tester.Texts())
	}
	shootPlugins(t, tester, "plugin-market-detail")
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if !tester.HasText(locales.PluginsMarketDescription()) || !tester.HasText("Canvas Bridge") {
		t.Fatalf("Escape did not return to the market: %#v", tester.Texts())
	}
	if !tester.Focused(locales.PluginsOpenNamed("Canvas Bridge")) {
		t.Fatal("the market did not restore the plugin's selection")
	}
	closePageMarket(t, tester)
	if !tester.HasText(locales.PluginsMarketBrowse()) || !tester.HasText("Focus Mode") {
		t.Fatalf("back did not return to the category: %#v", tester.Texts())
	}
	if !tester.Focused(locales.PluginsMarketBrowse()) {
		t.Fatal("the category did not restore the market entry")
	}
}

func TestPluginsPageDetailActionsAndAccent(t *testing.T) {
	homepage := "https://example.com/focus"
	entry := pageEntry()
	entry.Versions[0].Capabilities = plugins.Capabilities{Storage: true}
	host := &pagePluginHost{
		config: plugins.Config{Enabled: true, Sources: []string{"https://plugins.example/index.json"}},
		installed: []plugins.Installed{{
			Manifest: plugins.Manifest{
				ID: "focus", Name: "Focus Mode", Version: "1.0.0", Author: "Ada",
				Homepage: homepage, Description: "Dims everything but the paragraph being written.",
			},
			Enabled:  true,
			Verified: true,
		}},
		entries: []plugins.Entry{entry},
	}
	_, state := pluginsPage(t, host)
	if err := testerRefresh(t, state); err != nil {
		t.Fatal(err)
	}
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 3000)
	tester.Frame()
	openPagePlugin(t, tester, "Focus Mode")

	update, ok := tester.AccessByRole(ui.RoleButton, locales.PluginsUpdate())
	if !ok {
		t.Fatalf("no update action: %#v", tester.AccessAll())
	}
	home, ok := tester.AccessByRole(ui.RoleLink, locales.PluginsOpenHomepage())
	if !ok {
		t.Fatalf("no homepage link: %#v", tester.AccessAll())
	}
	accent := state.Theme.Semantic().Surface.Inverse
	if got := tester.Image().RGBAAt(int(update.Bounds.X+5), int(update.Bounds.Y+update.Bounds.H/2)); !nearColor(got, accent) {
		t.Fatalf("the update action is not the accent: %#v, want %#v", got, accent)
	}
	if got := tester.Image().RGBAAt(int(home.Bounds.X+5), int(home.Bounds.Y+home.Bounds.H/2)); nearColor(got, accent) {
		t.Fatalf("the homepage link takes the accent: %#v", got)
	}

	if err := tester.Click(locales.PluginsUpdate()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !tester.HasText(locales.PluginsConfirm()) {
		t.Fatalf("no approval for the widened update: %#v", tester.Texts())
	}
	if err := tester.Click(locales.PluginsConfirm()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if len(host.installed) != 1 || host.installed[0].Manifest.Version != "1.5.0" {
		t.Fatalf("installed = %#v", host.installed)
	}
	if tester.HasText(locales.PluginsUpdate()) {
		t.Fatalf("the update survives the update: %#v", tester.Texts())
	}

	if err := tester.Click(locales.PluginsDisableAction()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if host.installed[0].Enabled {
		t.Fatal("disable did not reach the host")
	}
	if !tester.HasText(locales.PluginsEnableAction()) {
		t.Fatalf("no enable action after disabling: %#v", tester.Texts())
	}
	if err := tester.Click(locales.PluginsEnableAction()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !host.installed[0].Enabled {
		t.Fatal("enable did not reach the host")
	}

	if err := tester.Click(locales.PluginsUninstall()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if len(host.installed) != 0 {
		t.Fatalf("uninstall left %#v", host.installed)
	}
	if tester.HasText(locales.PluginsReadmeEmpty()) {
		t.Fatalf("the detail survives the uninstall: %#v", tester.Texts())
	}
}

func nearColor(got color.RGBA, want ui.Color) bool {
	const tolerance = 12
	return abs(int(got.R)-int(want.R)) <= tolerance &&
		abs(int(got.G)-int(want.G)) <= tolerance &&
		abs(int(got.B)-int(want.B)) <= tolerance
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func TestPluginsPageReadmeRendersAndFallsBack(t *testing.T) {
	host := &pagePluginHost{
		config: plugins.Config{Enabled: true, Sources: []string{"https://plugins.example/index.json"}},
		readme: "# Focus\n\n- **Dims** the page with `focus`.",
		entries: []plugins.Entry{{
			ID: "focus", Name: "Focus Mode", Author: "Ada", Repo: "https://github.com/ada/focus",
			Versions: []plugins.Version{{Version: "1.5.0", API: jsplugin.API}},
		}},
	}
	_, state := pluginsPage(t, host)
	if err := testerRefresh(t, state); err != nil {
		t.Fatal(err)
	}
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 2400)
	tester.Frame()
	openPageMarket(t, tester)
	openPagePlugin(t, tester, "Focus Mode")
	if !tester.HasText("Focus") || !tester.HasText("Dims the page with focus.") {
		t.Fatalf("the README did not render: %#v", tester.Texts())
	}
	for _, raw := range []string{"# Focus", "**Dims**", "`focus`"} {
		for _, text := range tester.Texts() {
			if strings.Contains(text, raw) {
				t.Fatalf("the README shows %q as written: %q", raw, text)
			}
		}
	}

	clickPluginButton(t, tester, locales.PluginsMarket())
	host.readme = ""
	openPagePlugin(t, tester, "Focus Mode")
	if !tester.HasText(locales.PluginsReadmeEmpty()) {
		t.Fatalf("no README fallback: %#v", tester.Texts())
	}
}

func TestPluginsPageFetching(t *testing.T) {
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
	openPageMarket(t, tester)
	if !tester.HasText(locales.PluginsFetching()) || !tester.HasText(locales.Cancel()) {
		t.Fatalf("no fetching label or cancel: %#v", tester.Texts())
	}
	refresh, ok := tester.AccessByRole(ui.RoleButton, locales.PluginsRefresh())
	if !ok || !refresh.Disabled {
		t.Fatalf("refresh while fetching = %+v", refresh)
	}
	if busy := tester.AccessAll(); len(busy) == 0 || !anyBusy(busy) {
		t.Fatal("the toolbar is not busy")
	}
	shootPlugins(t, tester, "plugins-fetching")
	if err := tester.Click(locales.Cancel()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if product.Data().Plugins.Loading {
		t.Fatal("the cancel did not stop the fetch")
	}
	close(host.browseGate)
	select {
	case <-delivered:
	case <-time.After(2 * time.Second):
		t.Fatal("the cancelled fetch never returned")
	}
}

func TestPluginsPageDeveloperLoad(t *testing.T) {
	host := &pagePluginHost{
		config:  plugins.Config{Enabled: true},
		preview: plugins.Manifest{ID: "local", Name: "Local", Version: "0.1.0", API: jsplugin.API},
	}
	_, state := pluginsPage(t, host)
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 2400)
	tester.Frame()
	if !tester.HasText(locales.PluginsFolder()) || !tester.HasText(locales.PluginsLoad()) {
		t.Fatalf("no folder loader: %#v", tester.Texts())
	}
	field, ok := tester.AccessByRole(ui.RoleTextField, locales.PluginsFolder())
	if !ok {
		t.Fatalf("no folder field: %#v", tester.AccessAll())
	}
	tester.ClickAt(field.Bounds.X+field.Bounds.W/2, field.Bounds.Y+field.Bounds.H/2)
	tester.Type("/tmp/local")
	tester.Frame()
	if err := tester.Click(locales.PluginsLoad()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if len(host.installed) != 1 || host.installed[0].Manifest.ID != "local" {
		t.Fatalf("loaded = %#v", host.installed)
	}
}

func TestPluginsPageApproval(t *testing.T) {
	host := &pagePluginHost{
		config: plugins.Config{Enabled: true, Sources: []string{"https://plugins.example/index.json"}},
		entries: []plugins.Entry{{
			ID: "canvas", Name: "Canvas Bridge", Author: "Nia", Source: plugins.SourceGitHub,
			Repo: "https://github.com/nia/canvas-bridge", Description: "Draws a canvas beside the page.",
			Versions: []plugins.Version{{
				Version: "0.3.0", API: jsplugin.API,
				Capabilities: plugins.Capabilities{Storage: true},
			}},
		}},
	}
	_, state := pluginsPage(t, host)
	if err := testerRefresh(t, state); err != nil {
		t.Fatal(err)
	}
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 2400)
	tester.Frame()
	openPageMarket(t, tester)
	if !tester.HasText(locales.PluginsUnreviewed()) {
		t.Fatalf("no unreviewed badge: %#v", tester.Texts())
	}
	openPagePlugin(t, tester, "Canvas Bridge")
	if err := tester.Click(locales.PluginsInstall()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !tester.HasText(locales.PluginsAccessStorage()) || !tester.HasText(locales.PluginsConfirm()) {
		t.Fatalf("no capability approval: %#v", tester.Texts())
	}
	if err := tester.Click(locales.PluginsConfirm()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if len(host.installed) != 1 || !host.installed[0].Granted.Storage {
		t.Fatalf("installed = %#v", host.installed)
	}
	if !tester.HasText(locales.PluginsInstalledBadge()) {
		t.Fatalf("no installed badge after install: %#v", tester.Texts())
	}
}

func TestPluginsPageMarketInstallApproval(t *testing.T) {
	host := &pagePluginHost{
		config: plugins.Config{Enabled: true, Sources: []string{"https://plugins.example/index.json"}},
		entries: []plugins.Entry{{
			ID: "canvas", Name: "Canvas Bridge", Author: "Nia", Source: plugins.SourceGitHub,
			Description: "Draws a canvas beside the page.",
			Versions: []plugins.Version{{
				Version: "0.3.0", API: jsplugin.API,
				Capabilities: plugins.Capabilities{Storage: true},
			}},
		}},
	}
	_, state := pluginsPage(t, host)
	if err := testerRefresh(t, state); err != nil {
		t.Fatal(err)
	}
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 2400)
	tester.Frame()
	openPageMarket(t, tester)
	if err := tester.Click(locales.PluginsInstall()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !tester.HasText(locales.PluginsAccessStorage()) || !tester.HasText(locales.PluginsConfirm()) {
		t.Fatalf("no capability approval in the market: %#v", tester.Texts())
	}
	if err := tester.Click(locales.PluginsConfirm()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if len(host.installed) != 1 || !host.installed[0].Granted.Storage {
		t.Fatalf("installed = %#v", host.installed)
	}
	if !tester.HasText(locales.PluginsInstalledBadge()) {
		t.Fatalf("no installed badge after the market install: %#v", tester.Texts())
	}
	if tester.HasText(locales.PluginsAccessStorage()) || tester.HasText(locales.PluginsConfirm()) {
		t.Fatalf("the approval survives the install: %#v", tester.Texts())
	}
}

func TestPluginsPageWithoutHost(t *testing.T) {
	state := New()
	state.Animate = false
	state.Data = appsettings.DefaultState().Data()
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 800)
	tester.Frame()
	if !tester.HasText(locales.PluginsUnavailable()) || !tester.HasText(locales.PluginsUnavailableDescription()) {
		t.Fatalf("unavailable page = %#v", tester.Texts())
	}
	if tester.HasText(locales.PluginsEnable()) {
		t.Fatal("the unavailable page offers the master switch")
	}
}

// Two sources may publish the same id: both are listed as themselves, and
// only the installed copy's own publisher offers its update.
func TestPluginsPageSameIDFromTwoSources(t *testing.T) {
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
				ID: "focus", Name: "Focus Alt", Author: "Ola", Origin: other,
				Versions: []plugins.Version{{Version: "3.0.0", API: jsplugin.API}},
			},
		},
	}
	_, state := pluginsPage(t, host)
	if err := testerRefresh(t, state); err != nil {
		t.Fatal(err)
	}
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 2400)
	tester.Frame()
	if !tester.HasText(locales.PluginsUpdate()) || !tester.HasText(locales.PluginsDetails()) {
		t.Fatalf("missing badges: %#v", tester.Texts())
	}
	openPagePlugin(t, tester, "Focus")
	if err := tester.Click(locales.PluginsUpdate()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if len(host.installed) != 1 || host.installed[0].Manifest.Version != "2.0.0" || host.installed[0].Origin != curated {
		t.Fatalf("the update came from another publisher: %#v", host.installed)
	}
}

func anyBusy(items []ui.AccessInfo) bool {
	for _, item := range items {
		if item.Busy {
			return true
		}
	}
	return false
}
