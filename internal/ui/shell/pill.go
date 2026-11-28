package shell

import (
	"math"
	"strconv"
	"strings"

	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/egoist/mygo/ui"
)

// The pill is where the field's query is written, and the query's
// conditions stand around it as ribbons, each saying its condition in
// words in the color of what it names: the first under the pill, the next
// over it, and so on, outward on either side as the field's cards go, so
// what is written always has the pill's whole width. Nothing of the
// query's language is ever written in the pill for them: a condition
// comes in by a click on the field, or by a key opened from the ribbons
// and one of its values taken (completion.go). A ribbon's × takes it away,
// as Backspace with nothing written takes the last; pressed, a ribbon
// opens its key to change it, and pressed with Option it turns to its
// opposite. Return opens the row the keys are on or takes what an open key
// holds, Tab takes a suggestion, the arrows move along the suggestions or
// the field's rows, and Escape closes an open key, then puts the
// suggestions away, then lets go of the pill; on the field, it puts the
// words away, then the conditions, then goes to the desk. Written after ">", what the pill holds names the app's commands.
// Beside it on the horizon stands Incipit's name, before it.

// horizonSide is how much room, at the reference type size, the field
// keeps on either side of the pill: for Incipit's name before it, and as
// much after it, so the pill stands in the middle.
const horizonSide = 140

// horizonView is what stands on the horizon at r: the pill, the ribbons
// around it as rl lays them out, Incipit's name before it, and the
// field's live statistics after it.
func (s *State) horizonView(c *ui.Context, semantic theme.Theme, r stageRect, rl ribbonLayout, w, k float32, animate bool) {
	gap := 12 * k
	// Pressed, Incipit's name goes home, as the field lane's Home does.
	mark := ui.ButtonBase(c.Key("wordmark")).Absolute().Top(0).Right(w-r.X+gap).Height(r.H).
		Translate(0, r.Y).
		AlignItems(ui.Center).FocusRing(false).KeepFocus().Label("Incipit")
	components.Hint(c, semantic, mark, locales.Home(), s.binding(VerbHome), components.HintAbove)
	if mark.Clicked() {
		s.goHome()
	}
	mark.Children(func() {
		components.Wordmark(c, "name", semantic, 22*k)
	})
	acts := s.fieldActions()
	s.noticeView(c, semantic, r, w, gap, k, animate)
	s.horizonStats(c, semantic, r, w, gap, animate)
	// The ribbons first, as they were laid out for what the pill held as
	// the frame began: the pill, taking the keys, may change it.
	// Carry the pill's vertical offset on an unclipped parent so each
	// ribbon's Scale transition never scales the horizon translation.
	ui.Box(c).Key("ribbons").Absolute().Left(0).Top(0).Translate(0, r.Y).Children(func() {
		for _, p := range rl.places {
			s.ribbon(c, semantic, p, k, animate)
		}
	})
	s.pillView(c, semantic, r, acts, k, animate)
	s.actionsView(c, semantic, acts, r, w, gap, k, animate)
}

type fieldStatsState struct {
	count, words components.RollingNumber
	lastWords    int
}

