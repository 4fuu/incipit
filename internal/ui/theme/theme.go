// Package theme maps Incipit's semantic materials and independent prose
// metrics into values MyGo paints. It is the only package that translates the
// product palette into MyGo's control theme.
package theme

import (
	"time"

	"github.com/caelyreth/incipit/internal/app/themes"
	"github.com/caelyreth/incipit/locales"
	"github.com/egoist/mygo/ui"
)

type Appearance uint8

const (
	Starfield Appearance = iota + 1
	Daybreak
)

// Accent is one of Cosmofi's six hued families. Static and Moonveil, the
// first and last of its palette, are the neutrals text is made of.
type Accent uint8

const (
	Halo Accent = iota
	Afterglow
	Remnant
	Unripe
	Life
	Regolith
)

var AllAccents = [...]Accent{Halo, Afterglow, Remnant, Unripe, Life, Regolith}

func (a Accent) Label() string {
	switch a {
	case Halo:
		return locales.ColorHalo()
	case Remnant:
		return locales.ColorRemnant()
	case Unripe:
		return locales.ColorUnripe()
	case Life:
		return locales.ColorLife()
	case Regolith:
		return locales.ColorRegolith()
	default:
		return locales.ColorAfterglow()
	}
}

// Family is one hue in Cosmofi's four roles.
type Family struct {
	Surface    ui.Color
	Muted      ui.Color
	Foreground ui.Color
	Emphasis   ui.Color
}

// What a thing is doing shows as the ink laid over whatever it stands
// on, never as a gray of its own: the same step on the chrome, the page,
// what is raised or what is set in, and never darker on one than on
// another. Under the pointer, pressed, chosen: each louder than the last.
// They are Cosmofi's states, kept here by hand.
const (
	StateHover   float32 = 0.08
	StatePressed float32 = 0.12
	StateChosen  float32 = 0.16
)

// The accent comes in as few steps, one meaning each: a hint under the
// pointer on what is the accent's, a tint on what something is dropped
// on or is taken, its surface on what is chosen in its hue, and strong
// for a ring around what has the keys. They are Cosmofi's tints.
const (
	TintHint   float32 = 0.08
	TintFill   float32 = 0.16
	TintStrong float32 = 0.85
)

type Surfaces struct {
	Background ui.Color
	Panel      ui.Color
	Page       ui.Color
	Inset      ui.Color
	// Chosen is a chosen row's fill in a list: neutral, laid over its
	// ground, louder than a hover, and marked with the accent at its edge
	// by the list.
	Chosen   ui.Color
	Backdrop ui.Color
	Elevated ui.Color
	// Inverse is what is chosen among a few, as which of the lane's
	// places the field shows: moonveil's ink as its ground, OnInverse its
	// words.
	Inverse ui.Color
}

type TextColors struct {
	Default   ui.Color
	Heading   ui.Color
	Muted     ui.Color
	OnInverse ui.Color
}

type IconColors struct {
	Default ui.Color
	Muted   ui.Color
	Accent  ui.Color
}

type BorderColors struct {
	Default  ui.Color
	Variant  ui.Color
	Focused  ui.Color
	Selected ui.Color
}

type ElementColors struct {
	Background ui.Color
	Hover      ui.Color
	Selected   ui.Color
}

type AccentColors struct {
	Foreground ui.Color
	// Hint, Tint and Strong are the accent's ink laid over its ground
	// (TintHint, TintFill, TintStrong); Muted is its opaque surface.
	Hint     ui.Color
	Tint     ui.Color
	Muted    ui.Color
	Strong   ui.Color
	OnAccent ui.Color
}

type ScrollbarColors struct {
	Thumb      ui.Color
	ThumbHover ui.Color
}

type StatusColor struct {
	Foreground ui.Color
	Background ui.Color
	Border     ui.Color
}

type StatusColors struct {
	Info    StatusColor
	Warning StatusColor
	Success StatusColor
	Danger  StatusColor
}

