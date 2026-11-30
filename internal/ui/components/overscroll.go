package components

import (
	"time"

	"github.com/caelyreth/incipit/internal/ui/motion"
	"github.com/caelyreth/incipit/internal/ui/theme"
	"github.com/egoist/mygo/ui"
)

// OverscrollStyle is one surface's edge behavior. Its rubber band reaches
// Share of the viewport, at least Minimum DIPs at the default UI size: a
// pull near the edge moves it about Resistance as far, giving less as it
// nears that extent. Response and DampingRatio are its return spring, as
// motion.Profile describes them.
type OverscrollStyle struct {
	Share        float32
	Minimum      float32
	Resistance   float32
	Response     float32
	DampingRatio float32
}

// Overscroll profiles from the roomiest reading surface to controls. A
// band reaches a share of its view, so the edge gives the same at any
// window size; the smaller a surface, the shorter and firmer its band and
// the quicker its return. Each return is a loose, critically damped spring
// that eases home without swinging past the edge, and each edge meets
// what arrives at it as it resists a pull, so a slow scroll barely moves
// it and a fling carries it out.
var (
	OverscrollEditor = OverscrollStyle{
		Share: 0.35, Minimum: 120,
		Resistance: 0.4, Response: 0.55, DampingRatio: 1,
	}
	OverscrollPanel = OverscrollStyle{
		Share: 0.3, Minimum: 100,
		Resistance: 0.36, Response: 0.5, DampingRatio: 1,
	}
	OverscrollList = OverscrollStyle{
		Share: 0.25, Minimum: 80,
		Resistance: 0.32, Response: 0.46, DampingRatio: 1,
	}
	OverscrollCompact = OverscrollStyle{
		Share: 0.2, Minimum: 40,
		Resistance: 0.28, Response: 0.42, DampingRatio: 1,
	}
)

// Limit is the extent of this style's rubber band over a viewport.
func (s OverscrollStyle) Limit(viewport, uiFontSize float32) float32 {
	if uiFontSize <= 0 {
		uiFontSize = theme.DefaultUIFontSize
	}
	return max(s.Minimum*uiFontSize/theme.DefaultUIFontSize, viewport*s.Share)
}

// Scroll owns an axis's position and applies this style at its bounds:
// the event's delta along the axis, at its time. A notch of a mouse wheel
// joins wheel's spring, handed over a frame at a time by Step so it
// scrolls smoothly; a touchpad's precise gesture already comes a frame at
// a time and, with the momentum after it, moves the axis at once.
func (s OverscrollStyle) Scroll(
	wheel *motion.Wheel,
	elastic *motion.Elastic,
	position, delta, low, high, viewport, uiFontSize float32,
	event ui.InputEvent,
) float32 {
	phase := motion.Phase(event.Precise, event.Momentum)
	if phase == motion.Direct && event.DX == 0 && event.DY == 0 {
		// An empty direct event: the fingers lifted.
		elastic.Lift()
		return position
	}
	if phase == motion.Notch {
		wheel.TurnAtEdge(delta, event.Time, elastic)
		return position
	}
	if delta*elastic.Offset() > 0 &&
		(delta > 0 && position <= low+0.5 || delta < 0 && position >= high-0.5) {
		elastic.Release()
	}
	wheel.Cancel()
	return motion.AxisScroll(elastic, delta, position, low, high,
		phase, event.Time,
		s.Limit(viewport, uiFontSize), s.profile(), motion.AxisPolicy{}).Position
}

// Step advances an owned axis with this style's edge response.
func (s OverscrollStyle) Step(
	wheel *motion.Wheel,
	elastic *motion.Elastic,
	position, low, high, viewport, uiFontSize float32,
	now time.Time,
	animate bool,
) (float32, bool) {
	return wheel.StepAxis(elastic, position, low, high, s.Limit(viewport, uiFontSize), s.profile(), now, animate)
}

// Handle takes edge input for one scroll surface with this style.
func (s OverscrollStyle) Handle(
	over *motion.Overscroll,
	event ui.InputEvent,
	state *ui.ScrollState,
	axis motion.Axis,
	viewport, uiFontSize float32,
) bool {
	return over.Handle(
		event,
		state,
		axis,
		s.Limit(viewport, uiFontSize),
		s.profile(),
	)
}

func (s OverscrollStyle) profile() motion.Profile {
	return motion.Profile{
		Resistance:   s.Resistance,
		Response:     s.Response,
		DampingRatio: s.DampingRatio,
	}
}

// BindOverscroll gives a scroll container its edge physics. The handler only
// takes input the container cannot use; everything else falls through to the
// normal scroll path.
func BindOverscroll(
	scroll ui.Element,
	state *ui.ScrollState,
	over *motion.Overscroll,
	axis motion.Axis,
	style OverscrollStyle,
	viewport, uiFontSize float32,
) ui.Element {
	return scroll.HandleInput(func(event ui.InputEvent) bool {
		return style.Handle(over, event, state, axis, viewport, uiFontSize)
	})
}