func (s *State) horizonStats(c *ui.Context, semantic theme.Theme, r stageRect, w, gap float32, animate bool) {
	if s.Library == nil {
		return
	}
	maxW := max(0, w-(r.X+r.W+gap)-gap)
	if maxW <= 0 {
		return
	}
	st := s.field.found.stats
	size := theme.TextXSmall.Size(s.Settings.UIFontSize)
	lineH := theme.TextXSmall.LineHeight(s.Settings.UIFontSize)
	ink := semantic.Text.Muted
	spaceGapW, _ := c.MeasureText(0, ui.Span{Text: "0 0", Font: theme.UIFontFamily, Size: size})
	pairW, _ := c.MeasureText(0, ui.Span{Text: "00", Font: theme.UIFontFamily, Size: size})
	spaceW := max(size*0.25, spaceGapW-pairW)
	sepW, _ := c.MeasureText(0, ui.Span{Text: "·", Font: theme.UIFontFamily, Size: size})

	var unit string
	switch st.mode {
	case statCommands:
		unit = locales.UnitCommands(st.count)
	case statSettings:
		unit = locales.UnitSections(st.count)
	default:
		unit = locales.UnitSheets(st.count)
		s.field.stats.lastWords = st.words
	}
	// Lifted in its layout, and carried along with the pill by a translation.
	row := ui.Row(c).Key("field-stats").Absolute().Top(-components.UIOpticalLift(s.Settings.UIFontSize)).Left(r.X+r.W+gap).Height(r.H).
		MaxWidth(maxW).AlignItems(ui.Center).IgnoreInput(!s.queryWritten()).Clip().
		Translate(0, r.Y)
	// The place's actions open, they stand where the stats did.
	acting := map[bool]float32{true: 1}[s.field.acting]
	standing := map[bool]float32{true: 1}[s.actionsStand()]
	if animate {
		acting = components.Follow(row, "acting", acting, components.MotionQuick)
		standing = components.Follow(row, "standing", standing, components.MotionQuick)
	}
	s.field.actingShown = acting
	// A notice stands where they do, as long as it stands, and so do the
	// actions standing open (actionsStand).
	away := max(acting, s.field.told, standing)
	row.Opacity(1 - away)
	row.Children(func() {
		s.field.stats.count.View(c, "stat-count", st.count, size, lineH, ink, animate)
		ui.Box(c.Key("stat-unit-gap")).Width(spaceW).Shrink(0)
		components.AnimatedText(c, "stat-unit", unit, size, lineH, ink, animate)

		wordCount := s.field.stats.lastWords
		wordUnit := locales.UnitWords(wordCount)
		targetShown := float32(0)
		if st.mode == statLibrary {
			targetShown = 1
		}
		sec := ui.Row(c).Key("stat-words-group").Height(lineH).AlignItems(ui.Center).Clip()
		shown := targetShown
		if animate {
			shown = sec.AnimateTo("shown", targetShown, components.Glide(components.MotionPanel))
		} else {
			sec.Jump("shown", targetShown)
		}
		shown = max(0, min(1, shown))
		sec.Opacity(shown)
		var wordsW, wordUnitW float32
		if shown > 0.001 {
			sec.Children(func() {
				ui.Text(c, "·").Font(theme.UIFontFamily).FontSize(size).FixedLineHeight(lineH).
					TextColor(ink).NoWrap().Shrink(0).MarginStart(2 * spaceW).MarginEnd(2 * spaceW)
				wordsW = s.field.stats.words.View(c, "stat-words", wordCount, size, lineH, ink, animate)
				ui.Box(c.Key("stat-word-gap")).Width(spaceW).Shrink(0)
				wordUnitW = components.AnimatedText(c, "stat-word-unit", wordUnit, size, lineH, ink, animate)
			})
			if shown < 0.999 {
				naturalW := 4*spaceW + sepW + wordsW + spaceW + wordUnitW
				sec.Width(naturalW * shown)
			}
		} else {
			sec.Width(0)
		}
		s.statsClear(c, semantic, size, lineH, ink, spaceW, sepW, away, animate)
	})
}

// pillGap is the room between what stands in the pill, at the reference
// type size.
const pillGap = 8

