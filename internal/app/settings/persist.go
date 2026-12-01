package settings

import (
	"encoding/json"
	"fmt"
	"log"
	"reflect"
	"strings"

	"github.com/caelyreth/incipit/internal/app/fonts"

	"github.com/caelyreth/incipit/internal/app/keymap"
	"github.com/caelyreth/incipit/internal/app/migrate"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/locales"
)

// ErrNewerVersion reports a settings record created by a newer build whose
// schema version is higher than persistedVersion.
var ErrNewerVersion = migrate.ErrNewerVersion

// persistedVersion is the current settings record format. Older versions are
// upgraded by internal/app/migrate; newer versions return ErrNewerVersion.
const persistedVersion = migrate.SettingsVersion

// persisted is the settings record as it lives beside the notebook.
// Appearance and writing modes are stored by name, not by enum number, so
// inserting a new mode cannot silently change an old preference.
type persisted struct {
	Version      int                        `json:"version"`
	Motion       bool                       `json:"motion"`
	Typewriter   bool                       `json:"typewriter"`
	Appearance   string                     `json:"appearance"`
	DarkTheme    string                     `json:"darkTheme,omitempty"`
	LightTheme   string                     `json:"lightTheme,omitempty"`
	UIFontSize   float32                    `json:"uiFontSize"`
	ProseSize    float32                    `json:"proseFontSize"`
	LineSpacing  float32                    `json:"lineSpacing"`
	Typeface     string                     `json:"typeface,omitempty"`
	ProseFont    string                     `json:"proseFont,omitempty"`
	CJKForms     string                     `json:"cjkForms,omitempty"`
	Menus        string                     `json:"menus,omitempty"`
	Keymap       map[string]*persistedChord `json:"keymap,omitempty"`
	PolicyValues map[string]json.RawMessage `json:"policy,omitempty"`
	// PluginRiskAccepted keeps the person's approval of the plugin host,
	// so turning plugins on asks only the first time.
	PluginRiskAccepted bool `json:"pluginRiskAccepted,omitempty"`
}

type persistedChord struct {
	Key       string `json:"key"`
	Modifiers uint8  `json:"modifiers"`
}

// Encode writes every setting the app keeps between launches.
func (s State) Encode() ([]byte, error) {
	values, err := json.Marshal(s.Policy)
	if err != nil {
		return nil, fmt.Errorf("settings: encode policy values: %w", err)
	}
	var policyValues map[string]json.RawMessage
	if err := json.Unmarshal(values, &policyValues); err != nil {
		return nil, fmt.Errorf("settings: encode policy values: %w", err)
	}
	record := persisted{
		Version:            persistedVersion,
		Motion:             s.Presentation.Motion,
		Typewriter:         s.Presentation.Typewriter,
		Appearance:         appearanceName(s.Appearance.Appearance),
		DarkTheme:          s.Appearance.DarkTheme,
		LightTheme:         s.Appearance.LightTheme,
		UIFontSize:         s.Appearance.UIFontSize,
		ProseSize:          s.Appearance.ProseFontSize,
		LineSpacing:        s.Appearance.LineSpacing,
		Typeface:           strings.ToLower(s.Appearance.Typeface.String()),
		ProseFont:          s.Appearance.ProseFont,
		CJKForms:           s.Appearance.CJKForms,
		Menus:              menusName(s.Appearance.DrawnMenus),
		Keymap:             persistedOverrides(s.Keymap),
		PolicyValues:       policyValues,
		PluginRiskAccepted: s.pluginRiskAccepted,
	}
	return json.Marshal(record)
}

// Decode replaces s with the recorded settings. A record that cannot be
// read leaves s unchanged. A loaded plugin that does not compile is left
// out, with a notice the page shows: the person's settings are kept and
// the app runs on the built-ins alone rather than being reset.
func (s *State) Decode(data []byte) error {
	if s == nil {
		return ErrInvalidChange
	}
	data, err := migrate.Settings(data)
	if err != nil {
		return err
	}
	var record persisted
	if err := json.Unmarshal(data, &record); err != nil {
		return fmt.Errorf("settings: decode: %w", err)
	}
	theme, ok := parseAppearance(record.Appearance)
	if !ok {
		return ErrInvalidAppearance
	}
	values, err := parsePolicyValues(record.PolicyValues)
	if err != nil {
		return err
	}
	prog, err := tryCompile(values)
	var notice *PluginNotice
	if err != nil {
		// The saved values are kept: it is a loaded plugin that does not
		// compile, so the app runs on the built-ins alone and says so
		// rather than resetting the person's settings.
		log.Printf("plugins do not compile, restoring settings on built-ins alone: %v", err)
		notice = &PluginNotice{Kind: PluginNoticeSettings, Title: locales.PluginsLoadFailed(), Detail: err.Error()}
		prog = compileBuiltins(values)
	}
	keys, err := parseOverrides(keymap.Declared(prog.Catalog()), record.Keymap)
	if err != nil {
		return err
	}
	host := s.Plugins
	riskAccepted := record.PluginRiskAccepted
	if host != nil && host.Config().Enabled {
		// The host already runs: the risk was accepted before it was kept.
		riskAccepted = true
	}
	candidate := State{
		Presentation: PresentationState{
			Motion:     record.Motion,
			Typewriter: record.Typewriter,
		},
		Appearance: AppearanceSettings{
			Appearance:    theme,
			DarkTheme:     record.DarkTheme,
			LightTheme:    record.LightTheme,
			UIFontSize:    record.UIFontSize,
			ProseFontSize: record.ProseSize,
			LineSpacing:   record.LineSpacing,
			Typeface:      parseTypeface(record.Typeface),
			ProseFont:     record.ProseFont,
			CJKForms:      record.CJKForms,
			DrawnMenus:    record.Menus == "drawn",
		}.Normalized(),
		Keymap:             keys,
		Policy:             values,
		Program:            prog,
		pluginDecls:        newPluginDeclCache(),
		pluginNotice:       notice,
		pluginRiskAccepted: riskAccepted,
	}
	candidate.Plugins = host
	*s = candidate
	return nil
}

