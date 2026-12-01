package page

import (
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
	"github.com/egoist/mygo/ui"
)

func TestRestoredScrollWaitsForTheViewport(t *testing.T) {
	el := newElement(t)
	for i := range 40 {
		typeText(el, "line")
		el.Editor.Do(vocab.Break{}, time.Unix(int64(1000+i), 0))
	}
	el.viewport = ui.Rect{W: 900, H: 200}
	pl := el.relayout()
	if _, high := el.scrollRange(pl); high < 80 {
		t.Fatalf("page scrolls only to %v", high)
	}

	el.viewport = ui.Rect{}
	el.RestoreScroll(80)
	el.relayout()
	if el.ScrollY() != 80 || el.restoreScroll == nil {
		t.Fatalf("scroll before layout = %v, pending %v", el.ScrollY(), el.restoreScroll != nil)
	}

	el.viewport = ui.Rect{W: 900, H: 200}
	pl = el.relayout()
	if el.ScrollY() != 80 || el.restoreScroll != nil {
		t.Fatalf("restored scroll = %v, pending %v", el.ScrollY(), el.restoreScroll != nil)
	}
	el.follow(pl, time.Unix(2000, 0))
	if el.ScrollY() != 80 {
		t.Fatalf("opening revealed the caret: scroll = %v, want 80", el.ScrollY())
	}
}

// room above a short page, and leaving it eases back into the page.
func TestTypewriterGlidesTheCaretsLineToTheCenter(t *testing.T) {
	el := newElement(t)
	typeText(el, "a line")
	t0 := time.Unix(5000, 0)
	pl := el.relayout()
	el.follow(pl, t0)
	el.stepViewport(t0, true)
	off := func() float32 { r := el.caretInElement(); return r.Y + r.H/2 - el.viewport.H/2 }
	before := off()
	el.Typewriter = true
	el.follow(pl, t0)
	el.stepViewport(t0.Add(80*time.Millisecond), true)
	mid := off()
	el.stepViewport(t0.Add(2*time.Second), true)
	if d := off(); d < -1 || d > 1 {
		t.Fatalf("the caret's line is %v off center", d)
	}
	if el.scroll >= 0 || mid <= before || mid >= -1 {
		t.Fatalf("no glide into the room above: %v off, %v midway, scroll %v", before, mid, el.scroll)
	}
	el.Typewriter = false
	t1 := t0.Add(3 * time.Second)
	el.follow(pl, t1)
	el.stepViewport(t1.Add(3*time.Second), true)
	if el.scroll != 0 {
		t.Fatalf("a short page leaves typewriter mode at %v, want its top", el.scroll)
	}
}

// A double click selects the word holding the glyph under the pointer:
// on a word's first glyph, that word, not what ends where it starts; on
// the space before it, the space.

func TestTheCaretsLineClearsTheDock(t *testing.T) {
	el := newElement(t)
	el.Top, el.Bottom, el.Dock = 48, 128, 80
	for range 40 {
		typeText(el, "a line")
		el.Editor.Do(vocab.Break{}, time.Unix(900, 0))
	}
	typeText(el, "the last")
	t0 := time.Unix(5000, 0)
	pl := el.relayout()
	el.Editor.reveal = true
	el.follow(pl, t0)
	el.stepViewport(t0.Add(3*time.Second), true)
	r := el.caretInElement()
	if r.Y+r.H > el.viewport.H-el.Dock {
		t.Fatalf("the caret's line reaches %v, under the dock from %v", r.Y+r.H, el.viewport.H-el.Dock)
	}
	if r.Y+r.H < el.viewport.H-el.Dock-2*el.Prose.LineHeight() {
		t.Fatalf("the caret's line at %v stands far above the dock at %v", r.Y+r.H, el.viewport.H-el.Dock)
	}
}

