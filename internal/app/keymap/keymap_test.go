package keymap

import (
	"errors"
	"slices"
	"testing"
)

func TestDefaultsBindEveryCommandOnce(t *testing.T) {
	t.Parallel()
	for _, platform := range []Platform{PlatformDarwin, PlatformOther} {
		km := Default(declaredFor(platform))
		for _, command := range defaultedFor(platform) {
			chord, ok := km.ChordFor(command.ID)
			if !ok || chord != command.Default {
				t.Fatalf("platform %d %s = %s,%v, want %s", platform, command.ID, chord, ok, command.Default)
			}
			for _, bound := range km.ChordsFor(command.ID) {
				if !slices.Contains(km.CommandsFor(bound), command.ID) {
					t.Fatalf("platform %d %s runs %v, not %s", platform, bound, km.CommandsFor(bound), command.ID)
				}
			}
		}
	}
}

func TestPlatformEditingDefaults(t *testing.T) {
	t.Parallel()
	other := Default(declaredFor(PlatformOther))
	for _, tc := range []struct {
		chord Chord
		want  CommandID
	}{
		{NewChord("home", ModifiersNone), "core.lineStart"},
		{NewChord("end", ModifiersNone), "core.lineEnd"},
		{NewChord("home", ModifiersPrimary), "core.pageStart"},
		{NewChord("end", ModifiersPrimary), "core.pageEnd"},
		{NewChord("left", ModifiersPrimary), "core.wordLeft"},
		{NewChord("right", ModifiersPrimary), "core.wordRight"},
		{NewChord("up", ModifiersPrimary), "core.paragraphUp"},
		{NewChord("down", ModifiersPrimary), "core.paragraphDown"},
		{NewChord("backspace", ModifiersPrimary), "core.deleteWordBackward"},
		{NewChord("delete", ModifiersPrimary), "core.deleteWordForward"},
		{NewChord("backspace", ModifiersPrimary|ModifiersShift), "core.deleteToStart"},
		{NewChord("delete", ModifiersPrimary|ModifiersShift), "core.deleteToEnd"},
		{NewChord("f3", ModifiersNone), "find.next"},
		{NewChord("f3", ModifiersShift), "find.previous"},
	} {
		if got := other.CommandsFor(tc.chord); !slices.Contains(got, tc.want) {
			t.Errorf("PlatformOther %s runs %v, want %s", tc.chord, got, tc.want)
		}
	}

	mac := Default(declaredFor(PlatformDarwin))
	for _, tc := range []struct {
		chord Chord
		want  CommandID
	}{
		{NewChord("left", ModifiersPrimary), "core.lineStart"},
		{NewChord("home", ModifiersNone), "core.lineStart"},
		{NewChord("right", ModifiersPrimary), "core.lineEnd"},
		{NewChord("end", ModifiersNone), "core.lineEnd"},
		{NewChord("up", ModifiersPrimary), "core.pageStart"},
		{NewChord("home", ModifiersControl), "core.pageStart"},
		{NewChord("down", ModifiersPrimary), "core.pageEnd"},
		{NewChord("end", ModifiersControl), "core.pageEnd"},
		{NewChord("left", ModifiersAlt), "core.wordLeft"},
		{NewChord("right", ModifiersAlt), "core.wordRight"},
		{NewChord("backspace", ModifiersPrimary), "core.deleteToStart"},
		{NewChord("delete", ModifiersPrimary), "core.deleteToEnd"},
		{NewChord("k", ModifiersControl), "core.deleteToEnd"},
	} {
		if got := mac.CommandsFor(tc.chord); !slices.Contains(got, tc.want) {
			t.Errorf("PlatformDarwin %s runs %v, want %s", tc.chord, got, tc.want)
		}
	}

	// Unbinding or remapping a command clears its alternates; Reset restores them.
	unbound, err := mac.Unbind("core.lineStart")
	if err != nil {
		t.Fatal(err)
	}
	if got := unbound.ChordsFor("core.lineStart"); len(got) != 0 {
		t.Fatalf("unbound lineStart still has %v", got)
	}
	if got := unbound.CommandsFor(NewChord("home", ModifiersNone)); len(got) != 0 {
		t.Fatalf("home still runs %v after unbind", got)
	}
	reset, err := unbound.Reset("core.lineStart")
	if err != nil {
		t.Fatal(err)
	}
	if got := reset.CommandsFor(NewChord("home", ModifiersNone)); !slices.Contains(got, "core.lineStart") {
		t.Fatalf("reset did not restore alternate home: %v", got)
	}
}

// Editing commands may share a key, tried in order; no other command may.
func TestOnlyEditingCommandsShareAKey(t *testing.T) {
	t.Parallel()
	tab := NewChord("tab", ModifiersNone)
	if got := Default(declared()).CommandsFor(tab); !slices.Equal(got, []CommandID{"core.leave", "lists.nest"}) {
		t.Fatalf("tab runs %v", got)
	}
	if _, err := Default(declared()).Remap(Typewriter, tab, ""); err == nil {
		t.Fatal("a window command shared an editing key")
	}
}

func TestRemapUnbindAndReset(t *testing.T) {
	t.Parallel()
	chord := NewChord("y", ModifiersPrimary)
	remapped, err := Default(declared()).Remap(Typewriter, chord, "")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := remapped.CommandFor(chord); got != Typewriter || !remapped.Overridden(Typewriter) {
		t.Fatalf("remap: %s runs %q", chord, got)
	}
	typewriter, _ := Default(declared()).Command(Typewriter)
	if _, ok := remapped.CommandFor(typewriter.Default); ok {
		t.Fatal("the old default still runs Typewriter")
	}
	unbound, err := remapped.Unbind(Typewriter)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := unbound.ChordFor(Typewriter); ok || !unbound.Overridden(Typewriter) {
		t.Fatal("an unbound command keeps a key")
	}
	reset, err := unbound.Reset(Typewriter)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := reset.ChordFor(Typewriter); got != typewriter.Default || reset.Overridden(Typewriter) {
		t.Fatalf("reset gave %s", got)
	}
	if !remapped.Overrides().Equal(Overrides{Typewriter: &chord}) {
		t.Fatal("a later change altered an earlier keymap")
	}
}

func TestChoosingTheDefaultAgainIsNoOverride(t *testing.T) {
	t.Parallel()
	typewriter, _ := Default(declared()).Command(Typewriter)
	keymap, err := Default(declared()).Remap(Typewriter, typewriter.Default, "")
	if err != nil {
		t.Fatal(err)
	}
	if keymap.Overridden(Typewriter) {
		t.Fatal("the default chord was recorded as an override")
	}
}

func TestTakenChordConflictsUnlessDisplaced(t *testing.T) {
	t.Parallel()
	settings, _ := Default(declared()).Command(Settings)
	var conflict *ConflictError
	if _, err := Default(declared()).Remap(Typewriter, settings.Default, ""); !errors.As(err, &conflict) {
		t.Fatalf("taken chord: %v", err)
	}
	moved, err := Default(declared()).Remap(Typewriter, settings.Default, Settings)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := moved.CommandFor(settings.Default); got != Typewriter {
		t.Fatalf("%s runs %s", settings.Default, got)
	}
	if _, ok := moved.ChordFor(Settings); ok {
		t.Fatal("the displaced command kept its key")
	}
}

func TestUnknownCommandsAreRejected(t *testing.T) {
	t.Parallel()
	chord := NewChord("y", ModifiersPrimary)
	if _, err := New(declared(), Overrides{"nothing": &chord}); !errors.Is(err, ErrUnknownCommand) {
		t.Fatalf("unknown override: %v", err)
	}
}
