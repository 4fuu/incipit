package settings

import (
	"encoding/json"
	"errors"
	"maps"
	"testing"

	"github.com/caelyreth/incipit/internal/app/fonts"
	"github.com/caelyreth/incipit/internal/app/keymap"
	"github.com/caelyreth/incipit/internal/app/manifest"
	"github.com/caelyreth/incipit/internal/editor/policy"
)

func TestSettingsRoundTrip(t *testing.T) {
	state := DefaultState()
	state.Presentation = PresentationState{Motion: true, Typewriter: true}
	state.Appearance = AppearanceSettings{
		Appearance:    Daybreak,
		UIFontSize:    20,
		ProseFontSize: 21,
		LineSpacing:   2,
		Typeface:      fonts.Sans,
		ProseFont:     "Georgia",
		CJKForms:      "jp",
		DrawnMenus:    true,
	}
	keys, err := state.Keymap.Remap(keymap.Typewriter, keymap.NewChord("y", keymap.ModifiersPrimary|keymap.ModifiersShift), "")
	if err != nil {
		t.Fatal(err)
	}
	state.Keymap = keys
	if _, err := state.Apply(SetOption("notation.reveal", "hidden")); err != nil {
		t.Fatal(err)
	}

	data, err := state.Encode()
	if err != nil {
		t.Fatal(err)
	}
	var restored State
	if err := restored.Decode(data); err != nil {
		t.Fatal(err)
	}
	if restored.Presentation != state.Presentation || restored.Appearance != state.Appearance {
		t.Fatalf("restored settings = %#v, want %#v", restored, state)
	}
	if !restored.Keymap.Overrides().Equal(state.Keymap.Overrides()) {
		t.Fatalf("restored keymap = %#v, want %#v", restored.Keymap.Overrides(), state.Keymap.Overrides())
	}
	if !maps.Equal(restored.Policy, state.Policy) {
		t.Fatalf("restored policy values = %#v, want %#v", restored.Policy, state.Policy)
	}
	if restored.Program == nil {
		t.Fatal("restored settings did not compile a program")
	}
}

func TestSettingsDecodeLeavesTheStateOnFailure(t *testing.T) {
	state := DefaultState()
	state.Presentation.Typewriter = true
	before := state
	if err := state.Decode([]byte(`{"version":99}`)); err == nil {
		t.Fatal("future settings version was accepted")
	}
	if state.Presentation != before.Presentation || state.Program != before.Program {
		t.Fatal("a failed decode changed the settings")
	}
	if err := state.Decode([]byte(`{"version":1,"theme":"unknown"}`)); err == nil {
		t.Fatal("unknown theme was accepted")
	}
}

// System is kept as chosen, and shows Starfield while the system is dark,
// Daybreak while it is light.
func TestSystemThemeKeptAndResolved(t *testing.T) {
	state := DefaultState()
	if _, err := state.Apply(NewAppearanceChange(AppearanceChange{Kind: SetTheme, Theme: uint8(System)})); err != nil {
		t.Fatal(err)
	}
	data, err := state.Encode()
	if err != nil {
		t.Fatal(err)
	}
	var restored State
	if err := restored.Decode(data); err != nil {
		t.Fatal(err)
	}
	if restored.Appearance.Appearance != System {
		t.Fatalf("restored theme %v, want System", restored.Appearance.Appearance)
	}
	if System.Resolved(true) != Starfield || System.Resolved(false) != Daybreak || Daybreak.Resolved(true) != Daybreak {
		t.Fatal("System resolves to the wrong palette")
	}
}

func TestDecodeNewerVersionReturnsErrNewerVersion(t *testing.T) {
	s := DefaultState()
	err := s.Decode([]byte(`{"version": 999, "theme": "system", "uiFontSize": 13, "proseFontSize": 17, "lineSpacing": 1.6}`))
	if !errors.Is(err, ErrNewerVersion) {
		t.Fatalf("err = %v, want ErrNewerVersion", err)
	}
}

// A loaded plugin that does not compile leaves the saved settings intact:
// the record is read on the built-ins alone, with a notice, instead of
// being reset to defaults.
func TestSettingsDecodeFallsBackToBuiltins(t *testing.T) {
	state := DefaultState()
	if _, err := state.Apply(SetOption("notation.reveal", "hidden")); err != nil {
		t.Fatal(err)
	}
	data, err := state.Encode()
	if err != nil {
		t.Fatal(err)
	}

	before := manifest.Plugins
	t.Cleanup(func() { manifest.Plugins = before })
	manifest.Plugins = []*policy.Policy{policy.Define(policy.CoreID, func(*policy.P) {})}

	var restored State
	if err := restored.Decode(data); err != nil {
		t.Fatalf("a broken plugin failed the decode: %v", err)
	}
	if restored.Policy["notation.reveal"] != "hidden" {
		t.Fatalf("the saved values were lost: %#v", restored.Policy)
	}
	if got, want := len(restored.Program.Catalog().Policies), len(compileBuiltins(nil).Catalog().Policies); got != want {
		t.Fatalf("the program has %d policies, want the %d built-ins", got, want)
	}
	if notice := restored.pluginNotice; notice == nil || notice.Kind != PluginNoticeSettings {
		t.Fatalf("notice = %#v", notice)
	}
}

func TestTextOptionParsesAndValidates(t *testing.T) {
	info := policy.OptionInfo{Kind: policy.OptionText}
	value, ok, err := parseOption(info, json.RawMessage(`"a token"`))
	if err != nil || !ok || value != "a token" {
		t.Fatalf("parseOption = %#v, %v, %v", value, ok, err)
	}
	if !valid(info, "a token") {
		t.Fatal("a string is not a valid text value")
	}
	if valid(info, true) {
		t.Fatal("a bool is a valid text value")
	}
	if _, ok, _ := parseOption(info, json.RawMessage(`3`)); ok {
		t.Fatal("a number parsed as text")
	}
}
