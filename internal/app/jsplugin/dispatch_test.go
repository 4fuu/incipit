package jsplugin

import (
	"bytes"
	"fmt"
	"log"
	"strings"
	"testing"

	"github.com/caelyreth/incipit/internal/editor/profile"
	"github.com/caelyreth/incipit/internal/editor/vocab"
)

const stampPlugin = `
function bytes(s) {
	let n = 0;
	for (const ch of s) {
		const c = ch.codePointAt(0);
		n += c < 0x80 ? 1 : c < 0x800 ? 2 : c < 0x10000 ? 3 : 4;
	}
	return n;
}

export function build(host) {
	host.on({ name: "stamp", intent: "PickTag", place: { kind: "anywhere" }, handler: "stamp" });
}

export function stamp(ctx) {
	const text = String(Date.now());
	const ref = ctx.unit.ref;
	const end = bytes(text);
	return {
		edits: [{ op: "editText", at: ref, from: ctx.unit.from, to: ctx.unit.to, items: [{ text }] }],
		selection: {
			kind: "text",
			anchor: { node: ref.node, slot: ref.slot, offset: ctx.unit.from },
			head: { node: ref.node, slot: ref.slot, offset: ctx.unit.from + end },
		},
	};
}
`

func TestHandlersReadTheIntentTime(t *testing.T) {
	pg := openProgram(t, compilePlugin(t, stampPlugin, nil, false))
	pg.typeText("abc")
	pg.must(profile.PickTag{Name: "ocean"})
	pg.want("page(paragraph(" + fmt.Sprint(pg.now.UnixMilli()) + "))")
}

func TestReplayProducesIdenticalDocuments(t *testing.T) {
	prog := compilePlugin(t, stampPlugin, nil, false)
	run := func() (*testPage, string) {
		pg := openProgram(t, prog)
		log := []vocab.Intent{
			vocab.Type{Text: "a"}, vocab.Type{Text: "b"}, vocab.Type{Text: "c"},
			profile.PickTag{Name: "ocean"},
			vocab.Type{Text: "d"}, vocab.Type{Text: "e"},
			vocab.Move{Unit: vocab.ByGrapheme, Dir: vocab.Backward},
			vocab.Type{Text: "f"},
			profile.PickTag{Name: "moon"},
		}
		for _, in := range log {
			pg.must(in)
		}
		view, _ := pg.e.View(1)
		return pg, outline(pg.e.Snapshot().Root()) + fmt.Sprintf(" %+v", view.Selection)
	}
	_, first := run()
	_, second := run()
	if first != second {
		t.Fatalf("replays differ\nfirst:  %s\nsecond: %s", first, second)
	}
}

func TestStrictRewriteMustDeclareItsOps(t *testing.T) {
	src := `
	export function build(host) {
		host.rewrite({ phase: "cleanup", handler: "mark", produces: ["editText"] });
	}
	export function mark(ctx) {
		return { edits: [{ op: "markText", at: ctx.unit.ref, from: 0, to: 1, add: [{ kind: "strong" }] }] };
	}`
	pg := openProgram(t, compilePlugin(t, src, nil, true))
	if err := pg.do(vocab.Type{Text: "a"}); err == nil || !strings.Contains(err.Error(), "undeclared") {
		t.Fatalf("strict rewrite: %v", err)
	}
}

func TestUnknownRuntimeOpIsReportedAndTheIntentPasses(t *testing.T) {
	src := `
	export function build(host) {
		host.on({ name: "bad", intent: "PickTag", place: { kind: "anywhere" }, handler: "bad" });
	}
	export function bad(ctx) {
		return { edits: [{ op: "explode", at: ctx.unit.ref }] };
	}`
	pg := openProgram(t, compilePlugin(t, src, nil, false))
	pg.typeText("abc")

	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)

	if err := pg.do(profile.PickTag{Name: "ocean"}); err != nil {
		t.Fatalf("the intent did not pass: %v", err)
	}
	pg.want("page(paragraph(abc))")
	if !strings.Contains(buf.String(), "unknown op") {
		t.Fatalf("the error was not reported: %q", buf.String())
	}
}

func TestAThrowingHandlerPasses(t *testing.T) {
	src := `
	export function build(host) {
		host.on({ name: "boom", intent: "PickTag", place: { kind: "anywhere" }, handler: "boom" });
	}
	export function boom(ctx) {
		throw new Error("boom");
	}`
	pg := openProgram(t, compilePlugin(t, src, nil, false))
	pg.typeText("abc")

	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)

	if err := pg.do(profile.PickTag{Name: "ocean"}); err != nil {
		t.Fatalf("the intent did not pass: %v", err)
	}
	pg.want("page(paragraph(abc))")
	if !strings.Contains(buf.String(), "boom") {
		t.Fatalf("the error was not reported: %q", buf.String())
	}
}

func TestModeRoundTripsThroughTheView(t *testing.T) {
	src := `
	export function build(host) {
		host.on({ name: "mode", intent: "PickTag", place: { kind: "anywhere" }, handler: "mode" });
	}
	export function mode(ctx) {
		const n = ((ctx.mode && ctx.mode.n) || 0) + 1;
		const ref = ctx.unit.ref;
		return {
			mode: { n },
			edits: [{ op: "editText", at: ref, from: 0, to: ctx.unit.to, items: [{ text: "n=" + n }] }],
		};
	}`
	pg := openProgram(t, compilePlugin(t, src, nil, false))
	pg.typeText("abc")
	pg.must(profile.PickTag{Name: "ocean"})
	pg.want("page(paragraph(n=1))")
	pg.must(profile.PickTag{Name: "moon"})
	pg.want("page(paragraph(n=2))")
}
