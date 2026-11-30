// Package themes defines Incipit's 1.0 color scheme format, validates and
// resolves palettes from JSON, embeds the built-in schemes, and manages custom
// user themes stored under the app's data folder.
package themes

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	// Kind identifies an Incipit theme document in JSON files, allowing the
	// importer and future global dropover to recognize theme files reliably.
	Kind = "incipit.theme"

	// Version is the stable 1.0 theme schema version.
	Version = 1

	// FileExtension is the canonical suffix for exported and imported theme files.
	FileExtension = ".incipit-theme.json"

	// DefaultDarkID and DefaultLightID are the built-in fallback schemes.
	DefaultDarkID  = "starfield"
	DefaultLightID = "daybreak"
)

var (
	ErrInvalidFormat      = errors.New("themes: not an Incipit theme file")
	ErrUnsupportedVersion = errors.New("themes: unsupported theme schema version")
	ErrInvalidTheme       = errors.New("themes: invalid theme definition")
	ErrInvalidID          = errors.New("themes: invalid theme id")
	ErrBuiltinID          = errors.New("themes: cannot overwrite or remove a built-in theme")
	ErrConflict           = errors.New("themes: a custom theme with this id already exists")
	ErrNotFound           = errors.New("themes: theme not found")
)

var defaultBackdrop = RGBA(0, 0, 0, uint8(math.Round(0.38*255)))

// Appearance is whether a scheme is dark or light.
type Appearance string

const (
	AppearanceDark  Appearance = "dark"
	AppearanceLight Appearance = "light"
)

// FamilyName identifies one of Incipit's six Cosmofi hue families.
type FamilyName string

const (
	FamilyHalo      FamilyName = "halo"
	FamilyAfterglow FamilyName = "afterglow"
	FamilyRemnant   FamilyName = "remnant"
	FamilyUnripe    FamilyName = "unripe"
	FamilyLife      FamilyName = "life"
	FamilyRegolith  FamilyName = "regolith"
)

var allFamilyNames = [6]FamilyName{
	FamilyHalo,
	FamilyAfterglow,
	FamilyRemnant,
	FamilyUnripe,
	FamilyLife,
	FamilyRegolith,
}

// Color is a straight sRGB RGBA color independent of any UI toolkit.
type Color struct {
	R, G, B, A uint8
}

func RGB(r, g, b uint8) Color     { return Color{R: r, G: g, B: b, A: 255} }
func RGBA(r, g, b, a uint8) Color { return Color{R: r, G: g, B: b, A: a} }

