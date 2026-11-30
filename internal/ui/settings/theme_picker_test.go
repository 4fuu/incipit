package settings

import (
	"errors"
	"testing"

	appsettings "github.com/caelyreth/incipit/internal/app/settings"
	"github.com/caelyreth/incipit/internal/app/themes"
	"github.com/caelyreth/incipit/locales"
	"github.com/egoist/mygo/ui"
)

func TestThemeModeAndColorSchemePicker(t *testing.T) {
	product := appsettings.DefaultState()
	state := New()
	state.Animate = false
	sync := func() {
		state.Data = product.Data()
		state.Appearance = product.Appearance.Appearance
		dark := product.Appearance.Appearance.Resolved(true) != appsettings.Daybreak
		resolved := themes.Resolve(state.Themes, product.Appearance.ResolvedThemeID(true), dark)
		state.Theme = state.Theme.WithPalette(resolved.Palette)
	}
	state.Themes = themes.Builtins()
	var imported, openedFolder bool
	var exportedID string
	state.ImportTheme = func() { imported = true }
	state.OpenThemesFolder = func() { openedFolder = true }
	state.ExportTheme = func(id string) { exportedID = id }
	state.Apply = func(change appsettings.Change) {
		if _, err := product.Apply(change); err != nil {
			t.Fatalf("apply %+v: %v", change, err)
		}
		sync()
	}
	sync()

	tester := ui.NewTester(state.cards(appsettings.Appearance), 640, 1400)
	tester.Frame()

	// Both Dark and Light color scheme rows are always visible, showing Starfield and Daybreak by default.
	if !tester.HasText(locales.DarkColorScheme()) || !tester.HasText(locales.LightColorScheme()) ||
		!tester.HasText(locales.ThemeStarfield()) || !tester.HasText(locales.ThemeDaybreak()) {
		t.Fatalf("expected dark and light color scheme rows with Starfield/Daybreak, got %#v", tester.Texts())
	}

	// Open picker and choose Everforest Dark.
	if err := tester.Click(locales.ThemeStarfield()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !tester.HasText("Everforest Dark") || !tester.HasText("Nord") {
		t.Fatalf("picker missing built-in dark themes: %#v", tester.Texts())
	}
	if err := tester.Click("Everforest Dark"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if product.Appearance.DarkTheme != "everforest-dark" {
		t.Fatalf("DarkTheme = %q, want everforest-dark", product.Appearance.DarkTheme)
	}

	// Switch to System mode: both Dark and Light color scheme pickers appear.
	if err := tester.Click(locales.ThemeSystem()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !tester.HasText(locales.DarkColorScheme()) || !tester.HasText(locales.LightColorScheme()) {
		t.Fatalf("System mode should show both dark and light scheme pickers: %#v", tester.Texts())
	}

	// Custom theme actions fire callbacks.
	if err := tester.Click(locales.ImportThemeEllipsis()); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click(locales.OpenThemesFolder()); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click(locales.ExportThemeEllipsis()); err != nil {
		t.Fatal(err)
	}
	if !imported || !openedFolder || exportedID != "everforest-dark" {
		t.Fatalf("actions imported=%v folder=%v exported=%q", imported, openedFolder, exportedID)
	}
}

func TestCustomThemesRowShowsLoadIssues(t *testing.T) {
	state := New()
	state.Animate = false
	state.Data = appsettings.DefaultState().Data()
	state.Appearance = appsettings.Starfield
	state.ThemeIssues = []themes.LoadIssue{
		{Name: "broken.json", Err: errors.New("bad hex")},
	}
	tester := ui.NewTester(state.cards(appsettings.Appearance), 640, 1400)
	tester.Frame()
	if !tester.HasText(locales.ThemeLoadIssues(1)) {
		t.Fatalf("missing load issue warning in %#v", tester.Texts())
	}
}

func TestThemePickerSearchKeyboardAndNarrowLayout(t *testing.T) {
	product := appsettings.DefaultState()
	state := New()
	state.Animate = false
	state.Themes = themes.Builtins()
	state.ImportTheme = func() {}
	state.OpenThemesFolder = func() {}
	state.ExportTheme = func(string) {}
	state.Data = product.Data()
	state.Appearance = product.Appearance.Appearance
	state.Apply = func(change appsettings.Change) {
		if _, err := product.Apply(change); err != nil {
			t.Fatal(err)
		}
		state.Data = product.Data()
		state.Appearance = product.Appearance.Appearance
	}

	// Render the Interface card directly at a narrow width (360px) to verify wrapped custom theme controls stay inside bounds.
	const cardWidth = float32(360)
	tester := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(state.Theme.MyGoTheme())
		semantic := state.Theme.Semantic()
		ui.Column(c).Fill().Padding(16).Children(func() {
			ui.Column(c).Width(cardWidth).Children(func() {
				state.SectionView(c, semantic, appsettings.Appearance.Key()+"/"+interfaceKey, "")
			})
		})
	}, 420, 1400)
	tester.Frame()
	if !tester.HasText(locales.ImportThemeEllipsis()) || !tester.HasText(locales.OpenThemesFolder()) {
		t.Fatalf("narrow layout missing theme actions: %#v", tester.Texts())
	}
	for _, label := range []string{locales.ImportThemeEllipsis(), locales.OpenThemesFolder(), locales.ExportThemeEllipsis()} {
		rect, ok := tester.Find(label)
		if !ok {
			t.Fatalf("missing %q in narrow layout", label)
		}
		if rect.X+rect.W > 16+cardWidth+1 {
			t.Fatalf("%q overflowed narrow card: rect=%+v", label, rect)
		}
	}

	// Open picker, filter via query, select with Enter.
	if err := tester.Click(locales.ThemeStarfield()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	state.themePicker.query = "nord"
	tester.Frame()
	if !tester.HasText("Nord") || tester.HasText("Everforest Dark") {
		t.Fatalf("search filter mismatch: %#v", tester.Texts())
	}
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if product.Appearance.DarkTheme != "nord" {
		t.Fatalf("Enter did not select Nord: DarkTheme=%q", product.Appearance.DarkTheme)
	}
}
