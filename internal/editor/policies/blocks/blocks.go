// Package blocks is the blocks policy: the text blocks a selection
// touches take another kind, or a quote around them; outdented, they leave
// the container holding them. In source text, as a code block's, nesting
// is the lines' indentation.
package blocks

import (
	"slices"
	"strings"

	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
	"time"
)

// ID is the policy's id.
const ID = "blocks"

// Policy is the blocks policy.
var Policy = policy.Define(ID, func(p *policy.P) {
	in := policy.Slot.Inside()
	policy.On(p, "retype", policy.Intent[profile.Retype](), in, retype).Caret().Range()
	policy.On(p, "wrap-quote", policy.Intent[profile.WrapQuote](), in, wrapQuote).Caret().Range()
	policy.On(p, "nest", policy.Intent[profile.Nest](), in, nest).Caret().Range()
	policy.On(p, "jump-heading", policy.Intent[profile.JumpHeading](), in, jumpHeading).Any()
	p.Command("blocks.previousHeading", "commands.previousHeading", profile.JumpHeading{Dir: vocab.Backward}, policy.Key("alt+primary+up"))
	p.Command("blocks.nextHeading", "commands.nextHeading", profile.JumpHeading{Dir: vocab.Forward}, policy.Key("alt+primary+down"))
	policy.On(p, "move-block", policy.Intent[profile.MoveBlock](), in, moveBlock).Caret()
	p.Command("blocks.moveUp", "commands.moveUp", profile.MoveBlock{Dir: vocab.Backward}, policy.Key("alt+primary+shift+up"),
		policy.Offer(profile.MoveOffers, 0, "", policy.Spans(policy.SpanCaret)))
	p.Command("blocks.moveDown", "commands.moveDown", profile.MoveBlock{Dir: vocab.Forward}, policy.Key("alt+primary+shift+down"),
		policy.Offer(profile.MoveOffers, 1, "", policy.Spans(policy.SpanCaret)))

	// The kinds are offered for whole blocks, or at a caret for its block:
	// never for a part of a block's text.
	kinds := policy.Spans(policy.SpanCaret | policy.SpanBlocks)
	// Each kind has its key, as word processors give them: ⌥⌘0 for body
	// text, ⌥⌘1 to ⌥⌘3 for the headings.
	p.Command("blocks.paragraph", "commands.paragraph", profile.Retype{To: profile.Paragraph},
		policy.Offer(profile.KindOffers, 0, "p", kinds), policy.Key("alt+primary+0"))
	for level := 1; level <= 3; level++ {
		digit := string(rune('0' + level))
		p.Command(vocab.CommandID("blocks.heading"+digit), "commands.heading"+digit, profile.Retype{To: profile.Heading, Attrs: headingAttrs(level)},
			policy.Offer(profile.KindOffers, level, digit, kinds), policy.Key("alt+primary+"+digit))
	}
	p.Command("blocks.quote", "commands.quote", profile.WrapQuote{}, policy.Offer(profile.KindOffers, 4, "q", kinds))
	p.Command("blocks.codeBlock", "commands.codeBlock", profile.Retype{To: profile.Code}, policy.Offer(profile.KindOffers, 7, "c", kinds))
	policy.State(p, policy.Intent[profile.Retype](), retyped)
	policy.State(p, policy.Intent[profile.WrapQuote](), quoted)

	// The card's demonstration, played by the engine itself.
	p.Showcase(2400*time.Millisecond,
		policy.Types("Tides"),
		policy.Waits(500*time.Millisecond),
		policy.Presses(profile.Retype{To: profile.Heading, Attrs: headingAttrs(1)}),
		policy.Waits(600*time.Millisecond),
		policy.Presses(profile.Retype{To: profile.Heading, Attrs: headingAttrs(2)}),
		policy.Waits(600*time.Millisecond),
		policy.Presses(profile.WrapQuote{}),
	)
}, policy.Label("policies.blocks"), policy.Description("policies.blocks.description"))

func headingAttrs(level int) doc.Attrs {
	return doc.MakeAttrs(doc.Field{Num: profile.FieldLevel, Value: doc.Int(int64(level))})
}

