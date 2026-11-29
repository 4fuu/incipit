package jsplugin

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/caelyreth/incipit/internal/app/manifest"
	"github.com/caelyreth/incipit/internal/editor/doc"
	"github.com/caelyreth/incipit/internal/editor/engine"
	"github.com/caelyreth/incipit/internal/editor/policy"
	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
)

func programOf(t *testing.T, file string, values policy.Values) *policy.Program {
	t.Helper()
	return compilePlugin(t, readPlugin(t, file), values, false)
}

func openProgramOn(t *testing.T, prog *policy.Program, snap *doc.Snapshot) *testPage {
	t.Helper()
	e := engine.New(snap, prog, engine.Options{Trace: true})
	e.OpenView(1)
	return &testPage{t: t, e: e, now: time.Unix(10, 0)}
}

func (p *testPage) send(in vocab.Intent) *engine.Published {
	p.t.Helper()
	p.now = p.now.Add(time.Second)
	out, err := p.e.Do(1, vocab.Input{Intent: in, At: p.now})
	if err != nil {
		p.t.Fatal(err)
	}
	return out
}

func (p *testPage) view() policy.View {
	p.t.Helper()
	v, ok := p.e.View(1)
	if !ok {
		p.t.Fatal("no view")
	}
	return v
}

func annotationsNamed(v policy.View, kind string) []policy.Annotation {
	var out []policy.Annotation
	for _, a := range v.Annotations.All() {
		if a.Kind.String() == kind {
			out = append(out, a)
		}
	}
	return out
}

func effectOf(effects []policy.Effect, kind policy.EffectKind) (policy.Effect, bool) {
	for _, e := range effects {
		if e.Kind == kind {
			return e, true
		}
	}
	return policy.Effect{}, false
}

func rewriteIndex(t *testing.T, prog *policy.Program, phase doc.Phase, id string) int {
	t.Helper()
	for i, r := range prog.Rewrites(phase) {
		if r.ID() == id {
			return i
		}
	}
	t.Fatalf("no rewrite %s in %v", id, prog.Rewrites(phase))
	return -1
}

// --- rewrites ------------------------------------------------------------

func TestRewritesOrderAgainstBuiltIns(t *testing.T) {
	// Ordering names a policy, so a plugin's rewrites all run on one side
	// of a built-in's in a phase.
	plugin := func(order string) *policy.Program {
		return compilePlugin(t, `
		export function build(host) {
			host.rewrite({name: "r", phase: "characters", handler: "noop", trigger: {kinds: ["nodeChanged"]}, `+order+`});
		}
		export function noop() { return {pass: true}; }`, nil, false)
	}
	before := plugin(`before: ["typography"]`)
	if rewriteIndex(t, before, policy.PhaseCharacters, "js.test.r") >=
		rewriteIndex(t, before, policy.PhaseCharacters, "typography.characters") {
		t.Fatalf("rewrites %v", before.Rewrites(policy.PhaseCharacters))
	}
	after := plugin(`after: ["typography"]`)
	if rewriteIndex(t, after, policy.PhaseCharacters, "js.test.r") <=
		rewriteIndex(t, after, policy.PhaseCharacters, "typography.characters") {
		t.Fatalf("rewrites %v", after.Rewrites(policy.PhaseCharacters))
	}
	plain := plugin("")
	if rewriteIndex(t, plain, policy.PhaseCharacters, "js.test.r") <=
		rewriteIndex(t, plain, policy.PhaseCharacters, "typography.characters") {
		t.Fatalf("an unordered rewrite runs before the built-in: %v", plain.Rewrites(policy.PhaseCharacters))
	}
}

