package jsplugin

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
)

// --- journal records -----------------------------------------------------

func (b *bridge) recordJSON(rec doc.Record) Record {
	return Record{
		Kind:   recordKindName(rec.Kind),
		Class:  originClassName(rec.Origin.Class),
		Policy: rec.Policy,
		Slot:   b.refJSON(rec.Slot),
		From:   rec.From,
		To:     rec.To,
	}
}

func (b *bridge) recordsJSON(records []doc.Record) []Record {
	if len(records) == 0 {
		return nil
	}
	out := make([]Record, 0, len(records))
	for _, rec := range records {
		out = append(out, b.recordJSON(rec))
	}
	return out
}

// --- tree location -------------------------------------------------------

func (b *bridge) nodeInfo(r doc.Reader, id doc.ID) *NodeInfo {
	n, ok := r.Node(id)
	if !ok {
		return nil
	}
	info := &NodeInfo{ID: b.ids.handle(id), Kind: r.Schema().KindName(n.Kind())}
	if parent, slot, index, ok := vocab.Index(r, id); ok {
		info.Parent = b.ids.handle(parent)
		info.Slot, info.Index = slot, index
	}
	return info
}

// --- marks ---------------------------------------------------------------

func (b *bridge) markJSON(r doc.Reader, m doc.Mark) Mark {
	out := Mark{Kind: fmt.Sprintf("markKind(%d)", m.Kind)}
	if spec, ok := r.Schema().Mark(m.Kind); ok {
		out.Kind = spec.Name
		out.Attrs = attrsJSON(spec.Fields, m.Attrs)
	}
	return out
}

func (b *bridge) marksJSON(r doc.Reader, ms *doc.MarkSet) []Mark {
	if ms == nil {
		return nil
	}
	marks := ms.Marks()
	if len(marks) == 0 {
		return nil
	}
	out := make([]Mark, 0, len(marks))
	for _, m := range marks {
		out = append(out, b.markJSON(r, m))
	}
	return out
}

// attrsJSON is a node's or mark's attributes by field name, for the values
// doc.Value holds: scalars, and records addressed by field number, which
// is the only name a nested field has.
func attrsJSON(fields []doc.FieldSpec, a doc.Attrs) map[string]any {
	if a.Len() == 0 {
		return nil
	}
	out := map[string]any{}
	for _, f := range a.Fields() {
		name := fmt.Sprint(f.Num)
		for _, spec := range fields {
			if spec.Num == f.Num {
				name = spec.Name
				break
			}
		}
		out[name] = valueJSON(f.Value)
	}
	return out
}

func valueJSON(v doc.Value) any {
	switch v.Kind() {
	case doc.ValueInt:
		return v.Int()
	case doc.ValueBool:
		return v.Bool()
	case doc.ValueText:
		return v.Text()
	case doc.ValueList:
		records := make([]any, 0, v.Len())
		for _, rec := range v.Records() {
			records = append(records, attrsJSON(nil, rec))
		}
		return records
	case doc.ValueRaw:
		_, payload := v.RawWire()
		return payload
	}
	return nil
}

// --- writing state -------------------------------------------------------

func (b *bridge) compositionJSON(c *policy.Ctx) *CompositionInfo {
	comp := c.Composition()
	if comp == nil {
		return nil
	}
	return &CompositionInfo{At: b.caretJSON(doc.CaretAt(comp.At)), Text: comp.Text, Selected: comp.Selected}
}

func (b *bridge) pendingJSON(c *policy.Ctx) []Mark {
	p := c.Pending()
	if p == nil {
		return nil
	}
	return b.marksJSON(c.Doc(), p.Marks)
}

func (b *bridge) suggestionJSON(c *policy.Ctx) *SuggestionInfo {
	s := c.Suggestion()
	if s == nil {
		return nil
	}
	return &SuggestionInfo{At: b.caretJSON(doc.CaretAt(s.At)), Text: s.Text}
}

// --- annotations ---------------------------------------------------------

func (b *bridge) anchorJSON(a policy.Anchor) AnchorDecl {
	return AnchorDecl{From: b.caretJSON(a.From), To: b.caretJSON(a.To)}
}

func (b *bridge) anchorOf(a AnchorDecl) (policy.Anchor, error) {
	from, err := b.caretOf(a.From)
	if err != nil {
		return policy.Anchor{}, err
	}
	to, err := b.caretOf(a.To)
	if err != nil {
		return policy.Anchor{}, err
	}
	if from.Pos.Ref() != to.Pos.Ref() {
		return policy.Anchor{}, fmt.Errorf("an anchor's ends are in different slots")
	}
	return policy.Anchor{From: from, To: to}, nil
}

func (b *bridge) annotationJSON(a policy.Annotation) AnnotationInfo {
	return AnnotationInfo{ID: b.annoIDs.handle(doc.ID(a.ID)), Kind: b.annoName(a.Kind), Anchor: b.anchorJSON(a.Anchor), Data: a.Data}
}

// annotationsJSON is the plugin's own annotations in the view, in creation
// order.
func (b *bridge) annotationsJSON(c *policy.Ctx) []AnnotationInfo {
	var out []AnnotationInfo
	for _, a := range c.Annotations().All() {
		if a.Owner == b.policyID {
			out = append(out, b.annotationJSON(a))
		}
	}
	return out
}

func (b *bridge) annoName(k policy.AnnotationKind) string {
	for name, kind := range b.annos {
		if kind == k {
			return name
		}
	}
	return fmt.Sprintf("annotation(%d)", k.ID())
}

