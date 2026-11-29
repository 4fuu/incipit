package window

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/caelyreth/incipit/internal/app/jsplugin"
	"github.com/caelyreth/incipit/internal/app/manifest"
	"github.com/caelyreth/incipit/internal/app/plugins"
	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/internal/editor/profile"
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

	if _, err := app.Product.Apply(appsettings.SetPluginEnabled("tags", false)); err != nil {
		t.Fatal(err)
	}
	app.syncPlugins()
	app.applyPolicy()
	if hasPluginCard(app) {
		t.Fatal("the disabled plugin still has a settings card")
	}
}