func TestRewriteReadsTheSiteAndRecords(t *testing.T) {
	pg := openProgram(t, programOf(t, "order.js", nil))
	pg.typeText("a")
	pg.want("page(paragraph(b))")

	seen := annotationsNamed(pg.view(), "seen")
	if len(seen) != 1 {
		t.Fatalf("annotations %+v", seen)
	}
	data, ok := seen[0].Data.(map[string]any)
	if !ok {
		t.Fatalf("data %T", seen[0].Data)
	}
	if data["text"] != "a" || data["from"] != float64(0) || data["to"] != float64(1) {
		t.Fatalf("site data %+v", data)
	}
	records, _ := data["records"].([]any)
	if len(records) != 1 || records[0] != "textInserted:typing" {
		t.Fatalf("records %+v", records)
	}

	pg.must(vocab.Undo{})
	pg.want("page(paragraph(a))")
	pg.must(vocab.Undo{})
	pg.want("page(paragraph())")
}

// --- observers -----------------------------------------------------------

func TestObserverTriggersOnlyWhereDeclared(t *testing.T) {
	prog := programOf(t, "observe.js", nil)
	found := false
	for _, o := range prog.Observers() {
		if o.Policy() != "js.test" {
			continue
		}
		found = true
		if kinds := o.Trigger().Kinds; len(kinds) != 1 || kinds[0] != doc.RecordNodesInserted {
			t.Fatalf("trigger %+v", o.Trigger())
		}
	}
	if !found {
		t.Fatalf("observers %+v", prog.Observers())
	}
	pg := openProgram(t, prog)
	pg.typeText("a")
	if hits := annotationsNamed(pg.view(), "hit"); len(hits) != 0 {
		t.Fatalf("typing fired the observer: %+v", hits)
	}

	pg.must(vocab.Command{ID: "js.test.insert"})
	pg.want("page(paragraph(a) paragraph(new))")
	hits := annotationsNamed(pg.view(), "hit")
	if len(hits) != 1 {
		t.Fatalf("annotations %+v", hits)
	}
	data := hits[0].Data.(map[string]any)
	records, _ := data["kinds"].([]any)
	if len(records) != 1 || records[0] != "nodesInserted:command" {
		t.Fatalf("records %+v", records)
	}
}

// --- annotations ---------------------------------------------------------

func TestAnnotationsCreateReadAndDrop(t *testing.T) {
	prog := programOf(t, "annotate.js", nil)
	decorated := false
	for _, d := range prog.Decorations() {
		if d.Kind.String() == "flag" && d.Group == profile.GroupStrong {
			decorated = true
		}
	}
	if !decorated {
		t.Fatalf("decorations %+v", prog.Decorations())
	}

	pg := openProgram(t, prog)
	pg.typeText("ab")
	pg.must(vocab.Command{ID: "js.test.annotate"})
	flags := annotationsNamed(pg.view(), "flag")
	if len(flags) != 1 {
		t.Fatalf("annotations %+v", flags)
	}
	if a := flags[0].Anchor; a.From.Pos.Offset != 0 || a.To.Pos.Offset != 2 {
		t.Fatalf("anchor %+v", a)
	}
	if data := flags[0].Data.(map[string]any); data["tag"] != "x" || data["n"] != float64(2) {
		t.Fatalf("data %+v", data)
	}
	if flags[0].Lifetime.Kind != policy.CaretLeaves || flags[0].Lifetime.Span == nil {
		t.Fatalf("lifetime %+v", flags[0].Lifetime)
	}

	pg.must(vocab.Command{ID: "js.test.read"})
	pg.want("page(paragraph([flag:h:x:0-2]))")

	// The caret leaves the lifetime's span at the end of the annotation.
	leaving := openProgram(t, prog)
	leaving.typeText("ab")
	leaving.must(vocab.Command{ID: "js.test.annotate"})
	leaving.typeText("c")
	if flags := annotationsNamed(leaving.view(), "flag"); len(flags) != 0 {
		t.Fatalf("caretLeaves left %+v", flags)
	}

	pg.must(vocab.Command{ID: "js.test.clear"})
	if flags := annotationsNamed(pg.view(), "flag"); len(flags) != 0 {
		t.Fatalf("dropKinds left %+v", flags)
	}
}