// TagColors are a tag's, in the page as in a list: quiet, neutral, so a
// sheet's tags never add a hue to the window.
type TagColors struct {
	Background ui.Color
	Foreground ui.Color
}

type ProseColors struct {
	Text               ui.Color
	Strong             ui.Color
	Notation           ui.Color
	Subtle             ui.Color
	Selection          ui.Color
	Emphasis           ui.Color
	EmphasisBackground ui.Color
	StrongForeground   ui.Color
	StrongBackground   ui.Color
}

type CodeColors struct {
	Keyword     ui.Color
	Type        ui.Color
	Constant    ui.Color
	Number      ui.Color
	String      ui.Color
	Escape      ui.Color
	Comment     ui.Color
	Func        ui.Color
	Variable    ui.Color
	Property    ui.Color
	Operator    ui.Color
	Punctuation ui.Color
	Section     ui.Color
	Inserted    ui.Color
	Deleted     ui.Color
	Error       ui.Color
}

// Theme is the complete semantic product theme, independent of the subset of
// fields MyGo exposes in ui.Theme. Every color field is a fixed ui.Color field
// or array so Transition animates all theme and syntax colors smoothly.
type Theme struct {
	Dark         bool
	SchemeID     string
	AccentFamily Accent
	Surface      Surfaces
	Text         TextColors
	Icon         IconColors
	Border       BorderColors
	Element      ElementColors
	GhostElement ElementColors
	Accent       AccentColors
	Status       StatusColors
	Scrollbar    ScrollbarColors
	Tag          TagColors
	Prose        ProseColors
	Code         CodeColors
	// Families are the six hues, by Accent, for what wears a color of its
	// own, as a group.
	Families [len(AllAccents)]Family
}

type Settings struct {
	Appearance Appearance
	// Palette is the resolved color scheme to paint. When nil, Semantic falls
	// back to the built-in Starfield or Daybreak palette matching Appearance.
	Palette       *themes.ResolvedPalette
	Accent        Accent
	UIFontSize    float32
	ProseFontSize float32
	LineSpacing   float32
	// ProseFamily is the prose's family list, ProseFontFamily alone when
	// empty.
	ProseFamily string
	// DrawnMenus draws the popup menus in the window's flyouts on macOS,
	// as they always are on Windows and Linux.
	DrawnMenus bool
}

const (
	MinUIFontSize     float32 = 12
	MaxUIFontSize     float32 = 24
	DefaultUIFontSize float32 = 16
	// DefaultProseFontSize is a reading size for a page: larger than the
	// interface, as a book's text is, but not a display size.
	DefaultProseFontSize float32 = 17
)

func DefaultSettings() Settings {
	return Settings{
		Appearance:    Starfield,
		Accent:        Halo,
		UIFontSize:    DefaultUIFontSize,
		ProseFontSize: DefaultProseFontSize,
		LineSpacing:   DefaultLineSpacing,
	}
}

// WithPalette returns settings updated to paint palette with its polarity and
// default accent family.
func (s Settings) WithPalette(p themes.ResolvedPalette) Settings {
	copyP := p
	s.Palette = &copyP
	if p.Dark {
		s.Appearance = Starfield
	} else {
		s.Appearance = Daybreak
	}
	s.Accent = Accent(p.DefaultAccent)
	return s
}

// Prose is document text's style under these settings.
func (s Settings) Prose() ProseStyle {
	p := NewProseStyle(s.ProseFontSize).WithSpacing(s.LineSpacing)
	if s.ProseFamily != "" {
		p.Family = s.ProseFamily
	}
	return p
}

func (s Settings) Normalized() Settings {
	s.UIFontSize = clamp(s.UIFontSize, MinUIFontSize, MaxUIFontSize)
	prose := s.Prose()
	s.ProseFontSize, s.LineSpacing = prose.FontSize, prose.Spacing
	return s
}