// A deadline the engine keeps, as a rewrite's pulse ending, is not the
// writer's doing: the page stays where the writer scrolled it.
func TestADeadlineLeavesTheScrollBe(t *testing.T) {
	el := newElement(t)
	el.viewport = ui.Rect{W: 900, H: 600}
	t0 := time.Unix(5000, 0)
	for range 40 {
		el.Editor.Do(vocab.Type{Text: "a line of words"}, t0)
		el.Editor.Do(vocab.Break{}, t0)
	}
	for _, r := range "the end --" {
		el.Editor.Do(vocab.Type{Text: string(r)}, t0)
	}
	if el.Editor.timeAt.IsZero() {
		t.Fatal("the rewrite left no deadline to test with")
	}
	el.follow(el.relayout(), t0)
	el.stepViewport(t0.Add(2*time.Second), true)
	t1 := t0.Add(3 * time.Second)
	el.scrollBy(ui.InputEvent{Kind: ui.InputScroll, DY: -400, Precise: true, Time: t1}, t1)
	scrolled := el.scroll
	el.Editor.Due(el.Editor.timeAt)
	t2 := t1.Add(time.Second)
	el.follow(el.relayout(), t2)
	el.stepViewport(t2.Add(2*time.Second), true)
	if scrolled >= 1000 || el.scroll != scrolled {
		t.Fatalf("the deadline moved the page from %v to %v", scrolled, el.scroll)
	}
}

func TestTouchpadMomentumReturnsTheEdgeOfAShortPage(t *testing.T) {
	for _, direction := range []float32{-1, 1} {
		short, long := newElement(t), newElement(t)
		short.viewport.H, long.viewport.H = 300, 300
		at := time.Unix(6900, 0)
		typeText(short, "a short note")
		for range 40 {
			long.Editor.Do(vocab.Type{Text: "a line of words"}, at)
			long.Editor.Do(vocab.Break{}, at)
		}
		if lo, hi := short.scrollRange(short.relayout()); lo != hi {
			t.Fatalf("short page can scroll from %v to %v", lo, hi)
		}
		lo, hi := long.scrollRange(long.relayout())
		if hi-lo < 100 {
			t.Fatalf("long page can scroll only %v DIPs", hi-lo)
		}
		if direction > 0 {
			long.scroll = hi
		}
		frame := func(delta float32, momentum, input bool) {
			at = at.Add(16 * time.Millisecond)
			for _, el := range []*Element{short, long} {
				if input {
					event := ui.InputEvent{Kind: ui.InputScroll, DY: direction * delta, Precise: true, Momentum: momentum, Time: at}
					el.scrollBy(event, at)
				}
				el.stepViewport(at, true)
			}
		}
		for _, delta := range []float32{16, 37, 53, 68, 46, 18, 0} {
			frame(delta, false, true)
		}
		if pull := abs32(short.overscroll.Offset()); pull < 40 {
			t.Fatalf("the gesture pulled only %v DIPs", pull)
		}
		momentum := float32(15)
		for n := range 60 {
			frame(momentum, true, n < 30)
			momentum *= 0.88
			if got, want := short.overscroll.Offset(), long.overscroll.Offset(); abs32(got-want) > 0.01 {
				t.Fatalf("direction %v, momentum frame %d: short page has %v DIPs of stretch, long page has %v", direction, n+1, got, want)
			}
		}
		if pull := short.overscroll.Offset(); pull != 0 {
			t.Fatalf("the edge did not come back: %v", pull)
		}
	}
}

