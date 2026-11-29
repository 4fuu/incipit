package motion

import (
	"testing"
	"time"
)

// A glide aimed again at a frame's time later than the next frame steps
// it at, as a display's refresh sets a frame's time before the clock's,
// stands where it was handed over: it does not swing back past it along
// its path and snap ahead the frame after.
func TestAGlideSteppedBeforeItStartsStandsWhereItStarts(t *testing.T) {
	var g Glide
	t0 := time.Unix(100, 0)
	g.To(0, 300, t0)
	at := t0.Add(120 * time.Millisecond)
	moving, _ := g.Step(0, at, true)
	g.To(moving, 340, at)
	before, _ := g.Step(moving, at.Add(-16*time.Millisecond), true)
	if before < moving-0.01 || before > moving+0.01 {
		t.Fatalf("stepped 16 ms before it was aimed again, the glide stands at %v, not where it was at %v", before, moving)
	}
	after, _ := g.Step(before, at.Add(16*time.Millisecond), true)
	if after <= moving {
		t.Fatalf("a frame on, the glide stands at %v, not on from %v", after, moving)
	}
}
