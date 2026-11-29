// Inserts and moves blocks at the caret's node, located through Ctx.Node.

export function build(host) {
  host.on({ name: "locate", intent: "PickTag", place: { kind: "anywhere" }, handler: "locate" });
  host.command({ id: "js.test.locate", label: "locate", intent: { kind: "PickTag" } });
}

export function locate(ctx) {
  const node = ctx.node;
  return {
    edits: [
      {
        op: "insert",
        parent: node.parent,
        slot: node.slot,
        index: node.index + 1,
        nodes: [{ kind: "paragraph", slots: ["three"] }],
      },
      { op: "move", id: node.id, parent: node.parent, slot: node.slot, index: 0 },
    ],
  };
}
