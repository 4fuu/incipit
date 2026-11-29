// Annotations: create one with a lifetime, read the plugin's own back with
// their handles, drop them by kind, and publish a deadline.

export function build(host) {
  host.annotation({ name: "flag", scoped: true, group: "mark.strong" });
  host.on({ name: "flag", intent: "PickTag", place: { kind: "anywhere" }, handler: "flag" });
  host.command({
    id: "js.test.annotate",
    label: "annotate",
    intent: { kind: "PickTag", payload: { name: "flag" } },
  });
  host.command({
    id: "js.test.clear",
    label: "clear",
    intent: { kind: "PickTag", payload: { name: "clear" } },
  });
  host.command({
    id: "js.test.deadline",
    label: "deadline",
    intent: { kind: "PickTag", payload: { name: "deadline" } },
  });
  host.command({
    id: "js.test.read",
    label: "read",
    intent: { kind: "PickTag", payload: { name: "read" } },
  });
}

export function flag(ctx) {
  const name = (ctx.intent.payload || {}).name;
  if (name === "flag") {
    const at = ctx.head;
    const span = { from: { node: at.node, slot: at.slot, offset: 0 }, to: { node: at.node, slot: at.slot, offset: ctx.unit.to } };
    return {
      annotate: [{
        kind: "flag",
        anchor: span,
        data: { tag: "x", n: 2 },
        lifetime: { kind: "caretLeaves", span },
      }],
      effects: [{ kind: "beep", data: { source: "js" } }],
    };
  }
  if (name === "clear") {
    return { dropKinds: ["flag"], separateUndo: true, reveal: true };
  }
  if (name === "deadline") {
    return {
      annotate: [{
        kind: "flag",
        anchor: { from: ctx.head, to: ctx.head },
        lifetime: { kind: "deadline", atMs: ctx.nowMs + 5000 },
      }],
      effects: [{ kind: "media", data: { look: "up" } }],
    };
  }
  if (name === "read") {
    const out = (ctx.annotations || []).map(a => {
      const data = a.data || {};
      return a.kind + ":" + (a.id > 0 ? "h" : "-") + ":" + (data.tag || "-") + ":" + a.anchor.from.offset + "-" + a.anchor.to.offset;
    });
    const ref = ctx.unit.ref;
    return { edits: [{ op: "editText", at: ref, from: 0, to: ctx.unit.to, items: [{ text: "[" + out.join(",") + "]" }] }] };
  }
  return { pass: true };
}
