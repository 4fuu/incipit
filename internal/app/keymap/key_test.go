package keymap

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestNormalizeModifiersUsesPlatformPrimary(t *testing.T) {
	t.Parallel()
	native := ui.Ctrl | ui.Alt | ui.Shift | ui.Super
	if got, want := NormalizeModifiers(native, PlatformDarwin),
		ModifiersControl|ModifiersAlt|ModifiersShift|ModifiersPrimary; got != want {
		t.Fatalf("darwin modifiers = %v, want %v", got, want)
	}
	if got, want := NormalizeModifiers(native, PlatformOther),
		ModifiersPrimary|ModifiersAlt|ModifiersShift|ModifiersSuper; got != want {
		t.Fatalf("other modifiers = %v, want %v", got, want)
	}
	if got := NormalizeModifiers(ui.Ctrl, PlatformDarwin); got != ModifiersControl {
		t.Fatalf("darwin control = %v", got)
	}
	if got := NormalizeModifiers(ui.Super, PlatformDarwin); got != ModifiersPrimary {
		t.Fatalf("darwin command = %v", got)
	}
}

// Every chord a default binds can be pressed: its native spelling reads
// back as the same chord on its platform.
func TestDefaultChordsRoundTripThroughNativeKeys(t *testing.T) {
	t.Parallel()
	for _, platform := range []Platform{PlatformDarwin, PlatformOther} {
		for _, command := range defaultedFor(platform) {
			chords := append([]Chord{command.Default}, command.Alternates...)
			for _, chord := range chords {
				modifiers, key, ok := Native(chord, platform)
				if !ok {
					t.Fatalf("platform %d %s: %s has no native spelling", platform, command.ID, chord)
				}
				name, _ := key.Name()
				back := NewChord(name, NormalizeModifiers(modifiers, platform))
				if back != chord {
					t.Fatalf("platform %d %s: %s → %s", platform, command.ID, chord, back)
				}
			}
		}
	}
	if _, _, ok := Native(NewChord("j", ModifiersFunction), PlatformDarwin); ok {
		t.Fatal("an Fn chord has no native spelling")
	}
}

func TestResolveEventPrefersLogicalAndFallsBackToPhysical(t *testing.T) {
	t.Parallel()
	a, s := NewChord("a", ModifiersPrimary), NewChord("s", ModifiersPrimary)
	keymap, err := New(declared(), Overrides{NewPage: &a, ClosePage: &s})
	if err != nil {
		t.Fatal(err)
	}
	logical := ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyA, PhysicalKey: ui.KeyS, Mods: ui.Super}
	if got, ok := ResolveEvent(keymap, logical, PlatformDarwin); !ok || got != NewPage {
		t.Fatalf("logical lookup = %q,%v", got, ok)
	}
	physical := ui.InputEvent{Kind: ui.InputKeyDown, Key: ui.KeyUnknown, PhysicalKey: ui.KeyS, Mods: ui.Super}
	if got, ok := ResolveEvent(keymap, physical, PlatformDarwin); !ok || got != ClosePage {
		t.Fatalf("physical lookup = %q,%v", got, ok)
	}
	unmodified := physical
	unmodified.Mods = 0
	if _, ok := ResolveEvent(keymap, unmodified, PlatformDarwin); ok {
		t.Fatal("positional shortcut resolved without a shortcut modifier")
	}
	otherLogical := physical
	otherLogical.Key = ui.KeyJ
	if _, ok := ResolveEvent(keymap, otherLogical, PlatformDarwin); ok {
		t.Fatal("physical key replaced a logical key that is not configured")
	}
}

func TestNonKeyEventsProduceNoChords(t *testing.T) {
	t.Parallel()
	for _, kind := range []ui.InputKind{
		ui.InputKeyUp, ui.InputText, ui.InputCompose, ui.InputCommand, ui.InputPointerDown,
	} {
		event := ui.InputEvent{Kind: kind, Key: ui.KeyRight}
		if chords := EventChords(event, PlatformDarwin); len(chords) != 0 {
			t.Fatalf("%v produced chords: %#v", kind, chords)
		}
	}
}
