// An analyzer that reports the unit fields it reads.

export function build(host) {
  host.facts({ name: "probe", group: "tag" });
  host.analyze({ scope: "lines", handler: "probe", produces: ["probe"] });
  host.on({ name: "mode", intent: "PickTag", place: { kind: "anywhere" }, handler: "mode" });
  host.command({ id: "js.test.unitmode", label: "mode", intent: { kind: "PickTag" } });
}

export function mode(ctx) {
  return { mode: { n: 7 } };
}

export function probe(u) {
  return [{
    kind: "probe",
    from: u.from,
    to: u.to,
    data: {
      line: u.line,
      enclosing: u.enclosing || [],
      context: u.context ? u.context.Level : null,
      mode: u.mode || null,
    },
  }];
}
