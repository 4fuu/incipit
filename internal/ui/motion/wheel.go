package motion

import (
	"math"
	"time"
)

const (
	// The wheel follows a mass-spring-damper, as Zen tunes Firefox's: a
	// unit mass, critically damped, with these spring constants in DIPs a
	// second squared per DIP. A new gesture begins on the softer begin
	// spring, continuous notches use the regular one, and a wheel slowing
	// down uses the slow one, so the motion lands softly rather than
	// stopping at a deadline.
	wheelSpringBegin    = float32(600)
	wheelSpringRegular  = float32(650)
	wheelSpringSlowdown = float32(250)
	// wheelNewGesture is the quiet that begins a new gesture, and
	// wheelSlowdownMin and wheelSlowdownRatio tell a wheel slowing down: a
	// gap of at least the minimum, and at least the ratio of the one before
	// it.
	wheelNewGesture    = 100 * time.Millisecond
	wheelSlowdownMin   = 25 * time.Millisecond
	wheelSlowdownRatio = 2
	// A burst of notches should give less than a sustained finger pull:
	// the wheel stretches at most wheelEdgeExtent of the band, at
	// wheelEdgeGain of its resistance.
	wheelEdgeExtent = 0.35
	wheelEdgeGain   = 0.5
	wheelEdgeTail   = 1 // DIP of visible stretch
)

// Wheel carries the notches of a mouse wheel to the content on a
// mass-spring-damper, as Firefox's smooth scroll and Zen's tuning of it
// do, so that one notch does not jump the whole distance at once and the
// motion lands softly. Only notches come through it: a touchpad's precise
// gestures already arrive a frame at a time and the content follows them
// as they come. A notch turned the other way stops the travel still to
// come that way, so the wheel answers at once.
//
// Step produces travel independent of the viewport. StepAxis sends only
// the part of that frame's travel beyond the edge into the rubber band.
type Wheel struct {
	// position is where the spring is and to where it goes. velocity is
	// in DIPs a second, spring the stiffness of the run, and updated
	// when it last moved.
	position, to float32
	velocity     float32
	spring       float32
	updated      time.Time
	moving       bool
	// lastTurn times the wheel's cadence, for its spring, and turns counts
	// the notches it has carried.
	lastTurn time.Time
	lastGap  time.Duration
	turns    int
}

// Turn adds a notch of delta to what the wheel scrolls, at now.
func (w *Wheel) Turn(delta float32, now time.Time) {
	if w == nil || delta == 0 {
		return
	}
	if !w.moving {
		w.position, w.velocity = w.to, 0
		w.updated = now
	}
	w.spring = w.cadence(now)
	if remaining := w.to - w.position; remaining*delta < 0 {
		// Turned back: the travel still to come the old way stops where the
		// content is, and the notch goes on from there from rest.
		w.to, w.velocity = w.position+delta, 0
	} else {
		w.to += delta
	}
	w.limit()
	w.moving = w.to != w.position || w.velocity != 0
}

// TurnAtEdge takes over a visible pull without shortening the notch or
// braking a return already moving in the requested direction.
func (w *Wheel) TurnAtEdge(delta float32, now time.Time, edge *Elastic) {
	if delta == 0 {
		return
	}
	takingEdge := !w.Moving() && edge.offset != 0
	inward := delta*edge.offset > 0
	if inward && w.remaining()*delta <= 0 {
		delta += edge.offset
	}
	w.Turn(delta, now)
	if takingEdge {
		w.updated = edge.updated
		if inward && edge.velocity*delta < 0 {
			w.velocity = -edge.velocity
			w.limit()
		}
	}
}

// cadence picks the spring for this notch after the wheel's last turns: a
// new gesture begins softly, continuous notches use the regular spring,
// and notches slowing down use the slow one, as Firefox chooses them.
func (w *Wheel) cadence(now time.Time) float32 {
	gap := time.Duration(0)
	if !w.lastTurn.IsZero() {
		gap = now.Sub(w.lastTurn)
	}
	spring := wheelSpringRegular
	switch {
	case w.turns == 0 || gap >= wheelNewGesture:
		spring = wheelSpringBegin
	case w.lastGap > 0 && gap >= wheelSlowdownMin && gap >= w.lastGap*wheelSlowdownRatio:
		spring = wheelSpringSlowdown
	}
	w.lastTurn, w.lastGap, w.turns = now, gap, w.turns+1
	return spring
}

