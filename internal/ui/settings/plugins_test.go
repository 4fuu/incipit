package settings

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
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
	if err := tester.Click(name); err != nil {
		t.Fatal(err)
	}
	tester.Advance(time.Second)
	tester.Frame()
}

func TestPluginsPageIsOneCardWithGrid(t *testing.T) {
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
	sections := state.Sections("")
	var pluginsSections []Section
	for _, sec := range sections {
		if sec.Category == appsettings.Plugins {
			pluginsSections = append(pluginsSections, sec)
		}
	}
	if len(pluginsSections) != 1 || pluginsSections[0].Key != pluginsKey {
		t.Fatalf("Plugins sections = %#v, want one %q card", pluginsSections, pluginsKey)
	}
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 2200)
	tester.Frame()
	for _, text := range []string{locales.PluginsSearchPlaceholder(), locales.PluginsResultCount(3),
		locales.PluginsInstalledBadge(), locales.PluginsStars(1200), locales.PluginsUnreviewed()} {
		if !tester.HasText(text) {
			t.Fatalf("missing %q in %#v", text, tester.Texts())
		}
	}
	focus, ok := tester.Find("Focus Mode")
	if !ok {
		t.Fatal("no Focus Mode card")
	}
	canvas, ok := tester.Find("Canvas Bridge")
	if !ok {
		t.Fatal("no Canvas Bridge card")
	}
	outline, ok := tester.Find("Outline")
	if !ok {
		t.Fatal("no Outline card")
	}
	if focus.Y != canvas.Y || focus.X == canvas.X {
		t.Fatalf("the first two cards did not tile a row: focus %#v, canvas %#v", focus, canvas)
	}
	if outline.Y <= focus.Y {
		t.Fatalf("the third card did not wrap: outline %#v, focus %#v", outline, focus)
	}
	description := ""
	for _, text := range tester.Texts() {
		if strings.HasPrefix(text, "Draws a canvas beside the page") {
			description = text
		}
	}
	if description == "" || len([]rune(description)) > 201 || !strings.HasSuffix(description, "…") {
		t.Fatalf("the card description is not truncated: %q", description)
	}
	shootPlugins(t, tester, "plugins-unified-grid")
}

func testerRefresh(t *testing.T, state *State) error {
	t.Helper()
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 2200)
	tester.Frame()
	if err := tester.Click(locales.PluginsRefresh()); err != nil {
		return err
	}
	tester.Advance(time.Second)
	tester.Frame()
	return nil
}

