// Rules that answer a caret or a range.

export function build(host) {
  host.on({ name: "caret", intent: "PickTag", place: { kind: "anywhere" }, handler: "caret", shapes: ["caret"] });
  host.on({ name: "range", intent: "PickTag", place: { kind: "anywhere" }, handler: "range", shapes: ["range", "node"] });
  host.command({
    id: "js.test.shape",
    label: "shape",
    intent: { kind: "PickTag" },
  });
}

export function caret(ctx) {
  return { edits: [{ op: "editText", at: ctx.unit.ref, from: ctx.unit.from, to: ctx.unit.to, items: [{ text: "C" }] }] };
}

export function range(ctx) {
  return { edits: [{ op: "editText", at: ctx.unit.ref, from: ctx.unit.from, to: ctx.unit.to, items: [{ text: "R" }] }] };
}