func (c Color) Hex() string {
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

func (c Color) mix(other Color, t float64) Color {
	lerp := func(a, b uint8) uint8 {
		return uint8(math.Round(float64(a) + (float64(b)-float64(a))*t))
	}
	return Color{
		R: lerp(c.R, other.R),
		G: lerp(c.G, other.G),
		B: lerp(c.B, other.B),
		A: lerp(c.A, other.A),
	}
}

// RelativeLuminance returns WCAG 2.x relative luminance in [0, 1].
func (c Color) RelativeLuminance() float64 {
	ch := func(v uint8) float64 {
		s := float64(v) / 255.0
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(c.R) + 0.7152*ch(c.G) + 0.0722*ch(c.B)
}

// ContrastRatio returns the WCAG 2.x contrast ratio between c and other (>= 1).
func (c Color) ContrastRatio(other Color) float64 {
	l1, l2 := c.RelativeLuminance(), other.RelativeLuminance()
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

func parseHex(raw string, allowAlpha bool) (Color, error) {
	s := strings.TrimSpace(raw)
	if len(s) == 7 && s[0] == '#' {
		v, err := strconv.ParseUint(s[1:], 16, 32)
		if err != nil {
			return Color{}, fmt.Errorf("%w: invalid hex %q", ErrInvalidTheme, raw)
		}
		return RGB(uint8(v>>16), uint8(v>>8), uint8(v)), nil
	}
	if allowAlpha && len(s) == 9 && s[0] == '#' {
		v, err := strconv.ParseUint(s[1:], 16, 32)
		if err != nil {
			return Color{}, fmt.Errorf("%w: invalid hex %q", ErrInvalidTheme, raw)
		}
		return RGBA(uint8(v>>24), uint8(v>>16), uint8(v>>8), uint8(v)), nil
	}
	if allowAlpha {
		return Color{}, fmt.Errorf("%w: expected #rrggbb or #rrggbbaa, got %q", ErrInvalidTheme, raw)
	}
	return Color{}, fmt.Errorf("%w: expected #rrggbb, got %q", ErrInvalidTheme, raw)
}

// ValidID reports whether id is a safe, lowercase kebab-case theme identifier
// of length 1..64 starting with [a-z0-9].
func ValidID(id string) bool {
	if len(id) == 0 || len(id) > 64 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		isAlnum := (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
		if !isAlnum && (i == 0 || c != '-') {
			return false
		}
	}
	return true
}

func normalizeID(name string) string {
	low := strings.ToLower(filepath.Base(strings.TrimSpace(name)))
	low = strings.TrimSuffix(strings.TrimSuffix(low, FileExtension), ".json")
	var b strings.Builder
	prevDash := false
	for _, r := range low {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if b.Len() > 0 && !prevDash {
			b.WriteByte('-')
			prevDash = true
		}
		if b.Len() >= 64 {
			break
		}
	}
	return strings.Trim(b.String(), "-")
}

// ThemeSpec is the stable 1.0 JSON schema for an Incipit color scheme file.
type ThemeSpec struct {
	Schema     string         `json:"$schema,omitempty"`
	Kind       string         `json:"kind"`
	Version    int            `json:"version"`
	ID         string         `json:"id,omitempty"`
	Name       string         `json:"name"`
	Author     string         `json:"author,omitempty"`
	Appearance Appearance     `json:"appearance"`
	Surfaces   SurfacesSpec   `json:"surfaces"`
	Borders    BordersSpec    `json:"borders"`
	Text       TextSpec       `json:"text"`
	Scrollbar  *ScrollbarSpec `json:"scrollbar,omitempty"`
	Families   FamiliesSpec   `json:"families"`
	Overrides  *OverridesSpec `json:"overrides,omitempty"`
}

type SurfacesSpec struct {
	Background string `json:"background"`
	Page       string `json:"page"`
	Elevated   string `json:"elevated,omitempty"`
	Inset      string `json:"inset,omitempty"`
}

type BordersSpec struct {
	Default string `json:"default"`
	Subtle  string `json:"subtle,omitempty"`
}

type TextSpec struct {
	Primary  string `json:"primary"`
	Emphasis string `json:"emphasis,omitempty"`
	Muted    string `json:"muted"`
}

type ScrollbarSpec struct {
	Thumb      string `json:"thumb,omitempty"`
	ThumbHover string `json:"thumbHover,omitempty"`
}

// FamilySpec accepts either a single "#rrggbb" shorthand (setting Foreground)
// or a full object with optional surface, muted, and emphasis shades.
type FamilySpec struct {
	Surface    string `json:"surface,omitempty"`
	Muted      string `json:"muted,omitempty"`
	Foreground string `json:"foreground"`
	Emphasis   string `json:"emphasis,omitempty"`
}

func (f *FamilySpec) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '"' {
		var hex string
		if err := json.Unmarshal(trimmed, &hex); err != nil {
			return err
		}
		*f = FamilySpec{Foreground: hex}
		return nil
	}
	type plain FamilySpec
	var p plain
	if err := json.Unmarshal(trimmed, &p); err != nil {
		return err
	}
	*f = FamilySpec(p)
	return nil
}

func (f FamilySpec) MarshalJSON() ([]byte, error) {
	if f.Surface == "" && f.Muted == "" && f.Emphasis == "" {
		return json.Marshal(f.Foreground)
	}
	type plain FamilySpec
	return json.Marshal(plain(f))
}

type FamiliesSpec struct {
	Accent    FamilyName `json:"accent,omitempty"`
	Halo      FamilySpec `json:"halo"`
	Afterglow FamilySpec `json:"afterglow"`
	Remnant   FamilySpec `json:"remnant"`
	Unripe    FamilySpec `json:"unripe"`
	Life      FamilySpec `json:"life"`
	Regolith  FamilySpec `json:"regolith"`
}

type OverridesSpec struct {
	Backdrop string               `json:"backdrop,omitempty"`
	Accent   *AccentOverridesSpec `json:"accent,omitempty"`
	Status   *StatusOverridesSpec `json:"status,omitempty"`
	Prose    *ProseOverridesSpec  `json:"prose,omitempty"`
	Code     *CodeOverridesSpec   `json:"code,omitempty"`
}

type AccentOverridesSpec struct {
	OnAccent string `json:"onAccent,omitempty"`
}

type StatusOverridesSpec struct {
	Info    *StatusColorSpec `json:"info,omitempty"`
	Warning *StatusColorSpec `json:"warning,omitempty"`
	Success *StatusColorSpec `json:"success,omitempty"`
	Danger  *StatusColorSpec `json:"danger,omitempty"`
}

type StatusColorSpec struct {
	Foreground string `json:"foreground,omitempty"`
	Background string `json:"background,omitempty"`
	Border     string `json:"border,omitempty"`
}

type ProseOverridesSpec struct {
	Emphasis  *ProseSpanSpec `json:"emphasis,omitempty"`
	Strong    *ProseSpanSpec `json:"strong,omitempty"`
	Selection string         `json:"selection,omitempty"`
}

type ProseSpanSpec struct {
	Foreground string `json:"foreground,omitempty"`
	Background string `json:"background,omitempty"`
}

type CodeOverridesSpec struct {
	Keyword     string `json:"keyword,omitempty"`
	Type        string `json:"type,omitempty"`
	Constant    string `json:"constant,omitempty"`
	Number      string `json:"number,omitempty"`
	String      string `json:"string,omitempty"`
	Escape      string `json:"escape,omitempty"`
	Comment     string `json:"comment,omitempty"`
	Func        string `json:"func,omitempty"`
	Variable    string `json:"variable,omitempty"`
	Property    string `json:"property,omitempty"`
	Operator    string `json:"operator,omitempty"`
	Punctuation string `json:"punctuation,omitempty"`
	Section     string `json:"section,omitempty"`
	Inserted    string `json:"inserted,omitempty"`
	Deleted     string `json:"deleted,omitempty"`
	Error       string `json:"error,omitempty"`
}

// ResolvedFamily is a validated, fully populated hue family.
type ResolvedFamily struct {
	Surface    Color
	Muted      Color
	Foreground Color
	Emphasis   Color
}

// ResolvedStatus is a validated, fully populated status color triple.
type ResolvedStatus struct {
	Foreground Color
	Background Color
	Border     Color
}

// ResolvedPalette is the complete, deterministic color palette derived from a
// ThemeSpec. Every field is populated and ready for direct UI translation.
type ResolvedPalette struct {
	ID            string
	Name          string
	Author        string
	Dark          bool
	DefaultAccent int

	Background Color
	Page       Color
	Elevated   Color
	Inset      Color

	BorderDefault Color
	BorderSubtle  Color

	TextPrimary  Color
	TextEmphasis Color
	TextMuted    Color

	ScrollbarThumb      Color
	ScrollbarThumbHover Color

	Families [6]ResolvedFamily

	Backdrop         Color
	HasOnAccent      bool
	OnAccentOverride Color

	StatusInfo    ResolvedStatus
	StatusWarning ResolvedStatus
	StatusSuccess ResolvedStatus
	StatusDanger  ResolvedStatus

	ProseEmphasisFg   Color
	ProseEmphasisBg   Color
	ProseStrongFg     Color
	ProseStrongBg     Color
	HasProseSelection bool
	ProseSelection    Color

	CodeKeyword     Color
	CodeType        Color
	CodeConstant    Color
	CodeNumber      Color
	CodeString      Color
	CodeEscape      Color
	CodeComment     Color
	CodeFunc        Color
	CodeVariable    Color
	CodeProperty    Color
	CodeOperator    Color
	CodePunctuation Color
	CodeSection     Color
	CodeInserted    Color
	CodeDeleted     Color
	CodeError       Color
}

// OnAccent returns the readable ink on top of accentFg.
func (p ResolvedPalette) OnAccent(accentFg Color) Color {
	if p.HasOnAccent {
		return p.OnAccentOverride
	}
	if p.Background.ContrastRatio(accentFg) >= p.TextEmphasis.ContrastRatio(accentFg) {
		return p.Background
	}
	return p.TextEmphasis
}

// Sniff reports whether data is a JSON object declaring kind "incipit.theme".
func Sniff(data []byte) bool {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return false
	}
	var head struct {
		Kind    string `json:"kind"`
		Version int    `json:"version"`
	}
	return json.Unmarshal(trimmed, &head) == nil && head.Kind == Kind && head.Version > 0
}

// Parse decodes, validates, and resolves a ThemeSpec from JSON bytes.
// When spec.ID is omitted, fallbackID (typically the filename) is normalized.
func Parse(data []byte, fallbackID string) (ThemeSpec, ResolvedPalette, error) {
	var spec ThemeSpec
	if err := json.Unmarshal(data, &spec); err != nil {
		return ThemeSpec{}, ResolvedPalette{}, fmt.Errorf("%w: %v", ErrInvalidFormat, err)
	}
	if spec.Kind != Kind {
		return ThemeSpec{}, ResolvedPalette{}, fmt.Errorf("%w: expected kind %q, got %q", ErrInvalidFormat, Kind, spec.Kind)
	}
	if spec.Version != Version {
		return ThemeSpec{}, ResolvedPalette{}, fmt.Errorf("%w: version %d (supported: %d)", ErrUnsupportedVersion, spec.Version, Version)
	}
	id := strings.TrimSpace(spec.ID)
	if id == "" {
		id = normalizeID(fallbackID)
	}
	if !ValidID(id) {
		return ThemeSpec{}, ResolvedPalette{}, fmt.Errorf("%w: %q", ErrInvalidID, id)
	}
	spec.ID = id
	spec.Name = strings.TrimSpace(spec.Name)
	if spec.Name == "" {
		return ThemeSpec{}, ResolvedPalette{}, fmt.Errorf("%w: missing theme name", ErrInvalidTheme)
	}
	spec.Author = strings.TrimSpace(spec.Author)
	if spec.Appearance != AppearanceDark && spec.Appearance != AppearanceLight {
		return ThemeSpec{}, ResolvedPalette{}, fmt.Errorf("%w: appearance must be %q or %q, got %q", ErrInvalidTheme, AppearanceDark, AppearanceLight, spec.Appearance)
	}

	resolved, err := resolve(spec)
	if err != nil {
		return ThemeSpec{}, ResolvedPalette{}, err
	}
	return spec, resolved, nil
}

type colorParser struct{ err error }

func (cp *colorParser) reqRGB(dst *Color, field, raw string) {
	if cp.err != nil {
		return
	}
	c, err := parseHex(raw, false)
	if err != nil {
		cp.err = fmt.Errorf("%s: %w", field, err)
		return
	}
	*dst = c
}

func (cp *colorParser) optRGB(dst *Color, field, raw string, fallback Color) {
	if raw == "" {
		*dst = fallback
		return
	}
	cp.reqRGB(dst, field, raw)
}

func (cp *colorParser) set(dst *Color, field, raw string, allowAlpha bool) bool {
	if raw == "" || cp.err != nil {
		return false
	}
	c, err := parseHex(raw, allowAlpha)
	if err != nil {
		cp.err = fmt.Errorf("%s: %w", field, err)
		return false
	}
	*dst = c
	return true
}

func resolve(spec ThemeSpec) (ResolvedPalette, error) {
	dark := spec.Appearance == AppearanceDark
	p := ResolvedPalette{
		ID:       spec.ID,
		Name:     spec.Name,
		Author:   spec.Author,
		Dark:     dark,
		Backdrop: defaultBackdrop,
	}

	var cp colorParser
	cp.reqRGB(&p.Background, "surfaces.background", spec.Surfaces.Background)
	cp.reqRGB(&p.Page, "surfaces.page", spec.Surfaces.Page)
	cp.reqRGB(&p.BorderDefault, "borders.default", spec.Borders.Default)
	cp.reqRGB(&p.TextPrimary, "text.primary", spec.Text.Primary)
	cp.reqRGB(&p.TextMuted, "text.muted", spec.Text.Muted)
	if cp.err != nil {
		return ResolvedPalette{}, cp.err
	}

	// Deterministic defaults for omitted neutrals.
	elevatedDefault := p.Page.mix(RGB(255, 255, 255), 0.55)
	insetDefault := p.Background.mix(p.BorderDefault, 0.25)
	emphasisDefault := p.TextPrimary.mix(RGB(0, 0, 0), 0.20)
	if dark {
		elevatedDefault = p.Page.mix(p.TextPrimary, 0.06)
		if p.Background != p.Page {
			insetDefault = p.Page.mix(p.Background, 0.50)
		} else {
			insetDefault = p.Page.mix(p.TextPrimary, 0.04)
		}
		emphasisDefault = p.TextPrimary.mix(RGB(255, 255, 255), 0.35)
	}
	cp.optRGB(&p.Elevated, "surfaces.elevated", spec.Surfaces.Elevated, elevatedDefault)
	cp.optRGB(&p.Inset, "surfaces.inset", spec.Surfaces.Inset, insetDefault)
	cp.optRGB(&p.BorderSubtle, "borders.subtle", spec.Borders.Subtle, p.BorderDefault.mix(p.Page, 0.35))
	cp.optRGB(&p.TextEmphasis, "text.emphasis", spec.Text.Emphasis, emphasisDefault)

	p.ScrollbarThumb = p.BorderDefault.mix(p.TextMuted, 0.22)
	p.ScrollbarThumbHover = p.BorderDefault.mix(p.TextMuted, 0.45)
	if spec.Scrollbar != nil {
		cp.set(&p.ScrollbarThumb, "scrollbar.thumb", spec.Scrollbar.Thumb, false)
		cp.set(&p.ScrollbarThumbHover, "scrollbar.thumbHover", spec.Scrollbar.ThumbHover, false)
	}

	if spec.Families.Accent != "" {
		idx := slices.Index(allFamilyNames[:], spec.Families.Accent)
		if idx < 0 {
			return ResolvedPalette{}, fmt.Errorf("%w: unknown families.accent %q", ErrInvalidTheme, spec.Families.Accent)
		}
		p.DefaultAccent = idx
	}

	rawFamilies := [6]FamilySpec{
		spec.Families.Halo,
		spec.Families.Afterglow,
		spec.Families.Remnant,
		spec.Families.Unripe,
		spec.Families.Life,
		spec.Families.Regolith,
	}
	for i, fs := range rawFamilies {
		prefix := "families." + string(allFamilyNames[i])
		var fg Color
		cp.reqRGB(&fg, prefix+".foreground", fs.Foreground)
		if cp.err != nil {
			return ResolvedPalette{}, cp.err
		}
		surfMix, emphTarget := 0.18, RGB(0, 0, 0)
		if dark {
			surfMix, emphTarget = 0.17, RGB(255, 255, 255)
		}
		fam := ResolvedFamily{Foreground: fg}
		cp.optRGB(&fam.Surface, prefix+".surface", fs.Surface, p.Page.mix(fg, surfMix))
		cp.optRGB(&fam.Muted, prefix+".muted", fs.Muted, p.Page.mix(fg, 0.48))
		cp.optRGB(&fam.Emphasis, prefix+".emphasis", fs.Emphasis, fg.mix(emphTarget, 0.08))
		p.Families[i] = fam
	}
	if cp.err != nil {
		return ResolvedPalette{}, cp.err
	}

	statusOf := func(f ResolvedFamily) ResolvedStatus {
		return ResolvedStatus{Foreground: f.Foreground, Background: f.Surface, Border: f.Muted}
	}
	p.StatusInfo = statusOf(p.Families[0])    // halo
	p.StatusDanger = statusOf(p.Families[1])  // afterglow
	p.StatusSuccess = statusOf(p.Families[4]) // life
	p.StatusWarning = statusOf(p.Families[5]) // regolith

	const proseWashAlpha = 140 // round(0.55 * 255)
	p.ProseEmphasisFg = p.Families[3].Foreground
	p.ProseEmphasisBg = RGBA(p.Families[3].Surface.R, p.Families[3].Surface.G, p.Families[3].Surface.B, proseWashAlpha)
	p.ProseStrongFg = p.Families[5].Foreground
	p.ProseStrongBg = RGBA(p.Families[5].Surface.R, p.Families[5].Surface.G, p.Families[5].Surface.B, proseWashAlpha)

	// Defaults follow Cosmofi's Éclat syntax roles.
	p.CodeKeyword = p.Families[1].Foreground
	p.CodeType = p.Families[5].Foreground
	p.CodeConstant = p.Families[4].Emphasis
	p.CodeNumber = p.Families[5].Foreground
	p.CodeString = p.Families[3].Foreground
	p.CodeEscape = p.TextMuted
	p.CodeComment = p.TextMuted
	p.CodeFunc = p.Families[0].Foreground
	p.CodeVariable = p.Families[0].Foreground
	p.CodeProperty = p.Families[0].Foreground
	p.CodeOperator = p.TextMuted
	p.CodePunctuation = p.TextMuted
	p.CodeSection = p.Families[4].Emphasis
	p.CodeInserted = p.Families[4].Foreground
	p.CodeDeleted = p.Families[1].Foreground
	p.CodeError = p.Families[1].Emphasis

	if spec.Overrides != nil {
		applyOverrides(&cp, &p, spec.Overrides)
		if cp.err != nil {
			return ResolvedPalette{}, cp.err
		}
	}
	return p, nil
}

func applyOverrides(cp *colorParser, p *ResolvedPalette, ov *OverridesSpec) {
	cp.set(&p.Backdrop, "overrides.backdrop", ov.Backdrop, true)
	if ov.Accent != nil {
		p.HasOnAccent = cp.set(&p.OnAccentOverride, "overrides.accent.onAccent", ov.Accent.OnAccent, false)
	}
	if ov.Status != nil {
		applyStatus := func(name string, dst *ResolvedStatus, spec *StatusColorSpec) {
			if spec == nil {
				return
			}
			cp.set(&dst.Foreground, "overrides.status."+name+".foreground", spec.Foreground, false)
			cp.set(&dst.Background, "overrides.status."+name+".background", spec.Background, true)
			cp.set(&dst.Border, "overrides.status."+name+".border", spec.Border, false)
		}
		applyStatus("info", &p.StatusInfo, ov.Status.Info)
		applyStatus("warning", &p.StatusWarning, ov.Status.Warning)
		applyStatus("success", &p.StatusSuccess, ov.Status.Success)
		applyStatus("danger", &p.StatusDanger, ov.Status.Danger)
	}
	if ov.Prose != nil {
		if ov.Prose.Emphasis != nil {
			cp.set(&p.ProseEmphasisFg, "overrides.prose.emphasis.foreground", ov.Prose.Emphasis.Foreground, false)
			cp.set(&p.ProseEmphasisBg, "overrides.prose.emphasis.background", ov.Prose.Emphasis.Background, true)
		}
		if ov.Prose.Strong != nil {
			cp.set(&p.ProseStrongFg, "overrides.prose.strong.foreground", ov.Prose.Strong.Foreground, false)
			cp.set(&p.ProseStrongBg, "overrides.prose.strong.background", ov.Prose.Strong.Background, true)
		}
		p.HasProseSelection = cp.set(&p.ProseSelection, "overrides.prose.selection", ov.Prose.Selection, true)
	}
	if ov.Code != nil {
		cp.set(&p.CodeKeyword, "overrides.code.keyword", ov.Code.Keyword, false)
		cp.set(&p.CodeType, "overrides.code.type", ov.Code.Type, false)
		cp.set(&p.CodeConstant, "overrides.code.constant", ov.Code.Constant, false)
		cp.set(&p.CodeNumber, "overrides.code.number", ov.Code.Number, false)
		cp.set(&p.CodeString, "overrides.code.string", ov.Code.String, false)
		cp.set(&p.CodeEscape, "overrides.code.escape", ov.Code.Escape, false)
		cp.set(&p.CodeComment, "overrides.code.comment", ov.Code.Comment, false)
		cp.set(&p.CodeFunc, "overrides.code.func", ov.Code.Func, false)
		cp.set(&p.CodeVariable, "overrides.code.variable", ov.Code.Variable, false)
		cp.set(&p.CodeProperty, "overrides.code.property", ov.Code.Property, false)
		cp.set(&p.CodeOperator, "overrides.code.operator", ov.Code.Operator, false)
		cp.set(&p.CodePunctuation, "overrides.code.punctuation", ov.Code.Punctuation, false)
		cp.set(&p.CodeSection, "overrides.code.section", ov.Code.Section, false)
		cp.set(&p.CodeInserted, "overrides.code.inserted", ov.Code.Inserted, false)
		cp.set(&p.CodeDeleted, "overrides.code.deleted", ov.Code.Deleted, false)
		cp.set(&p.CodeError, "overrides.code.error", ov.Code.Error, false)
	}
}