// retyped is whether every text block the selection touches is of the
// kind, with its attributes: where retyping makes them plain again.
func retyped(c *policy.Ctx, in profile.Retype) bool {
	r := c.Doc()
	attrs := r.Schema().Canonical(in.To, in.Attrs)
	blocks := c.Span().Blocks
	for _, b := range blocks {
		if b.Kind() != in.To || !b.Attrs().Equal(attrs) {
			return false
		}
	}
	return len(blocks) > 0
}

// quoted is whether every text block the selection touches is in a
// quote.
func quoted(c *policy.Ctx, _ profile.WrapQuote) bool {
	blocks := c.Span().Blocks
	for _, b := range blocks {
		if _, ok := policy.Within(c.Doc(), b, profile.Quote); !ok {
			return false
		}
	}
	return len(blocks) > 0
}

// retype gives the text blocks the selection touches a kind where their
// slot takes it; blocks that already have it, with its attributes, become
// plain again.
func retype(c *policy.Ctx, in profile.Retype, _ policy.At[doc.SlotRef]) policy.Result {
	r := c.Doc()
	attrs := r.Schema().Canonical(in.To, in.Attrs)
	var edits []vocab.Edit
	for _, b := range c.Span().Blocks {
		if !r.Schema().IsTextBlock(b.Kind()) || !vocab.Accepts(r, b.ID(), in.To) {
			continue
		}
		kind, as := in.To, attrs
		if b.Kind() == kind && b.Attrs().Equal(as) {
			kind, as = r.Schema().Plain(), doc.Attrs{}
		}
		edits = append(edits, vocab.Retype(b.ID(), kind, as))
	}
	if len(edits) == 0 {
		return policy.Swallow
	}
	return policy.Do(edits...)
}

// wrapQuote wraps the blocks the selection touches in a quote, lifted to
// what the container holds; where every one is in a quote already, as
// retype makes a kind plain again, it lifts them out of their nearest
// quote instead: one level, the rest of the quote standing around them.
func wrapQuote(c *policy.Ctx, in profile.WrapQuote, _ policy.At[doc.SlotRef]) policy.Result {
	if quoted(c, in) {
		return unquote(c)
	}
	blocks := c.Span().Blocks
	ids := make([]doc.ID, len(blocks))
	for i, b := range blocks {
		ids[i] = b.ID()
	}
	run, ok := vocab.WrapRun(c.Doc(), ids, profile.Quote)
	if len(ids) == 0 || !ok {
		return policy.Swallow
	}
	return policy.Do(vocab.Wrap(run, profile.Quote, doc.Attrs{}))
}

// unquote lifts what of each quote the selection touches out of it: of
// the blocks it touches, each nearest quote's own block holding one, as a
// list holding an item, in reading order.
func unquote(c *policy.Ctx) policy.Result {
	r := c.Doc()
	var ids []doc.ID
	for _, b := range c.Span().Blocks {
		for id := b.ID(); ; {
			parent, _, ok := r.Parent(id)
			if !ok {
				break
			}
			if pn, _ := r.Node(parent); pn.Kind() == profile.Quote {
				if n, _ := r.Node(id); vocab.Accepts(r, parent, n.Kind()) && !slices.Contains(ids, id) {
					ids = append(ids, id)
				}
				break
			}
			id = parent
		}
	}
	if len(ids) == 0 {
		return policy.Swallow
	}
	return policy.Do(func(tx *doc.Tx) error {
		for _, id := range ids {
			if err := vocab.Lift(id)(tx); err != nil {
				return err
			}
		}
		return nil
	})
}

// nest steps the selection one level: in source text its lines'
// indentation, nearest; else, outdented, the blocks leave their container.
func nest(c *policy.Ctx, in profile.Nest, at policy.At[doc.SlotRef]) policy.Result {
	if res, ok := indent(c, in); ok {
		return res
	}
	return outdent(c, in, at)
}

// outdent lifts the text blocks the selection touches out of the
// container holding them, one level, as Backspace lifts a container's
// first block and Enter an empty one: outdent is one container less. An
// entry leaves through its own level (lists), and a block the slot around
// its container does not take stays.
func outdent(c *policy.Ctx, in profile.Nest, _ policy.At[doc.SlotRef]) policy.Result {
	if in.Dir != vocab.Backward {
		return policy.Pass
	}
	r := c.Doc()
	var ids []doc.ID
	for _, b := range c.Span().Blocks {
		if !r.Schema().IsEntry(b.Kind()) && vocab.CanLift(r, b.ID()) {
			ids = append(ids, b.ID())
		}
	}
	if len(ids) == 0 {
		return policy.Pass
	}
	return policy.Do(func(tx *doc.Tx) error {
		for _, id := range ids {
			if err := vocab.Lift(id)(tx); err != nil {
				return err
			}
		}
		return nil
	})
}

