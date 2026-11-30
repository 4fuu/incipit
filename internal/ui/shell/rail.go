package shell

import (
	"strconv"
	"strings"
	"time"

	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/caelyreth/incipit/locales"
	"github.com/egoist/mygo/ui"
)

// A list's contents stand in the field lane, under how the place is shown
// and down to the kept box (field-and-desk.md §4.7.6): a ruler of short
// ticks on one left edge, one for each divider, the divider at the list's
// top marked, scrolling where it holds more than its room. The pointer
// coming near, the ticks under it lengthen and brighten, the nearest most
// and the rest less as they go, a wave travelling with it, and a card
// beside the rail names the divider under it and what it holds. Pressed,
// the list goes to that divider. An open sheet on the desk shares the same
// ruler along its left margin for its heading outline (pageRail).

// railStop is one of the rail's dividers: its name, the group it is if it
// is one, how far down the list it stands, and how many sheets stand
// under it.
type railStop struct {
	name   string
	group  *GroupItem
	y      float32
	sheets int
}

// railState keeps a tick rail's scroll position and last hovered stop across
// frames.
type railState struct {
	scroll ui.ScrollState
	shown  int
}

// railStops appends to stops the dividers of the list f found, laid out
// in frames.
func railStops(stops []railStop, f *found, frames []stageFrame) []railStop {
	for i, wide := range listWide(f.cards) {
		if !wide {
			if n := len(stops); n > 0 {
				for _, id := range f.cards[i].rows {
					if strings.HasPrefix(id, "sheet:") {
						stops[n-1].sheets++
					}
				}
			}
			continue
		}
		b := f.cards[i].kind.(block)
		st := railStop{name: b.section}
		if b.section == "" {
			st.group = b.group
		}
		if st.name == "" {
			st.name = b.name()
		}
		if i < len(frames) {
			st.y = frames[i].Rect.Y
		}
		stops = append(stops, st)
	}
	return stops
}

// Its measures, at the reference type size: a stop's room, a tick at rest
// and at its longest, how far the wave reaches either side of the
// pointer, and the card's width.
const (
	railStep  = 10
	railTick  = 6
	railLong  = 20
	railReach = 56
	railCard  = 240
)

type railSpec struct {
	key            string
	state          *railState
	left, width    float32 // width 0 fills parent (Left(0).Right(0))
	top, bottom    float32
	count, current int
	cardWidth      float32 // 0 defaults to railCard*k
	label          func(int) string
	tickWidth      func(int) float32
	onClick        func(int)
	cardBody       func(int)
}

func drawRail(c *ui.Context, semantic theme.Theme, spec railSpec, k float32, animate bool) {
	if spec.count < 2 || spec.bottom-spec.top < railStep*k {
		return
	}
	step := railStep * k
	top, bottom := spec.top, spec.bottom
	if held := step * float32(spec.count); held < bottom-top {
		top += (bottom - top - held) / 2
		bottom = top + held
	}
	strip := ui.Box(c).Key(spec.key).Absolute().Left(0).Top(top).Height(bottom - top).
		Role(ui.RoleGroup).Label(locales.Contents()).
		Transition(appearingIf(animate, components.MotionNormal, &ui.Motion{Opacity: 0, X: -8 * k}, &ui.Motion{Opacity: 0}))
	if spec.width > 0 {
		strip.Width(spec.width)
	} else {
		strip.Right(0)
	}
	_, py, over := strip.PointerPosition()
	near := map[bool]float32{true: 1}[over]
	if animate {
		near = components.Follow(strip, "near", near, components.MotionQuick)
	}
	along := py + spec.state.scroll.Y
	under := -1
	if over {
		under = max(0, min(spec.count-1, int(along/step)))
		spec.state.shown = under
	}
	current := max(0, min(spec.current, spec.count-1))
	strip.Children(func() {
		ui.Scroll(c).Key("ruler").Fill().Scrollbars(false).TrackScroll(&spec.state.scroll).Children(func() {
			ui.Box(c).Key("ticks").WidthPercent(100).Height(step * float32(spec.count)).Children(func() {
				for i := range spec.count {
					at := step * float32(i)
					wave := near * max(0, 1-abs32(along-(at+step/2))/(railReach*k))
					if i == under {
						wave = near
					}
					baseW := float32(railTick)
					if spec.tickWidth != nil {
						baseW = spec.tickWidth(i)
					}
					btn := ui.ButtonBase(c.Key("rail-" + strconv.Itoa(i))).Absolute().Left(0).Right(0).Top(at).Height(step).
						AlignItems(ui.Center).Justify(ui.Start).PaddingStart(spec.left).FocusRing(false).KeepFocus().Label(locales.GoTo(spec.label(i)))
					if btn.Clicked() && spec.onClick != nil {
						spec.onClick(i)
					}
					ink := components.Blend(semantic.Border.Default, semantic.Text.Muted, wave)
					if i == current || i == under {
						ink = components.Blend(ink, semantic.Text.Heading, max(wave, 0.6))
					}
					btn.Children(func() {
						ui.Box(c).Key("tick").Width((baseW + (railLong-baseW)*wave) * k).Height(2 * k).Radius(k).Shrink(0).Background(ink)
					})
				}
			})
		})
	})
	if near < 0.001 {
		return
	}
	shown := max(0, min(spec.state.shown, spec.count-1))
	y := top + step*float32(shown) - spec.state.scroll.Y + step/2
	if animate {
		y = components.Follow(strip, "card-y", y, components.MotionQuick)
	}
	cardW := spec.cardWidth
	if cardW <= 0 {
		cardW = railCard * k
	}
	cardTop := max(spec.top, min(y-24*k, max(spec.top, spec.bottom-72*k)))
	card := ui.Column(c).Key("rail-card").Absolute().Left(spec.left+(railLong+12)*k).Top(cardTop).Width(cardW).
		Padding(12*k).Gap(4*k).Radius(12*k).IgnoreInput(true).AccessHidden(true).ZIndex(1).
		Background(semantic.Surface.Elevated).Border(1, semantic.Border.Variant).Opacity(near)
	card.Children(func() { spec.cardBody(shown) })
}

