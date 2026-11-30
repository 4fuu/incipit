package motion

import (
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	// A burst of notches should give less than a sustained finger pull:
	// the wheel stretches at most wheelEdgeExtent of the band, at
	// wheelEdgeGain of its resistance.
	wheelEdgeExtent = 0.35
	wheelEdgeGain   = 0.5
	wheelEdgeTail   = 1 // DIP of visible stretch
	// wheelQuiet is how long the wheel is still before its tail at an
	// edge is finished at once.
	wheelQuiet = 100 * time.Millisecond
)

// Wheel carries the notches of a mouse wheel to content that owns its
// offset, as the page, the field and wide tables do, on the spring scroll
// containers glide their notches on (ui.WheelSpring), so every surface
// scrolls under the wheel alike: each notch sets off at once and lands
// softly. Only notches come through it: a touchpad's precise gestures
// already arrive a frame at a time and the content follows them as they
// come. What Wheel adds is the edge: StepAxis sends only the part of a
// frame's travel past the end into the rubber band.
type Wheel struct {
	ui.WheelSpring
}

// Step is the travel the wheel hands over now, and whether it still moves;
// with motion off it hands over all of it at once.
func (w *Wheel) Step(now time.Time, animate bool) (float32, bool) {
	if !animate {
		return w.Finish(), false
	}
	return w.WheelSpring.Step(now)
}

// TurnAtEdge takes over a visible pull without shortening the notch or
// braking a return already moving in the requested direction.
func (w *Wheel) TurnAtEdge(delta float32, now time.Time, edge *Elastic) {
	if delta == 0 {
		return
	}
	takingEdge := !w.Moving() && edge.offset != 0
	inward := delta*edge.offset > 0
	if inward && w.Remaining()*delta <= 0 {
		delta += edge.offset
	}
	w.Turn(delta, now)
	if takingEdge {
		var speed float32
		if inward && edge.velocity*delta < 0 {
			speed = -edge.velocity
		}
		w.Carry(edge.updated, speed)
	}
}

// StepAxis advances the wheel and the elastic edge, but only one of them
// drives the visible offset in a frame.
func (w *Wheel) StepAxis(edge *Elastic, position, low, high, limit float32, profile Profile, now time.Time, animate bool) (float32, bool) {
	align := w.Remaining() * edge.offset
	delta, moving := w.Step(now, animate)
	if align > 0 {
		delta = edge.retract(delta, -w.Velocity(), now)
	}
	next := position + delta
	bounded := clamp(next, min(low, position), max(high, position))
	if animate && next != bounded {
		limit *= wheelEdgeExtent
		profile.Resistance *= wheelEdgeGain
		pull := bounded - next
		// Once the wheel quiets, finish the imperceptible tail at the edge
		// rather than waiting for the whole content glide to settle.
		if room := limit - abs(edge.offset); moving && room >= 0 && w.Quiet(now) >= wheelQuiet {
			if abs(w.Remaining())*profile.Resistance*(room/limit) <= wheelEdgeTail {
				pull -= w.Finish()
			}
		}
		edge.stretchWheel(pull, -w.Velocity(), limit, profile, now)
		return bounded, true
	}
	if moving && (align > 0 || align < 0 && delta == 0) {
		return bounded, true
	}
	_, pulling := edge.Step(now, animate)
	return bounded, moving || pulling
}
