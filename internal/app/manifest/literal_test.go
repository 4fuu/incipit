package manifest

import (
	"testing"

	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/present"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
)

// inCode opens a page with inline code turned on at the caret, after
// before.
func inCode(t *testing.T, before string) *page {
	t.Helper()
	p := open(t)
	p.typeText(before)
	p.do(vocab.Intent(profile.Format{Mark: profile.CodeMark}))
	return p
}

// Typed in inline code, syntax is code: no formula, mark, block or fence
// comes of it, at a line's start or within it, the backtick that closes
// the code aside.
func TestInlineCodeKeepsTypedSyntaxAsTyped(t *testing.T) {
	for _, before := range []string{"", "q "} {
		for _, typed := range []string{"$x", "$$", "*b*", "**b**", "_b_", "~s~", "## ", "- ", "> ", "1. ", "* "} {
			p := inCode(t, before)
			p.typeText(typed)
			p.want("page(paragraph(" + before + "<" + typed + ">))")
			if !hasMark(p, profile.CodeMark) {
				t.Fatalf("%q typed after %q should stay code.", typed, before)
			}
		}
	}
	for _, typed := range []string{"$x\t", "$$\t"} {
		p := inCode(t, "")
		p.typeText(typed)
		if holds(p, profile.Formula) || holds(p, profile.Math) {
			t.Fatalf("Tab after %q in inline code should make no formula.", typed)
		}
	}
	p := inCode(t, "")
	p.typeText("```")
	p.do(vocab.Break{})
	if holds(p, profile.Code) {
		t.Fatal("A fence typed in inline code should not make a code block.")
	}
	p = inCode(t, "q ")
	p.typeText("x`")
	p.typeText(" $y\t")
	if !holds(p, profile.Formula) {
		t.Fatal("Past the backtick that closes the code, Tab after \"$y\" should make a formula again.")
	}
}

// holds is whether the page holds a node of kind k.
func holds(p *page, k doc.Kind) bool {
	found := false
	p.e.Snapshot().Root().Walk(func(n *doc.Node) bool {
		if n.Kind() == k {
			found = true
		}
		return !found
	})
	return found
}

// Typed in inline code, characters stay as typed: no dash, ellipsis,
// curly quote or full-width punctuation is made of them, while the prose
// beside the code is still refined.
func TestInlineCodeKeepsItsCharacters(t *testing.T) {
	for _, typed := range []string{"a -- b", "w...", "it's", "中,好.", "---"} {
		p := inCode(t, "q ")
		p.typeText(typed)
		p.want("page(paragraph(q <" + typed + ">))")
	}
	p := inCode(t, "q ")
	p.typeText("x`")
	p.typeText(" it's")
	p.want("page(paragraph(q <x> it’s))")
}

// Pasted where the caret writes inline code, the clipboard's characters
// are code, as in a code block: in the code's middle, or with code turned
// on at the caret.
func TestPastingIntoInlineCodeKeepsTheCode(t *testing.T) {
	p := open(t)
	p.typeText("q `abcd`")
	p.do(vocab.Move{Unit: vocab.ByGrapheme, Dir: vocab.Backward})
	p.do(vocab.Move{Unit: vocab.ByGrapheme, Dir: vocab.Backward})
	p.do(vocab.Paste{Text: "*x* $y"})
	p.want("page(paragraph(q <abc*x* $yd>))")
	p = inCode(t, "q ")
	p.do(vocab.Paste{Text: "it's -- $z"})
	p.want("page(paragraph(q <it's -- $z>))")
}

// Tab's guide names the formula Tab would make over the text it makes it
// of, and goes once the word is left or made.
func TestTabsGuideNamesTheFormulaItMakes(t *testing.T) {
	p := open(t)
	p.typeText("a $x")
	g, ok := makingGuide(p)
	if !ok || g.Label != "guides.formula" || len(g.Covers) != 1 || g.At.Pos.Offset != 2 {
		t.Fatalf("guides %+v, want Tab's naming the formula over \"$x\"", p.e.Decorations(1).Guides)
	}
	p.typeText(" ")
	if _, ok := makingGuide(p); ok {
		t.Fatal("Past the word, Tab should offer no formula.")
	}
	p = open(t)
	p.typeText("$$")
	if g, ok := makingGuide(p); !ok || g.Label != "guides.math" {
		t.Fatalf("guides %+v, want Tab's naming the math block", p.e.Decorations(1).Guides)
	}
}

func makingGuide(p *page) (present.Guide, bool) {
	for _, g := range p.e.Decorations(1).Guides {
		if g.Label != "" {
			return g, true
		}
	}
	return present.Guide{}, false
}
