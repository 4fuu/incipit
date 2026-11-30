package window

import (
	"encoding/json"
	"fmt"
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
	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/locales"
	"github.com/egoist/mygo/ui"
)

// writeTagsPlugin writes the bridge's tags port as a loadable plugin
// folder and returns its path.
func writeTagsPlugin(t *testing.T) string {
	t.Helper()
	source, err := os.ReadFile(filepath.Join("..", "..", "app", "jsplugin", "testdata", "tags.js"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	manifestJSON, err := json.Marshal(plugins.Manifest{
		ID: "tags", Name: "Tags JS", Version: "1.0.0", API: jsplugin.API, Entry: "index.js",
		Locales: []string{"en"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), manifestJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "locales"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "locales", "en.json"), []byte(`{"js.tags.title":"Tags JS"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.js"), source, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// writeLanguagePack writes a language pack for tag as a loadable folder,
// with the app's own keys among its words.
func writeLanguagePack(t *testing.T, id, tag string) string {
	t.Helper()
	dir := t.TempDir()
	manifestJSON, err := json.Marshal(plugins.Manifest{
		ID: id, Name: "Deutsch", Version: "1.0.0", API: jsplugin.API, Locales: []string{tag}, LanguagePack: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), manifestJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "locales"), 0o755); err != nil {
		t.Fatal(err)
	}
	words := `{"pluginsEnable":"Plugins aktivieren"}`
	if err := os.WriteFile(filepath.Join(dir, "locales", tag+".json"), []byte(words), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// Enabling a language pack adds its language to the settings picker in
// the same pass, so it can be chosen without a restart.
func TestLanguagePackJoinsTheLanguagePicker(t *testing.T) {
	app, err := NewAppState()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close() })
	service, err := plugins.New(filepath.Join(t.TempDir(), "store"))
	if err != nil {
		t.Fatal(err)
	}
	app.Product.Plugins = service

	if _, err := app.Product.Apply(appsettings.LoadPluginDir(writeLanguagePack(t, "deutsch", "de"))); err != nil {
		t.Fatal(err)
	}
	app.Settings.Apply(appsettings.SetPluginsEnabled(true))
	app.Settings.Apply(appsettings.SetPluginEnabled("deutsch", true))

	if !slices.Contains(app.Settings.Languages, "de") {
		t.Fatalf("picker languages = %v, want de", app.Settings.Languages)
	}
	if got := locales.In("de").PluginsEnable(); got != "Plugins aktivieren" {
		t.Fatalf("de pluginsEnable = %q", got)
	}
}

func hasPluginCard(app *AppState) bool {
	for _, card := range app.Product.Program.Catalog().Policies {
		if card.ID == "js.tags" {
			return true
		}
	}
	return false
}

func stylesTagGroup(s policy.Styling) (matched bool) {
	defer func() { _ = recover() }()
	return s.Group(policy.Fact{}) == profile.GroupTag
}

func pluginTagFacts(app *AppState) []string {
	e := app.pageElement().Editor.Engine
	var kind policy.FactID
	found := false
	for _, s := range e.Program().Styled() {
		if stylesTagGroup(s) {
			kind, found = s.Kind, true
		}
	}
	if !found {
		return nil
	}
	root := e.Snapshot().Root()
	if root.Slot(0).Len() == 0 {
		return nil
	}
	ref := doc.SlotRef{Node: root.Slot(0).Child(0).ID(), Slot: 0}
	view, _ := e.View(1)
	var out []string
	for _, f := range e.Program().FactsIn(e.Store(), e.Snapshot(), &view, ref, kind) {
		out = append(out, fmt.Sprint(f.Data))
	}
	return out
}

// The full loop: a folder load reaches the editor as a policy, its facts
// style the tag group, and turning the plugin off takes them away.
func TestPluginLoadFlowsIntoTheEditor(t *testing.T) {
	t.Cleanup(func() { manifest.Plugins = nil })
	app, err := NewAppState()
	if err != nil {
		t.Fatal(err)
	}
	service, err := plugins.New(filepath.Join(t.TempDir(), "store"))
	if err != nil {
		t.Fatal(err)
	}
	app.Product.Plugins = service
	if _, err := app.Product.Apply(appsettings.SetOption("tags.enabled", false)); err != nil {
		t.Fatal(err)
	}

	outcome, err := app.Product.Apply(appsettings.LoadPluginDir(writeTagsPlugin(t)))
	if err != nil || !outcome.PolicyChanged {
		t.Fatalf("load: %v %+v", err, outcome)
	}
	for _, change := range []appsettings.Change{
		appsettings.SetPluginsEnabled(true),
		appsettings.SetPluginEnabled("tags", true),
	} {
		if _, err := app.Product.Apply(change); err != nil {
			t.Fatal(err)
		}
	}
	app.syncPlugins()
	app.applyPolicy()
	if !hasPluginCard(app) {
		t.Fatal("the loaded plugin has no settings card")
	}

	tester := atTheDesk(app)
	for _, r := range "Notes #ocean" {
		tester.Type(string(r))
		tester.Frame()
	}
	tester.Frame()
	if facts := pluginTagFacts(app); len(facts) != 1 {
		t.Fatalf("plugin tag facts = %v, want one", facts)
	}
	dir := writeTagsPlugin(t)
	path := filepath.Join(dir, "index.js")
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	updated := strings.Replace(string(source), `ch === "#"`, `ch === "@"`, 1)
	if err := os.WriteFile(path, []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}
	app.Settings.Apply(appsettings.LoadPluginDir(dir))
	if facts := pluginTagFacts(app); len(facts) != 0 {
		t.Fatalf("reloaded plugin still recognizes the old tag syntax: %v", facts)
	}
	tester.Type(" @moon")
	tester.Frame()
	if facts := pluginTagFacts(app); len(facts) != 1 || !strings.Contains(facts[0], "moon") {
		t.Fatalf("reloaded plugin did not recognize the new tag syntax: %v", facts)
	}

	if _, err := app.Product.Apply(appsettings.SetPluginEnabled("tags", false)); err != nil {
		t.Fatal(err)
	}
	app.syncPlugins()
	app.applyPolicy()
	if hasPluginCard(app) {
		t.Fatal("the disabled plugin still has a settings card")
	}
}

func TestFirstPluginEnableRefreshesOpenSettings(t *testing.T) {
	app, err := NewAppState()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close() })
	service, err := plugins.New(filepath.Join(t.TempDir(), "store"))
	if err != nil {
		t.Fatal(err)
	}
	app.Product.Plugins = service
	app.refreshSettingsData()
	app.Shell.FindSettings(appsettings.Plugins.Title())
	tester := ui.NewTester(app.View, 1260, 850)
	run(tester, time.Second)
	if tester.HasText(locales.PluginsMarketBrowse()) {
		t.Fatal("market visible before enabling plugins")
	}
	master, ok := tester.AccessByRole(ui.RoleSwitch, locales.PluginsRuntime())
	if !ok {
		t.Fatalf("plugin switch missing: %v", tester.Texts())
	}
	tester.ClickAt(master.Bounds.X+master.Bounds.W/2, master.Bounds.Y+master.Bounds.H/2)
	run(tester, time.Second)
	if err := tester.Click(locales.PluginsRiskConfirm()); err != nil {
		t.Fatal(err)
	}
	run(tester, time.Second)
	for _, label := range []string{locales.PluginsMarketBrowse(), locales.PluginsLoad()} {
		if !tester.HasText(label) {
			t.Fatalf("%q did not appear in the still-open settings: %v", label, tester.Texts())
		}
	}
}

// A plugin whose policy does not compile must not keep the editor from
// opening: the app starts on its built-ins and the page says what was
// left out.
func TestColdStartWithABrokenPluginOpensOnBuiltIns(t *testing.T) {
	before := manifest.Plugins
	t.Cleanup(func() { manifest.Plugins = before })
	// A plugin policy that does not compile: its id is the core policy's.
	manifest.Plugins = []*policy.Policy{policy.Define(policy.CoreID, func(*policy.P) {})}

	app, err := NewAppState()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close() })
	app.Product.Plugins = &fakePluginService{}

	got := app.Product.Program.Catalog().Policies
	if len(got) != len(manifest.Manifest.Enabled) {
		t.Fatalf("the editor opened on %d policies, want the %d built-ins", len(got), len(manifest.Manifest.Enabled))
	}
	core := false
	for _, info := range got {
		core = core || info.ID == policy.CoreID
	}
	if !core {
		t.Fatal("the core policy is missing")
	}
	notice := app.Product.Data().Plugins.Notice
	if notice == nil || notice.Kind != appsettings.PluginNoticeSettings {
		t.Fatalf("notice = %#v", notice)
	}
}

// Browse reaches the network, so the change returns at once: the plugin
// page shows it is working and the rest of the window stays live.
func TestPluginBrowseLeavesTheWindowLive(t *testing.T) {
	app, err := NewAppState()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.Close() })
	service := &fakePluginService{
		config:        plugins.Config{Enabled: true, Sources: []string{"https://plugins.example/index.json"}},
		entries:       []plugins.Entry{{ID: "focus", Name: "Focus", Versions: []plugins.Version{{Version: "1.0.0", API: jsplugin.API}}}},
		browseGate:    make(chan struct{}),
		browseStarted: make(chan struct{}, 1),
	}
	app.Product.Plugins = service
	delivered := make(chan appsettings.Change, 1)
	app.Product.Deliver = func(change appsettings.Change) { delivered <- change }

	app.Settings.Apply(appsettings.BrowsePlugins())
	select {
	case <-service.browseStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("the fetch never reached the host")
	}
	if data := app.Product.Data().Plugins; !data.Loading || len(data.Browse) != 0 {
		t.Fatalf("the page while the fetch runs = %#v", data)
	}
	// The window keeps taking changes while the fetch is out.
	app.Settings.Apply(appsettings.SetPresentation(appsettings.PresentationMotion, false))
	if app.Product.Presentation.Motion {
		t.Fatal("a settings change waited on the fetch")
	}

	close(service.browseGate)
	var result appsettings.Change
	select {
	case result = <-delivered:
	case <-time.After(2 * time.Second):
		t.Fatal("the fetch never reported back")
	}
	app.Settings.Apply(result)
	data := app.Product.Data().Plugins
	if data.Loading || len(data.Browse) != 1 || data.Browse[0].Entry.ID != "focus" {
		t.Fatalf("the page after the fetch = %#v", data)
	}
}
