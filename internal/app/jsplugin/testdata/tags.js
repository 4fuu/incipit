// The tags policy in JavaScript: a "#" where a word starts and a letter
// after it writes a tag, and a pick names the tag the caret is in.

const OPENS_WORD = /[\s\p{Ps}\p{Pi}]/u;
const LETTER = /^\p{L}$/u;
const NAME = /^[\p{L}\p{M}\p{Nd}_-]$/u;

function bytes(s) {
  let n = 0;
  for (const ch of s) {
    const c = ch.codePointAt(0);
    n += c < 0x80 ? 1 : c < 0x800 ? 2 : c < 0x10000 ? 3 : 4;
  }
  return n;
}

function tagAt(text, start) {
  let j = start;
  if (j >= text.length) return null;
  const first = String.fromCodePoint(text.codePointAt(j));
  if (!LETTER.test(first)) return null;
  j += first.length;
  let end = j;
  while (j < text.length) {
    const ch = String.fromCodePoint(text.codePointAt(j));
    if (!NAME.test(ch)) break;
    j += ch.length;
    if (ch !== "-") end = j;
  }
  if (end <= start) return null;
  return { name: text.slice(start, end), end };
}

export function analyzeTags(u) {
  const text = u.text;
  const spans = [];
  let prev = null;
  for (let i = 0; i < text.length; ) {
    const ch = String.fromCodePoint(text.codePointAt(i));
    if (ch === "#" && (prev === null || OPENS_WORD.test(prev))) {
      const tag = tagAt(text, i + 1);
      if (tag) {
        const from = u.from + bytes(text.slice(0, i));
        const to = u.from + bytes(text.slice(0, tag.end));
        spans.push({ kind: "tag", from, to, innerFrom: from, innerTo: to, data: { Name: tag.name } });
        prev = "#";
        i = tag.end;
        continue;
      }
    }
    prev = ch;
    i += ch.length;
  }
  return spans;
}

// pick writes the picked name over the tag's and ends its word.
export function pick(ctx) {
  const payload = ctx.intent.payload || {};
  const name = payload.Name || payload.name;
  if (!name || !/^\p{L}[\p{L}\p{M}\p{Nd}_-]*$/u.test(name) || name.endsWith("-")) {
    return { pass: true };
  }
  const head = ctx.head;
  const facts = (ctx.facts || []).filter(f => f.kind === "tag" && f.from <= head.offset && head.offset <= f.to);
  if (!facts.length || !ctx.unit) return { pass: true };
  const fact = facts[0];
  const at = ctx.unit.from;
  const after = ctx.unit.text.slice(fact.to - at, fact.to - at + 1);
  const text = "#" + name + (after === " " ? "" : " ");
  const ref = ctx.unit.ref;
  const end = fact.from + bytes(text) + (after === " " ? 1 : 0);
  const caret = { node: ref.node, slot: ref.slot, offset: end };
  return {
    edits: [{ op: "editText", at: ref, from: fact.from, to: fact.to, items: [{ text }] }],
    selection: { kind: "text", anchor: caret, head: caret },
  };
}

export function build(host) {
  host.facts({ name: "tag", group: "tag" });
  host.analyze({
    scope: "lines",
    handler: "analyzeTags",
    produces: ["tag"],
    where: { literal: false, hasMarks: true },
  });
  host.on({ name: "pick", intent: "PickTag", place: { kind: "fact", name: "tag" }, handler: "pick" });
  host.command({
    id: "js.tags.pick",
    label: "Pick Tag",
    intent: { kind: "PickTag", payload: { Name: "ocean" } },
  });
  host.showcase({
    holdMs: 2600,
    beats: [
      { kind: "type", text: "Notes on tides #ocean" },
      { kind: "wait", waitMs: 500 },
      { kind: "type", text: " and #moon phases." },
    ],
  });
}
