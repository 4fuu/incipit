package themes

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestBuiltinsLoadAndMatchCosmofiParity(t *testing.T) {
	t.Parallel()
	list := Builtins()
	if len(list) < 10 {
		t.Fatalf("expected built-in catalog, got %d themes", len(list))
	}
	seen := map[string]bool{}
	for _, e := range list {
		if !e.Builtin {
			t.Fatalf("%s should be marked Builtin", e.Spec.ID)
		}
		if seen[e.Spec.ID] {
			t.Fatalf("duplicate builtin id %q", e.Spec.ID)
		}
		seen[e.Spec.ID] = true
		if e.Palette.Background.ContrastRatio(e.Palette.TextPrimary) < 4.5 {
			t.Errorf("builtin %q has low primary contrast %.2f", e.Spec.ID, e.Palette.Background.ContrastRatio(e.Palette.TextPrimary))
		}
	}

	sf := DefaultDark()
	if sf.Background != RGB(0x17, 0x17, 0x16) || sf.Page != RGB(0x1b, 0x1b, 0x19) ||
		sf.TextPrimary != RGB(0xc1, 0xbf, 0xb3) || sf.Families[0].Foreground != RGB(0xa1, 0x9e, 0xc2) ||
		sf.OnAccent(sf.Families[0].Foreground) != sf.Background {
		t.Fatalf("Starfield parity mismatch: %+v", sf)
	}
	db := DefaultLight()
	if db.Background != RGB(0xf3, 0xf2, 0xef) || db.Page != RGB(0xfc, 0xfc, 0xfa) ||
		db.TextPrimary != RGB(0x53, 0x52, 0x48) || db.Families[5].Emphasis != RGB(0x9b, 0x5f, 0x1e) ||
		db.OnAccent(db.Families[0].Foreground) != db.Background {
		t.Fatalf("Daybreak parity mismatch: %+v", db)
	}
}

func TestSniffAndParseShorthandAndOverrides(t *testing.T) {
	t.Parallel()
	if Sniff([]byte(`{"hello":"world"}`)) {
		t.Fatal("Sniff accepted non-theme JSON")
	}
	if Sniff([]byte(`# markdown`)) {
		t.Fatal("Sniff accepted markdown")
	}

	raw := []byte(`{
		"kind": "incipit.theme",
		"version": 1,
		"name": "Forest Minimal",
		"appearance": "dark",
		"surfaces": { "background": "#1c2023", "page": "#22272b" },
		"borders": { "default": "#3b4248" },
		"text": { "primary": "#d8dee9", "muted": "#88929b" },
		"families": {
			"accent": "life",
			"halo": "#7fbbb3",
			"afterglow": "#e67e80",
			"remnant": "#d699b6",
			"unripe": "#dbbc7f",
			"life": "#a7c080",
			"regolith": "#e69875"
		},
		"overrides": {
			"backdrop": "#10121480",
			"accent": { "onAccent": "#111111" },
			"prose": { "selection": "#3a4a3f88" },
			"code": { "keyword": "#ff00aa", "comment": "#667788", "func": "#11aaee" }
		}
	}`)
	if !Sniff(raw) {
		t.Fatal("Sniff rejected valid theme JSON")
	}
	spec, palette, err := Parse(raw, "My Forest Theme.incipit-theme.json")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if spec.ID != "my-forest-theme" {
		t.Fatalf("derived id = %q, want my-forest-theme", spec.ID)
	}
	if palette.DefaultAccent != 4 {
		t.Fatalf("default accent = %d, want 4 (life)", palette.DefaultAccent)
	}
	if palette.OnAccent(palette.Families[4].Foreground) != RGB(0x11, 0x11, 0x11) {
		t.Fatalf("onAccent override ignored: %+v", palette.OnAccent(palette.Families[4].Foreground))
	}
	if !palette.HasProseSelection || palette.ProseSelection != RGBA(0x3a, 0x4a, 0x3f, 0x88) {
		t.Fatalf("prose selection override = %+v", palette.ProseSelection)
	}
	if palette.CodeKeyword != RGB(0xff, 0x00, 0xaa) || palette.CodeComment != RGB(0x66, 0x77, 0x88) || palette.CodeFunc != RGB(0x11, 0xaa, 0xee) {
		t.Fatalf("code overrides = keyword %+v comment %+v func %+v", palette.CodeKeyword, palette.CodeComment, palette.CodeFunc)
	}
	if palette.CodeString != palette.Families[3].Foreground || palette.CodeConstant != palette.Families[4].Emphasis || palette.CodeError != palette.Families[1].Emphasis {
		t.Fatalf("code defaults mismatch: string=%+v constant=%+v error=%+v", palette.CodeString, palette.CodeConstant, palette.CodeError)
	}
	if palette.Families[4].Surface == (Color{}) || palette.Elevated == (Color{}) || palette.Inset == (Color{}) {
		t.Fatalf("derived colors missing: %+v", palette)
	}

	exported, err := Export(Entry{Spec: spec, Palette: palette})
	if err != nil {
		t.Fatalf("Export failed: %v", err)
	}
	_, roundTripped, err := Parse(exported, "")
	if err != nil {
		t.Fatalf("re-parse exported failed: %v", err)
	}
	if roundTripped.Families != palette.Families || roundTripped.Elevated != palette.Elevated {
		t.Fatalf("export round-trip changed derived palette")
	}
}

