package page

import (
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/app/manifest"
	"github.com/caelyreth/incipit/internal/editor/policies/notation"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/internal/editor/vocab"
)

// At every stop of a page, among the glyphs notation draws as well as in
// text, an input method's preedit stands where its commit lands: the page
// shows the same text composing as after the commit, and where the commit
// would be kept out, as among a code fence's backticks, nothing is shown.
func TestAPreeditStandsWhereItsCommitLands(t *testing.T) {
	// Each page composes text of its script, which no spacing rewrite
	// sets apart: "zq", or "字" among CJK.
	pages := []struct {
		name  string
		lines []string
		text  string
	}{
		{"emphasis", []string{"a **b** c"}, ""},
		{"marks", []string{"a ~~s~~ _e_ `c` d"}, ""},
		{"heading", []string{"## head"}, ""},
		{"task", []string{"- [ ] task"}, ""},
		{"ordered", []string{"1. item"}, ""},
		{"quote", []string{"> quote"}, ""},
		{"code", []string{"```go", "x := 1"}, ""},
		{"code without info", []string{"```", "x"}, ""},
		{"cjk emphasis", []string{"放 **内** 存 ~~删~~"}, "字"},
		{"link", []string{"a [b](c) d"}, ""},
		{"nested list", []string{"- a", "\t- b"}, ""},
		{"quoted task", []string{"> - [x] done"}, ""},
		{"formula", []string{"a $x$ b"}, ""},
		{"table", []string{"| a | b |", "| - | - |", "| c | d |"}, ""},
	}
	reveal := notation.RevealShown
	open := func(lines []string) *Element {
		el := newElement(t)
		prog, err := manifest.Compile(policy.Values{notation.ID + ".reveal": reveal}, true)
		if err != nil {
			t.Fatal(err)
		}
		el.Editor.Engine.SetProgram(prog)
		if len(lines) > 1 {
			write(el, lines[:len(lines)-1]...)
		}
		typeText(el, lines[len(lines)-1])
		el.relayout()
		return el
	}
	shown := func(el *Element) string {
		el.relayout()
		var all string
		for _, u := range el.Editor.layout.units {
			for _, s := range u.surfaces {
				all += s.text + "|"
			}
		}
		return all
	}
	for _, r := range []string{notation.RevealShown, notation.RevealHidden} {
		reveal = r
		for _, pg := range pages {
			n := 0
			for _, u := range open(pg.lines).Editor.layout.units {
				for _, s := range u.surfaces {
					n += len(s.stops)
				}
			}
			for i := range n {
				el := open(pg.lines)
				var at vocab.Place
				k := i
				for _, u := range el.Editor.layout.units {
					for _, s := range u.surfaces {
						if k >= 0 && k < len(s.stops) {
							at = vocab.Place{Stop: s.stops[k].caret(), Clicks: 1}
						}
						k -= len(s.stops)
					}
				}
				el.Editor.Do(at, time.Unix(900, 0))
				el.relayout()
				before := shown(el)
				text := pg.text
				if text == "" {
					text = "zq"
				}
				el.client.SetMarkedText(nil, text, ui16(utf16Len(text)))
				composing := shown(el)
				el.client.ReplaceText(nil, text)
				if after := shown(el); composing != after {
					t.Errorf("%s (%s), at %+v: composing shows %q, the commit %q (before %q)", pg.name, reveal, at.Stop, composing, after, before)
				}
			}
		}
	}
}

// Composing over a code block's selected info string shows the preedit in
// its place, and the commit takes it.
func TestAPreeditReplacesASelectedInfoString(t *testing.T) {
	el := newElement(t)
	write(el, "```go")
	typeText(el, "x")
	u := el.Editor.layout.units[0]
	// The fence's stops: its backticks to -3, "go" to -1.
	var info vocab.Place
	for _, st := range u.surfaces[0].stops {
		if c := st.caret(); c.Offset == 0 && c.Stop == -2 {
			info = vocab.Place{Stop: c, Clicks: 2, Over: vocab.Forward}
		}
	}
	el.Editor.Do(vocab.Place{Stop: info.Stop, Clicks: 1}, time.Unix(900, 0))
	el.Editor.Do(info, time.Unix(901, 0))
	el.relayout()
	el.client.SetMarkedText(nil, "字", ui16(1))
	el.relayout()
	if got := el.Editor.layout.units[0].surfaces[0].text; got != "```字\nx\n```" {
		t.Fatalf("composing over the info string shows %q", got)
	}
	el.client.ReplaceText(nil, "字")
	el.relayout()
	if got := el.Editor.layout.units[0].surfaces[0].text; got != "```字\nx\n```" {
		t.Fatalf("the commit over the info string shows %q", got)
	}
}
