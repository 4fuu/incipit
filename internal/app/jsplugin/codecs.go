package jsplugin

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
)

// decodeJSON moves a value the sandbox returned, or one crossing to it,
// through its JSON form: Call hands numbers back as int64 or float64 and
// objects as maps, and protocol structs are their JSON.
func decodeJSON(raw any, into any) error {
	if raw == nil {
		return nil
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, into)
}

func intValue(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		if n == math.Trunc(n) && n >= math.MinInt32 && n <= math.MaxInt32 {
			return int(n), true
		}
	}
	return 0, false
}

func kindNamed(name string) (doc.Kind, bool) { return kindNamedIn(profile.Schema(), name) }

func kindNamedIn(s *doc.Schema, name string) (doc.Kind, bool) {
	for _, k := range s.Kinds() {
		if s.KindName(k) == name {
			return k, true
		}
	}
	return 0, false
}

func markNamed(name string) (doc.MarkKind, bool) { return markNamedIn(profile.Schema(), name) }

func markNamedIn(s *doc.Schema, name string) (doc.MarkKind, bool) {
	for _, k := range s.MarkKinds() {
		if spec, ok := s.Mark(k); ok && spec.Name == name {
			return k, true
		}
	}
	return 0, false
}

// groupNamed finds a group declared anywhere in the program. Groups are
// numbered in declaration order and cannot be removed, so probing stops
// at the first number whose name is its own fallback spelling.
func groupNamed(name string) (vocab.Group, bool) {
	for i := 1; i <= 1<<16; i++ {
		g := vocab.Group(i)
		s := g.String()
		if s == name {
			return g, true
		}
		if s == fmt.Sprintf("group(%d)", i) {
			return 0, false
		}
	}
	return 0, false
}

// intentKindNamed finds a kind by the name NewIntentKind registered.
func intentKindNamed(name string) (vocab.IntentKind, bool) {
	for i := 1; i <= 255; i++ {
		k := vocab.IntentKind(i)
		s := k.String()
		if s == "intent?" {
			break
		}
		if s == name {
			return k, true
		}
	}
	return 0, false
}

var roleIDs = map[string]vocab.RoleID{
	"Pair":      vocab.RolePair.ID,
	"Leveled":   vocab.RoleLeveled.ID,
	"Leavable":  vocab.RoleLeavable.ID,
	"Structure": vocab.RoleStructure.ID,
	"Continued": vocab.RoleContinued.ID,
	"Closer":    vocab.RoleCloser.ID,
	"Syntax":    vocab.RoleSyntax.ID,
	"Spanned":   vocab.RoleSpanned.ID,
}

func granularityOf(scope string) (policy.Granularity, bool) {
	switch scope {
	case "lines":
		return policy.Lines, true
	case "sentences":
		return policy.Sentences, true
	case "blocks", "slots", "whole":
		return policy.Slots, true
	}
	return 0, false
}

func phaseOf(name string) (doc.Phase, bool) {
	switch strings.ToLower(name) {
	case "structure":
		return policy.PhaseStructure, true
	case "characters":
		return policy.PhaseCharacters, true
	case "script":
		return policy.PhaseScript, true
	case "cleanup":
		return policy.PhaseCleanup, true
	}
	return 0, false
}

// recordKindsOf maps the op kinds a rewrite declares it produces to the
// journal records those ops leave.
func recordKindsOf(op string) ([]doc.RecordKind, bool) {
	switch op {
	case "editText":
		return []doc.RecordKind{doc.RecordTextInserted, doc.RecordTextDeleted}, true
	case "markText":
		return []doc.RecordKind{doc.RecordMarks}, true
	case "transfer":
		return []doc.RecordKind{doc.RecordTransferred}, true
	case "setNode":
		return []doc.RecordKind{doc.RecordNodeChanged}, true
	case "insert":
		return []doc.RecordKind{doc.RecordNodesInserted}, true
	case "remove":
		return []doc.RecordKind{doc.RecordNodesRemoved}, true
	case "move":
		return []doc.RecordKind{doc.RecordNodeMoved}, true
	}
	return nil, false
}