func (b *bridge) lifetimeOf(d LifetimeDecl) (policy.Lifetime, error) {
	kind, ok := lifetimeKindNamed(d.Kind)
	if !ok {
		return policy.Lifetime{}, fmt.Errorf("unknown lifetime %q", d.Kind)
	}
	switch kind {
	case policy.Deadline:
		if d.AtMS == 0 {
			return policy.Lifetime{}, fmt.Errorf("a deadline lifetime needs atMs")
		}
		return policy.Until(time.UnixMilli(d.AtMS)), nil
	case policy.CaretLeaves:
		if d.Span == nil {
			return policy.Lifetime{Kind: kind}, nil
		}
		span, err := b.anchorOf(*d.Span)
		if err != nil {
			return policy.Lifetime{}, err
		}
		return policy.Lifetime{Kind: kind, Span: &span}, nil
	default:
		return policy.Lifetime{Kind: kind}, nil
	}
}

func (b *bridge) annotatesOf(decls []AnnotateDecl) ([]policy.Annotate, error) {
	out := make([]policy.Annotate, 0, len(decls))
	for i, d := range decls {
		kind, ok := b.annos[d.Kind]
		if !ok {
			return nil, fmt.Errorf("annotate %d: unknown annotation kind %q", i, d.Kind)
		}
		anchor, err := b.anchorOf(d.Anchor)
		if err != nil {
			return nil, fmt.Errorf("annotate %d: %w", i, err)
		}
		lifetime, err := b.lifetimeOf(d.Lifetime)
		if err != nil {
			return nil, fmt.Errorf("annotate %d: %w", i, err)
		}
		out = append(out, policy.Annotate{Kind: kind, Anchor: anchor, Data: d.Data, Lifetime: lifetime})
	}
	return out, nil
}

func (b *bridge) dropKindsOf(names []string) ([]policy.AnnotationKind, error) {
	out := make([]policy.AnnotationKind, 0, len(names))
	for _, name := range names {
		kind, ok := b.annos[name]
		if !ok {
			return nil, fmt.Errorf("unknown annotation kind %q", name)
		}
		out = append(out, kind)
	}
	return out, nil
}

// --- effects -------------------------------------------------------------

func (b *bridge) effectsOf(decls []EffectDecl) ([]policy.Effect, error) {
	out := make([]policy.Effect, 0, len(decls))
	for i, d := range decls {
		kind, ok := effectKindNamed(d.Kind)
		if !ok {
			return nil, fmt.Errorf("effect %d: unknown kind %q", i, d.Kind)
		}
		data := d.Data
		if m, ok := data.(map[string]any); ok {
			m["plugin"] = b.plugin.ID
			data = m
		}
		out = append(out, policy.Effect{Kind: kind, Data: data})
	}
	return out, nil
}

// --- unit ----------------------------------------------------------------

// unitJSON reads one inline slot range as a handler sees it. Line is the
// whole slot's, -1, since a handler is called once per intent, not per
// line. Mode is the plugin's view mode.
func (b *bridge) unitJSON(c *policy.Ctx, ref doc.SlotRef, from, to int) *Unit {
	u := b.slotUnit(c.Doc(), ref, from, to)
	if u == nil {
		return nil
	}
	u.Line = -1
	if p := c.Program().Profile(); p != nil {
		u.Context = p.Context(c.Doc(), ref)
	}
	u.Mode = wireMode(c.Mode(b.policyID))
	return u
}

// slotUnit reads a slot range's text, kind, enclosing kinds and spec, as
// an analyzer's unit does.
func (b *bridge) slotUnit(r doc.Reader, ref doc.SlotRef, from, to int) *Unit {
	n, ok := r.Node(ref.Node)
	if !ok || ref.Slot < 0 || ref.Slot >= n.NumSlots() || !n.Slot(ref.Slot).IsInline() {
		return nil
	}
	spec, _ := vocab.SlotSpec(r, ref)
	content := n.Slot(ref.Slot).Content()
	u := &Unit{
		Ref:       b.refJSON(ref),
		From:      from,
		To:        to,
		Text:      content.FlatRange(from, to),
		Kind:      r.Schema().KindName(n.Kind()),
		Literal:   spec.Literal,
		HasMarks:  spec.Marks != nil,
		Line:      -1,
		Enclosing: b.enclosingJSON(r, ref.Node),
	}
	return u
}

func (b *bridge) enclosingJSON(r doc.Reader, id doc.ID) []string {
	var out []string
	ids := doc.Ancestors(r, id)
	for i := len(ids) - 1; i >= 0; i-- {
		if a, ok := r.Node(ids[i]); ok {
			out = append(out, r.Schema().KindName(a.Kind()))
		}
	}
	return out
}

func (b *bridge) analyzerUnit(u *policy.Unit) *Unit {
	kind := ""
	if u.Owner != nil {
		kind = profile.Schema().KindName(u.Owner.Kind())
	}
	out := &Unit{
		Ref:      b.refJSON(u.Slot),
		From:     u.From,
		To:       u.To,
		Text:     u.Text(),
		Kind:     kind,
		Literal:  u.Spec.Literal,
		HasMarks: u.Spec.Marks != nil,
		Line:     u.Line,
		Context:  u.Context,
	}
	for _, k := range u.Enclosing {
		out.Enclosing = append(out.Enclosing, profile.Schema().KindName(k))
	}
	out.Mode = wireMode(u.Mode)
	return out
}

// wireMode is a mode as handlers read it: the JSON the plugin set.
func wireMode(v any) any {
	mv, ok := v.(modeValue)
	if !ok {
		return nil
	}
	var out any
	if err := json.Unmarshal([]byte(mv.JSON), &out); err != nil {
		return nil
	}
	return out
}
