// Package formulas is the formulas policy: "$" is a dollar sign, and Tab
// right after "$" and the word it starts makes them a formula, that word
// its source, with the caret where it was; Tab after "$$" alone in a
// paragraph makes the paragraph a math block. The key's guide names what
// it makes over the text it makes it of. A formula's spelling closes it:
// "$" at its source's end steps past it, as Tab does, as navigation steps
// past every Closer.
package formulas

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
)

// ID is the policy's id.
const ID = "formulas"

// Dialect values for newly created formulas and math blocks.
const (
	DialectTeX   = "tex"
	DialectTypst = "typst"
)

// Dialect selects the syntax for newly created inline formulas and math blocks.
var Dialect = policy.Enum("dialect", DialectTeX, []policy.Choice[string]{
	{Value: DialectTeX, Label: "settings.formulas.dialect.tex"},
	{Value: DialectTypst, Label: "settings.formulas.dialect.typst"},
}, policy.Label("settings.formulas.dialect"), policy.Description("settings.formulas.dialect.description"))

// draft is a draft fact's data: text Tab makes a formula of, "$" and the
// word it starts, or a math block of, "$$" alone in a paragraph.
type draft struct{ Math bool }

// Policy is the formulas policy.
var Policy = policy.Define(ID, func(p *policy.P) {
	dialect := profile.DialectTeX
	if policy.Get(p, Dialect) == DialectTypst {
		dialect = profile.DialectTypst
	}

	drafts := policy.Facts[draft](p, "draft")
	p.Analyze(policy.Lines, analyze(drafts), []policy.FactID{drafts.Kind()},
		policy.Where(func(u *policy.Unit) bool { return !u.Spec.Literal && u.Spec.Marks != nil }))
	policy.On(p, "make", policy.Intent[vocab.Leave](), drafts.AtEnd(), makeOf(dialect)).When(policy.Prose, policy.Takes(profile.Formula))

	p.Command("formulas.toggleDialect", "commands.toggleMathDialect", profile.ToggleMathDialect{}, policy.Offer(profile.FormulaOffers, 0, ""))
	mathNode := policy.Node(profile.Math)
	formulaNode := policy.Node(profile.Formula)
	held := policy.Or(mathNode.Selected(), mathNode.Own(), formulaNode.Selected(), formulaNode.Own())
	policy.On(p, "toggle-dialect", policy.Intent[profile.ToggleMathDialect](), held, toggleDialect).Any()
	policy.On(p, "set-dialect", policy.Intent[profile.SetMathDialect](), policy.Slot.Inside(), setDialect).Any()

	// The card's demonstration, played by the engine itself.
	p.Showcase(2600*time.Millisecond,
		policy.Types("Energy is $E"),
		policy.Waits(900*time.Millisecond),
		policy.Presses(vocab.Leave{}),
		policy.Types(" = mc^2"),
		policy.Waits(500*time.Millisecond),
		policy.Presses(vocab.Leave{}),
		policy.Types(", give or take $5."),
	)
}, policy.Label("policies.formulas"), policy.Description("policies.formulas.description"))

var spelling = string(profile.FormulaSpelling)

// analyze finds the line's drafts: each "$" with the word after it, up
// to a space or another "$", and a paragraph that is "$$" alone. Code and
// objects stand in no draft.
func analyze(drafts *policy.FactKind[draft]) func(u *policy.Unit, e *policy.Emit) {
	return func(u *policy.Unit, e *policy.Emit) {
		var b strings.Builder
		u.Content.Each(func(at int, it doc.Item) bool {
			lo, hi := max(at, u.From), min(at+it.Len(), u.To)
			if lo >= hi {
				return at < u.To
			}
			if it.Node != nil || profile.Schema().Literal(it.Marks) {
				b.WriteString(strings.Repeat("\x00", hi-lo))
			} else {
				b.WriteString(it.Text[lo-at : hi-at])
			}
			return true
		})
		text := b.String()
		if text == spelling+spelling && u.Owner.Kind() == profile.Paragraph && u.Content.Len() == len(text) {
			e.Fact(drafts.Span(u.From, u.To, draft{Math: true}))
			return
		}
		for i := 0; i < len(text); {
			if !strings.HasPrefix(text[i:], spelling) {
				_, n := utf8.DecodeRuneInString(text[i:])
				i += n
				continue
			}
			end := i + len(spelling)
			for end < len(text) {
				r, n := utf8.DecodeRuneInString(text[end:])
				if r == 0 || unicode.IsSpace(r) || strings.HasPrefix(text[end:], spelling) {
					break
				}
				end += n
			}
			e.Fact(drafts.Span(u.From+i, u.From+end, draft{}))
			i = end
		}
	}
}