func TestAnnotationDeadlineAndEffects(t *testing.T) {
	pg := openProgram(t, programOf(t, "annotate.js", nil))
	pg.typeText("ab")
	out := pg.send(vocab.Command{ID: "js.test.deadline"})

	want := time.UnixMilli(pg.now.UnixMilli() + 5000)
	found := false
	for _, d := range out.Deadlines {
		found = found || d.Equal(want)
	}
	if !found {
		t.Fatalf("deadlines %v, want %v", out.Deadlines, want)
	}
	effect, ok := effectOf(out.Effects, policy.EffectMedia)
	if !ok {
		t.Fatalf("effects %+v", out.Effects)
	}
	if data, _ := effect.Data.(map[string]any); data["look"] != "up" {
		t.Fatalf("effect data %+v", effect.Data)
	}

	out = pg.send(vocab.Command{ID: "js.test.clear"})
	if _, ok := effectOf(out.Effects, policy.EffectReveal); !ok {
		t.Fatalf("reveal missing from %+v", out.Effects)
	}
}

// --- rules ---------------------------------------------------------------

func TestRuleShapes(t *testing.T) {
	pg := openProgram(t, programOf(t, "shapes.js", nil))
	pg.typeText("ab")
	pg.must(profile.PickTag{Name: "x"})
	pg.want("page(paragraph(C))")

	pg.must(vocab.Move{Unit: vocab.ByGrapheme, Dir: vocab.Backward, Extend: true})
	pg.must(profile.PickTag{Name: "x"})
	pg.want("page(paragraph(R))")
}

func TestRuleConditions(t *testing.T) {
	pg := openProgram(t, programOf(t, "cond.js", nil))
	pg.typeText("ab")
	pg.must(profile.PickTag{Name: "x"})
	pg.want("page(paragraph(OK))")

	spaced := openProgram(t, programOf(t, "cond.js", nil))
	spaced.typeText("a ")
	spaced.must(profile.PickTag{Name: "x"})
	spaced.want("page(paragraph(a ))")

	next := openProgram(t, programOf(t, "condnext.js", nil))
	next.typeText("ab c")
	next.must(vocab.Move{Unit: vocab.ByGrapheme, Dir: vocab.Backward})
	next.must(vocab.Move{Unit: vocab.ByGrapheme, Dir: vocab.Backward})
	next.must(profile.PickTag{Name: "x"})
	next.want("page(paragraph(OK))")
}

func TestUnknownShapeConditionAndTriggerAreBuildErrors(t *testing.T) {
	oldPlugins := manifest.Plugins
	defer func() { manifest.Plugins = oldPlugins }()
	for name, src := range map[string]string{
		"shape": `export function build(host) {
			host.on({name: "r", intent: "PickTag", place: {kind: "anywhere"}, handler: "h", shapes: ["grid"]});
		}
		export function h() {}`,
		"condition": `export function build(host) {
			host.on({name: "r", intent: "PickTag", place: {kind: "anywhere"}, handler: "h", conditions: ["mood"]});
		}
		export function h() {}`,
		"condition class": `export function build(host) {
			host.on({name: "r", intent: "PickTag", place: {kind: "anywhere"}, handler: "h", conditions: ["prevChar:emoji"]});
		}
		export function h() {}`,
		"condition kind": `export function build(host) {
			host.on({name: "r", intent: "PickTag", place: {kind: "anywhere"}, handler: "h", conditions: ["takes:sprocket"]});
		}
		export function h() {}`,
		"extent": `export function build(host) {
			host.rewrite({phase: "cleanup", handler: "h", extent: "everything"});
		}
		export function h() {}`,
		"spares": `export function build(host) {
			host.rewrite({phase: "cleanup", handler: "h", spares: ["Nope"]});
		}
		export function h() {}`,
		"trigger kind": `export function build(host) {
			host.observe({handler: "h", trigger: {kinds: ["textExploded"]}});
		}
		export function h() {}`,
		"trigger class": `export function build(host) {
			host.rewrite({phase: "cleanup", handler: "h", trigger: {classes: ["magic"]}});
		}
		export function h() {}`,
		"annotation group": `export function build(host) {
			host.annotation({name: "a", group: "no.such.group"});
		}`,
		"annotation twice": `export function build(host) {
			host.annotation({name: "a"});
			host.annotation({name: "a"});
		}`,
	} {
		t.Run(name, func(t *testing.T) {
			pol, err := Define(Plugin{ID: "test", Source: src})
			if err != nil {
				t.Fatal(err)
			}
			manifest.Plugins = []*policy.Policy{pol}
			if _, err := manifest.Compile(nil, false); err == nil {
				t.Fatal("compile accepted the plugin")
			} else if !strings.Contains(err.Error(), "js.test") {
				t.Fatalf("error does not name the policy: %v", err)
			}
		})
	}
}

