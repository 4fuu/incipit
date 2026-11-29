// Pending marks, and the marks text at the caret takes.

export function build(host) {
  host.on({ name: "marks", intent: "PickTag", place: { kind: "anywhere" }, handler: "marks" });
  host.command({ id: "js.test.bold", label: "bold", intent: { kind: "PickTag", payload: { name: "bold" } } });
  host.command({ id: "js.test.plain", label: "plain", intent: { kind: "PickTag", payload: { name: "plain" } } });
  host.command({ id: "js.test.marks", label: "marks", intent: { kind: "PickTag", payload: { name: "marks" } } });
}

function kinds(marks) {
  const out = (marks || []).map(m => m.kind);
  return out.length ? out.join(",") : "-";
}

export function marks(ctx) {
  const name = (ctx.intent.payload || {}).name;
  if (name === "bold") {
    return { pending: [{ kind: "strong" }] };
  }
  if (name === "plain") {
    return { dropPending: true };
  }
  const text = kinds(ctx.typedMarks) + "/" + kinds(ctx.pending);
  return {
    edits: [{ op: "editText", at: ctx.unit.ref, from: ctx.unit.to, to: ctx.unit.to, items: [{ text: "(" + text + ")" }] }],
  };
}