func (s *State) pillView(c *ui.Context, semantic theme.Theme, r stageRect, acts []fieldAction, k float32, animate bool) {
	pill := ui.Row(c).Key("pill").Absolute().Left(r.X).Top(0).Size(r.W, r.H).
		Translate(0, r.Y).
		Radius(r.H / 2).Background(semantic.Surface.Page).
		PaddingStart(r.H * 0.4).Gap(pillGap * k).AlignItems(ui.Center).
		Cursor(ui.CursorText).Role(ui.RoleSearch).Label(locales.Search())
	var input ui.Element
	pill.Children(func() {
		input = ui.TextInputBase(c.Key("pill-input"), &s.field.words).
			Grow(1).MinWidth(0).Font(theme.UIFontFamily).
			FontSize(theme.TextDefault.Size(s.Settings.UIFontSize)).
			TextColor(semantic.Text.Heading).Placeholder(s.pillPlaceholder()).Label(locales.Search())
		input.OnTextKey(s.pillKey)
		if edit := s.field.edit; edit != nil {
			s.field.edit = nil
			// The caret goes after what was set, as it would after typing it.
			input.ReplaceText(0, math.MaxInt, *edit).SetTextSelection(math.MaxInt, math.MaxInt)
		}
		if s.field.focus && !s.OnDesk() && !s.field.hidden {
			s.field.focus = false
			input.Focus()
		}
		s.spaceKey()
		// A condition written whole, a space after it, becomes a ribbon.
		if strings.HasSuffix(s.field.words, " ") && strings.TrimSpace(s.field.words) != "" {
			if s.takeConditions(s.field.words) {
				s.setWords(s.field.words)
			}
		}
		// What is written or narrowed by is cleared beside the count of
		// what it finds (statsClear), not in the pill.
		atEnd := s.actionsAtEnd(acts)
		if atEnd {
			s.actionsButton(c, semantic, acts, r.H, k, animate)
		}
	})
	_, caret := input.TextSelection()
	if s.offer(byteOffset(s.field.words, caret)) {
		c.AnimationFrame()
	}
	focused := input.Focused()
	// The host stands the menu's keys down while the pill takes them.
	if pressing := focused && s.pressesKeys(); pressing != s.field.pressing && s.AppSettings != nil {
		s.field.pressing = pressing
		s.AppSettings.Pressing(pressing)
	}
	// Open, the pill shows what it can narrow by around it; let go of, only
	// what the query holds. Scrolling never opens or closes it, so what
	// the field makes room for stays as it is under the hand.
	open := focused
	if open != s.field.open {
		s.field.open = open
		if !open {
			s.settleQuery()
		}
		c.AnimationFrame()
	}
	if !focused && pill.Clicked() {
		s.field.focus = true
	}
	// Pressed with the field scrolled away, the pill brings it back.
	if (pill.Pressed() || input.Pressed()) && !s.field.home {
		s.homeward()
	}
	target := float32(0)
	if focused {
		target = 1
	}
	active := target
	if animate {
		active = components.Follow(pill, "focus", target, components.MotionQuick)
	}
	pill.Border(1, components.Blend(semantic.Border.Variant, semantic.Border.Focused, active))
}

// pressesKeys reports whether the pill takes the keys pressed as the open
// key's value: $key's, opened among the settings, finds the actions a
// shortcut runs by pressing it, as the Keymap's rows record one. What is
// typed still narrows its values.
func (s *State) pressesKeys() bool {
	k := s.completing()
	return k != nil && k == s.field.opened && k.Name == "key" && s.InSettings() && s.AppSettings != nil
}

// pressedChord reports a key the pill takes as a shortcut pressed: one
// held with a modifier past Shift, or a function key, which neither types
// nor moves in the pill.
func pressedChord(key ui.TextKey) bool {
	if key.Mods&^ui.Shift != 0 {
		return true
	}
	switch key.Key {
	case ui.KeyF1, ui.KeyF2, ui.KeyF3, ui.KeyF4, ui.KeyF5, ui.KeyF6,
		ui.KeyF7, ui.KeyF8, ui.KeyF9, ui.KeyF10, ui.KeyF11, ui.KeyF12:
		return true
	}
	return false
}