func (s Settings) resolvedPalette() themes.ResolvedPalette {
	if s.Palette != nil {
		return *s.Palette
	}
	if s.Appearance == Daybreak {
		return themes.DefaultLight()
	}
	return themes.DefaultDark()
}

func uiColor(c themes.Color) ui.Color {
	return ui.Color{R: c.R, G: c.G, B: c.B, A: c.A}
}

func (s Settings) Semantic() Theme {
	p := s.resolvedPalette()
	var families [len(AllAccents)]Family
	for i, f := range p.Families {
		families[i] = Family{
			Surface:    uiColor(f.Surface),
			Muted:      uiColor(f.Muted),
			Foreground: uiColor(f.Foreground),
			Emphasis:   uiColor(f.Emphasis),
		}
	}
	accentIdx := s.Accent
	if int(accentIdx) >= len(families) {
		accentIdx = Halo
	}
	accent := families[accentIdx]
	accentRaw := p.Families[accentIdx]

	bg := uiColor(p.Background)
	page := uiColor(p.Page)
	raised := uiColor(p.Elevated)
	inset := uiColor(p.Inset)
	hairline := uiColor(p.BorderDefault)
	subtle := uiColor(p.BorderSubtle)
	ink := uiColor(p.TextPrimary)
	emphasis := uiColor(p.TextEmphasis)
	muted := uiColor(p.TextMuted)
	guide := uiColor(p.ScrollbarThumb)
	track := uiColor(p.ScrollbarThumbHover)

	selection := accent.Surface
	if p.HasProseSelection {
		selection = uiColor(p.ProseSelection)
	}
	return Theme{
		Dark:         p.Dark,
		SchemeID:     p.ID,
		AccentFamily: accentIdx,
		Surface: Surfaces{
			Background: bg,
			Panel:      bg,
			Page:       page,
			Inset:      inset,
			Chosen:     ink.Alpha(StateChosen),
			Backdrop:   uiColor(p.Backdrop),
			Elevated:   raised,
			Inverse:    emphasis,
		},
		Text: TextColors{
			Default:   ink,
			Heading:   emphasis,
			Muted:     muted,
			OnInverse: bg,
		},
		Icon: IconColors{
			Default: ink,
			Muted:   muted,
			Accent:  accent.Foreground,
		},
		Border: BorderColors{
			Default:  hairline,
			Variant:  subtle,
			Focused:  accent.Foreground,
			Selected: accent.Foreground,
		},
		Element: ElementColors{
			Background: inset,
			Hover:      ink.Alpha(StateHover).Over(inset),
			Selected:   ink.Alpha(StatePressed).Over(inset),
		},
		GhostElement: ElementColors{
			Background: ui.Transparent,
			Hover:      ink.Alpha(StateHover),
			Selected:   ink.Alpha(StatePressed),
		},
		Accent: AccentColors{
			Foreground: accent.Foreground,
			Hint:       accent.Foreground.Alpha(TintHint),
			Tint:       accent.Foreground.Alpha(TintFill),
			Muted:      accent.Surface,
			Strong:     accent.Foreground.Alpha(TintStrong),
			OnAccent:   uiColor(p.OnAccent(accentRaw.Foreground)),
		},
		Status: StatusColors{
			Info:    StatusColor{Foreground: uiColor(p.StatusInfo.Foreground), Background: uiColor(p.StatusInfo.Background), Border: uiColor(p.StatusInfo.Border)},
			Warning: StatusColor{Foreground: uiColor(p.StatusWarning.Foreground), Background: uiColor(p.StatusWarning.Background), Border: uiColor(p.StatusWarning.Border)},
			Success: StatusColor{Foreground: uiColor(p.StatusSuccess.Foreground), Background: uiColor(p.StatusSuccess.Background), Border: uiColor(p.StatusSuccess.Border)},
			Danger:  StatusColor{Foreground: uiColor(p.StatusDanger.Foreground), Background: uiColor(p.StatusDanger.Background), Border: uiColor(p.StatusDanger.Border)},
		},
		Scrollbar: ScrollbarColors{
			Thumb:      guide,
			ThumbHover: track,
		},
		Tag: TagColors{
			// Between a hover and a press, laid over its ground: a tag
			// stays a step off the row it stands in, hovered or not.
			Background: ink.Alpha((StateHover + StatePressed) / 2),
			Foreground: muted,
		},
		Prose: ProseColors{
			Text:               ink,
			Strong:             emphasis,
			Notation:           muted,
			Subtle:             hairline,
			Selection:          selection,
			Emphasis:           uiColor(p.ProseEmphasisFg),
			EmphasisBackground: uiColor(p.ProseEmphasisBg),
			StrongForeground:   uiColor(p.ProseStrongFg),
			StrongBackground:   uiColor(p.ProseStrongBg),
		},
		Code: CodeColors{
			Keyword:     uiColor(p.CodeKeyword),
			Type:        uiColor(p.CodeType),
			Constant:    uiColor(p.CodeConstant),
			Number:      uiColor(p.CodeNumber),
			String:      uiColor(p.CodeString),
			Escape:      uiColor(p.CodeEscape),
			Comment:     uiColor(p.CodeComment),
			Func:        uiColor(p.CodeFunc),
			Variable:    uiColor(p.CodeVariable),
			Property:    uiColor(p.CodeProperty),
			Operator:    uiColor(p.CodeOperator),
			Punctuation: uiColor(p.CodePunctuation),
			Section:     uiColor(p.CodeSection),
			Inserted:    uiColor(p.CodeInserted),
			Deleted:     uiColor(p.CodeDeleted),
			Error:       uiColor(p.CodeError),
		},
		Families: families,
	}
}

