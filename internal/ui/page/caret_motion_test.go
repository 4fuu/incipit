package page

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/vocab"
)

// motionPage is a page of the lines vertical motion passes: a task list,
// a code block, its lines each ended by a newline, and a paragraph long
// enough to wrap.
func motionPage(t *testing.T) *Element {
	t.Helper()
	el := newElement(t)
	write(el, "- [x] Notebook refills", "[ ] Batteries")
	el.Editor.Do(vocab.Break{}, time.Unix(210, 0))
	write(el, "```html")
	el.Editor.Do(vocab.Paste{Text: "he  feg\nadgsdfg\n\nsdfgsdfg long line\nsdgsdg"}, time.Unix(300, 0))
	el.Editor.Do(vocab.Move{Unit: vocab.ToPageEdge, Dir: vocab.Forward}, time.Unix(301, 0))
	el.Editor.Do(vocab.Break{}, time.Unix(302, 0))
	typeText(el, strings.Repeat("words that wrap ", 18))
	return el
}

// caretY is where the caret's line stands on the page.
func caretY(el *Element) float32 {
	r, _ := el.Editor.layout.caretBox(el.Editor.Selection().Head, el.Editor.metrics)
	return r.Y
}

// Up and Down from every caret place on the page move one line, to the
// one above or below as they stand, and Home and End keep the line: a
// line a newline ends holds its end, as a code block's do.
func TestEveryPlaceMovesOneLineUpOrDown(t *testing.T) {
	el := motionPage(t)
	ed := el.Editor
	clock := int64(1000)
	do := func(in vocab.Intent) {
		clock++
		ed.Do(in, time.Unix(clock, 0))
		el.relayout()
	}
	visual := func(dir vocab.VisualDirection) {
		if in, ok := ed.resolve(vocab.VisualMove{Dir: dir}, 600); ok {
			do(in)
		}
	}
	// The places, walked forward, and the lines they stand on.
	do(vocab.Move{Unit: vocab.ToPageEdge, Dir: vocab.Backward})
	var places []doc.Caret
	var ys []float32
	for {
		y, at := caretY(el), ed.Selection().Head
		places = append(places, at)
		if !slices.Contains(ys, y) {
			ys = append(ys, y)
		}
		do(vocab.Move{Unit: vocab.ByGrapheme, Dir: vocab.Forward})
		if ed.Selection().Head == at && caretY(el) == y {
			break
		}
	}
	slices.Sort(ys)
	if len(ys) < 12 {
		t.Fatalf("The page should stand on many lines, the paragraph wrapped: %v.", ys)
	}
	for k, at := range places {
		for _, dir := range []vocab.VisualDirection{vocab.Up, vocab.Down, vocab.LineStart, vocab.LineEnd} {
			do(vocab.Place{Stop: at})
			y0, from := caretY(el), ed.Selection().Head
			visual(dir)
			i, want := slices.Index(ys, y0), y0
			switch {
			case dir == vocab.Down && i+1 < len(ys):
				want = ys[i+1]
			case dir == vocab.Up && i > 0:
				want = ys[i-1]
			}
			if y := caretY(el); y != want {
				t.Fatalf("Place %d (%v), moving %v: the caret went from the line at %v to %v, not %v.", k, from, dir, y0, y, want)
			}
		}
	}
}

// Every stop's place in its surface's text, as laid out walking the
// surface once, is where u16Of finds it on its own: through a code block's
// fences and highlighted tokens, a list's markers and a mark's spelling.
func TestStopsAreFoundWhereTheirOffsetsAre(t *testing.T) {
	el := motionPage(t)
	typeText(el, " and **bold** text")
	checked := 0
	for _, u := range el.Editor.layout.units {
		for _, sl := range u.surfaces {
			for _, st := range sl.stops {
				ps := st.pres.Stops[st.i]
				if want := sl.u16Of(ps.Offset(), ps.Caret.Stop); st.u != want {
					t.Fatalf("stop %d of %q stands at %d, not %d", st.i, sl.text, st.u, want)
				}
				checked++
			}
		}
	}
	if checked < 200 {
		t.Fatalf("only %d stops checked", checked)
	}
}
