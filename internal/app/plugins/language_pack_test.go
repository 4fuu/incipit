package plugins

import (
	"slices"
	"strings"
	"testing"

	"github.com/caelyreth/incipit/internal/app/jsplugin"
	"github.com/caelyreth/incipit/locales"
	"github.com/egoist/mygo/i18n"
)

// A language pack adds a language the app does not ship, and the app's
// own messages say its words. Add only adds languages: turning the pack
// off leaves the language for the rest of the run.
func TestLanguagePackAddsANewLanguage(t *testing.T) {
	service, _ := newTestService(t, Config{Enabled: true})
	dir := writePluginDir(t, Manifest{
		ID:           "deutsch",
		Name:         "Deutsch",
		Version:      "1.0.0",
		API:          jsplugin.API,
		Locales:      []string{"de"},
		LanguagePack: true,
	}, map[string]string{
		"locales/de.json": `{"pluginsEnable":"Plugins aktivieren"}`,
	})
	if _, err := service.LoadDir(dir); err != nil {
		t.Fatal(err)
	}
	if err := service.SetEnabled("deutsch", true); err != nil {
		t.Fatal(err)
	}
	if _, errs := service.Policies(); len(errs) != 0 {
		t.Fatalf("Policies: %v", errs)
	}
	if !slices.Contains(i18n.Languages(), "de") {
		t.Fatalf("languages = %v, want de among them", i18n.Languages())
	}
	if got := locales.Catalog.Format("de", "pluginsEnable", nil); got != "Plugins aktivieren" {
		t.Fatalf("de pluginsEnable = %q", got)
	}
	if got := locales.Catalog.Format("en", "pluginsEnable", nil); got != "Enable plugins" {
		t.Fatalf("en pluginsEnable = %q", got)
	}

	if err := service.SetEnabled("deutsch", false); err != nil {
		t.Fatal(err)
	}
	if _, errs := service.Policies(); len(errs) != 0 {
		t.Fatalf("Policies after disable: %v", errs)
	}
	if !slices.Contains(i18n.Languages(), "de") {
		t.Fatal("Add is one way: de must stay for the run after the pack is off")
	}

	// Enabling it again adds nothing, and reports no error for the
	// language it added before.
	if err := service.SetEnabled("deutsch", true); err != nil {
		t.Fatal(err)
	}
	if _, errs := service.Policies(); len(errs) != 0 {
		t.Fatalf("Policies after re-enable: %v", errs)
	}
}

func TestLanguagePackValidation(t *testing.T) {
	service, _ := newTestService(t, Config{Enabled: true})
	for _, tc := range []struct {
		name    string
		pack    bool
		locales []string
		files   map[string]string
		wantErr string
	}{
		{
			name:    "app keys for a new language",
			pack:    true,
			locales: []string{"fr"},
			files:   map[string]string{"locales/fr.json": `{"pluginsEnable":"Activer les plugins"}`},
		},
		{
			name:    "catalog metadata beside the words",
			pack:    true,
			locales: []string{"it"},
			files:   map[string]string{"locales/it.json": `{"@@locale":"it","@pluginsEnable":{"description":"A setting."},"pluginsEnable":"Abilita plugin"}`},
		},
		{
			name:    "a language the app ships",
			pack:    true,
			locales: []string{"ja"},
			wantErr: "ships",
		},
		{
			name:    "no locale",
			pack:    true,
			wantErr: "at least one locale",
		},
		{
			name:    "a tag that is not canonical",
			pack:    true,
			locales: []string{"de-de"},
			files:   map[string]string{"locales/de-de.json": `{"pluginsEnable":"Plugins aktivieren"}`},
			wantErr: "canonical",
		},
		{
			name:    "app keys for a normal plugin",
			locales: []string{"en"},
			files:   map[string]string{"locales/en.json": `{"pluginsEnable":"Enable plugins"}`},
			wantErr: "not under",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			manifest := testManifest("pack")
			manifest.LanguagePack = tc.pack
			manifest.Locales = tc.locales
			files := map[string]string{"index.js": "export default {}"}
			for name, body := range tc.files {
				files[name] = body
			}
			dir := writePluginDir(t, manifest, files)
			preview, err := service.PreviewDir(dir)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("PreviewDir = %#v, %v, want an error about %q", preview, err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("PreviewDir: %v", err)
			}
			if preview.LanguagePack != tc.pack || !slices.Equal(preview.Locales, tc.locales) {
				t.Fatalf("preview = %#v", preview)
			}
		})
	}
}