// pillPlaceholder is what the pill says with nothing written: what an
// open key takes, or where to go.
func (s *State) pillPlaceholder() string {
	switch {
	case s.pressesKeys():
		return locales.PressKeys()
	case s.field.opened != nil:
		// What the key says of its value: "Title has…", "Updated…".
		return s.field.opened.Prompt()
	case s.InSettings():
		return locales.SearchSettings()
	case s.commanding():
		return locales.SearchCommands()
	case s.inTrash():
		return locales.SearchTrash()
	}
	// It says what it searches: the group the field is in, or everything.
	if g, ok := s.scopeGroup(); ok {
		return locales.SearchGroup(g.Title())
	}
	return locales.SearchAllSheets()
}

// ribbonH and ribbonGap are a ribbon's height and the room around it, at
// the reference type size.
const ribbonH, ribbonGap = 28, 6

// ribbonKind is what a ribbon is: one of the query's conditions; a key it
// can be narrowed by, or a value of the key being written, either idle
// until pressed; or how many more there are than stand.
func (s *State) pillKey(key ui.TextKey) bool {
	if s.pressesKeys() && pressedChord(key) {
		if name, ok := s.AppSettings.KeyName(key.Mods, key.Key); ok {
			s.toggleValue(s.field.opened, name)
		}
		return true
	}
	plain := key.Mods == 0
	if plain && s.actionKey(key.Key) {
		return true
	}
	switch key.Key {
	case ui.KeyEscape:
		if len(s.field.picked) > 0 || s.field.acting || s.field.opened != nil || s.offered() {
			s.escapeField()
		} else {
			s.field.quiet = true
		}
		return true
	case ui.KeyBackspace:
		switch {
		case s.field.words != "":
		case s.field.opened != nil:
			s.closeKey()
			return true
		case len(s.field.conditions) > 0:
			s.broaden(len(s.field.conditions) - 1)
			return true
		}
	case ui.KeyTab, ui.KeyEnter:
		if key.Key == ui.KeyTab && !plain {
			break
		}
		switch {
		case s.field.opened != nil:
			s.takeOpened()
			return true
		case s.offered():
			s.activate("suggest:"+strconv.Itoa(s.suggested()), false)
			return true
		}
		if key.Key == ui.KeyTab {
			break
		}
		aside := key.Mods&(ui.Cmd|ui.Alt) != 0
		if s.field.holding {
			s.field.takeNext, s.field.entered, s.field.enteredAside = true, true, aside
			return true
		}
		s.enter(aside)
		return true
	case ui.KeyDown, ui.KeyUp:
		if plain && s.offered() {
			// While something is being written, the arrows go along what
			// may stand there.
			s.stepSuggestion(map[ui.Key]int{ui.KeyUp: -1, ui.KeyDown: 1}[key.Key])
			return true
		}
	}
	return s.fieldKey(key)
}

// ribbonTransition brings a ribbon in outward from the pill, moves it as
// the ribbons around it come and go, and tucks it back toward the pill as
// it leaves, mirroring the vertical travel between upper and bottom rows.
func ribbonTransition(animate, above bool, k float32) ui.ElementTransition {
	if !animate {
		return ui.ElementTransition{Duration: 1}
	}
	spring := components.Settle(components.MotionScene)
	shift := -8 * k
	if above {
		shift = 8 * k
	}
	// Stay >= 0.93 so the scale remains in the 1.0 raster bucket across the entire
	// entrance/exit rather than switching from the 0.917 bucket mid-flight.
	gone := &ui.Motion{Y: shift, Opacity: 0, Scale: 0.93}
	return ui.ElementTransition{
		Animation: &spring, ExitDuration: components.MotionQuick, ExitEase: ui.EaseOut,
		Position: true, Colors: true, Enter: gone, Exit: gone,
	}
}

// enter opens or runs the row the keys are on, or else the first sheet or
// command the field ranks; aside, beside what is open.
func (s *State) enter(aside bool) {
	id := s.field.chosen
	if id == "" {
		for _, row := range s.field.ranked {
			if strings.HasPrefix(row, "sheet:") || strings.HasPrefix(row, "command:") {
				id = row
				break
			}
		}
	}
	s.activate(id, aside)
}
