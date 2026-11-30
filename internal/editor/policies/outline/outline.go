// Package outline is the outline policy: it summarises a page's headings in
// document order so callers can present an in-page table of contents without
// walking the whole document tree on every frame.
package outline

import (
	"strings"

	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/internal/editor/profile"
)

// Heading is one titled heading in a page's outline, in document order.
type Heading struct {
	Node  doc.ID
	Level int
	Title string
}

// Summary is the page summary the compiled policy exposes. It is assigned
// when the policy is built.
var Summary *policy.SummaryKind[[]Heading]

// Policy is the outline policy.
var Policy = policy.Define("outline", func(p *policy.P) {
	Summary = policy.Summarize(p, "page", policy.Summary[[]Heading]{
		Leaf:    leaf,
		Combine: combine,
	})
}, policy.Label("policies.outline"), policy.Description("policies.outline.description"))

// combine joins two heading slices without mutating either cached slice.
func combine(a, b []Heading) []Heading {
	if len(a) == 0 {
		return b
	}
	if len(b) == 0 {
		return a
	}
	out := make([]Heading, len(a)+len(b))
	copy(out, a)
	copy(out[len(a):], b)
	return out
}

func headingOf(n *doc.Node) (Heading, bool) {
	if n == nil || n.Kind() != profile.Heading {
		return Heading{}, false
	}
	title := strings.Join(strings.Fields(n.Text()), " ")
	if title == "" {
		return Heading{}, false
	}
	return Heading{Node: n.ID(), Level: profile.HeadingLevel(n), Title: title}, true
}

func leaf(n *doc.Node) []Heading {
	if h, ok := headingOf(n); ok {
		return []Heading{h}
	}
	return nil
}

// HeadingsOf collects a node tree's headings directly, for callers that have
// no compiled program yet.
func HeadingsOf(n *doc.Node) []Heading {
	var out []Heading
	var walk func(*doc.Node)
	walk = func(n *doc.Node) {
		if n == nil {
			return
		}
		if h, ok := headingOf(n); ok {
			out = append(out, h)
		}
		for _, slot := range n.Slots() {
			if slot.IsInline() {
				continue
			}
			for _, child := range slot.Children() {
				walk(child)
			}
		}
	}
	walk(n)
	return out
}

// Page returns a page's headings in document order, using the policy's
// memoised summary once the outline policy is part of the compiled program.
func Page(store *policy.Store, root *doc.Node) []Heading {
	if store != nil && Summary != nil {
		return policy.SummaryOf(store, Summary, root)
	}
	return HeadingsOf(root)
}
