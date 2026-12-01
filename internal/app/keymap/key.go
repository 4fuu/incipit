package keymap

import "github.com/egoist/mygo/ui"

// Platform selects the native meaning of the primary modifier and platform
// keyboard conventions. PlatformCurrent follows the operating system running
// this process.
type Platform uint8

const (
	PlatformCurrent Platform = iota
	PlatformDarwin
	PlatformOther
)

// CurrentPlatform is the platform this process runs on.
func CurrentPlatform() Platform {
	if ui.DefaultKeyStyle == ui.KeyStyleMac {
		return PlatformDarwin
	}
	return PlatformOther
}

func (p Platform) resolved() Platform {
	if p == PlatformCurrent {
		return CurrentPlatform()
	}
	return p
}

func (p Platform) style() ui.KeyStyle {
	if p.resolved() == PlatformDarwin {
		return ui.KeyStyleMac
	}
	return ui.KeyStyleStandard
}

// NormalizeModifiers converts MyGo's modifier bits to canonical modifiers.
// On macOS Command is primary and Control stays distinct; elsewhere Control
// is primary and Super stays distinct. MyGo reports no Function modifier.
func NormalizeModifiers(modifiers ui.Modifiers, platform Platform) Modifiers {
	var normalized Modifiers
	if modifiers&ui.Shift != 0 {
		normalized = normalized.With(ModifierShift)
	}
	if modifiers&ui.Alt != 0 {
		normalized = normalized.With(ModifierAlt)
	}
	if platform.resolved() == PlatformDarwin {
		if modifiers&ui.Ctrl != 0 {
			normalized = normalized.With(ModifierControl)
		}
		if modifiers&ui.Super != 0 {
			normalized = normalized.With(ModifierPrimary)
		}
		return normalized
	}
	if modifiers&ui.Ctrl != 0 {
		normalized = normalized.With(ModifierPrimary)
	}
	if modifiers&ui.Super != 0 {
		normalized = normalized.With(ModifierSuper)
	}
	return normalized
}

// NativeModifiers is the inverse of NormalizeModifiers. A chord with Fn, or
// with both Control and Super where the platform folds one into primary,
// has no MyGo spelling.
func NativeModifiers(modifiers Modifiers, platform Platform) (ui.Modifiers, bool) {
	if modifiers.Has(ModifierFunction) {
		return 0, false
	}
	var native ui.Modifiers
	if modifiers.Has(ModifierShift) {
		native |= ui.Shift
	}
	if modifiers.Has(ModifierAlt) {
		native |= ui.Alt
	}
	if platform.resolved() == PlatformDarwin {
		if modifiers.Has(ModifierSuper) {
			return 0, false
		}
		if modifiers.Has(ModifierControl) {
			native |= ui.Ctrl
		}
		if modifiers.Has(ModifierPrimary) {
			native |= ui.Super
		}
		return native, true
	}
	if modifiers.Has(ModifierControl) {
		return 0, false
	}
	if modifiers.Has(ModifierPrimary) {
		native |= ui.Ctrl
	}
	if modifiers.Has(ModifierSuper) {
		native |= ui.Super
	}
	return native, true
}

// Native spells chord as the MyGo modifiers and key that press it.
func Native(chord Chord, platform Platform) (ui.Modifiers, ui.Key, bool) {
	key, ok := ui.KeyNamed(chord.Key)
	if !ok {
		return 0, 0, false
	}
	modifiers, ok := NativeModifiers(chord.Modifiers, platform)
	return modifiers, key, ok
}

// EventChords returns the chords one key-down event may mean, in lookup
// order. The layout's logical key is authoritative; the ANSI physical key is
// considered only when the layout reports none and a shortcut modifier is
// held, so typing on non-US layouts is not disturbed.
func EventChords(event ui.InputEvent, platform Platform) []Chord {
	if event.Kind != ui.InputKeyDown {
		return nil
	}
	modifiers := NormalizeModifiers(event.Mods, platform)
	chords := make([]Chord, 0, 2)
	if key, ok := event.Key.Name(); ok {
		chords = append(chords, NewChord(key, modifiers))
	}
	if event.Key == ui.KeyUnknown && event.PhysicalKey != ui.KeyUnknown &&
		event.Mods&(ui.Ctrl|ui.Alt|ui.Super) != 0 {
		if key, ok := event.PhysicalKey.Name(); ok {
			chord := NewChord(key, modifiers)
			if len(chords) == 0 || chords[0] != chord {
				chords = append(chords, chord)
			}
		}
	}
	return chords
}

// ResolveEvent returns the command a key-down event runs.
func ResolveEvent(keymap *Keymap, event ui.InputEvent, platform Platform) (CommandID, bool) {
	for _, chord := range EventChords(event, platform) {
		if command, ok := keymap.CommandFor(chord); ok {
			return command, true
		}
	}
	return "", false
}
