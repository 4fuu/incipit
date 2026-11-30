package page

import (
	"time"

	"github.com/caelyreth/incipit/internal/ui/components"
	"github.com/caelyreth/incipit/internal/ui/motion"
	"github.com/caelyreth/incipit/internal/ui/page/table"
	"github.com/egoist/mygo/ui"
)

// A code block keeps its lines whole: a line wider than its panel runs
// past it, and the block scrolls across within the panel (unitLayout.
// across), as a table wider than its room does, on the same elastic edges
// and wheel: the sideways wheel over it scrolls it, and a caret moved
// past what it shows glides it into view. The scroll is the page's, kept
// by the unit, and applying it moves the surfaces, so every geometry, a
// click, the caret, the selection, the input method's, reads one place.

// codeScroll is how far u's text is scrolled across, nil while it never was.
func (el *Element) codeScroll(u *unitLayout, create bool) *table.Scroll {
	if !create {
		return recalled[table.Scroll](el, u.pres.Unit, "across")
	}
	return memo(el, u.pres.Unit, "across", func() *table.Scroll { return &table.Scroll{} })
}

// settleAcross scrolls a text unit on a panel across as the page keeps it,
// stepping its scroll on to the paint's time on a frame; it reports
// whether the scroll still moves.
func (el *Element) settleAcross(u *unitLayout, frame bool) bool {
	sc := el.codeScroll(u, false)
	if sc == nil {
		placeAcross(u, 0)
		return false
	}
	moving := false
	if frame {
		var scrolling, gliding bool
		sc.X, scrolling = components.OverscrollPanel.Step(&sc.Wheel, &sc.Over,
			sc.X, 0, u.across, u.view.W, el.UIFontSize, el.springs.now, el.springs.animate)
		sc.X, gliding = sc.Glide.Step(sc.X, el.springs.now, el.springs.animate)
		moving = scrolling || gliding
	}
	sc.X = max(0, min(sc.X, u.across))
	placeAcross(u, sc.X-sc.Over.Offset())
	return moving
}

// placeAcross stands u's text on its panel scrolled across by x.
func placeAcross(u *unitLayout, x float32) {
	for _, s := range u.surfaces {
		if s.inset > 0 {
			s.x = s.left - x
		}
	}
}

// wheelCode scrolls a code block wider than its panel across by dx, by
// hand, with the pointer over it: a notch of a mouse wheel glides it, a
// touchpad's precise gesture moves it as it comes.
func (el *Element) wheelCode(u *unitLayout, x, y float32, ev ui.InputEvent, dx float32) bool {
	if u.across <= 0 || y < u.y || y >= u.bottom() || x < u.x+u.view.X || x >= u.x+u.view.X+u.view.W {
		return false
	}
	sc := el.codeScroll(u, true)
	sc.Glide.Cancel()
	sc.X = components.OverscrollPanel.Scroll(&sc.Wheel, &sc.Over, sc.X, dx, 0, u.across, u.view.W, el.UIFontSize, ev)
	placeAcross(u, sc.X-sc.Over.Offset())
	return true
}

// revealAcross glides a code block the caret is in across, as far as
// brings the caret into view with a line's room beside it.
func (el *Element) revealAcross(pc place, now time.Time) {
	u, s := pc.unit, pc.surface
	if u.across <= 0 || s == nil || s.inset <= 0 {
		return
	}
	sc := el.codeScroll(u, true)
	room := el.Editor.metrics.Body * 2
	at := s.left + s.caretRect(pc.stop.u).X
	target, changed := motion.Reveal(sc.X, u.view.W, at-room, 2*room, false, false)
	if !changed {
		return
	}
	target = max(0, min(target, u.across))
	if target != sc.X || sc.Glide.Moving() {
		sc.Wheel.Cancel()
		sc.Glide.To(sc.X, target, now)
	}
}
