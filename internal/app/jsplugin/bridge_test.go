package jsplugin

import (
	"encoding/json"
	"fmt"
	"os"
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

func readPlugin(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// compilePlugin builds the product's manifest with one JS policy after the
// built-ins, as the app does.
func compilePlugin(t *testing.T, src string, values policy.Values, strict bool) *policy.Program {
	t.Helper()
	pol, err := Define(Plugin{ID: "test", Name: "Test", Source: src})
	if err != nil {
		t.Fatal(err)
	}
	oldPlugins, oldChecked := manifest.Plugins, manifest.Checked
	manifest.Plugins = []*policy.Policy{pol}
	manifest.Checked = strict
	prog, err := manifest.Compile(values, strict)
	manifest.Plugins, manifest.Checked = oldPlugins, oldChecked
	if err != nil {
		t.Fatal(err)
	}
	return prog
}

type testPage struct {
	t   *testing.T
	e   *engine.Engine
	now time.Time
}

func openProgram(t *testing.T, prog *policy.Program) *testPage {
	t.Helper()
	snap, err := profile.EmptyPage(1, 5, doc.NewInterner())
	if err != nil {
		t.Fatal(err)
	}
	e := engine.New(snap, prog, engine.Options{Trace: true})
	e.OpenView(1)
	return &testPage{t: t, e: e, now: time.Unix(10, 0)}
}

func (p *testPage) do(in vocab.Intent) error {
	p.t.Helper()
	p.now = p.now.Add(time.Second)
	_, err := p.e.Do(1, vocab.Input{Intent: in, At: p.now})
	return err
}

func (p *testPage) must(in vocab.Intent) {
	p.t.Helper()
	if err := p.do(in); err != nil {
		p.t.Fatal(err)
	}
}

func (p *testPage) typeText(s string) {
	p.t.Helper()
	for _, r := range s {
		p.must(vocab.Type{Text: string(r)})
	}
}

func outline(n *doc.Node) string {
	var b strings.Builder
	var walk func(n *doc.Node)
	walk = func(n *doc.Node) {
		b.WriteString(profile.Schema().KindName(n.Kind()))
		b.WriteByte('(')
		for i, s := range n.Slots() {
			if i > 0 {
				b.WriteByte('|')
			}
			if s.IsInline() {
				s.Content().Each(func(_ int, it doc.Item) bool {
					switch {
					case it.Node != nil:
						walk(it.Node)
					case it.Marks != nil && !it.Marks.Empty():
						b.WriteString("<" + it.Text + ">")
					default:
						b.WriteString(it.Text)
					}
					return true
				})
				continue
			}
			for j, c := range s.Children() {
				if j > 0 {
					b.WriteByte(' ')
				}
				walk(c)
			}
		}
		b.WriteByte(')')
	}
	walk(n)
	return b.String()
}

func (p *testPage) want(s string) {
	p.t.Helper()
	if got := outline(p.e.Snapshot().Root()); got != s {
		p.t.Fatalf("got  %s\nwant %s", got, s)
	}
}

// stylesTagGroup reports whether a styling targets the tag group. A styling
// resolves its group from a fact's data, so kinds bound to another data type
// are skipped rather than probed with a mismatched fact.
func stylesTagGroup(s policy.Styling) (matched bool) {
	defer func() { _ = recover() }()
	return s.Group(policy.Fact{}) == profile.GroupTag
}

// tagFacts reads the facts styled in the tag group, as extents and data.
func tagFacts(t *testing.T, e *engine.Engine) []string {
	t.Helper()
	var kind policy.FactID
	found := false
	for _, s := range e.Program().Styled() {
		if stylesTagGroup(s) {
			kind, found = s.Kind, true
		}
	}
	if !found {
		t.Fatal("no fact kind styles the tag group")
	}
	root := e.Snapshot().Root()
	if root.Slot(0).Len() == 0 {
		t.Fatal("the page has no blocks")
	}
	ref := doc.SlotRef{Node: root.Slot(0).Child(0).ID(), Slot: 0}
	view, _ := e.View(1)
	var out []string
	for _, f := range e.Program().FactsIn(e.Store(), e.Snapshot(), &view, ref, kind) {
		data, err := json.Marshal(f.Data)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, fmt.Sprintf("%d..%d/%d..%d %s",
			f.Outer.From.At, f.Outer.To.At, f.Inner.From.At, f.Inner.To.At, data))
	}
	return out
}

// --- tests ---------------------------------------------------------------

func TestDefineRejectsSourceThatDoesNotCompile(t *testing.T) {
	if _, err := Define(Plugin{ID: "bad", Source: "export function build( {"}); err == nil {
		t.Fatal("Define accepted broken source")
	}
}

func TestABuildErrorGoesThroughFail(t *testing.T) {
	oldPlugins := manifest.Plugins
	defer func() { manifest.Plugins = oldPlugins }()
	for name, src := range map[string]string{
		"unknown group": `export function build(host) { host.facts({name: "t", group: "no.such.group"}); }`,
		"unknown intent": `export function build(host) {
			host.on({name: "r", intent: "NoSuchIntent", place: {kind: "anywhere"}, handler: "h"});
		}
		export function h() {}`,
		"unknown kind": `export function build(host) {
			host.on({name: "r", intent: "PickTag", place: {kind: "node", name: "sprocket"}, handler: "h"});
		}
		export function h() {}`,
		"unknown role": `export function build(host) {
			host.on({name: "r", intent: "PickTag", place: {kind: "role", name: "Nope"}, handler: "h"});
		}
		export function h() {}`,
		"missing handler": `export function build(host) {
			host.on({name: "r", intent: "PickTag", place: {kind: "anywhere"}, handler: "absent"});
		}`,
		"missing build": `export const x = 1;`,
		"duplicate command": `export function build(host) {
			const intent = {kind: "PickTag", payload: {Name: "ocean"}};
			host.command({id: "js.test.c", label: "A", intent});
			host.command({id: "js.test.c", label: "B", intent});
		}`,
		"bad option": `export function build(host) { host.option({id: "n", kind: "enum", default: "x", choices: []}); }`,
	} {
		t.Run(name, func(t *testing.T) {
			pol, err := Define(Plugin{ID: "test", Source: src})
			if err != nil {
				t.Fatal(err)
			}
			manifest.Plugins = []*policy.Policy{pol}
			_, err = manifest.Compile(nil, false)
			if err == nil {
				t.Fatal("compile accepted the plugin")
			}
			if !strings.Contains(err.Error(), "js.test") {
				t.Fatalf("error does not name the policy: %v", err)
			}
		})
	}
}

func TestOptionsAreReadWhileBuilding(t *testing.T) {
	src := `
	export function build(host) {
		const extra = host.option({id: "extra", kind: "bool", default: false, label: "Extra"});
		const level = host.option({id: "level", kind: "int", default: 2, min: 1, max: 6});
		const mode = host.option({id: "mode", kind: "enum", default: "b",
			choices: [{value: "a", label: "A"}, {value: "b", label: "B"}]});
		const marks = host.option({id: "marks", kind: "list", default: ["x"],
			choices: [{value: "x"}, {value: "y"}]});
		const token = host.option({id: "token", kind: "text", default: "", secret: true});
		if (level !== 3 || mode !== "a" || marks.join(",") !== "y" || token !== "secret") {
			host.command({id: "js.test.wrong", label: "Wrong", intent: {kind: "PickTag"}});
		}
		if (extra) {
			host.command({id: "js.test.extra", label: "Extra", intent: {kind: "PickTag"}});
		}
	}`
	prog := compilePlugin(t, src, policy.Values{
		"js.test.level": 3,
		"js.test.mode":  "a",
		"js.test.marks": []string{"y"},
		"js.test.extra": true,
		"js.test.token": "secret",
	}, false)
	if _, ok := prog.Command("js.test.extra"); !ok {
		t.Fatal("the option value did not reach build")
	}
	if _, ok := prog.Command("js.test.wrong"); ok {
		t.Fatal("build read the defaults, not the values")
	}
	catalog := prog.Catalog()
	var keys []string
	for _, p := range catalog.Policies {
		if p.ID != "js.test" {
			continue
		}
		for _, o := range p.Options {
			keys = append(keys, o.Key)
		}
	}
	for _, want := range []string{"js.test.extra", "js.test.level", "js.test.mode", "js.test.marks", "js.test.token"} {
		found := false
		for _, k := range keys {
			found = found || k == want
		}
		if !found {
			t.Fatalf("option %s is not in the catalog: %v", want, keys)
		}
	}
	for _, p := range catalog.Policies {
		for _, o := range p.Options {
			if o.Key == "js.test.token" && !o.Secret {
				t.Fatalf("text option lost its secret flag: %+v", o)
			}
		}
	}
}

func TestShowcaseCommandPaintAndGuide(t *testing.T) {
	src := `
	export function build(host) {
		host.facts({name: "mark", group: "mark.strong"});
		host.command({id: "js.test.cmd", label: "Do", intent: {kind: "PickTag", payload: {Name: "ocean"}}, key: "primary+k"});
		host.guide("js.test.cmd");
		host.paint({group: "tag", place: {kind: "anywhere"}});
		host.showcase({holdMs: 1500, beats: [
			{kind: "type", text: "hi"},
			{kind: "wait", waitMs: 20},
			{kind: "press", intent: {kind: "PickTag", payload: {Name: "ocean"}}},
		]});
	}`
	prog := compilePlugin(t, src, nil, false)
	cmd, ok := prog.Command("js.test.cmd")
	if !ok {
		t.Fatal("no command")
	}
	if cmd.Key != "primary+k" {
		t.Fatalf("key %q", cmd.Key)
	}
	if _, ok := cmd.Intent.(profile.PickTag); !ok {
		t.Fatalf("intent is %T, want PickTag", cmd.Intent)
	}
	found := false
	for _, g := range prog.Guides() {
		found = found || g.Command == "js.test.cmd"
	}
	if !found {
		t.Fatalf("guides %+v", prog.Guides())
	}
	for _, p := range prog.Catalog().Policies {
		if p.ID != "js.test" {
			continue
		}
		if p.Showcase == nil || p.Showcase.Hold != 1500*time.Millisecond || len(p.Showcase.Beats) != 3 {
			t.Fatalf("showcase %+v", p.Showcase)
		}
		return
	}
	t.Fatal("no policy card")
}

// TestIntentPayloadsCarryHandles checks that a node id in an intent's
// payload crosses to JavaScript as its handle and comes back as the id.
func TestIntentPayloadsCarryHandles(t *testing.T) {
	b := newBridge(Plugin{ID: "test"})
	id := doc.ID(0x63033b0ca389c400)
	h := b.ids.handle(id)
	in := vocab.Place{
		Stop: doc.CaretAt(doc.Pos{Node: id, Slot: 1, Offset: 3}),
		Node: id,
	}
	payload := b.payloadOf(in).(map[string]any)
	stop := payload["stop"].(map[string]any)
	if stop["node"] != h || payload["node"] != h {
		t.Fatalf("payload does not carry handles: %#v", payload)
	}
	back, err := b.translateIntent(vocab.Place{
		Stop: doc.CaretAt(doc.Pos{Node: doc.ID(h), Slot: 1, Offset: 3}),
		Node: doc.ID(h),
	})
	if err != nil {
		t.Fatal(err)
	}
	p := back.(vocab.Place)
	if p.Stop.Node != id || p.Node != id {
		t.Fatalf("payload came back as %+v, want node %v", p, id)
	}
}