// --- results and context -------------------------------------------------

func TestNodeLocationAddressesInsertAndMove(t *testing.T) {
	pg := openProgram(t, programOf(t, "locate.js", nil))
	pg.typeText("one")
	pg.must(vocab.Break{})
	pg.typeText("two")
	pg.must(vocab.Command{ID: "js.test.locate"})
	pg.want("page(paragraph(two) paragraph(one) paragraph(three))")
}

func TestCellSelectionRoundTrips(t *testing.T) {
	snap, err := profile.EmptyPage(1, 5, doc.NewInterner())
	if err != nil {
		t.Fatal(err)
	}
	table := profile.TableOf([][]string{{"a", "b"}, {"c", "d"}})
	tx := snap.Begin(doc.Origin{Class: doc.OriginCommand})
	if err := tx.Apply(doc.Remove{IDs: []doc.ID{snap.Root().Slot(0).Child(0).ID()}}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Apply(doc.Insert{Parent: snap.Root().ID(), Slot: 0, Index: 0, Nodes: []*doc.Node{table}}); err != nil {
		t.Fatal(err)
	}
	page, err := tx.Commit()
	if err != nil {
		t.Fatal(err)
	}

	pg := openProgramOn(t, programOf(t, "cells.js", nil), page)
	tableID := page.Root().Slot(0).Child(0).ID()
	pg.must(vocab.Command{ID: "js.test.cells"})
	sel := pg.view().Selection
	if sel.Kind != doc.SelectCells {
		t.Fatalf("selection %+v", sel)
	}
	if sel.Cells.Table != tableID || sel.Cells.Anchor != (doc.CellCoord{Row: 0, Column: 0}) || sel.Cells.Head != (doc.CellCoord{Row: 1, Column: 1}) {
		t.Fatalf("cells %+v", sel.Cells)
	}

	pg.must(vocab.Command{ID: "js.test.cellsread"})
	cell := pg.e.Snapshot().Root().Slot(0).Child(0).Slot(0).Child(1).Slot(0).Child(1)
	if got := cell.Slot(0).Content().Flat(); got != "cells:0,0-1,1:t" {
		t.Fatalf("read %q", got)
	}
}

func TestAttrsRoundTrip(t *testing.T) {
	pg := openProgram(t, programOf(t, "attrs.js", nil))
	pg.typeText("x")
	pg.must(vocab.Command{ID: "js.test.heading"})
	root := pg.e.Snapshot().Root()
	n := root.Slot(0).Child(0)
	if n.Kind() != profile.Heading || profile.HeadingLevel(n) != 3 {
		t.Fatalf("%s level %d", profile.Schema().KindName(n.Kind()), profile.HeadingLevel(n))
	}

	pg.must(vocab.Command{ID: "js.test.insertheading"})
	pg.want("page(heading(x) heading(T))")
	root = pg.e.Snapshot().Root()
	if level := profile.HeadingLevel(root.Slot(0).Child(1)); level != 2 {
		t.Fatalf("inserted level %d", level)
	}

	pg.must(vocab.Command{ID: "js.test.table"})
	root = pg.e.Snapshot().Root()
	table := root.Slot(0).Child(1)
	if table.Kind() != profile.Table {
		t.Fatalf("inserted %s", profile.Schema().KindName(table.Kind()))
	}
	shape := profile.TableShapeOf(table)
	if len(shape.Columns) != 1 || shape.Columns[0].Width != 120 || shape.Header {
		t.Fatalf("shape %+v", shape)
	}
}

func TestPendingMarksAndTypedMarks(t *testing.T) {
	pg := openProgram(t, programOf(t, "marks.js", nil))
	pg.typeText("a")
	pg.must(vocab.Command{ID: "js.test.bold"})
	pg.must(vocab.Command{ID: "js.test.marks"})
	pg.want("page(paragraph(a(strong/strong)))")

	pg.must(vocab.Command{ID: "js.test.bold"})
	pg.must(vocab.Command{ID: "js.test.plain"})
	pg.must(vocab.Command{ID: "js.test.marks"})
	pg.want("page(paragraph(a(strong/strong)(-/-)))")

	pg.typeText("b")
	pg.want("page(paragraph(a(strong/strong)(-/-)b))")
}

func TestWritingStateAndUnitContext(t *testing.T) {
	pg := openProgram(t, programOf(t, "state.js", nil))
	pg.typeText("ab")
	pg.must(vocab.Command{ID: "js.test.mode"})
	pg.must(vocab.Command{ID: "js.test.unit"})
	pg.want("page(paragraph(line=-1|enclosing=page|context=-|mode=3))")

	pg.must(vocab.Command{ID: "js.test.dropmode"})
	pg.must(vocab.Command{ID: "js.test.unit"})
	pg.want("page(paragraph(line=-1|enclosing=page|context=-|mode=-))")

	pg.must(vocab.Command{ID: "js.test.node"})
	pg.want("page(paragraph(paragraph|p|0|0|r))")

	comp := openProgram(t, programOf(t, "state.js", nil))
	comp.typeText("ab")
	comp.must(vocab.Compose{Preedit: "にほ", Selected: [2]int{0, 0}})
	comp.must(vocab.Command{ID: "js.test.comp"})
	comp.want("page(paragraph(にほ|0,0))")

	sugg := openProgram(t, programOf(t, "state.js", nil))
	sugg.typeText("ab")
	head := sugg.view().Selection.Head.Pos
	sugg.must(profile.SetSuggestion{At: head, Text: "xyz"})
	sugg.must(vocab.Command{ID: "js.test.sugg"})
	sugg.want("page(paragraph(xyz))")
}

func TestAnalyzerUnitFields(t *testing.T) {
	prog := programOf(t, "unit.js", nil)
	pg := openProgram(t, prog)
	pg.typeText("# ")
	pg.typeText("ab")

	data := probeData(t, pg)
	if data["line"] != float64(0) {
		t.Fatalf("line %+v", data["line"])
	}
	enclosing, _ := data["enclosing"].([]any)
	if len(enclosing) != 1 || enclosing[0] != "page" {
		t.Fatalf("enclosing %+v", enclosing)
	}
	if data["context"] != float64(1) {
		t.Fatalf("context %+v", data["context"])
	}
	if data["mode"] != nil {
		t.Fatalf("mode %+v", data["mode"])
	}

	pg.must(vocab.Command{ID: "js.test.unitmode"})
	pg.typeText("c")
	if mode, _ := probeData(t, pg)["mode"].(map[string]any); mode["n"] != float64(7) {
		t.Fatalf("mode %+v", mode)
	}
}

func probeData(t *testing.T, pg *testPage) map[string]any {
	t.Helper()
	prog := pg.e.Program()
	var kind policy.FactID
	found := false
	for _, s := range prog.Styled() {
		if s.Group == profile.GroupTag {
			kind, found = s.Kind, true
		}
	}
	if !found {
		t.Fatal("no probe fact kind")
	}
	root := pg.e.Snapshot().Root()
	ref := doc.SlotRef{Node: root.Slot(0).Child(0).ID(), Slot: 0}
	view := pg.view()
	facts := prog.FactsIn(pg.e.Store(), pg.e.Snapshot(), &view, ref, kind)
	if len(facts) == 0 {
		t.Fatal("no probe facts")
	}
	data, ok := facts[0].Data.(map[string]any)
	if !ok {
		t.Fatalf("fact data %T", facts[0].Data)
	}
	return data
}

// --- intents and labels --------------------------------------------------

func TestIntentPayloadWireNames(t *testing.T) {
	prog := compilePlugin(t, `
	export function build(host) {
		host.on({name: "echo", intent: "PickTag", place: {kind: "anywhere"}, handler: "echo"});
		host.command({id: "js.test.echo", label: "echo", intent: {kind: "PickTag", payload: {name: "ocean"}}});
		host.command({id: "js.test.move", label: "move", intent: {kind: "Move", payload: {unit: 2, dir: 1, extend: true}}});
	}
	export function echo(ctx) {
		const p = ctx.intent.payload || {};
		return {edits: [{op: "editText", at: ctx.unit.ref, from: 0, to: ctx.unit.to, items: [{text: p.name}]}]};
	}`, nil, false)
	cmd, ok := prog.Command("js.test.echo")
	if !ok {
		t.Fatal("no echo command")
	}
	if pick, ok := cmd.Intent.(profile.PickTag); !ok || pick.Name != "ocean" {
		t.Fatalf("intent %#v", cmd.Intent)
	}
	move, ok := prog.Command("js.test.move")
	if !ok {
		t.Fatal("no move command")
	}
	if m, ok := move.Intent.(vocab.Move); !ok || m.Unit != vocab.ByWord || m.Dir != vocab.Forward || !m.Extend {
		t.Fatalf("intent %#v", move.Intent)
	}

	pg := openProgram(t, prog)
	pg.typeText("ab")
	pg.must(vocab.Command{ID: "js.test.echo"})
	pg.want("page(paragraph(ocean))")
}

func TestPayloadFieldsAreLowerCamel(t *testing.T) {
	b := newBridge(Plugin{ID: "test"})
	payload := b.payloadOf(vocab.Place{
		Stop: doc.CaretAt(doc.Pos{Node: 1, Slot: 0, Offset: 2}),
		Cells: &doc.CellRange{
			Table: 1, Anchor: doc.CellCoord{Row: 0, Column: 1},
			Head: doc.CellCoord{Row: 2, Column: 3}, WholeColumns: true,
		},
	}).(map[string]any)
	for _, key := range []string{"stop", "cells", "anchor", "node", "over", "clicks", "extend", "toggle"} {
		if _, ok := payload[key]; !ok {
			t.Fatalf("payload %#v lacks %q", payload, key)
		}
	}
	cells := payload["cells"].(map[string]any)
	if anchor := cells["anchor"].(map[string]any); fmt.Sprint(anchor["row"], anchor["column"]) != "0 1" {
		t.Fatalf("anchor %#v", anchor)
	}
	if cells["wholeColumns"] != true {
		t.Fatalf("cells %#v", cells)
	}
	if _, ok := payload["atSurfaceEdge"]; ok {
		t.Fatalf("payload holds a Go field name: %#v", payload)
	}
}

func TestLabelsAreNamespaced(t *testing.T) {
	prog := compilePlugin(t, `
	export function build(host) {
		host.option({id: "mode", kind: "enum", default: "a", label: "title", description: "desc",
			choices: [{value: "a", label: "alpha"}]});
		host.command({id: "js.test.cmd", label: "pick", intent: {kind: "PickTag"}});
	}`, nil, false)
	for _, p := range prog.Catalog().Policies {
		if p.ID != "js.test" {
			continue
		}
		var o policy.OptionInfo
		for _, opt := range p.Options {
			if opt.Key == "js.test.mode" {
				o = opt
			}
		}
		if o.Key == "" {
			t.Fatalf("options %+v", p.Options)
		}
		if o.Label != "js.test.title" || o.Description != "js.test.desc" {
			t.Fatalf("labels %q %q", o.Label, o.Description)
		}
		if len(o.ChoiceLabels) != 1 || o.ChoiceLabels[0] != "js.test.alpha" {
			t.Fatalf("choice labels %+v", o.ChoiceLabels)
		}
	}
	cmd, ok := prog.Command("js.test.cmd")
	if !ok || cmd.Label != "js.test.pick" {
		t.Fatalf("command %+v", cmd)
	}
}
