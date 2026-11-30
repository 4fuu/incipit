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
	"github.com/caelyreth/incipit/internal/text/query"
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

// pluginsView is the Plugins category as the field shows it: the
// management cards, or one scope under its ribbon.
type pluginsView struct {
	product *appsettings.State
	state   *State
	tester  *ui.Tester
	scope   string
}

func newPluginsView(t *testing.T, host plugins.Service, width, height int) *pluginsView {
	t.Helper()
	product, state := pluginsPage(t, host)
	view := &pluginsView{product: product, state: state, scope: appsettings.Plugins.Key()}
	state.Find = func(words string) {
		view.scope = scopeInFind(words)
	}
	view.tester = ui.NewTester(func(c *ui.Context) {
		state.cardsScope(view.scope, float32(width))(c)
	}, width+40, height)
	view.tester.Frame()
	return view
}

func scopeInFind(words string) string {
	for _, cond := range query.Conditions(query.Parse(words)) {
		if cond.Key.Name == "in" {
			return cond.Value
		}
	}
	return ""
}

func (v *pluginsView) openMarket(t *testing.T) {
	t.Helper()
	clickPluginButton(t, v.tester, locales.PluginsMarketBrowse())
}

func (v *pluginsView) openPlugin(t *testing.T, name string) {
	t.Helper()
	clickPluginButton(t, v.tester, locales.PluginsOpenNamed(name))
}

