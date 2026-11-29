// Rewrites ordered against a built-in, and a rewrite that annotates the
// site and records it ran for, edits with its own undo step.

export function build(host) {
  host.annotation({ name: "seen" });
  host.rewrite({
    name: "early",
    phase: "characters",
    handler: "noop",
    trigger: { kinds: ["textInserted"], classes: ["typing"] },
    extent: "changedRanges",
    before: ["typography"],
  });
  host.rewrite({
    name: "swap",
    phase: "cleanup",
    handler: "swap",
    trigger: { kinds: ["textInserted"], classes: ["typing"] },
    extent: "changedRanges",
    spares: ["Syntax"],
    produces: ["editText"],
  });
}

export function noop(ctx) {
  return { pass: true };
}

export function swap(ctx) {
  const site = ctx.site;
  const slot = { node: site.slot.node, slot: site.slot.slot };
  const records = (ctx.records || []).map(r => r.kind + ":" + r.class);
  const seen = {
    kind: "seen",
    anchor: { from: { ...slot, offset: site.from }, to: { ...slot, offset: site.to } },
    data: { text: ctx.unit.text, from: site.from, to: site.to, records },
    lifetime: { kind: "withView" },
  };
  if (ctx.unit.text !== "a") {
    return { annotate: [seen] };
  }
  return {
    edits: [{ op: "editText", at: ctx.unit.ref, from: ctx.unit.from, to: ctx.unit.to, items: [{ text: "b" }] }],
    annotate: [seen],
    separateUndo: true,
  };
}