// menusName is how a record names the menus chosen: "drawn" for the
// app's own, nothing for the system's.
func menusName(drawn bool) string {
	if drawn {
		return "drawn"
	}
	return ""
}

// parseTypeface is the style a record names, Serif for none or one not
// known.
func parseTypeface(name string) fonts.Style {
	if name == "sans" {
		return fonts.Sans
	}
	return fonts.Serif
}

func appearanceName(theme ThemeChoice) string {
	switch theme {
	case Daybreak:
		return "light"
	case System:
		return "system"
	default:
		return "dark"
	}
}

func parseAppearance(name string) (ThemeChoice, bool) {
	switch name {
	case "dark":
		return Starfield, true
	case "light":
		return Daybreak, true
	case "system":
		return System, true
	default:
		return 0, false
	}
}

func persistedOverrides(keys *keymap.Keymap) map[string]*persistedChord {
	if keys == nil {
		return nil
	}
	overrides := keys.Overrides()
	if len(overrides) == 0 {
		return nil
	}
	out := make(map[string]*persistedChord, len(overrides))
	for command, chord := range overrides {
		var saved *persistedChord
		if chord != nil {
			saved = &persistedChord{Key: chord.Key, Modifiers: uint8(chord.Modifiers)}
		}
		out[string(command)] = saved
	}
	return out
}

func parseOverrides(commands []keymap.Command, saved map[string]*persistedChord) (*keymap.Keymap, error) {
	declared := keymap.Default(commands)
	overrides := keymap.Overrides{}
	for name, saved := range saved {
		command := keymap.CommandID(name)
		if _, ok := declared.Command(command); !ok {
			continue
		}
		if saved == nil {
			overrides[command] = nil
			continue
		}
		chord := keymap.Chord{Key: saved.Key, Modifiers: keymap.Modifiers(saved.Modifiers)}
		overrides[command] = &chord
	}
	keys, err := keymap.New(commands, overrides)
	if err != nil {
		return nil, fmt.Errorf("settings: saved keymap: %w", err)
	}
	return keys, nil
}

// parsePolicyValues reads values against this build's catalog. Options the
// build no longer knows, or values outside their domain, are dropped, so a
// settings record survives a policy being added or removed.
func parsePolicyValues(saved map[string]json.RawMessage) (policy.Values, error) {
	if len(saved) == 0 {
		return nil, nil
	}
	catalog := DefaultState().Program.Catalog()
	known := make(map[string]policy.OptionInfo)
	for _, p := range catalog.Policies {
		for _, o := range p.Options {
			known[o.Key] = o
		}
	}
	values := policy.Values{}
	for key, raw := range saved {
		info, ok := known[key]
		if !ok {
			continue
		}
		value, ok, err := parseOption(info, raw)
		if err != nil {
			return nil, fmt.Errorf("settings: option %s: %w", key, err)
		}
		if ok {
			values[key] = value
		}
	}
	if len(values) == 0 {
		return nil, nil
	}
	return values, nil
}

func parseOption(info policy.OptionInfo, raw json.RawMessage) (any, bool, error) {
	switch info.Kind {
	case policy.OptionBool:
		var value bool
		if err := json.Unmarshal(raw, &value); err != nil {
			return nil, false, nil
		}
		return value, true, nil
	case policy.OptionInt:
		var value int
		if err := json.Unmarshal(raw, &value); err != nil {
			return nil, false, nil
		}
		if value < info.Min || value > info.Max {
			return nil, false, nil
		}
		return value, true, nil
	case policy.OptionText:
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return nil, false, nil
		}
		return value, true, nil
	case policy.OptionEnum:
		return parseChoice(info.Choices, raw)
	case policy.OptionList:
		var raws []json.RawMessage
		if err := json.Unmarshal(raw, &raws); err != nil {
			return nil, false, nil
		}
		if len(raws) == 0 || len(info.Choices) == 0 {
			return nil, false, nil
		}
		list := reflect.MakeSlice(reflect.SliceOf(reflect.TypeOf(info.Choices[0])), 0, len(raws))
		for _, item := range raws {
			value, ok, err := parseChoice(info.Choices, item)
			if err != nil || !ok {
				return nil, false, nil
			}
			list = reflect.Append(list, reflect.ValueOf(value))
		}
		return list.Interface(), true, nil
	}
	return nil, false, nil
}

func parseChoice(choices []any, raw json.RawMessage) (any, bool, error) {
	for _, choice := range choices {
		target := reflect.New(reflect.TypeOf(choice))
		if err := json.Unmarshal(raw, target.Interface()); err != nil {
			continue
		}
		if reflect.DeepEqual(choice, target.Elem().Interface()) {
			return choice, true, nil
		}
	}
	return nil, false, nil
}