// indent nests the lines a selection touches in source text one level, as
// Nest nests an item: one SourceIndent at each line's start, or one taken
// from it; not ok outside source text, or with no indentation to take,
// which is the container's to outdent.
func indent(c *policy.Ctx, in profile.Nest) (policy.Result, bool) {
	from, to := c.Range()
	if b, ok := wholeBlock(c.Doc(), from, to); ok {
		// A source block selected whole, its fences and all, nests every
		// line it holds.
		if ref, ok := vocab.FirstTextSlot(b); ok && ref.Node == b.ID() {
			if in, ok := c.Inline(ref); ok {
				from, to = doc.At(ref, 0), doc.At(ref, in.Len())
			}
		}
	}
	ref := from.Ref()
	spec, ok := vocab.SlotSpec(c.Doc(), ref)
	content, ok2 := c.Inline(ref)
	if !ok || !ok2 || to.Ref() != ref || !spec.Literal || !spec.Lines {
		return policy.Result{}, false
	}
	flat := content.Flat()
	start, end := vocab.LineAround(flat, from.Offset, to.Offset)
	type change struct{ at, n int }
	var changes []change
	for at := start; at <= end; {
		n := len(profile.SourceIndent)
		if in.Dir == vocab.Backward {
			n = 0
			for n < len(profile.SourceIndent) && at+n < len(flat) && flat[at+n] == ' ' {
				n++
			}
			if n == 0 && at < len(flat) && flat[at] == '\t' {
				n = 1
			}
		}
		if n > 0 {
			changes = append(changes, change{at, n})
		}
		next := strings.IndexByte(flat[at:end], '\n')
		if next < 0 {
			break
		}
		at += next + 1
	}
	if len(changes) == 0 {
		return policy.Result{}, false
	}
	var edits []vocab.Edit
	for i := len(changes) - 1; i >= 0; i-- {
		ch := changes[i]
		if in.Dir == vocab.Backward {
			edits = append(edits, vocab.Ops(doc.EditText{At: ref, From: ch.at, To: ch.at + ch.n}))
		} else {
			edits = append(edits, vocab.Ops(doc.EditText{At: ref, From: ch.at, To: ch.at, Items: []doc.Item{doc.TextItem(profile.SourceIndent, nil)}}))
		}
	}
	// Each end keeps its place in its line's text, the indentation moving
	// before it.
	moved := func(off int) int {
		out := off
		for _, ch := range changes {
			switch {
			case in.Dir != vocab.Backward && ch.at <= off:
				out += ch.n
			case in.Dir == vocab.Backward && ch.at < off:
				out -= min(ch.n, off-ch.at)
			}
		}
		return out
	}
	sel := c.Selection()
	sel.Anchor = doc.CaretAt(doc.At(ref, moved(sel.Anchor.Pos.Offset)))
	sel.Head = doc.CaretAt(doc.At(ref, moved(sel.Head.Pos.Offset)))
	res := policy.Do(edits...)
	res.Selection = &sel
	return res, true
}

// wholeBlock is the one block a range covers whole: from the gap before
// it to the gap after it or its text's end, as a selection from before
// its marker reaches.
func wholeBlock(r doc.Reader, from, to doc.Pos) (*doc.Node, bool) {
	n, ok := r.Node(from.Node)
	if !ok || from.Slot >= n.NumSlots() || n.Slot(from.Slot).IsInline() || from.Offset >= n.Slot(from.Slot).Len() {
		return nil, false
	}
	b := n.Slot(from.Slot).Child(from.Offset)
	if to.Ref() == from.Ref() && to.Offset == from.Offset+1 {
		return b, true
	}
	ref, ok := vocab.LastTextSlot(b)
	if !ok || ref.Node != b.ID() || to.Ref() != ref || to.Offset != b.Slot(ref.Slot).Len() {
		return nil, false
	}
	return b, true
}