func TestPluginsPageSearchSortAndInstalledOnly(t *testing.T) {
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
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 2200)
	tester.Frame()
	if !tester.HasText(locales.PluginsResultCount(3)) {
		t.Fatalf("no result count: %#v", tester.Texts())
	}

	state.Query = "canvas"
	tester.Frame()
	tester.Advance(200 * time.Millisecond)
	tester.Frame()
	if tester.HasText("Focus Mode") || tester.HasText("Outline") {
		t.Fatalf("the settings query did not narrow the list: %#v", tester.Texts())
	}
	if !tester.HasText("Canvas Bridge") || !tester.HasText(locales.PluginsResultCount(1)) {
		t.Fatalf("search result = %#v", tester.Texts())
	}

	state.Query = ""
	tester.Frame()
	tester.Advance(200 * time.Millisecond)
	tester.Frame()
	field, ok := tester.AccessByRole(ui.RoleTextField, locales.PluginsSearchPlaceholder())
	if !ok {
		t.Fatalf("no search field: %#v", tester.AccessAll())
	}
	tester.ClickAt(field.Bounds.X+field.Bounds.W/2, field.Bounds.Y+field.Bounds.H/2)
	tester.Type("focs")
	tester.Advance(200 * time.Millisecond)
	tester.Frame()
	if !tester.HasText("Focus Mode") || tester.HasText("Canvas Bridge") {
		t.Fatalf("typing in the card did not filter: %#v", tester.Texts())
	}
	if clear, ok := tester.AccessByRole(ui.RoleButton, locales.Clear()); ok {
		tester.ClickAt(clear.Bounds.X+clear.Bounds.W/2, clear.Bounds.Y+clear.Bounds.H/2)
	}
	tester.Frame()
	tester.Type("zzz")
	tester.Advance(200 * time.Millisecond)
	tester.Frame()
	if !tester.HasText(locales.PluginsEmptyTitle()) || !tester.HasText(locales.PluginsEmptyDescription()) {
		t.Fatalf("no empty state: %#v", tester.Texts())
	}
	if clear, ok := tester.AccessByRole(ui.RoleButton, locales.Clear()); ok {
		tester.ClickAt(clear.Bounds.X+clear.Bounds.W/2, clear.Bounds.Y+clear.Bounds.H/2)
	}
	tester.Frame()
	tester.Advance(200 * time.Millisecond)
	tester.Frame()

	state.Query = ""
	tester.Frame()
	tester.Advance(200 * time.Millisecond)
	tester.Frame()
	installedOnly, ok := tester.AccessByRole(ui.RoleSwitch, locales.PluginsInstalledOnly())
	if !ok {
		t.Fatalf("no installed-only switch: %#v", tester.AccessAll())
	}
	tester.ClickAt(installedOnly.Bounds.X+installedOnly.Bounds.W/2, installedOnly.Bounds.Y+installedOnly.Bounds.H/2)
	tester.Frame()
	if !state.Data.Plugins.InstalledOnly {
		t.Fatal("the installed-only switch did not reach the page")
	}
	if tester.HasText("Canvas Bridge") || tester.HasText("Outline") || !tester.HasText("Focus Mode") {
		t.Fatalf("installed-only = %#v", tester.Texts())
	}

	sortFace, ok := tester.AccessByRole(ui.RoleMenuButton, locales.PluginsSortMostStars())
	if !ok {
		t.Fatalf("no sort menu: %#v", tester.AccessAll())
	}
	tester.ClickAt(sortFace.Bounds.X+sortFace.Bounds.W/2, sortFace.Bounds.Y+sortFace.Bounds.H/2)
	tester.Frame()
	if err := tester.Click(locales.PluginsSortAlphabetical()); err != nil {
		t.Fatalf("sort menu = %v, menu %v", err, tester.Menu())
	}
	tester.Frame()
	if state.Data.Plugins.Sort != appsettings.PluginSortName {
		t.Fatalf("sort = %v", state.Data.Plugins.Sort)
	}
	shootPlugins(t, tester, "plugins-sorted-installed")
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
	for _, text := range []string{locales.PluginsEnable(), locales.PluginsSearchPlaceholder()} {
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
	if !tester.HasText(locales.PluginsSearchPlaceholder()) || tester.HasText(locales.PluginsReadmeEmpty()) {
		t.Fatalf("back did not return to the list: %#v", tester.Texts())
	}
	if !tester.Focused(locales.PluginsOpenNamed("Focus Mode")) {
		t.Fatal("back did not restore the selection")
	}
	openPagePlugin(t, tester, "Focus Mode")
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if !tester.HasText(locales.PluginsSearchPlaceholder()) || tester.HasText(locales.PluginsReadmeEmpty()) {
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

	if err := tester.Click(locales.PluginsBackToList()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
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
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 1900)
	tester.Frame()
	if err := tester.Click(locales.PluginsLoadFromFolder()); err != nil {
		t.Fatal(err)
	}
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
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if !tester.HasText(locales.PluginsSearchPlaceholder()) {
		t.Fatalf("Escape did not return to the list: %#v", tester.Texts())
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
	if !tester.HasText(locales.PluginsInstalledBadge()) || !tester.HasText(locales.PluginsUpdate()) {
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

func TestPluginsPageLazyBatches(t *testing.T) {
	var entries []plugins.Entry
	for i := 0; i < 30; i++ {
		entries = append(entries, plugins.Entry{
			ID: fmt.Sprintf("p%02d", i), Name: fmt.Sprintf("Plugin %02d", i),
			Versions: []plugins.Version{{Version: "1.0.0", API: jsplugin.API}},
		})
	}
	host := &pagePluginHost{
		config:  plugins.Config{Enabled: true, Sources: []string{"https://plugins.example/index.json"}},
		entries: entries,
	}
	_, state := pluginsPage(t, host)
	if err := testerRefresh(t, state); err != nil {
		t.Fatal(err)
	}
	tester := ui.NewTester(state.cards(appsettings.Plugins), 640, 5000)
	tester.Frame()
	if !tester.HasText(locales.PluginsShowMore(6)) {
		t.Fatalf("no show-more action: %#v", tester.Texts())
	}
	if tester.HasText("Plugin 24") {
		t.Fatal("the grid rendered beyond its first batch")
	}
	if err := tester.Click(locales.PluginsShowMore(6)); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !tester.HasText("Plugin 29") {
		t.Fatalf("show more did not render the rest: %#v", tester.Texts())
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
