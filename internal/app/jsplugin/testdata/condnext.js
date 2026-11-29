// A rule that answers only where a space follows the caret.

export function build(host) {
  host.on({
    name: "next",
    intent: "PickTag",
    place: { kind: "anywhere" },
    handler: "next",
    conditions: ["nextChar:space"],
  });
  host.command({ id: "js.test.next", label: "next", intent: { kind: "PickTag" } });
}

export function next(ctx) {
  return { edits: [{ op: "editText", at: ctx.unit.ref, from: ctx.unit.from, to: ctx.unit.to, items: [{ text: "OK" }] }] };
}