func TestParseRejectsInvalidInputs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		raw  string
		want error
	}{
		{"wrong kind", `{"kind":"other","version":1}`, ErrInvalidFormat},
		{"newer version", `{"kind":"incipit.theme","version":99}`, ErrUnsupportedVersion},
		{"bad id", `{"kind":"incipit.theme","version":1,"id":"../evil","name":"X","appearance":"dark"}`, ErrInvalidID},
		{"bad hex", `{"kind":"incipit.theme","version":1,"id":"x","name":"X","appearance":"dark","surfaces":{"background":"#fff","page":"#000000"},"borders":{"default":"#111111"},"text":{"primary":"#eeeeee","muted":"#999999"},"families":{"halo":"#111111","afterglow":"#111111","remnant":"#111111","unripe":"#111111","life":"#111111","regolith":"#111111"}}`, ErrInvalidTheme},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := Parse([]byte(tc.raw), ""); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestStoreImportConflictRemoveAndBrokenFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	store := &Store{Dir: dir}

	// Write a broken JSON file; LoadAll must report an issue without failing builtins.
	if err := os.WriteFile(filepath.Join(dir, "broken.json"), []byte(`{not json`), 0o644); err != nil {
		t.Fatal(err)
	}
	entries, issues := store.LoadAll()
	if len(entries) != len(Builtins()) || len(issues) != 1 {
		t.Fatalf("entries=%d issues=%d", len(entries), len(issues))
	}

	custom := []byte(`{
		"kind": "incipit.theme",
		"version": 1,
		"id": "midnight-ink",
		"name": "Midnight Ink",
		"appearance": "dark",
		"surfaces": { "background": "#111318", "page": "#151820" },
		"borders": { "default": "#2a2f3a" },
		"text": { "primary": "#d0d5e0", "muted": "#7d8596" },
		"families": {
			"halo": "#8aa4f8",
			"afterglow": "#f28b82",
			"remnant": "#d794c4",
			"unripe": "#e8c87d",
			"life": "#81c995",
			"regolith": "#f0a96e"
		}
	}`)
	plan, err := store.InspectImport(custom, "midnight.json")
	if err != nil || plan.Conflict {
		t.Fatalf("InspectImport = %+v, %v", plan, err)
	}
	if _, err := store.CommitImport(plan, false); err != nil {
		t.Fatalf("CommitImport failed: %v", err)
	}

	// Second import detects conflict and refuses without overwrite.
	plan2, err := store.InspectImport(custom, "midnight.json")
	if err != nil || !plan2.Conflict {
		t.Fatalf("expected conflict on re-import, got %+v, %v", plan2, err)
	}
	if _, err := store.CommitImport(plan2, false); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}
	if _, err := store.CommitImport(plan2, true); err != nil {
		t.Fatalf("overwrite CommitImport failed: %v", err)
	}

	// Built-in id cannot be imported or removed.
	builtinAttempt := []byte(`{
		"kind": "incipit.theme",
		"version": 1,
		"id": "starfield",
		"name": "Fake Starfield",
		"appearance": "dark",
		"surfaces": { "background": "#111318", "page": "#151820" },
		"borders": { "default": "#2a2f3a" },
		"text": { "primary": "#d0d5e0", "muted": "#7d8596" },
		"families": {
			"halo": "#8aa4f8",
			"afterglow": "#f28b82",
			"remnant": "#d794c4",
			"unripe": "#e8c87d",
			"life": "#81c995",
			"regolith": "#f0a96e"
		}
	}`)
	if _, err := store.InspectImport(builtinAttempt, "starfield.json"); !errors.Is(err, ErrBuiltinID) {
		t.Fatalf("expected ErrBuiltinID, got %v", err)
	}
	if err := store.Remove("starfield"); !errors.Is(err, ErrBuiltinID) {
		t.Fatalf("expected ErrBuiltinID on Remove, got %v", err)
	}

	// Resolve finds the custom theme for dark, falls back to daybreak for light.
	entries, _ = store.LoadAll()
	if got := Resolve(entries, "midnight-ink", true); got.Spec.ID != "midnight-ink" {
		t.Fatalf("Resolve dark = %q, want midnight-ink", got.Spec.ID)
	}
	if got := Resolve(entries, "midnight-ink", false); got.Spec.ID != DefaultLightID {
		t.Fatalf("Resolve mismatched light = %q, want %s", got.Spec.ID, DefaultLightID)
	}

	// Remove deletes custom theme.
	if err := store.Remove("midnight-ink"); err != nil {
		t.Fatalf("Remove failed: %v", err)
	}
	entries, _ = store.LoadAll()
	if got := Resolve(entries, "midnight-ink", true); got.Spec.ID != DefaultDarkID {
		t.Fatalf("after remove, Resolve = %q, want %s", got.Spec.ID, DefaultDarkID)
	}
}
