// Sets node attributes, and inserts nodes with attributes and a record list.

export function build(host) {
  host.on({ name: "attrs", intent: "PickTag", place: { kind: "anywhere" }, handler: "attrs" });
  host.command({ id: "js.test.heading", label: "heading", intent: { kind: "PickTag", payload: { name: "heading" } } });
  host.command({ id: "js.test.insertheading", label: "insertheading", intent: { kind: "PickTag", payload: { name: "insertheading" } } });
  host.command({ id: "js.test.table", label: "table", intent: { kind: "PickTag", payload: { name: "table" } } });
}

export function attrs(ctx) {
  const name = (ctx.intent.payload || {}).name;
  const node = ctx.node;
  if (name === "heading") {
    return { edits: [{ op: "setNode", id: node.id, kind: "heading", attrs: { level: 3 } }] };
  }
  if (name === "insertheading") {
    return {
      edits: [{
        op: "insert",
        parent: node.parent,
        slot: node.slot,
        index: node.index + 1,
        nodes: [{ kind: "heading", attrs: { level: 2 }, slots: ["T"] }],
      }],
    };
  }
  if (name === "table") {
    return {
      edits: [{
        op: "insert",
        parent: node.parent,
        slot: node.slot,
        index: node.index + 1,
        nodes: [{ kind: "table", attrs: { columns: [{ "2": 120 }], header: false } }],
      }],
    };
  }
  return { pass: true };
}
