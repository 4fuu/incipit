package settings

import (
	"bytes"
	"context"
	"errors"
	"image"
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
	"github.com/caelyreth/incipit/internal/ui/theme"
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
	readmeErr   error
	previewErr  error
	browseErr   error
	discoverErr error
	// browseGate holds a fetch open, so a test can draw the page while
	// the network is still out.
	browseGate    chan struct{}
	browseStarted chan struct{}
	checkUpdate   func(context.Context, plugins.Entry) (plugins.Entry, error)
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

func (f *pagePluginHost) FetchREADME(context.Context, string) (string, error) {
	return f.readme, f.readmeErr
}

func (f *pagePluginHost) CheckUpdate(ctx context.Context, entry plugins.Entry) (plugins.Entry, error) {
	return f.checkUpdate(ctx, entry)
}

func (f *pagePluginHost) Discover(context.Context, bool) ([]plugins.Entry, error) {
	return f.discovered, f.discoverErr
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
// management cards with their dialogs.
type pluginsView struct {
	product *appsettings.State
	state   *State
	tester  *ui.Tester
}

func newPluginsView(t *testing.T, host plugins.Service, width, height int) *pluginsView {
	t.Helper()
	product, state := pluginsPage(t, host)
	view := &pluginsView{product: product, state: state}
	view.tester = ui.NewTester(state.pluginCards(float32(width)), width+40, height)
	view.tester.Frame()
	return view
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
	for range 2 {
		if _, ok := v.tester.AccessByRole(ui.RoleButton, locales.Close()); !ok {
			return
		}
		clickPluginButton(t, v.tester, locales.Close())
	}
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

func pluginSectionsOf(state *State, words string) []Section {
	var out []Section
	for _, sec := range state.Sections(words) {
		if sec.Category == appsettings.Plugins {
			out = append(out, sec)
		}
	}
	return out
}

// The Plugins category's management cards are the master switch, one card
// per installed plugin, and the one card that loads a folder or opens the
// market.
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
	tester := view.tester
	for _, text := range []string{
		locales.PluginsEnable(), locales.PluginsEnableDescription(), locales.PluginsRuntime(), locales.PluginsEnabledCount(1),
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
	headings := map[string]int{}
	fields, menus := 0, 0
	for _, item := range tester.AccessAll() {
		switch item.Role {
		case ui.RoleHeading:
			headings[item.Name]++
		case ui.RoleTextField:
			fields++
		case ui.RoleMenuButton:
			menus++
		}
	}
	if fields != 0 || menus != 0 {
		t.Fatalf("the page still draws a custom search or sort: %d fields, %d menus", fields, menus)
	}
	for _, name := range []string{locales.PluginsEnable(), "Focus Mode", locales.PluginsMore()} {
		if headings[name] != 1 {
			t.Fatalf("%q has %d headings", name, headings[name])
		}
	}
	for _, text := range tester.Texts() {
		if strings.Contains(text, locales.PluginsBy("Ada")) && (strings.Contains(text, "Focus Mode") || strings.Contains(text, pageEntry().Description)) {
			t.Fatalf("metadata repeats the card header: %q", text)
		}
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
	v.tester.Key(0, ui.KeyEscape)
	v.tester.Frame()
}

func TestPluginsMarketDialog(t *testing.T) {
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
	view := newPluginsView(t, host, 960, 780)
	view.openMarket(t)
	tester := view.tester
	for _, text := range []string{
		locales.PluginsMarket(),
		"Focus Mode", "Canvas Bridge", "Outline",
		locales.PluginsInstalledBadge(), locales.PluginsUpdate(),
		locales.PluginsUnreviewed(), locales.PluginsRefresh(),
	} {
		if !tester.HasText(text) {
			t.Fatalf("the market is missing %q in %#v", text, tester.Texts())
		}
	}
	var previous ui.Rect
	for _, name := range []string{"Focus Mode", "Canvas Bridge", "Outline"} {
		card, ok := tester.AccessByRole(ui.RoleButton, locales.PluginsOpenNamed(name))
		if !ok || (previous.W > 0 && (card.Bounds.Y != previous.Y || card.Bounds.X <= previous.X)) {
			t.Fatalf("%s is not the next card on the same row: %+v after %+v", name, card.Bounds, previous)
		}
		previous = card.Bounds
	}
	search, ok := tester.AccessByRole(ui.RoleTextField, locales.Search())
	close, closeOK := tester.AccessByRole(ui.RoleButton, locales.Close())
	if !ok || !closeOK || abs(int(search.Bounds.Y+search.Bounds.H/2-close.Bounds.Y-close.Bounds.H/2)) > 2 {
		t.Fatalf("the search and close controls are not in the same header: %+v and %+v", search.Bounds, close.Bounds)
	}
	assertNoBack(t, tester)
	shootPlugins(t, tester, "plugins-market")

	tester.ClickAt(search.Bounds.X+search.Bounds.W/2, search.Bounds.Y+search.Bounds.H/2)
	tester.Type("canvas")
	tester.Frame()
	if _, ok := tester.AccessByRole(ui.RoleButton, locales.PluginsOpenNamed("Canvas Bridge")); !ok {
		t.Fatalf("the canvas card is missing: %#v", tester.Texts())
	}
	if _, ok := tester.AccessByRole(ui.RoleButton, locales.PluginsOpenNamed("Outline")); ok {
		t.Fatal("the market search did not filter out Outline")
	}
	shootPlugins(t, tester, "plugins-market-search")
	view.openPlugin(t, "Canvas Bridge")
	if _, ok := tester.AccessByRole(ui.RoleDialog, "Canvas Bridge"); !ok {
		t.Fatal("the card did not open its detail dialog")
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if search, ok := tester.AccessByRole(ui.RoleTextField, locales.Search()); !ok || search.Value != "canvas" {
		t.Fatalf("Escape did not return to the filtered market: %+v", search)
	}
	if _, ok := tester.AccessByRole(ui.RoleButton, locales.PluginsOpenNamed("Outline")); ok {
		t.Fatal("closing the detail cleared the market filter")
	}
	view.state.pluginSearch = "nothing here"
	tester.Frame()
	if !tester.HasText(locales.PluginsMarketNoMatches()) {
		t.Fatalf("no empty result for the words: %#v", tester.Texts())
	}
	clickPluginButton(t, tester, locales.Close())
	if _, ok := tester.AccessByRole(ui.RoleButton, locales.ChooseFolder()); !ok {
		t.Fatal("closing the market did not return to management")
	}
}

// A plugin's scope is its heading over its about, README, access, options
// and services cards, reached by its card's row.
func TestPluginsDetailDialog(t *testing.T) {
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
	view := newPluginsView(t, host, 960, 980)
	var changes []appsettings.Change
	var run *PluginServiceRun
	var logText, exported string
	view.state.PluginLog = func(id string) string {
		if id == "focus" {
			return logText
		}
		return ""
	}
	view.state.ExportPluginLog = func(id string) { exported = id }
	view.state.PluginRun = func(id, handler string) *PluginServiceRun {
		if id == "focus" && handler == "sync" {
			return run
		}
		return nil
	}
	apply := view.state.Apply
	view.state.Apply = func(change appsettings.Change) {
		changes = append(changes, change)
		if change.Kind == appsettings.ChangePluginRun {
			run = &PluginServiceRun{Running: true}
		}
		apply(change)
	}
	if err := view.refreshAll(); err != nil {
		t.Fatal(err)
	}
	view.openPlugin(t, "Focus Mode")
	tester := view.tester
	if _, ok := tester.AccessByRole(ui.RoleDialog, "Focus Mode"); !ok {
		t.Fatal("the installed plugin did not open a detail dialog")
	}
	for _, text := range []string{
		"Focus Mode", pageEntry().Description,
		locales.PluginsAbout(), locales.PluginsLinks(),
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
	for _, name := range []string{locales.PluginsAbout(),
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

	overview, _ := tester.AccessByRole(ui.RoleHeading, locales.PluginsAbout())
	readme, ok := tester.Find("Dims the page with focus.")
	if !ok || readme.X <= overview.Bounds.X+overview.Bounds.W || tester.HasText(locales.PluginsReadme()) {
		t.Fatalf("README should be directly alongside the overview, without a heading: %+v", readme)
	}
	tester.Scroll(overview.Bounds.X+20, overview.Bounds.Y+100, 0, 350)
	tester.Advance(time.Second)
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
	tester.Scroll(overview.Bounds.X+20, overview.Bounds.Y+100, 0, 850)
	tester.Advance(time.Second)
	shootPlugins(t, tester, "plugin-detail")
	if err := tester.Click(locales.PluginsRunNow()); err != nil {
		t.Fatalf("no run action: %v", err)
	}
	tester.Frame()
	if !slices.ContainsFunc(changes, func(change appsettings.Change) bool {
		return change.Kind == appsettings.ChangePluginRun && change.PluginService == "sync"
	}) {
		t.Fatalf("the service did not run: %#v", changes)
	}
	if !tester.HasText(locales.PluginsServiceRunning()) {
		t.Fatalf("the pending run is not shown: %#v", tester.Texts())
	}
	count := len(changes)
	_ = tester.Click(locales.PluginsRunNow())
	if len(changes) != count {
		t.Fatal("a second click dispatched another run while the service was busy")
	}
	shootPlugins(t, tester, "plugin-service-running")
	run = &PluginServiceRun{}
	tester.Frame()
	if !tester.HasText(locales.PluginsServiceSucceeded()) || tester.HasText(locales.PluginsServiceRunning()) {
		t.Fatalf("the completed run is not shown: %#v", tester.Texts())
	}
	shootPlugins(t, tester, "plugin-service-succeeded")
	if err := tester.Click(locales.PluginsRunNow()); err != nil || len(changes) != count+1 {
		t.Fatalf("the service could not be run again after completion: %v", err)
	}
	run = &PluginServiceRun{Err: errors.New("Connection refused by the remote server")}
	logText = strings.Repeat("14:31:52  sync: Completed successfully\n", 32) + "14:32:07  sync: Run failed: " + run.Err.Error()
	tester.Frame()
	if !tester.HasText("Run failed: Connection refused by the remote se…") || tester.HasText(locales.PluginsServiceSucceeded()) {
		t.Fatalf("the failed run is not shown: %#v", tester.Texts())
	}
	shootPlugins(t, tester, "plugin-service-failed")
	clickPluginButton(t, tester, locales.PluginsCopyError())
	if got := tester.Clipboard(); got != run.Err.Error() {
		t.Fatalf("clipboard = %q, want the complete error", got)
	}
	if region, ok := tester.Find("Sync now"); ok {
		tester.Scroll(region.X+5, region.Y+5, 0, 1500)
		tester.Advance(time.Second)
	}
	shootPlugins(t, tester, "plugin-log-entry")
	clickPluginButton(t, tester, locales.PluginsViewLog())
	if !tester.HasText(logText) || view.state.pluginLogScroll.MaxY <= 0 {
		t.Fatalf("the plugin log is missing full text or scrolling: %v", tester.Texts())
	}
	logText += "\n14:32:35  sync: Completed successfully"
	tester.Frame()
	if scroll := view.state.pluginLogScroll; scroll.Y != scroll.MaxY {
		t.Fatalf("new entries should follow the bottom, scroll = %+v", scroll)
	}
	shootPlugins(t, tester, "plugin-log-view")
	clickPluginButton(t, tester, locales.Export())
	if exported != "focus" {
		t.Fatalf("exported plugin %q, want focus", exported)
	}
	clickPluginButton(t, tester, locales.Back())
	clickPluginButton(t, tester, locales.Close())
	if _, ok := tester.AccessByRole(ui.RoleButton, locales.ChooseFolder()); !ok {
		t.Fatal("closing an installed plugin's detail did not return to management")
	}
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

	master, ok := tester.AccessByRole(ui.RoleSwitch, locales.PluginsRuntime())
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

func TestPluginsDetailCheckUpdate(t *testing.T) {
	entry := pageEntry()
	entry.Origin, entry.Source = "https://plugins.example/index.json", plugins.SourceRegistry
	entry.Versions = []plugins.Version{{Version: "1.5.0", API: jsplugin.API}}
	other := entry
	other.Origin = "https://other.example/index.json"
	other.Versions = []plugins.Version{{Version: "8.0.0", API: jsplugin.API}}
	requests := make(chan plugins.Entry, 1)
	type reply struct {
		entry plugins.Entry
		err   error
	}
	replies := make(chan reply, 1)
	host := &pagePluginHost{
		config: plugins.Config{Enabled: true}, entries: []plugins.Entry{entry, other},
		installed: []plugins.Installed{{
			Manifest: plugins.Manifest{ID: entry.ID, Name: entry.Name, Version: "1.5.0"},
			Origin:   entry.Origin, Enabled: true, Verified: true,
		}},
		checkUpdate: func(ctx context.Context, entry plugins.Entry) (plugins.Entry, error) {
			requests <- entry
			select {
			case result := <-replies:
				return result.entry, result.err
			case <-ctx.Done():
				return plugins.Entry{}, ctx.Err()
			}
		},
	}
	view := newPluginsView(t, host, 720, 680)
	if err := view.refreshAll(); err != nil {
		t.Fatal(err)
	}
	view.openPlugin(t, entry.Name)
	tester := view.tester
	delivered := make(chan appsettings.Change, 1)
	view.product.Deliver = func(change appsettings.Change) { delivered <- change }
	begin := func() {
		t.Helper()
		clickPluginButton(t, tester, locales.PluginsCheckUpdate())
		select {
		case got := <-requests:
			if got.ID != entry.ID || got.Origin != entry.Origin {
				t.Fatalf("checked %s from %s", got.ID, got.Origin)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("update check did not reach the host")
		}
		if !tester.HasText(locales.PluginsCheckingUpdate()) || !tester.HasText(locales.Cancel()) {
			t.Fatal("check has no progress label or cancel button")
		}
		if _, ok := tester.AccessByRole(ui.RoleButton, locales.PluginsCheckUpdate()); ok {
			t.Fatal("can start another check while checking")
		}
	}
	finish := func(result reply) {
		t.Helper()
		replies <- result
		select {
		case change := <-delivered:
			view.state.Apply(change)
			tester.Frame()
		case <-time.After(2 * time.Second):
			t.Fatal("no update check result")
		}
	}
	shootPlugins(t, tester, "plugin-update-ready")
	begin()
	shootPlugins(t, tester, "plugin-update-checking")
	finish(reply{entry: entry})
	if !tester.HasText(locales.PluginsNoCompatibleUpdate()) {
		t.Fatal("no result after checking the installed version")
	}
	shootPlugins(t, tester, "plugin-update-current")
	begin()
	finish(reply{err: errors.New("Service unavailable")})
	if !tester.HasText(locales.PluginsCheckUpdateFailed()) || tester.HasText(locales.PluginsNoCompatibleUpdate()) {
		t.Fatal("failed check was not distinguished from no compatible update")
	}
	shootPlugins(t, tester, "plugin-update-error")
	begin()
	updated := entry
	updated.Versions = []plugins.Version{{Version: "3.0.0", API: jsplugin.API + 1}, {Version: "1.6.0", API: jsplugin.API}}
	finish(reply{entry: updated})
	if _, ok := tester.AccessByRole(ui.RoleButton, locales.PluginsUpdate()); !ok {
		t.Fatalf("compatible update not offered: %#v", tester.Texts())
	}
	if installed := host.installed[0].Manifest.Version; installed != "1.5.0" {
		t.Fatalf("checking installed %s without approval", installed)
	}
	if detail := view.state.Data.Plugins.Details[view.state.pluginDetail]; detail.Release.Version != "1.6.0" {
		t.Fatalf("offered version = %s", detail.Release.Version)
	}
	shootPlugins(t, tester, "plugin-update-available")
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
	for _, action := range []string{locales.PluginsDisableAction(), locales.PluginsUninstall()} {
		button, ok := tester.AccessByRole(ui.RoleButton, action)
		if !ok || button.Bounds.Y != update.Bounds.Y || button.Bounds.X <= update.Bounds.X {
			t.Fatalf("%q is not in the action row beside update: %+v", action, button.Bounds)
		}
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
	if _, ok := tester.AccessByRole(ui.RoleButton, locales.PluginsUpdate()); ok {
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
	title := locales.PluginsUninstallTitle("Focus Mode")
	if _, ok := tester.AccessByRole(ui.RoleAlertDialog, title); !ok || len(host.installed) != 1 {
		t.Fatal("the trash button must ask before removing the plugin")
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if _, ok := tester.AccessByRole(ui.RoleDialog, "Focus Mode"); !ok || len(host.installed) != 1 {
		t.Fatal("dismissing uninstall must leave the installed plugin and its detail open")
	}
	clickPluginButton(t, tester, locales.PluginsUninstall())
	clickPluginButton(t, tester, locales.Cancel())
	if len(host.installed) != 1 {
		t.Fatal("cancel uninstalled the plugin")
	}
	clickPluginButton(t, tester, locales.PluginsUninstall())
	clickPluginButton(t, tester, locales.PluginsUninstall())
	if len(host.installed) != 0 {
		t.Fatalf("uninstall left %#v", host.installed)
	}
	if _, ok := tester.AccessByRole(ui.RoleDialog, "Focus Mode"); ok {
		t.Fatal("uninstall did not close the detail dialog")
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
		readme: "# Focus\n\n- **Dims** the page with `focus`.\n\nRead the [**setup** guide](docs/setup.md#quick) to start.\n\n" +
			"| Option | Default |\n| :--- | ---: |\n| Opacity | 70% |\n\n[Unsafe link](file:///etc/example)",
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
	view := newPluginsView(t, host, 960, 780)
	if err := view.refreshAll(); err != nil {
		t.Fatal(err)
	}
	view.openMarket(t)
	delivered := make(chan appsettings.Change, 1)
	view.product.Deliver = func(change appsettings.Change) { delivered <- change }
	view.openPlugin(t, "Focus Mode")
	if _, ok := view.tester.AccessByRole(ui.RoleProgress, locales.PluginsReadmeLoading()); !ok || view.tester.HasText(locales.PluginsReadmeEmpty()) {
		t.Fatal("a pending README must show a spinner instead of the empty state")
	}
	select {
	case result := <-delivered:
		view.state.Apply(result)
	case <-time.After(2 * time.Second):
		t.Fatal("the README was not delivered")
	}
	view.tester.Frame()
	if _, ok := view.tester.AccessByRole(ui.RoleProgress, locales.PluginsReadmeLoading()); ok {
		t.Fatal("README is still busy after delivery")
	}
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

	link, ok := view.tester.AccessByRole(ui.RoleLink, "setup guide")
	if !ok {
		t.Fatalf("README link is absent: %#v", view.tester.AccessAll())
	}
	view.tester.ClickAt(link.Bounds.X+link.Bounds.W/2, link.Bounds.Y+link.Bounds.H/2)
	if got := view.tester.OpenedURLs(); !slices.Equal(got, []string{"https://github.com/ada/focus/blob/HEAD/docs/setup.md#quick"}) {
		t.Fatalf("README link opened %v", got)
	}
	if _, ok := view.tester.AccessByRole(ui.RoleLink, "Unsafe link"); ok {
		t.Fatal("a local file must not become a link")
	}
	left, leftOK := view.tester.Find("Option")
	right, rightOK := view.tester.Find("Default")
	value, valueOK := view.tester.Find("70%")
	if !leftOK || !rightOK || !valueOK || right.X <= left.X || left.Y != right.Y || value.Y <= right.Y || value.X < right.X {
		t.Fatalf("table headers and cells are not arranged into columns: %v %v %v", left, right, value)
	}

	clickPluginButton(t, view.tester, locales.Close())
	view.openPlugin(t, "Canvas Bridge")
	if !view.tester.HasText(locales.PluginsReadmeEmpty()) {
		t.Fatalf("no README fallback: %#v", view.tester.Texts())
	}
}

func TestPluginReadmePreviewRendersImages(t *testing.T) {
	const raw = `[![Build badge](https://badges.example/build.svg)](https://ci.example/build)

<p><img src="assets/preview.png" alt="Preview screenshot"></p>

![Missing image](assets/missing.png)`
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 600, 160))); err != nil {
		t.Fatal(err)
	}
	fetched := make(chan string, 8)
	fetch := func(_ context.Context, target string) ([]byte, error) {
		fetched <- target
		switch target {
		case "https://badges.example/build.svg":
			return []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="76" height="20"><rect width="76" height="20" fill="#272"/></svg>`), nil
		case "https://raw.githubusercontent.com/ada/focus/HEAD/assets/preview.png":
			return picture.Bytes(), nil
		default:
			return nil, errors.New("image missing")
		}
	}
	tester := ui.NewTester(func(c *ui.Context) {
		pluginReadmePreview(c, "readme", "https://github.com/ada/focus", raw, theme.Theme{}, theme.DefaultUIFontSize, 380, fetch)
	}, 380, 250)
	deadline := time.Now().Add(2 * time.Second)
	for {
		tester.Frame()
		if img, ok := tester.AccessByRole(ui.RoleImage, "Preview screenshot"); ok {
			if img.Bounds.W < 300 || img.Bounds.W > 380 || img.Bounds.W/img.Bounds.H < 3.70 || img.Bounds.W/img.Bounds.H > 3.80 {
				t.Fatalf("screenshot didn't scale to fit with its aspect ratio: %+v", img.Bounds)
			}
			if _, ok := tester.AccessByRole(ui.RoleImage, "Build badge"); ok {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("README pictures did not render: %#v", tester.AccessAll())
		}
		time.Sleep(time.Millisecond)
	}
	if !tester.HasText("Missing image") || len(fetched) != 3 {
		t.Fatalf("image fallback or fetch deduplication failed: %v", tester.Texts())
	}
	badge, ok := tester.AccessByRole(ui.RoleLink, "Build badge")
	if !ok {
		t.Fatal("the linked badge has no link role")
	}
	tester.ClickAt(badge.Bounds.X+badge.Bounds.W/2, badge.Bounds.Y+badge.Bounds.H/2)
	if got := tester.OpenedURLs(); !slices.Equal(got, []string{"https://ci.example/build"}) {
		t.Fatalf("linked badge opened %v", got)
	}
}

func TestPluginsMarketShowsScanWarningsWithoutLosingResults(t *testing.T) {
	host := &pagePluginHost{config: plugins.Config{Enabled: true}, discoverErr: errors.New("Service unavailable")}
	view := newPluginsView(t, host, 960, 760)
	view.openMarket(t)
	tester := view.tester
	if !tester.HasText(locales.PluginsDiscoverFailed()) || tester.HasText(locales.PluginsMarketEmpty()) {
		t.Fatalf("a failed scan looks empty: %v", tester.Texts())
	}
	shootPlugins(t, tester, "market-scan-failed")
	host.discovered = []plugins.Entry{pageCanvas()}
	host.discoverErr = plugins.ErrDiscoveryIncomplete
	clickPluginButton(t, tester, locales.PluginsRefresh())
	if !tester.HasText(locales.PluginsDiscoverIncomplete()) || !tester.HasText("Canvas Bridge") {
		t.Fatalf("partial results or warning missing: %v", tester.Texts())
	}
	shootPlugins(t, tester, "market-scan-partial")
	host.discovered = nil
	host.discoverErr = errors.New("GitHub rate limit")
	clickPluginButton(t, tester, locales.PluginsRefresh())
	if !tester.HasText(locales.PluginsDiscoverFailed()) || !tester.HasText("Canvas Bridge") {
		t.Fatalf("a failed rescan removed existing results: %v", tester.Texts())
	}
	shootPlugins(t, tester, "market-scan-retained")
	host.discoverErr = nil
	clickPluginButton(t, tester, locales.PluginsRefresh())
	if !tester.HasText(locales.PluginsMarketEmpty()) || tester.HasText("Canvas Bridge") {
		t.Fatalf("complete empty result failed to replace old results: %v", tester.Texts())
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

	view := &pluginsView{product: product, state: state, tester: ui.NewTester(state.pluginCards(640), 680, 800)}
	view.tester.Frame()
	view.openMarket(t)

	select {
	case <-host.browseStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("the fetch never reached the host")
	}
	view.tester.Frame()
	if !view.tester.HasText(locales.PluginsFetching()) || !view.tester.HasText(locales.Cancel()) {
		t.Fatalf("no fetching label or cancel: %#v", view.tester.Texts())
	}
	if refresh, ok := view.tester.AccessByRole(ui.RoleButton, locales.PluginsRefresh()); ok && !refresh.Disabled {
		t.Fatalf("refresh still active while fetching = %+v", refresh)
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
	view.management(t)
	view.openMarket(t)
	if product.Data().Plugins.Loading {
		t.Fatal("reopening the market restarted the cancelled fetch")
	}
	clickPluginButton(t, view.tester, locales.PluginsRefresh())
	select {
	case result := <-delivered:
		state.Apply(result)
		view.tester.Frame()
	case <-time.After(2 * time.Second):
		t.Fatal("manual refresh did not complete")
	}
	if !view.tester.HasText("Focus Mode") {
		t.Fatal("manual refresh did not show the fetched plugin")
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
	if _, ok := tester.AccessByRole(ui.RoleTextField, locales.PluginsFolder()); ok {
		t.Fatal("the developer path is still editable")
	}
	if load, ok := tester.AccessByRole(ui.RoleButton, locales.PluginsLoad()); !ok || !load.Disabled {
		t.Fatal("load must wait for a folder selection")
	}
	view.state.ChoosePluginFolder = func(current string, selected func(string)) {
		if current != "" {
			t.Fatalf("the initial choice should not have a directory: %q", current)
		}
		selected("/tmp/local plugin")
	}
	clickPluginButton(t, tester, locales.ChooseFolder())
	if !tester.HasText("/tmp/local plugin") {
		t.Fatal("the selected folder is not shown")
	}
	if err := tester.Click(locales.PluginsLoad()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if len(host.installed) != 1 || host.installed[0].Manifest.ID != "local" {
		t.Fatalf("loaded = %#v", host.installed)
	}
}

func TestPluginsPageApproval(t *testing.T) {
	entry := pageCanvas()
	entry.Versions[0].Capabilities.Storage = true
	host := &pagePluginHost{
		config:  plugins.Config{Enabled: true, Sources: []string{"https://plugins.example/index.json"}},
		entries: []plugins.Entry{entry},
	}
	view := newPluginsView(t, host, 640, 2400)
	if err := view.refreshAll(); err != nil {
		t.Fatal(err)
	}
	view.openMarket(t)
	if !view.tester.HasText(locales.PluginsUnreviewed()) {
		t.Fatalf("no unreviewed badge: %#v", view.tester.Texts())
	}
	view.openPlugin(t, entry.Name)
	install, ok := view.tester.AccessByRole(ui.RoleButton, locales.PluginsInstall())
	if !ok {
		t.Fatalf("no install action: %#v", view.tester.AccessAll())
	}
	close, _ := view.tester.AccessByRole(ui.RoleButton, locales.Close())
	if install.Bounds.Y <= close.Bounds.Y+close.Bounds.H || install.Bounds.X >= close.Bounds.X {
		t.Fatalf("install is not in the left action area: %+v", install.Bounds)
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
	if view.tester.HasText(locales.PluginsConfirm()) {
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