// A notch of a mouse wheel glides the page to its distance over a few
// frames, none of them the whole notch, where a touchpad's precise gesture
// moves it at once, taking it from the notch still on its way. With motion
// off, the notch lands at once too.
func TestWheelNotchesGlideThePage(t *testing.T) {
	el := newElement(t)
	el.viewport = ui.Rect{W: 900, H: 300}
	t0 := time.Unix(7000, 0)
	for range 40 {
		el.Editor.Do(vocab.Type{Text: "a line of words"}, t0)
		el.Editor.Do(vocab.Break{}, t0)
	}
	if _, high := el.scrollRange(el.relayout()); high < 400 {
		t.Fatalf("the page scrolls only to %v", high)
	}
	before := el.scroll
	notch := ui.InputEvent{Kind: ui.InputScroll, DY: 120, Time: t0}
	el.scrollBy(notch, t0)
	if el.scroll != before {
		t.Fatalf("a wheel's notch jumped the page from %v to %v", before, el.scroll)
	}
	at := t0.Add(16 * time.Millisecond)
	el.stepViewport(at, true)
	first := el.scroll - before
	if first <= 0 || first >= 120 {
		t.Fatalf("the notch's first frame moved %v of 120", first)
	}
	for range 40 {
		at = at.Add(16 * time.Millisecond)
		el.stepViewport(at, true)
	}
	if d := el.scroll - before; abs32(d-120) > 0.01 {
		t.Fatalf("the notch landed at %v, want 120", d)
	}

	// A touchpad takes the page as it comes, and the notch's rest goes.
	el.scrollBy(ui.InputEvent{Kind: ui.InputScroll, DY: 80, Time: at}, at)
	el.stepViewport(at.Add(16*time.Millisecond), true)
	glided := el.scroll
	precise := ui.InputEvent{Kind: ui.InputScroll, DY: 50, Precise: true, Time: at.Add(16 * time.Millisecond)}
	el.scrollBy(precise, at.Add(16*time.Millisecond))
	if el.scroll < glided || abs32(el.scroll-(glided+50)) > 0.01 {
		t.Fatalf("a precise gesture moved the page from %v to %v, want %v", glided, el.scroll, glided+50)
	}
	el.stepViewport(at.Add(300*time.Millisecond), true)
	if abs32(el.scroll-(glided+50)) > 0.01 {
		t.Fatalf("the notch went on after a precise gesture took over: %v, want %v", el.scroll, glided+50)
	}

	// Without motion, a notch lands at once.
	parked := el.scroll
	t1 := at.Add(time.Second)
	el.scrollBy(ui.InputEvent{Kind: ui.InputScroll, DY: 60, Time: t1}, t1)
	el.stepViewport(t1, false)
	if d := el.scroll - parked; abs32(d-60) > 0.01 {
		t.Fatalf("without motion the notch moved %v, want 60", d)
	}
}

func TestWheelKeepsGlidingIntoThePagesEdge(t *testing.T) {
	el := newElement(t)
	el.viewport = ui.Rect{W: 900, H: 300}
	t0 := time.Unix(8000, 0)
	for range 40 {
		el.Editor.Do(vocab.Type{Text: "a line of words"}, t0)
		el.Editor.Do(vocab.Break{}, t0)
	}
	_, high := el.scrollRange(el.relayout())
	el.scroll = high - 32
	el.scrollBy(ui.InputEvent{Kind: ui.InputScroll, DY: 99, Time: t0}, t0)
	at := t0
	last := el.offset()
	var deepest float32
	for frame := 1; frame <= 90; frame++ {
		if frame == 3 {
			el.scrollBy(ui.InputEvent{Kind: ui.InputScroll, DY: 99, Time: at}, at)
		}
		at = at.Add(16 * time.Millisecond)
		el.stepViewport(at, true)
		visible := el.offset()
		if frame <= 4 && (visible-last < 3 || visible-last > 30) {
			t.Fatalf("frame %d stalled or jumped into the edge: moved %v DIPs", frame, visible-last)
		}
		if frame == 4 && visible <= high {
			t.Fatalf("no pull by frame %d; still %v DIPs from the edge", frame, high-visible)
		}
		last = visible
		if el.scroll > high {
			t.Fatalf("the page went past its end: %v, want %v", el.scroll, high)
		}
		deepest = min(deepest, el.overscroll.Offset())
	}
	if abs32(el.scroll-high) > 0.01 {
		t.Fatalf("the page stopped at %v, want its end %v", el.scroll, high)
	}
	if deepest > -5 || deepest < -35 {
		t.Fatalf("two notches should pull gently past the edge, got %v DIPs", -deepest)
	}
	if pull := el.overscroll.Offset(); pull != 0 {
		t.Fatalf("the edge did not come back: %v", pull)
	}
}

