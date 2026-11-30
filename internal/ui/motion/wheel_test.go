package motion

import "testing"

// A notch of the wheel reaches its distance in short frames, none of them
// much of the notch, and comes to rest softly at its destination.
func TestWheelNotchGlides(t *testing.T) {
	var wheel Wheel
	wheel.Turn(120, at(0))
	first, moving := wheel.Step(at(1), true)
	if !moving || first <= 0 || first >= 30 {
		t.Fatalf("the first frame of a notch handed over %v, moving %v", first, moving)
	}
	total := first
	for n := 2; n <= 60; n++ {
		delta, moving := wheel.Step(at(n), true)
		if delta < 0 {
			t.Fatalf("frame %d went back %v", n, delta)
		}
		total += delta
		if !moving {
			break
		}
	}
	if abs(total-120) > 0.01 {
		t.Fatalf("the notch handed over %v, want 120", total)
	}
	if wheel.Moving() {
		t.Fatal("the wheel still moves after its notch")
	}
}

// Notches add to one another, and a notch turned back stops the travel
// still to come the other way, from rest, so the wheel answers at once.
func TestWheelNotchesAddAndTurnBack(t *testing.T) {
	var wheel Wheel
	wheel.Turn(100, at(0))
	first, _ := wheel.Step(at(1), true)
	second, _ := wheel.Step(at(2), true)
	wheel.Turn(-40, at(2))
	total := first + second
	for n := 3; n <= 60; n++ {
		delta, moving := wheel.Step(at(n), true)
		if delta > 0 {
			t.Fatalf("frame %d went on forward %v after the wheel turned back", n, delta)
		}
		total += delta
		if !moving {
			break
		}
	}
	if want := first + second - 40; abs(total-want) > 0.01 {
		t.Fatalf("the turn back landed at %v, want %v", total, want)
	}
}

// A notch arriving between frames keeps the travel the last one had not
// yet handed over: retargeting at the event's time must not drop what the
// content was about to receive.
func TestWheelTurnBetweenFramesKeepsTheTravel(t *testing.T) {
	var wheel Wheel
	wheel.Turn(100, at(0))
	first, _ := wheel.Step(at(1), true)
	wheel.Turn(100, at(2)) // the event comes after the frame at 1
	total := first
	for n := 3; n <= 60; n++ {
		delta, moving := wheel.Step(at(n), true)
		total += delta
		if !moving {
			break
		}
	}
	if abs(total-200) > 0.01 {
		t.Fatalf("two notches handed over %v, want 200", total)
	}
}

// A notch arriving while the last still moves takes over its speed rather
// than stopping and starting again at each notch.
func TestWheelKeepsItsSpeedBetweenNotches(t *testing.T) {
	var wheel Wheel
	wheel.Turn(100, at(0))
	var last float32
	for n := 1; n <= 3; n++ {
		last, _ = wheel.Step(at(n), true)
	}
	wheel.Turn(100, at(3))
	after, _ := wheel.Step(at(4), true)
	if after < last*0.8 {
		t.Fatalf("the next notch slowed from %v to %v a frame", last, after)
	}
}

// The wheel begins softly, runs on the regular spring, and softens as it
// slows, as Firefox chooses its springs.
func TestWheelSpringSoftensAsTheWheelSlows(t *testing.T) {
	var wheel Wheel
	wheel.Turn(50, at(0))
	if wheel.spring != wheelSpringBegin {
		t.Fatalf("a new gesture runs on %v, want %v", wheel.spring, wheelSpringBegin)
	}
	wheel.Turn(50, at(3)) // 48ms later
	if wheel.spring != wheelSpringRegular {
		t.Fatalf("a continuous notch runs on %v, want %v", wheel.spring, wheelSpringRegular)
	}
	wheel.Turn(50, at(9)) // 96ms after the last, twice the gap before
	if wheel.spring != wheelSpringSlowdown {
		t.Fatalf("a slowing wheel runs on %v, want %v", wheel.spring, wheelSpringSlowdown)
	}
}

// With motion off, a notch lands at once, as it did before it glided.
func TestWheelWithoutMotionLandsAtOnce(t *testing.T) {
	var wheel Wheel
	wheel.Turn(80, at(0))
	delta, moving := wheel.Step(at(1), false)
	if delta != 80 || moving {
		t.Fatalf("without motion the notch handed over %v, moving %v", delta, moving)
	}
	if wheel.Moving() {
		t.Fatal("the wheel still moves without motion")
	}
}

// Cancelled, as by a reveal taking the view, the wheel lets the rest of
// its travel go.
func TestWheelCancelledLetsTheRestGo(t *testing.T) {
	var wheel Wheel
	wheel.Turn(100, at(0))
	first, _ := wheel.Step(at(1), true)
	wheel.Cancel()
	if delta, moving := wheel.Step(at(2), true); delta != 0 || moving {
		t.Fatalf("a cancelled wheel handed over %v, moving %v", delta, moving)
	}
	total := first
	for n := 2; n <= 30; n++ {
		delta, _ := wheel.Step(at(n), true)
		total += delta
	}
	if total >= 100 {
		t.Fatalf("a cancelled wheel still handed over the whole notch: %v", total)
	}
}
