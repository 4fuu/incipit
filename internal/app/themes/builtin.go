package themes

import (
	"embed"
	"fmt"
	"slices"
)

//go:embed builtin/*.incipit-theme.json
var builtinFS embed.FS

var builtinOrder = []string{
	"starfield",
	"daybreak",
	"everforest-dark",
	"everforest-light",
	"nord",
	"catppuccin-mocha",
	"catppuccin-macchiato",
	"catppuccin-frappe",
	"catppuccin-latte",
	"rose-pine",
	"rose-pine-dawn",
	"gruvbox-dark",
	"gruvbox-light",
	"undefined",
}

var (
	builtinEntries []Entry
	builtinByID    map[string]Entry
)

func init() {
	builtinEntries = make([]Entry, 0, len(builtinOrder))
	builtinByID = make(map[string]Entry, len(builtinOrder))
	for _, id := range builtinOrder {
		name := "builtin/" + id + FileExtension
		data, err := builtinFS.ReadFile(name)
		if err != nil {
			panic(fmt.Errorf("themes: read embedded %s: %w", name, err))
		}
		spec, resolved, err := Parse(data, id)
		if err != nil {
			panic(fmt.Errorf("themes: parse embedded %s: %w", name, err))
		}
		entry := Entry{Spec: spec, Palette: resolved, Builtin: true}
		builtinEntries = append(builtinEntries, entry)
		builtinByID[spec.ID] = entry
	}
}

// Builtins returns all embedded built-in themes in curated display order.
func Builtins() []Entry {
	return slices.Clone(builtinEntries)
}

// Builtin looks up a built-in theme by id.
func Builtin(id string) (Entry, bool) {
	e, ok := builtinByID[id]
	return e, ok
}

// DefaultDark returns the built-in default dark palette (Starfield).
func DefaultDark() ResolvedPalette {
	return builtinByID[DefaultDarkID].Palette
}

// DefaultLight returns the built-in default light palette (Daybreak).
func DefaultLight() ResolvedPalette {
	return builtinByID[DefaultLightID].Palette
}
