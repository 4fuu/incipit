package page

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
	"github.com/caelyreth/incipit/internal/ui/theme"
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
	for i, dir := range []vocab.VisualDirection{vocab.Down, vocab.LineEnd} {
		in, ok := ed.resolve(vocab.VisualMove{Dir: dir}, 600)
		if !ok {
			t.Fatalf("no move %v", dir)
		}
		ed.Do(in, time.Unix(int64(9201+i), 0))
		el.relayout()
	}
	if ed.Selection().Head.Offset != len(long) {
		t.Fatalf("the caret went to %v, not the long line's end", ed.Selection().Head)
	}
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

// A double click in a code block's opening fence selects the fence's run
// it lands in, its backticks or its info string, not the code below; typed
// text then takes the selected info string's place.
func TestADoubleClickInAFenceSelectsItsRun(t *testing.T) {
	el := newElement(t)
	write(el, "```go", "x := 1")
	typeText(el, "y := 2")
	code := func() (*unitLayout, *surfaceLayout) {
		for _, u := range el.Editor.layout.units {
			if u.pres.Group == profile.GroupCode {
				return u, u.surfaces[0]
			}
		}
		t.Fatal("no code unit")
		return nil, nil
	}
	// The fence's stops at the code's start: before its backticks (-6),
	// after them (-3), and at its line's end (-1).
	between := func(a, b int) (float32, float32) {
		u, s := code()
		ra, rb := s.caretRect(s.u16Of(0, a)), s.caretRect(s.u16Of(0, b))
		x, y := u.origin(s)
		return (ra.X+rb.X)/2 + x + el.column, ra.Y + y + ra.H/2 + el.Top - el.offset()
	}
	at := time.Unix(1000, 0)
	doubleClick := func(x, y float32) doc.Selection {
		for clicks := 1; clicks <= 2; clicks++ {
			for _, kind := range []ui.InputKind{ui.InputPointerDown, ui.InputPointerUp} {
				at = at.Add(time.Millisecond)
				el.handle(ui.InputEvent{Kind: kind, X: x, Y: y, Clicks: clicks, Time: at}, ui.Services{})
			}
		}
		return el.Editor.Selection()
	}
	if s := doubleClick(between(-6, -5)); s.Anchor.Stop != -6 || s.Head.Stop != -3 || s.Head.Offset != 0 {
		t.Fatalf("a double click on the backticks selected %v..%v", s.Anchor, s.Head)
	}
	if s := doubleClick(between(-3, -2)); s.Anchor.Stop != -3 || s.Head.Stop != -1 || s.Head.Offset != 0 {
		t.Fatalf("a double click on the info string selected %v..%v", s.Anchor, s.Head)
	}
	typeText(el, "rust")
	s := el.Editor.Selection()
	n, _ := el.Editor.Engine.Snapshot().Node(s.Head.Pos.Node)
	if info := profile.CodeInfo(n); info != "rust" || s.Head.Stop != -1 {
		t.Fatalf("typing over the selected info string left %q, the caret at stop %d", info, s.Head.Stop)
	}
	// The fence's stops now run from -8: its backticks to -5, "rust" to -1.
	doubleClick(between(-5, -4))
	el.Editor.Do(vocab.Delete{Unit: vocab.ByGrapheme, Dir: vocab.Backward}, at.Add(time.Millisecond))
	s = el.Editor.Selection()
	n, _ = el.Editor.Engine.Snapshot().Node(s.Head.Pos.Node)
	if info := profile.CodeInfo(n); info != "" || n.Kind() != profile.Code {
		t.Fatalf("deleting the selected info string left %q in a %v", info, n.Kind())
	}
}

// TestAnUnlabeledCodeBlockShowsAVirtualLanguageHint verifies that an unlabeled
// code block lays out a virtual detected-language hint beside its opening fence
// without adding stops, and drops the hint once an explicit language is typed.
func TestAnUnlabeledCodeBlockShowsAVirtualLanguageHint(t *testing.T) {
	render := func(name string, app theme.Appearance) {
		el := newElement(t)
		settings := theme.DefaultSettings()
		settings.Appearance = app
		el.Theme = settings.Semantic()
		write(el, "```")
		el.Editor.Do(vocab.Paste{Text: "package main\nfunc main() {\n    return\n}"}, time.Unix(300, 0))
		// Add a second explicitly labeled code block for visual comparison.
		el.Editor.Do(vocab.Break{}, time.Unix(301, 0))
		el.Editor.Do(vocab.Break{}, time.Unix(302, 0))
		el.Editor.Do(vocab.Break{}, time.Unix(303, 0))
		write(el, "```go")
		el.Editor.Do(vocab.Paste{Text: "package main\nfunc main() {\n    return\n}"}, time.Unix(304, 0))
		el.relayout()
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Fill().Background(el.Theme.Surface.Page).Children(func() { el.View(c) })
		}, 900, 460)
		el.Focus()
		tt.Frame()
		tt.Advance(time.Second)
		shoot(t, tt, name)

		var unlabeled, labeled *unitLayout
		for _, u := range el.Editor.layout.units {
			if u.pres.Group != profile.GroupCode {
				continue
			}
			if unlabeled == nil {
				unlabeled = u
			} else {
				labeled = u
			}
		}
		if unlabeled == nil || labeled == nil {
			t.Fatalf("expected two code units, got unlabeled=%v labeled=%v", unlabeled != nil, labeled != nil)
		}
		s := unlabeled.surfaces[0]
		if len(s.hints) != 1 {
			t.Fatalf("unlabeled code surface has %d hints, want 1", len(s.hints))
		}
		if s.hints[0].u != 3 {
			t.Fatalf("virtual hint anchored at u=%d, want 3 (after ```)", s.hints[0].u)
		}
		if len(labeled.surfaces[0].hints) != 0 {
			t.Fatalf("explicitly labeled code surface has %d hints, want 0", len(labeled.surfaces[0].hints))
		}
		// Typing an explicit language into the opening fence replaces the virtual hint.
		el.Editor.Do(vocab.Move{Unit: vocab.ToPageEdge, Dir: vocab.Backward}, time.Unix(305, 0))
		for range 3 {
			el.Editor.Do(vocab.Move{Unit: vocab.ByGrapheme, Dir: vocab.Forward}, time.Unix(306, 0))
		}
		typeText(el, "ts")
		el.relayout()
		for _, u := range el.Editor.layout.units {
			if u.pres.Unit == unlabeled.pres.Unit && len(u.surfaces[0].hints) != 0 {
				t.Fatalf("after writing explicit info, virtual hints = %d, want 0", len(u.surfaces[0].hints))
			}
		}
	}
	render("code-virtual-hint-dark", theme.Starfield)
	render("code-virtual-hint-light", theme.Daybreak)
}