func (v *pluginsView) management(t *testing.T) {
	t.Helper()
	v.scope = appsettings.Plugins.Key()
	v.tester.Frame()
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

func (v *pluginsView) refresh(t *testing.T) {
	t.Helper()
	v.openMarket(t)
	if err := v.tester.Click(locales.PluginsRefresh()); err != nil {
		t.Fatal(err)
	}
	v.tester.Advance(time.Second)
	v.tester.Frame()
	v.management(t)
}

func pluginSectionsOf(state *State, words string) []Section {
	var out []Section
	for _, sec := range state.Sections(words) {
		if sec.Category.Base() == appsettings.Plugins && sec.Category.Scope == "" {
			out = append(out, sec)
		}
	}
	return out
}

func pluginScopeSections(state *State, scope string) []Section {
	var out []Section
	for _, sec := range state.Sections("") {
		if sec.Category.Scope == scope {
			out = append(out, sec)
		}
	}
	return out
}

// The Plugins category's management cards are the master switch, one card
// per installed plugin, and the one card that loads a folder or opens the
// market. The market and every plugin are scopes of their own.
func TestPluginsManagementCards(t *testing.T) {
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
	view := newPluginsView(t, host, 640, 3000)
	if err := view.refreshAll(); err != nil {
		t.Fatal(err)
	}
	view.management(t)
	sections := pluginSectionsOf(view.state, "")
	if len(sections) != 3 {
		t.Fatalf("Plugins sections = %#v, want the master, the installed plugin and the more card", sections)
	}
	want := []struct{ key, title string }{
		{pluginsKey, locales.PluginsEnable()},
		{"plugin-focus@", "Focus Mode"},
		{pluginsMoreKey, locales.PluginsMore()},
	}
	for i, w := range want {
		if sections[i].Key != w.key || sections[i].Title != w.title {
			t.Fatalf("section %d = %#v, want %q %q", i, sections[i], w.key, w.title)
		}
	}
	if sections[1].Description != pageEntry().Description {
		t.Fatalf("the installed card's subtitle = %q", sections[1].Description)
	}
	for _, scope := range []string{pluginMarketScope, pluginScopeKey(appsettings.PluginListing{Entry: pageEntry()})} {
		if got := pluginScopeSections(view.state, scope); len(got) == 0 {
			t.Fatalf("no sections for scope %q", scope)
		}
	}
	for _, sec := range pluginSectionsOf(view.state, "") {
		if sec.Category.Scope != "" {
			t.Fatalf("a scope stands among the management cards: %#v", sec)
		}
	}

	tester := view.tester
	for _, text := range []string{
		locales.PluginsEnable(), locales.PluginsEnableDescription(), locales.PluginsRuntime(),
		"Focus Mode", pageEntry().Description,
		locales.PluginsBy("Ada"), locales.PluginsStars(1200),
		locales.PluginsVersion("1.5.0"), locales.PluginsInstalledVersion("1.0.0"),
		locales.PluginsUpdate(), locales.PluginsDetails(),
		locales.PluginsMore(), locales.PluginsMoreDescription(),
		locales.PluginsFolder(), locales.PluginsLoad(), locales.PluginsMarketBrowse(),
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
	if _, ok := tester.AccessByRole(ui.RoleSwitch, locales.PluginsEnableNamed("Focus Mode")); !ok {
		t.Fatalf("the installed card has no switch: %#v", tester.AccessAll())
	}
	if !tester.HasText(locales.PluginsEnableNamed("Focus Mode")) {
		t.Fatal("the installed card's switch is not named for the plugin")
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
}

// refreshAll fetches the sources once, as the market's refresh does.
func (v *pluginsView) refreshAll() error {
	v.openMarketNoFail()
	if err := v.tester.Click(locales.PluginsRefresh()); err != nil {
		return err
	}
	v.tester.Advance(time.Second)
	v.tester.Frame()
	v.managementNoFail()
	return nil
}

func (v *pluginsView) openMarketNoFail() {
	button, ok := v.tester.AccessByRole(ui.RoleButton, locales.PluginsMarketBrowse())
	if !ok {
		return
	}
	v.tester.ClickAt(button.Bounds.X+button.Bounds.W/2, button.Bounds.Y+button.Bounds.H/2)
	v.tester.Frame()
}

func (v *pluginsView) managementNoFail() {
	v.scope = appsettings.Plugins.Key()
	v.tester.Frame()
}

// The master card's header says what the switch is for; the switch row
// says something else. The installed card's header carries its name and
// description, and its switch row carries the facts about it.
func TestPluginsCardsHaveUnifiedHeaders(t *testing.T) {
	host := &pagePluginHost{
		config: plugins.Config{Enabled: true},
		installed: []plugins.Installed{{
			Manifest: plugins.Manifest{
				ID: "focus", Name: "Focus Mode", Version: "1.0.0", Author: "Ada",
				Description: "Dims everything but the paragraph being written.",
			},
			Enabled:  true,
			Verified: true,
		}},
		entries: []plugins.Entry{pageEntry()},
	}
	view := newPluginsView(t, host, 640, 2600)
	if err := view.refreshAll(); err != nil {
		t.Fatal(err)
	}
	texts := view.tester.Texts()
	headings := func(name string) int {
		n := 0
		for _, item := range view.tester.AccessAll() {
			if item.Role == ui.RoleHeading && item.Name == name {
				n++
			}
		}
		return n
	}
	if n := headings(locales.PluginsEnable()); n != 1 {
		t.Fatalf("the master card has %d headings: %#v", n, texts)
	}
	if n := headings("Focus Mode"); n != 1 {
		t.Fatalf("the installed card has %d headings: %#v", n, texts)
	}
	if !slices.Contains(texts, locales.PluginsRuntime()) {
		t.Fatalf("the master switch row is not distinct: %#v", texts)
	}
	if !slices.Contains(texts, pageEntry().Description) {
		t.Fatalf("the installed card has no subtitle: %#v", texts)
	}
	meta := pluginCardMeta(appsettings.PluginListing{
		Entry: pageEntry(), Version: pageEntry().Versions[0],
		Installed: true, InstalledVersion: "1.0.0",
	})
	if !slices.Contains(texts, meta) {
		t.Fatalf("the switch row is missing %q: %#v", meta, texts)
	}
	if strings.Contains(meta, "Focus Mode") || strings.Contains(meta, pageEntry().Description) {
		t.Fatalf("the switch row repeats the card: %q", meta)
	}
	if _, ok := view.tester.AccessByRole(ui.RoleHeading, locales.PluginsMore()); !ok {
		t.Fatalf("the more card has no heading: %#v", view.tester.AccessAll())
	}
}

// The more card merges the folder loader and the market entry: one card,
// a folder row, and a market row that opens the market's scope.
func TestPluginsMoreCard(t *testing.T) {
	host := &pagePluginHost{config: plugins.Config{Enabled: true}}
	view := newPluginsView(t, host, 640, 2200)
	texts := view.tester.Texts()
	for _, text := range []string{locales.PluginsMore(), locales.PluginsMoreDescription(),
		locales.PluginsFolder(), locales.PluginsLoad(), locales.PluginsMarketBrowse()} {
		if !slices.Contains(texts, text) {
			t.Fatalf("the more card is missing %q: %v", text, texts)
		}
	}
	headings := 0
	for _, item := range view.tester.AccessAll() {
		if item.Role == ui.RoleHeading && item.Name == locales.PluginsMore() {
			headings++
		}
	}
	if headings != 1 {
		t.Fatalf("the more card has %d headings", headings)
	}
	view.openMarket(t)
	if view.scope != pluginMarketScope {
		t.Fatalf("the market row opened %q", view.scope)
	}
	if !slices.Contains(view.tester.Texts(), locales.PluginsMarketDescription()) {
		t.Fatalf("the market scope is missing its description: %v", view.tester.Texts())
	}
	if _, ok := view.tester.AccessByRole(ui.RoleTextField, locales.PluginsFolder()); ok {
		t.Fatal("the market scope draws the folder field")
	}
}

// The market scope lists what the sources offer, filtered by the field's
// own words, each with its install and its way to its scope.
func TestPluginsMarketScope(t *testing.T) {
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
	view := newPluginsView(t, host, 640, 3200)
	if err := view.refreshAll(); err != nil {
		t.Fatal(err)
	}
	view.openMarket(t)
	if view.scope != pluginMarketScope {
		t.Fatalf("market scope = %q", view.scope)
	}
	tester := view.tester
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
	for _, hidden := range []string{locales.PluginsEnable(), locales.PluginsMore(), locales.PluginsFolder()} {
		if tester.HasText(hidden) {
			t.Fatalf("the market still shows the category's %q: %#v", hidden, tester.Texts())
		}
	}
	if _, ok := tester.AccessByRole(ui.RoleTextField, locales.PluginsFolder()); ok {
		t.Fatal("the market draws the developer folder field")
	}
	assertNoBack(t, tester)
	shootPlugins(t, tester, "plugins-market")

	view.state.Query = "canvas"
	tester.Frame()
	if !tester.HasText("Canvas Bridge") {
		t.Fatalf("the canvas card is missing: %#v", tester.Texts())
	}
	for _, hidden := range []string{"Focus Mode", "Outline", locales.PluginsEnable(), locales.PluginsMore()} {
		if tester.HasText(hidden) {
			t.Fatalf("the query did not narrow %q: %#v", hidden, tester.Texts())
		}
	}
	shootPlugins(t, tester, "plugins-market-search")
	view.state.Query = "nothing here"
	tester.Frame()
	if !tester.HasText(locales.PluginsMarketNoMatches()) {
		t.Fatalf("no empty result for the words: %#v", tester.Texts())
	}
}

// A plugin's scope is its heading over its about, README, access, options
// and services cards, reached by its card's row.
func TestPluginsPluginScope(t *testing.T) {
	before := manifest.Plugins
	manifest.Plugins = []*policy.Policy{focusPagePolicy()}
	t.Cleanup(func() { manifest.Plugins = before })

	homepage := "https://example.com/focus"
	dir := t.TempDir()
	source := `export function build(host) {
  host.service({ handler: "sync", everyMs: 30000, label: "Sync now" });
}
export async function sync() {}`
	if err := os.WriteFile(filepath.Join(dir, "index.js"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	host := &pagePluginHost{
		config: plugins.Config{Enabled: true, Sources: []string{"https://plugins.example/index.json"}},
		readme: "# Focus\n\n- **Dims** the page with `focus`.",
		installed: []plugins.Installed{{
			Manifest: plugins.Manifest{
				ID: "focus", Name: "Focus Mode", Version: "1.0.0", Author: "Ada",
				License: "MIT", Homepage: homepage, Entry: "index.js",
				Description: "Dims everything but the paragraph being written.",
				AuthorURL:   "https://ada.example", FundingURL: "https://fund.example/ada",
			},
			Enabled:  true,
			Verified: true,
			Dir:      dir,
			Granted:  plugins.Capabilities{Network: []string{"api.example.com"}, Storage: true},
		}},
		entries: []plugins.Entry{pageEntry()},
	}
	view := newPluginsView(t, host, 640, 4000)
	var changes []appsettings.Change
	apply := view.state.Apply
	view.state.Apply = func(change appsettings.Change) {
		changes = append(changes, change)
		apply(change)
	}
	if err := view.refreshAll(); err != nil {
		t.Fatal(err)
	}
	view.openPlugin(t, "Focus Mode")
	if !strings.HasPrefix(view.scope, pluginScopePrefix) || !strings.Contains(view.scope, "focus@") {
		t.Fatalf("plugin scope = %q", view.scope)
	}
	tester := view.tester
	for _, text := range []string{
		"Focus Mode", pageEntry().Description,
		locales.PluginsAbout(), locales.PluginsActions(), locales.PluginsLinks(),
		locales.PluginsReadme(), locales.PluginsReadmeDescription(),
		"Dims the page with focus.",
		locales.PluginsAccess(), locales.PluginsGrantedNetwork("api.example.com"), locales.PluginsGrantedStorage(),
		locales.PluginsOptions(), locales.PluginsOptionsDescription(), "Mode", "Focus mode", "Token",
		locales.PluginsServices(), locales.PluginsServicesDescription(), locales.PluginsRunNow(),
		locales.PluginsDonate(), locales.PluginsBy("Ada"),
	} {
		if !tester.HasText(text) {
			t.Fatalf("missing scope text %q in %#v", text, tester.Texts())
		}
	}
	for _, raw := range []string{"# Focus", "**Dims**", "`focus`"} {
		for _, text := range tester.Texts() {
			if strings.Contains(text, raw) {
				t.Fatalf("the README shows %q as written: %q", raw, text)
			}
		}
	}
	for _, name := range []string{locales.PluginsAbout(), locales.PluginsReadme(),
		locales.PluginsAccess(), locales.PluginsOptions(), locales.PluginsServices()} {
		if _, ok := tester.AccessByRole(ui.RoleHeading, name); !ok {
			t.Fatalf("%s is not a card heading: %#v", name, tester.AccessAll())
		}
	}
	if _, ok := tester.AccessByRole(ui.RoleButton, locales.PluginsAccess()); ok {
		t.Fatal("access is still a separate page action")
	}
	if _, ok := tester.AccessByRole(ui.RoleButton, locales.PluginsOptions()); ok {
		t.Fatal("options are still a separate page action")
	}
	if _, ok := tester.AccessByRole(ui.RoleTextField, "Token"); !ok {
		t.Fatalf("the secret option has no field: %#v", tester.AccessAll())
	}
	for _, link := range []string{locales.PluginsBy("Ada"), locales.PluginsDonate()} {
		if _, ok := tester.AccessByRole(ui.RoleLink, link); !ok {
			t.Fatalf("the scope has no %q link: %#v", link, tester.AccessAll())
		}
	}
	assertNoBack(t, tester)

	mode, ok := tester.AccessByRole(ui.RoleSwitch, "Mode")
	if !ok {
		t.Fatalf("no mode option: %#v", tester.AccessAll())
	}
	tester.ClickAt(mode.Bounds.X+mode.Bounds.W/2, mode.Bounds.Y+mode.Bounds.H/2)
	tester.Frame()
	if !slices.ContainsFunc(changes, func(change appsettings.Change) bool {
		return change.Kind == appsettings.ChangePolicy && change.Option == "js.focus.mode"
	}) {
		t.Fatalf("the option did not reach the settings: %#v", changes)
	}
	if err := tester.Click(locales.PluginsRunNow()); err != nil {
		t.Fatalf("no run action: %v", err)
	}
	tester.Frame()
	if !slices.ContainsFunc(changes, func(change appsettings.Change) bool {
		return change.Kind == appsettings.ChangePluginRun && change.PluginService == "sync"
	}) {
		t.Fatalf("the service did not run: %#v", changes)
	}
	shootPlugins(t, tester, "plugin-detail")
}

func assertNoBack(t *testing.T, tester *ui.Tester) {
	t.Helper()
	for _, item := range tester.AccessAll() {
		if item.Role != ui.RoleButton {
			continue
		}
		if item.Name == locales.CategoryPlugins() || item.Name == locales.PluginsMarket() ||
			strings.HasPrefix(item.Name, "Back ") || item.Name == "Back" {
			t.Fatalf("a back affordance stands: %q in %#v", item.Name, tester.AccessAll())
		}
	}
}

func focusPagePolicy() *policy.Policy {
	return policy.Define("js.focus", func(p *policy.P) {
		mode := policy.Bool("mode", true, policy.Label("Mode"), policy.Description("Focus mode"))
		policy.Get(p, mode)
		token := policy.Text("token", "", policy.Label("Token"), policy.Secret())
		policy.Get(p, token)
		p.Showcase(time.Second, policy.Types("Focus"))
	}, policy.Label("Focus"), policy.Description("Focus mode"))
}

// The first enable asks before it runs any plugin code. Until it is
// confirmed, the category is only the master switch: no plugin, more or
// market card, and no refresh.
func TestPluginsRiskGate(t *testing.T) {
	host := &pagePluginHost{
		config: plugins.Config{Enabled: false, Sources: []string{"https://plugins.example/index.json"}},
		installed: []plugins.Installed{{
			Manifest: plugins.Manifest{ID: "focus", Name: "Focus Mode", Version: "1.0.0", Author: "Ada"},
			Enabled:  true,
			Verified: true,
		}},
	}
	view := newPluginsView(t, host, 640, 2400)
	if sections := pluginSectionsOf(view.state, ""); len(sections) != 1 || sections[0].Key != pluginsKey {
		t.Fatalf("disabled sections = %#v, want the master alone", sections)
	}
	tester := view.tester
	for _, hidden := range []string{
		"Focus Mode", locales.PluginsEnableNamed("Focus Mode"),
		locales.PluginsMore(), locales.PluginsMarketBrowse(), locales.PluginsRefresh(),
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
	if sections := pluginSectionsOf(view.state, ""); len(sections) != 1 || sections[0].Key != pluginsKey {
		t.Fatalf("cancel showed more than the master: %#v", sections)
	}

	tester.ClickAt(master.Bounds.X+master.Bounds.W/2, master.Bounds.Y+master.Bounds.H/2)
	tester.Frame()
	if err := tester.Click(locales.PluginsRiskConfirm()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !host.config.Enabled || !view.state.Data.Plugins.Enabled {
		t.Fatal("the confirmation did not enable the host")
	}
	if tester.HasText(locales.PluginsRiskTitle()) {
		t.Fatalf("the risk survives the confirmation: %#v", tester.Texts())
	}
	if _, ok := tester.AccessByRole(ui.RoleSwitch, locales.PluginsEnableNamed("Focus Mode")); !ok {
		t.Fatalf("the plugin switch is missing once plugins are on: %#v", tester.AccessAll())
	}
	if !tester.HasText(locales.PluginsMore()) || !tester.HasText(locales.PluginsMarketBrowse()) {
		t.Fatalf("the management cards are missing once plugins are on: %#v", tester.Texts())
	}
	shootPlugins(t, tester, "plugins-risk-confirmed")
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
	view := newPluginsView(t, host, 640, 3000)
	if err := view.refreshAll(); err != nil {
		t.Fatal(err)
	}
	view.openPlugin(t, "Focus Mode")
	tester := view.tester

	update, ok := tester.AccessByRole(ui.RoleButton, locales.PluginsUpdate())
	if !ok {
		t.Fatalf("no update action: %#v", tester.AccessAll())
	}
	home, ok := tester.AccessByRole(ui.RoleLink, locales.PluginsOpenHomepage())
	if !ok {
		t.Fatalf("no homepage link: %#v", tester.AccessAll())
	}
	accent := view.state.Theme.Semantic().Surface.Inverse
	if got := tester.Image().RGBAAt(int(update.Bounds.X+5), int(update.Bounds.Y+update.Bounds.H/2)); !nearColor(got, accent) {
		t.Fatalf("the update action is not the accent: %#v, want %#v", got, accent)
	}
	if got := tester.Image().RGBAAt(int(home.Bounds.X+5), int(home.Bounds.Y+home.Bounds.H/2)); nearColor(got, accent) {
		t.Fatalf("the homepage link takes the accent: %#v", got)
	}

	tester.ClickAt(update.Bounds.X+update.Bounds.W/2, update.Bounds.Y+update.Bounds.H/2)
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

	disable, ok := tester.AccessByRole(ui.RoleButton, locales.PluginsDisableAction())
	if !ok {
		t.Fatalf("no disable action: %#v", tester.AccessAll())
	}
	tester.ClickAt(disable.Bounds.X+disable.Bounds.W/2, disable.Bounds.Y+disable.Bounds.H/2)
	tester.Frame()
	if host.installed[0].Enabled {
		t.Fatal("disable did not reach the host")
	}
	enable, ok := tester.AccessByRole(ui.RoleButton, locales.PluginsEnableAction())
	if !ok {
		t.Fatalf("no enable action after disabling: %#v", tester.AccessAll())
	}
	tester.ClickAt(enable.Bounds.X+enable.Bounds.W/2, enable.Bounds.Y+enable.Bounds.H/2)
	tester.Frame()
	if !host.installed[0].Enabled {
		t.Fatal("enable did not reach the host")
	}

	uninstall, ok := tester.AccessByRole(ui.RoleButton, locales.PluginsUninstall())
	if !ok {
		t.Fatalf("no uninstall action: %#v", tester.AccessAll())
	}
	tester.ClickAt(uninstall.Bounds.X+uninstall.Bounds.W/2, uninstall.Bounds.Y+uninstall.Bounds.H/2)
	tester.Frame()
	if len(host.installed) != 0 {
		t.Fatalf("uninstall left %#v", host.installed)
	}
	if view.scope != appsettings.Plugins.Key() {
		t.Fatalf("uninstall did not return to the management cards: %q", view.scope)
	}
	if !tester.HasText(locales.PluginsMore()) {
		t.Fatalf("the management cards are missing after uninstall: %#v", tester.Texts())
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
		entries: []plugins.Entry{
			{
				ID: "focus", Name: "Focus Mode", Author: "Ada", Repo: "https://github.com/ada/focus",
				Versions: []plugins.Version{{Version: "1.5.0", API: jsplugin.API}},
			},
			{
				ID: "canvas", Name: "Canvas Bridge", Author: "Nia",
				Versions: []plugins.Version{{Version: "0.3.0", API: jsplugin.API}},
			},
		},
	}
	view := newPluginsView(t, host, 640, 3000)
	if err := view.refreshAll(); err != nil {
		t.Fatal(err)
	}
	view.openMarket(t)
	view.openPlugin(t, "Focus Mode")
	if !view.tester.HasText("Focus") || !view.tester.HasText("Dims the page with focus.") {
		t.Fatalf("the README did not render: %#v", view.tester.Texts())
	}
	for _, raw := range []string{"# Focus", "**Dims**", "`focus`"} {
		for _, text := range view.tester.Texts() {
			if strings.Contains(text, raw) {
				t.Fatalf("the README shows %q as written: %q", raw, text)
			}
		}
	}

	view.scope = pluginMarketScope
	view.tester.Frame()
	view.openPlugin(t, "Canvas Bridge")
	if !view.tester.HasText(locales.PluginsReadmeEmpty()) {
		t.Fatalf("no README fallback: %#v", view.tester.Texts())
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

	view := &pluginsView{product: product, state: state, scope: appsettings.Plugins.Key()}
	state.Find = func(words string) { view.scope = scopeInFind(words) }
	view.tester = ui.NewTester(func(c *ui.Context) {
		state.cardsScope(view.scope, 640)(c)
	}, 680, 2200)
	view.tester.Frame()
	view.openMarket(t)

	state.Apply(appsettings.BrowsePlugins())
	select {
	case <-host.browseStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("the fetch never reached the host")
	}
	view.tester.Frame()
	if !view.tester.HasText(locales.PluginsFetching()) || !view.tester.HasText(locales.Cancel()) {
		t.Fatalf("no fetching label or cancel: %#v", view.tester.Texts())
	}
	refresh, ok := view.tester.AccessByRole(ui.RoleButton, locales.PluginsRefresh())
	if !ok || !refresh.Disabled {
		t.Fatalf("refresh while fetching = %+v", refresh)
	}
	if busy := view.tester.AccessAll(); len(busy) == 0 || !anyBusy(busy) {
		t.Fatal("the toolbar is not busy")
	}
	shootPlugins(t, view.tester, "plugins-fetching")
	if err := view.tester.Click(locales.Cancel()); err != nil {
		t.Fatal(err)
	}
	view.tester.Frame()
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
	view := newPluginsView(t, host, 640, 2400)
	tester := view.tester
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
	view := newPluginsView(t, host, 640, 2400)
	if err := view.refreshAll(); err != nil {
		t.Fatal(err)
	}
	view.openMarket(t)
	if !view.tester.HasText(locales.PluginsUnreviewed()) {
		t.Fatalf("no unreviewed badge: %#v", view.tester.Texts())
	}
	view.openPlugin(t, "Canvas Bridge")
	install, ok := view.tester.AccessByRole(ui.RoleButton, locales.PluginsInstall())
	if !ok {
		t.Fatalf("no install action: %#v", view.tester.AccessAll())
	}
	view.tester.ClickAt(install.Bounds.X+install.Bounds.W/2, install.Bounds.Y+install.Bounds.H/2)
	view.tester.Frame()
	if !view.tester.HasText(locales.PluginsAccessStorage()) || !view.tester.HasText(locales.PluginsConfirm()) {
		t.Fatalf("no capability approval: %#v", view.tester.Texts())
	}
	if err := view.tester.Click(locales.PluginsConfirm()); err != nil {
		t.Fatal(err)
	}
	view.tester.Frame()
	if len(host.installed) != 1 || !host.installed[0].Granted.Storage {
		t.Fatalf("installed = %#v", host.installed)
	}
	if !view.tester.HasText(locales.PluginsInstalledBadge()) {
		t.Fatalf("no installed badge after install: %#v", view.tester.Texts())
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
	view := newPluginsView(t, host, 640, 2400)
	if err := view.refreshAll(); err != nil {
		t.Fatal(err)
	}
	view.openMarket(t)
	install, ok := view.tester.AccessByRole(ui.RoleButton, locales.PluginsInstall())
	if !ok {
		t.Fatalf("no install action: %#v", view.tester.AccessAll())
	}
	view.tester.ClickAt(install.Bounds.X+install.Bounds.W/2, install.Bounds.Y+install.Bounds.H/2)
	view.tester.Frame()
	if !view.tester.HasText(locales.PluginsAccessStorage()) || !view.tester.HasText(locales.PluginsConfirm()) {
		t.Fatalf("no capability approval in the market: %#v", view.tester.Texts())
	}
	if err := view.tester.Click(locales.PluginsConfirm()); err != nil {
		t.Fatal(err)
	}
	view.tester.Frame()
	if len(host.installed) != 1 || !host.installed[0].Granted.Storage {
		t.Fatalf("installed = %#v", host.installed)
	}
	if !view.tester.HasText(locales.PluginsInstalledBadge()) {
		t.Fatalf("no installed badge after the market install: %#v", view.tester.Texts())
	}
	if view.tester.HasText(locales.PluginsAccessStorage()) || view.tester.HasText(locales.PluginsConfirm()) {
		t.Fatalf("the approval survives the install: %#v", view.tester.Texts())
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
	view := newPluginsView(t, host, 640, 2400)
	if err := view.refreshAll(); err != nil {
		t.Fatal(err)
	}
	if !view.tester.HasText(locales.PluginsUpdate()) || !view.tester.HasText(locales.PluginsDetails()) {
		t.Fatalf("missing badges: %#v", view.tester.Texts())
	}
	view.openPlugin(t, "Focus")
	update, ok := view.tester.AccessByRole(ui.RoleButton, locales.PluginsUpdate())
	if !ok {
		t.Fatalf("no update action: %#v", view.tester.AccessAll())
	}
	view.tester.ClickAt(update.Bounds.X+update.Bounds.W/2, update.Bounds.Y+update.Bounds.H/2)
	view.tester.Frame()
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
