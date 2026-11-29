package jsplugin

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/profile"
)

func baseDoc(t *testing.T) *doc.Snapshot {
	t.Helper()
	snap, err := profile.EmptyPage(1, 5, doc.NewInterner())
	if err != nil {
		t.Fatal(err)
	}
	p1 := snap.Root().Slot(0).Child(0).ID()
	tx := snap.Begin(doc.Origin{Class: doc.OriginCommand})
	if err := tx.Apply(doc.EditText{At: doc.SlotRef{Node: p1, Slot: 0},
		Items: []doc.Item{doc.TextItem("Hello world", nil)}}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Apply(doc.Insert{Parent: snap.Root().ID(), Slot: 0, Index: 1,
		Nodes: []*doc.Node{profile.NewParagraph(doc.TextItem("Second", nil))}}); err != nil {
		t.Fatal(err)
	}
	out, err := tx.Commit()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// wire applies the JSON a handler returns through the bridge's op decoder.
func wire(t *testing.T, b *bridge, snap *doc.Snapshot, raw string) (*doc.Snapshot, error) {
	t.Helper()
	var ops []Op
	if err := json.Unmarshal([]byte(raw), &ops); err != nil {
		t.Fatal(err)
	}
	prims, err := b.opsOf(snap, ops)
	if err != nil {
		return nil, err
	}
	tx := snap.Begin(doc.Origin{Class: doc.OriginCommand})
	if err := tx.ApplyAll(prims...); err != nil {
		return nil, err
	}
	return tx.Commit()
}

func TestOpsRoundTripThroughTheWire(t *testing.T) {
	snap := baseDoc(t)
	b := newBridge(Plugin{ID: "test"})
	root := b.ids.handle(snap.Root().ID())
	p1 := b.ids.handle(snap.Root().Slot(0).Child(0).ID())
	p2 := b.ids.handle(snap.Root().Slot(0).Child(1).ID())

	cases := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "editText",
			raw: fmt.Sprintf(`[{"op":"editText","at":{"node":%d,"slot":0},"from":0,"to":5,
				"items":[{"text":"Howdy"}]}]`, p1),
			want: "page(paragraph(Howdy world) paragraph(Second))",
		},
		{
			name: "markText",
			raw: fmt.Sprintf(`[{"op":"markText","at":{"node":%d,"slot":0},"from":0,"to":5,
				"add":[{"kind":"strong"}]}]`, p1),
			want: "page(paragraph(<Hello> world) paragraph(Second))",
		},
		{
			name: "transfer",
			raw: fmt.Sprintf(`[{"op":"transfer","fromSlot":{"node":%d,"slot":0},"toSlot":{"node":%d,"slot":0},
				"start":6,"end":11,"offset":0}]`, p1, p2),
			want: "page(paragraph(Hello ) paragraph(worldSecond))",
		},
		{
			name: "setNode",
			raw:  fmt.Sprintf(`[{"op":"setNode","id":%d,"kind":"heading","attrs":{"level":2}}]`, p1),
			want: "page(heading(Hello world) paragraph(Second))",
		},
		{
			name: "insert",
			raw: fmt.Sprintf(`[{"op":"insert","parent":%d,"slot":0,"index":1,
				"nodes":[{"kind":"heading","attrs":{"level":3},"slots":["Title"]}]}]`, root),
			want: "page(paragraph(Hello world) heading(Title) paragraph(Second))",
		},
		{
			name: "remove",
			raw:  fmt.Sprintf(`[{"op":"remove","ids":[%d]}]`, p2),
			want: "page(paragraph(Hello world))",
		},
		{
			name: "move",
			raw:  fmt.Sprintf(`[{"op":"move","id":%d,"parent":%d,"slot":0,"index":0}]`, p2, root),
			want: "page(paragraph(Second) paragraph(Hello world))",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, err := wire(t, b, snap, c.raw)
			if err != nil {
				t.Fatal(err)
			}
			if got := outline(out.Root()); got != c.want {
				t.Fatalf("got  %s\nwant %s", got, c.want)
			}
			if c.name == "setNode" {
				id, _ := b.ids.id(p1)
				n, _ := out.Node(id)
				if l := profile.HeadingLevel(n); l != 2 {
					t.Fatalf("level %d, want 2", l)
				}
			}
			if c.name == "insert" {
				n := out.Root().Slot(0).Child(1)
				if n.Kind() != profile.Heading || profile.HeadingLevel(n) != 3 {
					t.Fatalf("inserted %s level %d, want heading 3", profile.Schema().KindName(n.Kind()), profile.HeadingLevel(n))
				}
				text := n.Slot(0).Content().Flat()
				if text != "Title" {
					t.Fatalf("inserted text %q", text)
				}
			}
		})
	}
}

// A text item carries the marks it names, the way pasted or typed text
// does.
func TestEditTextCarriesMarks(t *testing.T) {
	snap := baseDoc(t)
	b := newBridge(Plugin{ID: "test"})
	p1 := b.ids.handle(snap.Root().Slot(0).Child(0).ID())
	out, err := wire(t, b, snap, fmt.Sprintf(`[{"op":"editText","at":{"node":%d,"slot":0},"from":0,"to":5,
		"items":[{"text":"Howdy","marks":[{"kind":"strong"}]}]}]`, p1))
	if err != nil {
		t.Fatal(err)
	}
	id, _ := b.ids.id(p1)
	n, _ := out.Node(id)
	it, _, ok := n.Slot(0).Content().ItemAt(0)
	if !ok || it.Marks == nil || !it.Marks.Has(profile.Strong) {
		t.Fatalf("item %+v does not carry strong", it)
	}
}

func TestUnknownOpAndMarkAreErrors(t *testing.T) {
	snap := baseDoc(t)
	b := newBridge(Plugin{ID: "test"})
	p1 := b.ids.handle(snap.Root().Slot(0).Child(0).ID())
	if _, err := wire(t, b, snap, `[{"op":"explode"}]`); err == nil || !strings.Contains(err.Error(), "unknown op") {
		t.Fatalf("unknown op: %v", err)
	}
	if _, err := wire(t, b, snap, fmt.Sprintf(`[{"op":"markText","at":{"node":%d,"slot":0},"from":0,"to":1,
		"add":[{"kind":"glow"}]}]`, p1)); err == nil || !strings.Contains(err.Error(), "unknown mark") {
		t.Fatalf("unknown mark: %v", err)
	}
	if _, err := wire(t, b, snap, fmt.Sprintf(`[{"op":"editText","at":{"node":%d,"slot":0},"from":0,"to":1,
		"items":[{"nodeId":999999}]}]`, p1)); err == nil || !strings.Contains(err.Error(), "no node") {
		t.Fatalf("unknown node: %v", err)
	}
}
