// Selects a table's cells, and reads a cell selection back.

export function build(host) {
  host.on({ name: "cells", intent: "PickTag", place: { kind: "node", name: "table" }, handler: "cells" });
  host.on({ name: "read", intent: "PickTag", place: { kind: "anywhere" }, handler: "read", shapes: ["cells"] });
  host.command({ id: "js.test.cells", label: "cells", intent: { kind: "PickTag", payload: { name: "cells" } } });
  host.command({ id: "js.test.cellsread", label: "cellsread", intent: { kind: "PickTag", payload: { name: "read" } } });
}

export function cells(ctx) {
  const table = ctx.place.id;
  return {
    selection: {
      kind: "cells",
      cells: { table, anchorRow: 0, anchorColumn: 0, headRow: 1, headColumn: 1, wholeRows: false },
    },
  };
}

export function read(ctx) {
  const sel = ctx.selection;
  const cells = sel.cells;
  const text = "cells:" + cells.anchorRow + "," + cells.anchorColumn + "-" + cells.headRow + "," + cells.headColumn + ":" + (cells.table > 0 ? "t" : "-");
  return { edits: [{ op: "editText", at: ctx.unit.ref, from: 0, to: ctx.unit.to, items: [{ text }] }] };
}