// contentsRail draws the list's rail in the lane, about the lane's middle
// line mid, in the room between top and bottom.
func (s *State) contentsRail(c *ui.Context, semantic theme.Theme, mid, top, bottom, k float32, animate bool) {
	stops := s.field.rail
	if !s.field.listed || len(stops) < 2 {
		return
	}
	current := 0
	for i, st := range stops {
		if st.y <= s.field.scroll+1 {
			current = i
		}
	}
	drawRail(c, semantic, railSpec{
		key: "contents-rail", state: &s.field.railState,
		left: mid - railTick*k/2, top: top, bottom: bottom,
		count: len(stops), current: current,
		label:   func(i int) string { return stops[i].name },
		onClick: func(i int) { s.field.home, s.field.homeTo = true, max(s.field.lo, min(stops[i].y, s.field.hi)) },
		cardBody: func(shown int) {
			st := stops[shown]
			ui.Row(c).Key("name").Gap(8 * k).AlignItems(ui.Center).Children(func() {
				if g := st.group; g != nil {
					ui.Icon(c, groupIcon(*g).SVG()).FontSize(15 * k).TextColor(groupInk(semantic, *g, semantic.Icon.Muted)).Shrink(0)
				}
				components.CenteredLabel(c, st.name, theme.TextDefault, semantic.Text.Heading).MinWidth(0)
			})
			components.CenteredLabel(c, locales.SheetsTotal(st.sheets, thousands(st.sheets)), theme.TextSmall, semantic.Text.Muted).FontFeatures("tnum")
		},
	}, k, animate)
}

// pageRail draws the active sheet's in-page outline ruler along its column's
// left margin, sharing the list rail's tick wave and preview card.
func (s *State) pageRail(c *ui.Context, semantic theme.Theme, column string, colW, textLeft, topBound, bottomBound, k float32, animate bool) {
	items := s.Outline
	if len(items) < 2 || textLeft < 28*k {
		return
	}
	if s.desk.railColumn != column {
		s.desk.railColumn, s.desk.rail = column, railState{}
	}
	minLevel, maxLevel := items[0].Level, items[0].Level
	for _, it := range items[1:] {
		minLevel, maxLevel = min(minLevel, it.Level), max(maxLevel, it.Level)
	}
	stripW := min(laneWidth*k, textLeft)
	left := min(16*k, max(8*k, (stripW-12*k)/2))
	drawRail(c, semantic, railSpec{
		key: "page-outline-rail", state: &s.desk.rail,
		left: left, width: stripW, top: topBound, bottom: bottomBound,
		count: len(items), current: s.OutlineCurrent,
		cardWidth: min(railCard*k, max(120*k, colW-(left+(railLong+12)*k)-16*k)),
		label:     func(i int) string { return items[i].Title },
		tickWidth: func(i int) float32 {
			if minLevel == maxLevel {
				return railTick
			}
			switch max(0, items[i].Level-minLevel) {
			case 0:
				return 12
			case 1:
				return 8
			default:
				return railTick
			}
		},
		onClick: func(i int) {
			if s.GoToOutline != nil {
				s.GoToOutline(items[i].Node)
			}
		},
		cardBody: func(shown int) {
			if parent := outlineParent(items, shown); parent != "" {
				components.Label(c, parent, theme.TextSmall, semantic.Text.Muted).MaxLines(1)
			}
			components.Label(c, items[shown].Title, theme.TextDefault, semantic.Text.Heading).MaxLines(2)
		},
	}, k, animate)
}

func outlineParent(items []OutlineItem, index int) string {
	for i := index - 1; i >= 0; i-- {
		if items[i].Level < items[index].Level {
			return items[i].Title
		}
	}
	return ""
}

// appearingIf is appearing while animate, else at once.
func appearingIf(animate bool, d time.Duration, enter, exit *ui.Motion) ui.ElementTransition {
	if !animate {
		return ui.ElementTransition{Duration: 1}
	}
	return appearing(d, enter, exit)
}