func TestWheelAtTheTopPullsItsEdge(t *testing.T) {
	for _, tc := range []struct {
		name      string
		notches   int
		low, high float32
	}{
		{"single", 1, 10, 22},
		{"short burst", 4, 30, 38},
		{"long burst", 10, 40, 45},
	} {
		t.Run(tc.name, func(t *testing.T) {
			el := newElement(t)
			el.viewport = ui.Rect{W: 900, H: 300}
			at := time.Unix(8500, 0)
			for range 40 {
				el.Editor.Do(vocab.Type{Text: "a line of words"}, at)
				el.Editor.Do(vocab.Break{}, at)
			}
			el.relayout()
			var peak float32
			lastNotch := (tc.notches - 1) * 3
			for n := range 120 {
				at = at.Add(16 * time.Millisecond)
				if n <= lastNotch && n%3 == 0 {
					el.scrollBy(ui.InputEvent{Kind: ui.InputScroll, DY: -99, Time: at}, at)
				}
				el.stepViewport(at, true)
				if el.scroll != 0 {
					t.Fatalf("frame %d moved the page from its top to %v", n, el.scroll)
				}
				pull := el.overscroll.Offset()
				if n < tc.notches*3 && pull < peak-0.5 {
					t.Fatalf("frame %d sprang the top back from %v to %v while the wheel turned", n, peak, pull)
				}
				peak = max(peak, pull)
				if n == lastNotch+25 && pull > peak/2 {
					t.Fatalf("400 ms after the last notch, %v of the peak %v DIPs still remain", pull, peak)
				}
			}
			if peak < tc.low || peak > tc.high {
				t.Fatalf("%d notches pulled %v DIPs, want [%v, %v]", tc.notches, peak, tc.low, tc.high)
			}
			if pull := el.overscroll.Offset(); pull != 0 {
				t.Fatalf("the edge did not come back: %v", pull)
			}
		})
	}
}

func TestWheelDoesNotSnapALargerTouchpadPull(t *testing.T) {
	el := newElement(t)
	el.viewport = ui.Rect{W: 900, H: 300}
	el.relayout()
	at := time.Unix(8550, 0)
	el.scrollBy(ui.InputEvent{Kind: ui.InputScroll, DY: -700, Precise: true, Time: at}, at)
	el.stepViewport(at, true)
	if pull := el.overscroll.Offset(); abs32(pull-84) > 0.01 {
		t.Fatalf("a precise gesture pulled %v DIPs, want 84", pull)
	}
	el.scrollBy(ui.InputEvent{Kind: ui.InputScroll, DY: -99, Time: at}, at)
	el.stepViewport(at.Add(16*time.Millisecond), true)
	if pull := el.overscroll.Offset(); pull <= 70 || pull >= 84 {
		t.Fatalf("the wheel did not let the larger pull return smoothly, first frame: %v", pull)
	}
}

