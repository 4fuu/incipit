// A rule that answers only where the caret is in prose after a letter.

export function build(host) {
  host.on({
    name: "cond",
    intent: "PickTag",
    place: { kind: "anywhere" },
    handler: "cond",
    conditions: ["rich", "prose", "prevChar:word"],
  });
  host.command({ id: "js.test.cond", label: "cond", intent: { kind: "PickTag" } });
}

export function cond(ctx) {
  return { edits: [{ op: "editText", at: ctx.unit.ref, from: ctx.unit.from, to: ctx.unit.to, items: [{ text: "OK" }] }] };
}
