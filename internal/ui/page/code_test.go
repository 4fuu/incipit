package page

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
	"github.com/egoist/mygo/ui"
)

// write types lines, each ended with Return.
func write(el *Element, lines ...string) {
	for _, l := range lines {
		typeText(el, l)
		el.Editor.Do(vocab.Break{}, time.Unix(200, 0))
	}
	el.relayout()
}

// shoot keeps the tester's picture in INCIPIT_SHOTS, when set, to look at.
func shoot(t *testing.T, tt *ui.Tester, name string) {
	dir := os.Getenv("INCIPIT_SHOTS")
	if dir == "" {
		return
	}
	tt.Frame()
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

// TestACodeBlockShowsItsFences lays out a code block after a paragraph:
// its fences are lines of their own, on its panel.
func TestACodeBlockShowsItsFences(t *testing.T) {
	el := newElement(t)
	write(el, "A paragraph before the code.", "```go")
	el.Editor.Do(vocab.Paste{Text: "// Greet says hello.\nfunc Greet(name string) string {\n\treturn \"hello, \" + name + 42\n}"}, time.Unix(300, 0))
	el.relayout()
	tt := ui.NewTester(el.View, 900, 600)
	tt.Frame()
	tt.Advance(time.Second)
	shoot(t, tt, "code")
	var code *unitLayout
	for _, u := range el.Editor.layout.units {
		if u.pres.Group == profile.GroupCode {
			code = u
			break
		}
	}
	if code == nil {
		t.Fatal("no code unit laid out")
	}
	s := code.surfaces[0]
	if !s.panel || s.inset == 0 {
		t.Fatalf("code surface panel %v inset %v, want on a panel", s.panel, s.inset)
	}
	if n := len(s.layout.Lines()); n != 6 {
		t.Fatalf("code lays out %d lines, want 6: four of code and two fences: %q", n, s.text)
	}
}

// TestACodeBlockSelectedWholeIsRinged selects a code block whole: its
// paint is a ring on its panel, as a figure's, no wash over its rows.
func TestACodeBlockSelectedWholeIsRinged(t *testing.T) {
	el := newElement(t)
	write(el, "```go", "x := 1")
	typeText(el, "y := 2")
	el.Editor.Do(vocab.SelectScope{}, time.Unix(300, 0))
	el.Editor.Do(vocab.SelectScope{}, time.Unix(301, 0))
	tt := ui.NewTester(el.View, 900, 300)
	tt.Frame()
	tt.Advance(time.Second)
	shoot(t, tt, "code-held")
	pl := el.Editor.layout
	var code *unitLayout
	for _, u := range pl.units {
		if u.pres.Group == profile.GroupCode {
			code = u
		}
	}
	for _, pt := range el.shownPaints(pl) {
		if pt.Group != vocab.GroupSelection {
			continue
		}
		pcs := pl.pieces(code, pt.Covers[0])
		if len(pcs) != 1 || pcs[0].surface != -1 || len(pcs[0].rows) != 1 || !pcs[0].rows[0].object {
			t.Fatalf("pieces %+v, want one ring", pcs)
		}
		return
	}
	t.Fatal("no selection paint")
}

// Moving the caret in code presents the block as it was: what a guide
// tries out, as Tab indenting the line, does not take the block's place in
// the view's memo, so a move lays nothing out anew.
func TestACaretMoveInCodeKeepsItsPresentation(t *testing.T) {
	el := newElement(t)
	write(el, "```go", "x := 1")
	typeText(el, "y := 2")
	code := func() *unitLayout {
		for _, u := range el.Editor.layout.units {
			if u.pres.Group == profile.GroupCode {
				return u
			}
		}
		t.Fatal("no code unit")
		return nil
	}
	for i := range 3 {
		before := code()
		el.Editor.Do(vocab.Move{Unit: vocab.ByGrapheme, Dir: vocab.Backward}, time.Unix(int64(400+i), 0))
		el.relayout()
		if after := code(); after.pres != before.pres || after != before {
			t.Fatalf("move %d presented or laid the code anew", i)
		}
	}
}

// A code block keeps its lines whole: a line wider than its panel runs
// past it, the sideways wheel scrolls the block across within the panel,
// its text and its caret with it, and the caret moved past what it shows
// glides it into view.
func TestACodeBlockScrollsAcrossItsLongLines(t *testing.T) {
	el := newElement(t)
	long := "x := []string{" + strings.Repeat(`"word", `, 30) + "}"
	write(el, "```go", long)
	typeText(el, "y := 2")
	code := func() *unitLayout {
		for _, u := range el.Editor.layout.units {
			if u.pres.Group == profile.GroupCode {
				return u
			}
		}
		t.Fatal("no code unit")
		return nil
	}
	u := code()
	s := u.surfaces[0]
	if n := len(s.layout.Lines()); n != 4 {
		t.Fatalf("the code lays out %d lines, want its 4 unwrapped", n)
	}
	if u.across <= 0 || u.view.W <= 0 {
		t.Fatalf("a long line runs %v past a view %v", u.across, u.view)
	}
	left := s.x
	el.pointer = ui.Point{X: el.column + u.x + 20, Y: el.Top + u.y + 10}
	el.handle(ui.InputEvent{Kind: ui.InputScroll, DX: 120, Precise: true, Time: time.Unix(9100, 0)}, ui.Services{})
	if x := code().surfaces[0].x; x != left-120 {
		t.Fatalf("a sideways scroll left the code's text at %v, from %v", x, left)
	}
	if el.ScrollY() != 0 {
		t.Fatalf("a sideways scroll moved the page to %v", el.ScrollY())
	}
	// Back at the start of the long line, the caret glides the code back;
	// at its end, along to it.
	ed := el.Editor
	ed.Do(vocab.Move{Unit: vocab.ToPageEdge, Dir: vocab.Backward}, time.Unix(9200, 0))
	ed.Do(vocab.VisualMove{Dir: vocab.Down}, time.Unix(9201, 0))
	in, _ := ed.resolve(vocab.VisualMove{Dir: vocab.LineEnd}, 600)
	ed.Do(in, time.Unix(9202, 0))
	ed.reveal = true
	el.follow(el.relayout(), time.Unix(9300, 0))
	el.paintNow, el.animate = time.Unix(9400, 0), false
	el.springs.now, el.springs.animate = el.paintNow, false
	el.settle(ed.layout, true)
	r, _ := ed.layout.caretBox(ed.Selection().Head, ed.metrics)
	u = code()
	if r.X < u.x+u.view.X || r.X > u.x+u.view.X+u.view.W {
		t.Fatalf("the caret at the line's end stands at %v, out of the view %v", r.X, u.view)
	}
	if code().surfaces[0].x >= left {
		t.Fatal("the caret at the line's end did not glide the code along")
	}
}
