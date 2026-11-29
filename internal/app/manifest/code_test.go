package manifest

import (
	"testing"

	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
)

// openCode opens a page on a code block in go, holding text.
func openCode(t *testing.T, text string) *page {
	t.Helper()
	p := open(t)
	p.typeText("```go")
	p.do(vocab.Break{})
	p.do(vocab.Paste{Text: text})
	return p
}

// Return starts the new line where the line it leaves starts, a level in
// after an opening bracket, whose closer goes on a line of its own.
func TestReturnInCodeKeepsTheIndentation(t *testing.T) {
	p := openCode(t, "func f() {\n    x := 1")
	p.do(vocab.Break{})
	p.typeText("y")
	p.want("page(code(func f() {\n    x := 1\n    y))")

	p = open(t)
	p.typeText("```go")
	p.do(vocab.Break{})
	p.typeText("if x {")
	p.do(vocab.Break{})
	p.typeText("y")
	p.want("page(code(if x {\n    y\n}))")
}

// Return past the code's end, in its closing fence, opens a paragraph
// after the block rather than a line in it.
func TestReturnInTheClosingFenceLeavesTheCode(t *testing.T) {
	p := openCode(t, "x")
	for range 4 {
		p.do(right)
	}
	p.do(vocab.Break{})
	p.typeText("after")
	p.want("page(code(x) paragraph(after))")
}

// SelectScope in code selects the code, then the block with its fences,
// whole, as a node: a delete takes it at once, as it takes a figure.
func TestSelectAllInCodeSelectsTheCodeThenTheBlock(t *testing.T) {
	p := openCode(t, "a\nb")
	for range 3 {
		p.do(vocab.Break{})
	}
	p.typeText("after")
	p.do(vocab.Place{Stop: doc.CaretAt(doc.At(doc.SlotRef{Node: p.e.Snapshot().Root().Slot(0).Child(0).ID()}, 1))})
	p.do(vocab.SelectScope{})
	from, to := p.selectedRange()
	if from.Offset != 0 || to.Offset != 3 || from.Node == p.e.Snapshot().Root().ID() {
		t.Fatalf("first select-all %v..%v, want the code", from, to)
	}
	if d := p.e.Decorations(1); len(d.Paints) == 0 || d.Paints[0].Covers[0].Whole {
		t.Fatalf("the code alone is not the block whole: %+v", d.Paints)
	}
	p.do(vocab.SelectScope{})
	if v, _ := p.e.View(1); v.Selection.Kind != doc.SelectNode {
		t.Fatalf("second select-all %+v, want the block as a node", v.Selection)
	}
	if covers := p.e.Decorations(1).Paints[0].Covers; len(covers) != 1 || !covers[0].Whole {
		t.Fatalf("second select-all covers %+v, want the block whole", covers)
	}
	p.do(vocab.Break{})
	p.want("page(code(a\nb) paragraph() paragraph(after))")
	p.do(vocab.Undo{})
	p.do(backspace)
	p.want("page(paragraph(after))")
}

// A delete of the code selected whole takes the code and keeps its block,
// as a range takes the text it covers.
func TestDeletingTheSelectedCodeKeepsTheBlock(t *testing.T) {
	p := openCode(t, "a\nb")
	for range 3 {
		p.do(vocab.Break{})
	}
	p.typeText("after")
	p.do(vocab.Place{Stop: doc.CaretAt(doc.At(doc.SlotRef{Node: p.e.Snapshot().Root().Slot(0).Child(0).ID()}, 1))})
	p.do(vocab.SelectScope{})
	p.do(backspace)
	p.want("page(code() paragraph(after))")
}

// Backspace after a code block holds it first, whole, as after a figure;
// the next takes it.
func TestBackspaceAfterCodeHoldsItFirst(t *testing.T) {
	p := openCode(t, "x")
	for range 3 {
		p.do(vocab.Break{})
	}
	p.typeText("y")
	p.do(left)
	p.do(backspace)
	p.want("page(code(x) paragraph(y))")
	armed := false
	for _, pt := range p.e.Decorations(1).Paints {
		if pt.Group == vocab.GroupArmed && len(pt.Covers) == 1 && pt.Covers[0].Whole {
			armed = true
		}
	}
	if !armed {
		t.Fatalf("paints %+v, want the code held whole", p.e.Decorations(1).Paints)
	}
	p.do(backspace)
	p.want("page(paragraph(y))")
}

func (p *page) selectedRange() (doc.Pos, doc.Pos) {
	p.t.Helper()
	v, _ := p.e.View(1)
	return v.Selection.Anchor.Pos, v.Selection.Head.Pos
}

// In a code block's opening fence, Leave (Tab) goes to the start of the first
// code line and guides it there; Nest never indents the code from a fence.
func TestTabInCodeFenceLeavesIntoFirstLineWithoutIndenting(t *testing.T) {
	p := openCode(t, "<div>")
	codeID := p.e.Snapshot().Root().Slot(0).Child(0).ID()
	p.do(vocab.Place{Stop: doc.CaretAt(doc.At(doc.SlotRef{Node: codeID}, 0))})
	// Step back into the opening fence, right after the language name.
	p.do(left)
	g, ok := guideFor(p, "core.leave")
	if !ok {
		t.Fatalf("in opening fence, core.leave guide missing: %+v", p.e.Decorations(1).Guides)
	}
	if want := (doc.Caret{Pos: doc.At(doc.SlotRef{Node: codeID}, 0)}); g.At != want {
		t.Fatalf("core.leave guide at %+v, want %+v", g.At, want)
	}
	if _, ok := guideFor(p, "lists.nest"); ok {
		t.Fatalf("in opening fence, lists.nest should not be guided: %+v", p.e.Decorations(1).Guides)
	}
	// Nesting directly from the fence does not indent the code below.
	p.do(profile.Nest{Dir: vocab.Forward})
	p.want("page(code(<div>))")
	// Among the opening backticks, neither Leave nor Nest alters the code.
	for range 3 {
		p.do(left)
	}
	if _, ok := guideFor(p, "core.leave"); ok {
		t.Fatalf("among opening backticks, core.leave should not be guided: %+v", p.e.Decorations(1).Guides)
	}
	p.do(profile.Nest{Dir: vocab.Forward})
	p.want("page(code(<div>))")
	// Back in the info string, Leave lands at the start of the first code line.
	for range 3 {
		p.do(right)
	}
	p.do(vocab.Leave{})
	if v, _ := p.e.View(1); v.Selection.Head != (doc.Caret{Pos: doc.At(doc.SlotRef{Node: codeID}, 0)}) {
		t.Fatalf("after Leave, caret = %+v, want start of first code line", v.Selection.Head)
	}
	p.want("page(code(<div>))")
}