// makeOf returns the handler making a draft a formula in dialect, or a
// math block, the caret where it was in what it makes.
func makeOf(dialect profile.MathDialect) func(*policy.Ctx, vocab.Leave, policy.At[draft]) policy.Result {
	return func(c *policy.Ctx, _ vocab.Leave, at policy.At[draft]) policy.Result {
		if at.Data.Math {
			return toMath(c, at, dialect)
		}
		ref := at.Slot
		n, ok := c.Doc().Node(ref.Node)
		if !ok {
			return policy.Pass
		}
		from, to := at.Fact.Outer.From.At, at.Fact.Outer.To.At
		source := n.Slot(ref.Slot).Content().FlatRange(from+len(spelling), to)
		var text []doc.Item
		if source != "" {
			text = append(text, doc.TextItem(source, nil))
		}
		formula := vocab.NewBlock(c.Doc().Schema(), profile.Formula, profile.MathDialectAttrs(dialect), text...)
		res := policy.Do(vocab.Ops(doc.EditText{At: ref, From: from, To: to, Items: []doc.Item{doc.NodeItem(formula)}}))
		res.Makes = &policy.Making{From: doc.CaretAt(doc.At(ref, from)), To: doc.CaretAt(doc.At(ref, to)), Label: "guides.formula"}
		res.Then = func(r doc.Reader) doc.Selection {
			n, _ := r.Node(ref.Node)
			if it, _, ok := n.Slot(ref.Slot).Content().ItemAt(from); ok && it.Node != nil {
				return doc.Collapsed(doc.CaretAt(doc.Pos{Node: it.Node.ID(), Offset: len(source)}))
			}
			return doc.Collapsed(doc.CaretAt(doc.At(ref, from)))
		}
		return res
	}
}

// toMath makes the paragraph "$$" alone stands in a math block in dialect,
// the caret in its source.
func toMath(c *policy.Ctx, at policy.At[draft], dialect profile.MathDialect) policy.Result {
	r := c.Doc()
	parent := at.Slot.Node
	gp, gslot, index, ok := vocab.Index(r, parent)
	if !ok {
		return policy.Pass
	}
	res := policy.Do(func(tx *doc.Tx) error {
		if err := tx.Apply(doc.Remove{IDs: []doc.ID{parent}}); err != nil {
			return err
		}
		return tx.Apply(doc.Insert{Parent: gp, Slot: gslot, Index: index, Nodes: []*doc.Node{vocab.NewBlock(tx.Schema(), profile.Math, profile.MathDialectAttrs(dialect))}})
	})
	res.Makes = &policy.Making{From: doc.CaretAt(doc.At(at.Slot, at.Fact.Outer.From.At)), To: doc.CaretAt(doc.At(at.Slot, at.Fact.Outer.To.At)), Label: "guides.math"}
	res.Then = func(r doc.Reader) doc.Selection {
		c, _ := vocab.BlockCaret(r, doc.Pos{Node: gp, Slot: gslot, Offset: index}, vocab.Backward)
		return doc.Collapsed(c)
	}
	return res
}

func toggleDialect(_ *policy.Ctx, _ profile.ToggleMathDialect, at policy.At[*doc.Node]) policy.Result {
	next := profile.DialectTypst
	if profile.MathDialectOf(at.Data) == profile.DialectTypst {
		next = profile.DialectTeX
	}
	return policy.Do(vocab.SetAttrs(at.Data.ID(), profile.MathDialectAttrs(next)))
}

func setDialect(c *policy.Ctx, in profile.SetMathDialect, _ policy.At[doc.SlotRef]) policy.Result {
	n, ok := c.Doc().Node(in.ID)
	if !ok || (n.Kind() != profile.Math && n.Kind() != profile.Formula) {
		return policy.Swallow
	}
	if profile.MathDialectOf(n) == in.Dialect {
		return policy.Swallow
	}
	return policy.Do(vocab.SetAttrs(in.ID, profile.MathDialectAttrs(in.Dialect)))
}