// idspace gives document ids, which are 64-bit, values JavaScript numbers
// can hold exactly. The protocol's uint64 fields carry the handles; a
// handle never changes for a plugin, so a mode may keep one.
type idspace struct {
	mu      sync.Mutex
	handles map[doc.ID]uint64
	ids     map[uint64]doc.ID
	next    uint64
}

// idspaces are per plugin, not per compile: a mode may keep a handle
// across a program rebuild, and the handle must still name the node.
var idspaces = struct {
	sync.Mutex
	of map[string]*idspace
}{of: map[string]*idspace{}}

func idspaceFor(plugin string) *idspace {
	idspaces.Lock()
	defer idspaces.Unlock()
	s, ok := idspaces.of[plugin]
	if !ok {
		s = &idspace{handles: map[doc.ID]uint64{}, ids: map[uint64]doc.ID{}}
		idspaces.of[plugin] = s
	}
	return s
}

func (s *idspace) handle(id doc.ID) uint64 {
	if id == 0 {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if h, ok := s.handles[id]; ok {
		return h
	}
	s.next++
	s.handles[id] = s.next
	s.ids[s.next] = id
	return s.next
}

func (s *idspace) id(h uint64) (doc.ID, bool) {
	if h == 0 {
		return 0, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.ids[h]
	return id, ok
}

func (b *bridge) refJSON(ref doc.SlotRef) SlotRef {
	return SlotRef{Node: b.ids.handle(ref.Node), Slot: ref.Slot}
}

func (b *bridge) refOf(ref SlotRef) (doc.SlotRef, error) {
	id, ok := b.ids.id(ref.Node)
	if !ok {
		return doc.SlotRef{}, fmt.Errorf("no node %d", ref.Node)
	}
	return doc.SlotRef{Node: id, Slot: ref.Slot}, nil
}

func (b *bridge) caretJSON(c doc.Caret) Caret {
	return Caret{Node: b.ids.handle(c.Pos.Node), Slot: c.Pos.Slot, Offset: c.Pos.Offset, Stop: c.Stop}
}

func (b *bridge) caretOf(c Caret) (doc.Caret, error) {
	id, ok := b.ids.id(c.Node)
	if !ok {
		return doc.Caret{}, fmt.Errorf("no node %d", c.Node)
	}
	return doc.Caret{Pos: doc.Pos{Node: id, Slot: c.Slot, Offset: c.Offset}, Stop: c.Stop}, nil
}

func (b *bridge) selectionJSON(c *policy.Ctx) Selection {
	sel := c.Selection()
	switch sel.Kind {
	case doc.SelectNode:
		return Selection{Kind: "node", Node: b.ids.handle(sel.Node)}
	case doc.SelectCells:
		cells := sel.Cells
		return Selection{
			Kind:   "cells",
			Anchor: b.caretJSON(c.Anchor()),
			Head:   b.caretJSON(c.Head()),
			Cells: &CellRange{
				Table:        b.ids.handle(cells.Table),
				AnchorRow:    cells.Anchor.Row,
				AnchorColumn: cells.Anchor.Column,
				HeadRow:      cells.Head.Row,
				HeadColumn:   cells.Head.Column,
				WholeRows:    cells.WholeRows,
				WholeColumns: cells.WholeColumns,
			},
		}
	}
	return Selection{Kind: "text", Anchor: b.caretJSON(c.Anchor()), Head: b.caretJSON(c.Head())}
}

func (b *bridge) selectionOf(s Selection) (doc.Selection, error) {
	switch s.Kind {
	case "text":
		anchor, err := b.caretOf(s.Anchor)
		if err != nil {
			return doc.Selection{}, err
		}
		head, err := b.caretOf(s.Head)
		if err != nil {
			return doc.Selection{}, err
		}
		return doc.TextRange(anchor, head), nil
	case "node":
		id, ok := b.ids.id(s.Node)
		if !ok {
			return doc.Selection{}, fmt.Errorf("no node %d", s.Node)
		}
		return doc.NodeSelection(id), nil
	case "cells":
		if s.Cells == nil {
			return doc.Selection{}, fmt.Errorf("a cell selection needs cells")
		}
		id, ok := b.ids.id(s.Cells.Table)
		if !ok {
			return doc.Selection{}, fmt.Errorf("no node %d", s.Cells.Table)
		}
		return doc.CellSelection(doc.CellRange{
			Table:        id,
			Anchor:       doc.CellCoord{Row: s.Cells.AnchorRow, Column: s.Cells.AnchorColumn},
			Head:         doc.CellCoord{Row: s.Cells.HeadRow, Column: s.Cells.HeadColumn},
			WholeRows:    s.Cells.WholeRows,
			WholeColumns: s.Cells.WholeColumns,
		}), nil
	}
	return doc.Selection{}, fmt.Errorf("unknown selection kind %q", s.Kind)
}

func factJSON(name string, f policy.Fact) FactSpan {
	from, to := f.Inner.From.At, f.Inner.To.At
	data := f.Data
	if data == nil {
		data = map[string]any{}
	}
	return FactSpan{
		Kind:      name,
		From:      f.Outer.From.At,
		To:        f.Outer.To.At,
		InnerFrom: &from,
		InnerTo:   &to,
		Data:      data,
	}
}

func sortFacts(facts []FactSpan) {
	sort.SliceStable(facts, func(i, j int) bool {
		if facts[i].From != facts[j].From {
			return facts[i].From < facts[j].From
		}
		if facts[i].To != facts[j].To {
			return facts[i].To < facts[j].To
		}
		return facts[i].Kind < facts[j].Kind
	})
}

// --- ops -----------------------------------------------------------------

// opsOf converts wire ops to the document's primitives, in order. An
// unknown kind or a reference the document does not hold is an error the
// caller reports; nothing is applied.
func (b *bridge) opsOf(r doc.Reader, ops []Op) ([]doc.Op, error) {
	out := make([]doc.Op, 0, len(ops))
	for i, op := range ops {
		o, err := b.opOf(r, op)
		if err != nil {
			return nil, fmt.Errorf("edit %d (%s): %w", i, op.Op, err)
		}
		out = append(out, o)
	}
	return out, nil
}

func (b *bridge) opOf(r doc.Reader, op Op) (doc.Op, error) {
	switch op.Op {
	case "editText":
		if op.At == nil {
			return nil, fmt.Errorf("no slot")
		}
		ref, err := b.refOf(*op.At)
		if err != nil {
			return nil, err
		}
		items, err := b.itemsOf(r, op.Items)
		if err != nil {
			return nil, err
		}
		return doc.EditText{At: ref, From: op.From, To: op.To, Items: items}, nil
	case "markText":
		if op.At == nil {
			return nil, fmt.Errorf("no slot")
		}
		add, err := markListOf(r, op.Add)
		if err != nil {
			return nil, err
		}
		remove := make([]doc.MarkKind, 0, len(op.RemoveMarks))
		for _, name := range op.RemoveMarks {
			k, ok := markNamedIn(r.Schema(), name)
			if !ok {
				return nil, fmt.Errorf("unknown mark %q", name)
			}
			remove = append(remove, k)
		}
		ref, err := b.refOf(*op.At)
		if err != nil {
			return nil, err
		}
		return doc.MarkText{At: ref, From: op.From, To: op.To, Add: add, Remove: remove}, nil
	case "transfer":
		if op.FromSlot == nil || op.ToSlot == nil {
			return nil, fmt.Errorf("no from or to slot")
		}
		from, err := b.refOf(*op.FromSlot)
		if err != nil {
			return nil, err
		}
		to, err := b.refOf(*op.ToSlot)
		if err != nil {
			return nil, err
		}
		return doc.Transfer{From: from, Start: op.Start, End: op.End, To: to, At: op.Offset, Whole: op.Whole}, nil
	case "setNode":
		id, ok := b.ids.id(op.ID)
		if !ok {
			return nil, fmt.Errorf("no node %d", op.ID)
		}
		k, ok := kindNamedIn(r.Schema(), op.Kind)
		if !ok {
			return nil, fmt.Errorf("unknown kind %q", op.Kind)
		}
		attrs, err := attrsOf(r.Schema(), k, op.Attrs)
		if err != nil {
			return nil, err
		}
		return doc.SetNode{ID: id, Kind: k, Attrs: attrs}, nil
	case "insert":
		parent, ok := b.ids.id(op.Parent)
		if !ok {
			return nil, fmt.Errorf("no node %d", op.Parent)
		}
		nodes, err := nodesOf(r, op.Nodes)
		if err != nil {
			return nil, err
		}
		return doc.Insert{Parent: parent, Slot: op.Slot, Index: op.Index, Nodes: nodes}, nil
	case "remove":
		ids := make([]doc.ID, 0, len(op.IDs))
		for _, h := range op.IDs {
			id, ok := b.ids.id(h)
			if !ok {
				return nil, fmt.Errorf("no node %d", h)
			}
			ids = append(ids, id)
		}
		return doc.Remove{IDs: ids}, nil
	case "move":
		id, ok := b.ids.id(op.ID)
		if !ok {
			return nil, fmt.Errorf("no node %d", op.ID)
		}
		parent, ok := b.ids.id(op.Parent)
		if !ok {
			return nil, fmt.Errorf("no node %d", op.Parent)
		}
		return doc.Move{ID: id, Parent: parent, Slot: op.Slot, Index: op.Index}, nil
	}
	return nil, fmt.Errorf("unknown op %q", op.Op)
}

func (b *bridge) itemsOf(r doc.Reader, items []Item) ([]doc.Item, error) {
	out := make([]doc.Item, 0, len(items))
	for i, it := range items {
		switch {
		case it.NodeID != 0:
			id, ok := b.ids.id(it.NodeID)
			if !ok {
				return nil, fmt.Errorf("item %d: no node %d", i, it.NodeID)
			}
			n, ok := r.Node(id)
			if !ok {
				return nil, fmt.Errorf("item %d: no node %d", i, it.NodeID)
			}
			out = append(out, doc.NodeItem(n))
		case it.Node != nil:
			n, err := nodeOf(r, *it.Node)
			if err != nil {
				return nil, fmt.Errorf("item %d: %w", i, err)
			}
			out = append(out, doc.NodeItem(n))
		default:
			marks, err := marksOf(r, it.Marks)
			if err != nil {
				return nil, fmt.Errorf("item %d: %w", i, err)
			}
			out = append(out, doc.TextItem(it.Text, marks))
		}
	}
	return out, nil
}

func marksOf(r doc.Reader, marks []Mark) (*doc.MarkSet, error) {
	if len(marks) == 0 {
		return nil, nil
	}
	out, err := markListOf(r, marks)
	if err != nil {
		return nil, err
	}
	return r.Marks().Intern(out), nil
}

func markListOf(r doc.Reader, marks []Mark) ([]doc.Mark, error) {
	out := make([]doc.Mark, 0, len(marks))
	for _, m := range marks {
		k, ok := markNamedIn(r.Schema(), m.Kind)
		if !ok {
			return nil, fmt.Errorf("unknown mark %q", m.Kind)
		}
		spec, _ := r.Schema().Mark(k)
		attrs, err := attrsOfFields(spec.Fields, m.Attrs)
		if err != nil {
			return nil, fmt.Errorf("mark %s: %w", m.Kind, err)
		}
		out = append(out, doc.Mark{Kind: k, Attrs: attrs})
	}
	return out, nil
}

func nodesOf(r doc.Reader, specs []NodeSpec) ([]*doc.Node, error) {
	out := make([]*doc.Node, 0, len(specs))
	for i, spec := range specs {
		n, err := nodeOf(r, spec)
		if err != nil {
			return nil, fmt.Errorf("node %d: %w", i, err)
		}
		out = append(out, n)
	}
	return out, nil
}

// nodeOf builds a new subtree from its wire form. A block slot cannot hold
// text, and attributes are the kind's scalar fields by name.
func nodeOf(r doc.Reader, spec NodeSpec) (*doc.Node, error) {
	k, ok := kindNamedIn(r.Schema(), spec.Kind)
	if !ok {
		return nil, fmt.Errorf("unknown kind %q", spec.Kind)
	}
	ks, _ := r.Schema().Kind(k)
	attrs, err := attrsOf(r.Schema(), k, spec.Attrs)
	if err != nil {
		return nil, err
	}
	if len(spec.Slots) > len(ks.Slots) {
		return nil, fmt.Errorf("%s has %d slots, not %d", spec.Kind, len(ks.Slots), len(spec.Slots))
	}
	slots := make([]doc.Slot, len(ks.Slots))
	for i, ss := range ks.Slots {
		if ss.Blocks {
			if i < len(spec.Slots) && spec.Slots[i] != "" {
				return nil, fmt.Errorf("slot %d of a %s holds blocks, not text", i, spec.Kind)
			}
			slots[i] = doc.BlockSlot()
			continue
		}
		text := ""
		if i < len(spec.Slots) {
			text = spec.Slots[i]
		}
		slots[i] = doc.InlineSlot(doc.TextItem(text, nil))
	}
	return doc.NewNode(k, attrs, slots...), nil
}

func attrsOf(s *doc.Schema, k doc.Kind, values map[string]any) (doc.Attrs, error) {
	spec, ok := s.Kind(k)
	if !ok {
		return doc.Attrs{}, fmt.Errorf("unknown kind %d", k)
	}
	return attrsOfFields(spec.Fields, values)
}

func attrsOfFields(fields []doc.FieldSpec, values map[string]any) (doc.Attrs, error) {
	if len(values) == 0 {
		return doc.Attrs{}, nil
	}
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	var out doc.Attrs
	for _, name := range names {
		var num uint16
		found := false
		for _, f := range fields {
			if f.Name == name {
				num, found = f.Num, true
				break
			}
		}
		if !found {
			return doc.Attrs{}, fmt.Errorf("unknown field %q", name)
		}
		spec := fieldSpec(fields, num)
		v, err := valueOf(spec, values[name])
		if err != nil {
			return doc.Attrs{}, fmt.Errorf("field %s: %w", name, err)
		}
		out = out.With(num, v)
	}
	return out, nil
}

func fieldSpec(fields []doc.FieldSpec, num uint16) *doc.FieldSpec {
	for i := range fields {
		if fields[i].Num == num {
			return &fields[i]
		}
	}
	return nil
}

// valueOf maps one wire attribute value to doc.Value: a scalar, or a list
// of records for a field that declares nested fields. A record's keys are
// its nested fields' numbers, the only name the schema gives them.
func valueOf(f *doc.FieldSpec, v any) (doc.Value, error) {
	if list, ok := v.([]any); ok {
		if f.NestedFields == nil {
			return doc.Value{}, fmt.Errorf("%s is not a list of records", f.Name)
		}
		records := make([]doc.Attrs, 0, len(list))
		for i, el := range list {
			record, ok := el.(map[string]any)
			if !ok {
				return doc.Value{}, fmt.Errorf("element %d is not a record", i)
			}
			attrs, err := nestedAttrs(f, record)
			if err != nil {
				return doc.Value{}, fmt.Errorf("element %d: %w", i, err)
			}
			records = append(records, attrs)
		}
		return doc.List(records...), nil
	}
	return scalarValue(v)
}

func nestedAttrs(f *doc.FieldSpec, record map[string]any) (doc.Attrs, error) {
	var out doc.Attrs
	for name, v := range record {
		num, err := strconv.ParseUint(name, 10, 16)
		if err != nil || !f.NestedFields(uint16(num)) {
			return doc.Attrs{}, fmt.Errorf("unknown nested field %q", name)
		}
		value, err := scalarValue(v)
		if err != nil {
			return doc.Attrs{}, err
		}
		out = out.With(uint16(num), value)
	}
	return out, nil
}

func scalarValue(v any) (doc.Value, error) {
	switch x := v.(type) {
	case bool:
		return doc.Bool(x), nil
	case string:
		return doc.Text(x), nil
	case int:
		return doc.Int(int64(x)), nil
	case int64:
		return doc.Int(x), nil
	case float64:
		if x == math.Trunc(x) && x >= math.MinInt64 && x <= math.MaxInt64 {
			return doc.Int(int64(x)), nil
		}
	}
	return doc.Value{}, fmt.Errorf("attribute values are text, numbers, bools or lists of records, not %T", v)
}