// MyGoTheme overlays the Incipit semantic colors onto MyGo's control theme.
func (s Settings) MyGoTheme() *ui.Theme {
	return s.MyGoThemeFor(s.Normalized().Semantic())
}

// MyGoThemeFor is MyGoTheme painted in semantic, such as a theme partway
// through a Transition, at these settings' scale. Every color is
// semantic's, so the controls blend as it does; it is dark while its
// background's relative luminance is below perceptual mid-gray, turning over
// halfway through a blend between dark and light schemes.
func (s Settings) MyGoThemeFor(semantic Theme) *ui.Theme {
	normalized := s.Normalized()
	result := ui.LightTheme()
	bg := semantic.Surface.Background
	result.Dark = themes.RGB(bg.R, bg.G, bg.B).RelativeLuminance() < 0.184
	result.Background = semantic.Surface.Background
	result.Surface = semantic.Element.Background
	result.SurfaceHover = semantic.Element.Hover
	result.SurfacePressed = semantic.Element.Selected
	result.Border = semantic.Border.Default
	result.Text = semantic.Text.Default
	result.TextMuted = semantic.Text.Muted
	result.Accent = semantic.Accent.Foreground
	result.AccentHover = semantic.Accent.Foreground
	result.AccentPressed = semantic.Accent.Foreground
	result.AccentText = semantic.Accent.OnAccent
	result.Danger = semantic.Status.Danger.Foreground
	result.Warning = semantic.Status.Warning.Foreground
	result.Success = semantic.Status.Success.Foreground
	result.Selection = semantic.Prose.Selection
	result.Focus = semantic.Border.Focused
	result.Scrollbar = semantic.Scrollbar.Thumb
	scale := normalized.UIFontSize / DefaultUIFontSize
	result.ScrollbarWidth = 6 * scale
	result.Radius = 8 * scale
	result.Spacing = 4 * scale
	result.FontSize = normalized.UIFontSize
	result.Font = UIFontFamily
	// A hint waits for the pointer to rest, so reading the field with the
	// pointer anywhere sets none off.
	result.TooltipDelay = 800 * time.Millisecond
	return result
}

func clamp(value, low, high float32) float32 {
	return max(low, min(value, high))
}