func TestWheelReversalGlidesThroughThePagesEdge(t *testing.T) {
	for _, tc := range []struct {
		name    string
		inward  float32
		notch   float32
		precise bool
	}{
		{"top", 1, 99, false},
		{"bottom", -1, 37, false},
		{"fractional reversal", 1, 4, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			el := newElement(t)
			el.viewport = ui.Rect{W: 900, H: 300}
			at := time.Unix(8600, 0)
			for range 40 {
				el.Editor.Do(vocab.Type{Text: "a line of words"}, at)
				el.Editor.Do(vocab.Break{}, at)
			}
			low, high := el.scrollRange(el.relayout())
			edge := low
			if tc.inward < 0 {
				edge = high
			}
			el.scroll = edge
			for n := range 108 {
				at = at.Add(16 * time.Millisecond)
				if n%3 == 0 {
					el.scrollBy(ui.InputEvent{Kind: ui.InputScroll, DY: -99 * tc.inward, Time: at}, at)
				}
				el.stepViewport(at, true)
			}
			visible := (el.offset() - edge) * tc.inward
			if visible > -20 {
				t.Fatalf("fixture did not pull far enough to test a reversal: %v", visible)
			}
			if tc.precise {
				// Windows can report partial wheel increments as precise
				// even after a full notch from the same mouse.
				at = at.Add(time.Millisecond)
				el.scrollBy(ui.InputEvent{Kind: ui.InputScroll, DY: -33, Precise: true, Time: at}, at)
				visible = el.offset()
				if visible < -45 {
					t.Fatalf("a partial notch escaped the wheel band: %v", visible)
				}
				for range 2 {
					at = at.Add(time.Millisecond)
					el.scrollBy(ui.InputEvent{Kind: ui.InputScroll, DY: tc.notch, Precise: true, Time: at}, at)
					if moved := el.offset() - visible; abs32(moved-tc.notch) > 0.01 {
						t.Fatalf("a partial notch moved the drawn page %v DIPs, want %v", moved, tc.notch)
					}
					visible += tc.notch
				}
				el.scrollBy(ui.InputEvent{Kind: ui.InputScroll, DY: 150, Precise: true, Time: at}, at)
				if want := visible + 150; abs32(el.ScrollY()-want) > 0.01 || el.offset() != el.ScrollY() {
					t.Fatalf("the remaining precise travel drew %v with scroll %v, want %v", el.offset(), el.ScrollY(), want)
				}
				return
			}
			at = at.Add(16 * time.Millisecond)
			el.scrollBy(ui.InputEvent{Kind: ui.InputScroll, DY: tc.notch * tc.inward, Time: at}, at)
			var lastStep float32
			for frame := 1; frame <= 40; frame++ {
				at = at.Add(16 * time.Millisecond)
				el.stepViewport(at, true)
				next := (el.offset() - edge) * tc.inward
				step := next - visible
				if frame == 1 && step < 1 {
					// The notch sets off at once, from the pull it takes over.
					t.Fatalf("the first frame stalled: %v → %v", visible, next)
				}
				if step < -0.01 || next > tc.notch+0.01 {
					t.Fatalf("frame %d went backward or past the target: %v → %v", frame, visible, next)
				}
				if visible < 0 && next >= 0 && (step < lastStep/1.6 || step > lastStep*1.6) {
					t.Fatalf("the edge changed speed abruptly: %v → %v DIPs/frame", lastStep, step)
				}
				if next < 0 && abs32(el.ScrollY()-edge) > 0.01 {
					t.Fatalf("frame %d scrolled the body to %v while the drawn page was still %v DIPs outside", frame, el.ScrollY(), -next)
				}
				visible, lastStep = next, step
				if frame == 1 {
					// The notch takes over from the pull's last step, a
					// frame before it came: its first frame spans two.
					lastStep /= 2
				}
			}
			if abs32(visible-tc.notch) > 0.01 || el.overscroll.Offset() != 0 {
				t.Fatalf("the page landed at %v with %v pull, want %v and no pull", visible, el.overscroll.Offset(), tc.notch)
			}
		})
	}
}

func TestWheelInterruptsThePagesReturningEdge(t *testing.T) {
	for _, tc := range []struct {
		name    string
		delta   float32
		precise bool
	}{
		{"back into the edge", -33, false},
		{"back into the edge with a partial notch", -4, true},
		{"on into the content", 99, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			el := newElement(t)
			el.viewport = ui.Rect{W: 900, H: 300}
			at := time.Unix(8700, 0)
			for range 40 {
				el.Editor.Do(vocab.Type{Text: "a line of words"}, at)
				el.Editor.Do(vocab.Break{}, at)
			}
			el.relayout()
			const frame = 16 * time.Millisecond
			for range 10 {
				el.scrollBy(ui.InputEvent{Kind: ui.InputScroll, DY: -99, Time: at}, at)
				for range 3 {
					at = at.Add(frame)
					el.stepViewport(at, true)
				}
			}
			for el.overscroll.Offset() > 28 {
				at = at.Add(frame)
				el.stepViewport(at, true)
			}
			before := el.offset()
			at = at.Add(frame)
			el.stepViewport(at, true)
			visible := el.offset()
			passiveStep := visible - before
			if passiveStep < 1.5 || visible > -18 {
				t.Fatalf("fixture did not catch the moving return: %v → %v", before, visible)
			}
			// Deliver the notch just before the next frame, not on a frame boundary.
			eventAt := at.Add(14 * time.Millisecond)
			el.scrollBy(ui.InputEvent{Kind: ui.InputScroll, DY: tc.delta, Precise: tc.precise, Time: eventAt}, eventAt)
			for n := 1; n <= 2; n++ {
				at = at.Add(frame)
				el.stepViewport(at, true)
				next := el.offset()
				if tc.delta < 0 && (!tc.precise || n == 1) && next > visible-0.1 {
					t.Fatalf("frame %d ignored the renewed pull: %v → %v", n, visible, next)
				}
				if tc.delta > 0 && next-visible < passiveStep*0.8 {
					t.Fatalf("frame %d slowed the return to %v DIPs after input, from %v", n, next-visible, passiveStep)
				}
				visible = next
			}
		})
	}
}