// limit keeps the spring's speed within what its destination allows, so a
// critically damped run reaches the destination without passing it.
func (w *Wheel) limit() {
	if w.spring <= 0 {
		return
	}
	limit := float32(math.Sqrt(float64(w.spring))) * abs(w.to-w.position)
	w.velocity = max(-limit, min(w.velocity, limit))
}

// StepAxis advances the wheel and the elastic edge, but only one of them
// drives the visible offset in a frame.
func (w *Wheel) StepAxis(edge *Elastic, position, low, high, limit float32, profile Profile, now time.Time, animate bool) (float32, bool) {
	align := w.remaining() * edge.offset
	delta, moving := w.Step(now, animate)
	if align > 0 {
		delta = edge.retract(delta, -w.velocity, now)
	}
	next := position + delta
	bounded := clamp(next, min(low, position), max(high, position))
	if animate && next != bounded {
		limit *= wheelEdgeExtent
		profile.Resistance *= wheelEdgeGain
		pull := bounded - next
		// Once the wheel quiets, finish the imperceptible tail at the edge
		// rather than waiting for the whole content glide to settle.
		if room := limit - abs(edge.offset); moving && room >= 0 && now.Sub(w.lastTurn) >= wheelNewGesture {
			remaining := w.remaining()
			if abs(remaining)*profile.Resistance*(room/limit) <= wheelEdgeTail {
				pull -= remaining
				w.position, w.velocity, w.moving = w.to, 0, false
			}
		}
		edge.stretchWheel(pull, -w.velocity, limit, profile, now)
		return bounded, true
	}
	if moving && (align > 0 || align < 0 && delta == 0) {
		return bounded, true
	}
	_, pulling := edge.Step(now, animate)
	return bounded, moving || pulling
}

// Step is the travel the wheel hands over now, and whether it still moves;
// with motion off it hands over all of it at once. A wheel at rest hands
// over nothing.
func (w *Wheel) Step(now time.Time, animate bool) (float32, bool) {
	if w == nil || !w.moving {
		return 0, false
	}
	if !animate {
		delta := w.to - w.position
		w.position, w.velocity, w.moving = w.to, 0, false
		return delta, false
	}
	if w.updated.IsZero() {
		w.updated = now
	}
	dt := now.Sub(w.updated)
	if dt <= 0 {
		return 0, w.moving
	}
	w.updated = now
	seconds := float32(dt.Seconds())
	omega := float32(math.Sqrt(float64(w.spring)))
	x := w.position - w.to
	v := w.velocity
	if x == 0 {
		v = 0
	} else if limit := omega * abs(x); v > limit {
		v = limit
	} else if v < -limit {
		v = -limit
	}
	// A critically damped spring, with unit mass, solved exactly over dt:
	// the position approaches its destination without crossing it.
	carry := v + omega*x
	decay := float32(math.Exp(float64(-omega * seconds)))
	next := w.to + (x+carry*seconds)*decay
	w.velocity = (v - omega*carry*seconds) * decay
	delta := next - w.position
	w.position = next
	if abs(w.to-w.position) <= glideSettle && abs(w.velocity) <= glideStill {
		delta += w.to - w.position
		w.position, w.velocity, w.moving = w.to, 0, false
	}
	return delta, w.moving
}

// Moving reports a wheel's notches still on their way.
func (w *Wheel) Moving() bool { return w != nil && w.moving }

func (w *Wheel) remaining() float32 {
	if w == nil || !w.moving {
		return 0
	}
	return w.to - w.position
}

// Cancel stops the notches where they are, letting the rest of their
// travel go.
func (w *Wheel) Cancel() {
	if w == nil {
		return
	}
	*w = Wheel{}
}
