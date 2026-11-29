// An observer that fires on inserted nodes from commands only.

export function build(host) {
  host.annotation({ name: "hit" });
  host.observe({
    handler: "hit",
    trigger: { kinds: ["nodesInserted"], classes: ["command"] },
  });
  host.on({ name: "insert", intent: "PickTag", place: { kind: "anywhere" }, handler: "insert" });
  host.command({
    id: "js.test.insert",
    label: "insert",
    intent: { kind: "PickTag", payload: { name: "insert" } },
  });
}

export function insert(ctx) {
  const node = ctx.node;
  return {
    edits: [{
      op: "insert",
      parent: node.parent,
      slot: node.slot,
      index: node.index + 1,
      nodes: [{ kind: "paragraph", slots: ["new"] }],
    }],
  };
}

export function hit(ctx) {
  const kinds = (ctx.records || []).map(r => r.kind + ":" + r.class);
  return {
    annotate: [{
      kind: "hit",
      anchor: { from: ctx.head, to: ctx.head },
      data: { kinds },
      lifetime: { kind: "withView" },
    }],
  };
}
