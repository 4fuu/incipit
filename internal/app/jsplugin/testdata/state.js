// Reports the writing state and tree location a handler reads.

export function build(host) {
  host.on({ name: "report", intent: "PickTag", place: { kind: "anywhere" }, handler: "report" });
  for (const name of ["unit", "node", "comp", "sugg", "mode", "dropmode"]) {
    host.command({ id: "js.test." + name, label: name, intent: { kind: "PickTag", payload: { name } } });
  }
}

function write(ctx, text) {
  return { edits: [{ op: "editText", at: ctx.unit.ref, from: ctx.unit.from, to: ctx.unit.to, items: [{ text }] }] };
}

export function report(ctx) {
  const name = (ctx.intent.payload || {}).name;
  const unit = ctx.unit;
  switch (name) {
    case "unit":
      return write(ctx, [
        "line=" + unit.line,
        "enclosing=" + (unit.enclosing || []).join(">"),
        "context=" + (unit.context ? unit.context.Level : "-"),
        "mode=" + (ctx.mode ? ctx.mode.n : "-"),
      ].join("|"));
    case "node": {
      const node = ctx.node;
      return write(ctx, [node.kind, node.parent > 0 ? "p" : "-", node.slot, node.index, ctx.root > 0 ? "r" : "-"].join("|"));
    }
    case "comp":
      return write(ctx, ctx.composition ? ctx.composition.text + "|" + ctx.composition.selected.join(",") : "-");
    case "sugg":
      return write(ctx, ctx.suggestion ? ctx.suggestion.text : "-");
    case "mode":
      return { mode: { n: 3 } };
    case "dropmode":
      return { dropMode: true };
  }
  return { pass: true };
}