// Text deleted at the page's end leaves the scroll past where the page now
// ends: it glides back in, and the next scroll pulls no edge.
func TestAPageThatShrankGlidesBackIn(t *testing.T) {
	el := newElement(t)
	tt := ui.NewTester(el.View, 900, 600)
	for range 40 {
		tt.Type("a line of words")
		tt.Key(0, ui.KeyEnter)
	}
	tt.Advance(time.Second)
	for range 12 {
		tt.Key(ui.Shift, ui.KeyUp)
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Advance(2 * time.Second)
	_, high := el.scrollRange(el.Editor.layout)
	if el.scroll > high+0.01 {
		t.Fatalf("the page stands at %v past its end at %v", el.scroll, high)
	}
}

// The view fades out at its top and its foot, where text has scrolled out
// past the room the page leaves: a caret's line under the top fade is
// revealed below it, and the mask stands whole between the fades.
func TestTheCaretsLineClearsTheTopFade(t *testing.T) {
	el := newElement(t)
	el.Top, el.Bottom, el.Dock = 96, 128, 80
	el.viewport = ui.Rect{W: 900, H: 600}
	t0 := time.Unix(5000, 0)
	for range 40 {
		el.Editor.Do(vocab.Type{Text: "a line"}, t0)
		el.Editor.Do(vocab.Break{}, t0)
	}
	el.Editor.Do(vocab.Move{Unit: vocab.ToPageEdge, Dir: vocab.Backward}, t0)
	for range 10 {
		el.Editor.Do(vocab.Move{Unit: vocab.ByParagraph, Dir: vocab.Forward}, t0)
	}
	el.relayout()
	el.Editor.reveal = false
	top, _ := el.edgeFades()
	// Scrolled so the caret's line stands half under the top fade.
	r := el.caretInElement()
	el.scroll += r.Y - top/2
	el.Editor.Do(vocab.Type{Text: "x"}, t0)
	el.follow(el.relayout(), t0)
	el.stepViewport(t0.Add(3*time.Second), true)
	if r := el.caretInElement(); r.Y < top {
		t.Fatalf("the caret's line stands at %v, under the fade to %v", r.Y, top)
	}
}

// A double click on a word just selected by one, which the system counts
// as the third and fourth presses of the run, selects that word again
// through the page's own presses.

// In Typewriter a click is a glance: placing the caret on another line, or
// checking a task's box, leaves the page where it is, so a double click
// lands where its first click did; the next key centres the caret where
// the glance left it.
func TestATypewriterClickIsAGlance(t *testing.T) {
	el := newElement(t)
	el.viewport = ui.Rect{W: 900, H: 400}
	el.Typewriter = true
	t0 := time.Unix(5000, 0)
	for range 30 {
		typeText(el, "a line")
		el.Editor.Do(vocab.Break{}, t0)
	}
	typeText(el, "- [ ] a task")
	for range 3 {
		el.Editor.Do(vocab.Break{}, t0)
		el.Editor.Do(vocab.Break{}, t0)
		typeText(el, "more")
	}
	at := t0
	settle := func() {
		at = at.Add(5 * time.Second)
		pl := el.relayout()
		el.follow(pl, at)
		el.stepViewport(at.Add(3*time.Second), true)
	}
	click := func(x, y float32) {
		el.press(x, y, 1, false, at)
		el.letGo(false, at)
	}
	settle()
	parked := el.ScrollY()
	caret := el.Editor.Selection().Head
	r, _ := el.Editor.layout.caretBox(caret, el.Editor.metrics)
	line := el.Prose.LineHeight()

	// A click two lines up, then the second click of a double click there.
	click(r.X, r.Y-2*line)
	settle()
	if el.ScrollY() != parked || el.Editor.Selection().Head == caret {
		t.Fatalf("a click moved the page from %v to %v (caret moved: %v)", parked, el.ScrollY(), el.Editor.Selection().Head != caret)
	}
	// The task's box, five lines up, is checked where it stands.
	before := el.Editor.Engine.Snapshot()
	box := taskBox(t, el)
	click(box.X, box.Y+box.H/2)
	settle()
	if el.ScrollY() != parked || el.Editor.Engine.Snapshot() == before {
		t.Fatalf("checking the box: page %v, want %v; changed %v", el.ScrollY(), parked, el.Editor.Engine.Snapshot() != before)
	}
	// The next key centres the caret where the glance left it.
	typeText(el, "x")
	settle()
	if el.ScrollY() == parked {
		t.Fatal("a key after the glance left the page unrecentred")
	}
}

// taskBox is the middle of the first task's box, in page coordinates:
// between its marker's first stop and its text's.
func taskBox(t *testing.T, el *Element) ui.Rect {
	t.Helper()
	snap := el.Editor.Engine.Snapshot()
	var item doc.ID
	var walk func(n *doc.Node)
	walk = func(n *doc.Node) {
		if item == 0 && n.Kind() == profile.Item && profile.TaskOf(n) != profile.NoTask {
			item = n.ID()
		}
		for _, sl := range n.Slots() {
			if !sl.IsInline() {
				for _, c := range sl.Children() {
					walk(c)
				}
			}
		}
	}
	walk(snap.Root())
	if item == 0 {
		t.Fatal("no task")
	}
	text, ok := el.Editor.layout.caretBox(doc.Caret{Pos: doc.Pos{Node: item}}, el.Editor.metrics)
	if !ok {
		t.Fatal("no task text")
	}
	// The box is the marker's last glyph, between the stop before it and
	// the text.
	before, ok := el.Editor.layout.caretBox(doc.Caret{Pos: doc.Pos{Node: item}, Stop: -2}, el.Editor.metrics)
	if !ok || before.X >= text.X {
		t.Fatalf("no box before the task's text: %v %v", before, ok)
	}
	return ui.Rect{X: (before.X + text.X) / 2, Y: text.Y, H: text.H}
}

func TestScrollToUnitAndActiveUnitTrackHeadings(t *testing.T) {
	el := newElement(t)
	el.Top, el.Bottom, el.Dock = 96, 96, 80
	el.viewport = ui.Rect{W: 900, H: 400}
	at := time.Unix(1000, 0)
	var headingIDs []doc.ID
	for s := range 4 {
		if s > 0 {
			el.Editor.Do(vocab.Break{}, at)
		}
		typeText(el, "# Section")
		headingIDs = append(headingIDs, el.Editor.Selection().Head.Pos.Node)
		for range 12 {
			el.Editor.Do(vocab.Break{}, at)
			typeText(el, "body paragraph text filling the page")
		}
	}
	el.frameNow = at
	pl := el.relayout()
	el.scroll = 0
	el.glide.Cancel()
	active := func() int { return el.ActiveUnit(len(headingIDs), func(i int) doc.ID { return headingIDs[i] }) }
	if got := active(); got != 0 {
		t.Fatalf("at top, ActiveUnit = %d, want 0", got)
	}
	el.ScrollToUnit(headingIDs[2])
	el.stepViewport(at.Add(2*time.Second), true)
	if got := active(); got != 2 {
		t.Fatalf("after jumping to heading 2, ActiveUnit = %d, want 2 (scroll=%v)", got, el.scroll)
	}
	var h2Top float32
	for _, u := range pl.units {
		if u.pres.Unit == headingIDs[2] {
			h2Top = u.top
			break
		}
	}
	if d := el.scroll - h2Top; d < -1 || d > 1 {
		t.Fatalf("scroll = %v, want heading 2 top %v", el.scroll, h2Top)
	}
	el.ScrollToUnit(headingIDs[0])
	el.stepViewport(at.Add(4*time.Second), true)
	if el.scroll != 0 || active() != 0 {
		t.Fatalf("after jumping back to heading 0: scroll=%v active=%d", el.scroll, active())
	}
}
