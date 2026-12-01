package window

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/app/themes"
	"github.com/caelyreth/incipit/internal/ui/theme"
)

func TestAppStateAppliesBuiltInAndCustomColorSchemes(t *testing.T) {
	app, err := NewAppState()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = app.Close() }()

	dir := t.TempDir()
	custom := `{
		"kind": "incipit.theme",
		"version": 1,
		"id": "forest-custom",
		"name": "Forest Custom",
		"appearance": "dark",
		"surfaces": { "background": "#101614", "page": "#141c19" },
		"borders": { "default": "#26332e" },
		"text": { "primary": "#d6e2dc", "muted": "#7d8f87" },
		"families": {
			"accent": "life",
			"halo": "#7fb8c9",
			"afterglow": "#e27d7d",
			"remnant": "#d08fb4",
			"unripe": "#d9c278",
			"life": "#7ec495",
			"regolith": "#e39c6b"
		}
	}`
	if err := os.WriteFile(filepath.Join(dir, "forest-custom.incipit-theme.json"), []byte(custom), 0o644); err != nil {
		t.Fatal(err)
	}
	app.useThemes(openThemes(dir))

	// Select custom dark theme through Settings.Apply.
	app.Settings.Apply(appsettings.NewAppearanceChange(appsettings.AppearanceChange{
		Kind:    appsettings.SetDarkTheme,
		ThemeID: "forest-custom",
	}))
	got := app.Shell.Settings.Semantic()
	if got.SchemeID != "forest-custom" || got.AccentFamily != theme.Life {
		t.Fatalf("active theme = id %q accent %v, want forest-custom / Life", got.SchemeID, got.AccentFamily)
	}

	// Open sheet editor follows the active scheme and retargets when switching to another dark scheme.
	col, _ := app.Workspace.Front()
	pageID, _ := app.Workspace.ColumnPage(col)
	session := app.sessions[pageID]
	now := time.Unix(1_700_000_000, 0)
	first, _ := app.sheetTheme(session, sheetName(pageID), now)
	if first.SchemeID != "forest-custom" {
		t.Fatalf("sheet theme = %q, want forest-custom", first.SchemeID)
	}

	app.Settings.Apply(appsettings.NewAppearanceChange(appsettings.AppearanceChange{
		Kind:    appsettings.SetDarkTheme,
		ThemeID: "nord",
	}))
	next, moving := app.sheetTheme(session, sheetName(pageID), now.Add(50*time.Millisecond))
	if next.SchemeID != "nord" || !moving {
		t.Fatalf("switching dark->dark did not transition sheet theme: id=%q moving=%v", next.SchemeID, moving)
	}

	// Missing custom theme falls back to Starfield on render while preserving preference.
	app.Settings.Apply(appsettings.NewAppearanceChange(appsettings.AppearanceChange{
		Kind:    appsettings.SetDarkTheme,
		ThemeID: "not-on-this-machine",
	}))
	if app.Product.Appearance.DarkTheme != "not-on-this-machine" {
		t.Fatalf("preference lost: %q", app.Product.Appearance.DarkTheme)
	}
	if app.Shell.Settings.Semantic().SchemeID != themes.DefaultDarkID {
		t.Fatalf("missing custom theme did not fall back to %s, got %q", themes.DefaultDarkID, app.Shell.Settings.Semantic().SchemeID)
	}
}
