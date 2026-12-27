// Used by both the tracker and the public site.
// h("button.main", {onclick}, "text", node, ...). Text is always set as text.
export function h(tag, props, ...kids) {
  const [name, ...cls] = tag.split(".");
  const e = document.createElement(name);
  if (cls.length) e.className = cls.join(" ");
  if (props && (typeof props !== "object" || props.nodeType || Array.isArray(props))) { kids.unshift(props); props = null; }
  for (const [k, v] of Object.entries(props || {})) {
    if (v == null || v === false) continue;
    if (k.startsWith("on")) e.addEventListener(k.slice(2), v);
    else if (k === "value" || k === "checked") e[k] = v;
    else e.setAttribute(k, v === true ? "" : v);
  }
  e.append(...kids.flat(9).filter(k => k != null && k !== false));
  return e;
}

// ---------- reading the document ----------
export const steps = s => s.groups.flatMap(g => g.steps);
export const lastResult = s => s.results.at(-1);
export const passed = s => lastResult(s)?.outcome === "pass";
export const failed = s => lastResult(s)?.outcome === "fail" && steps(s).some(x => x.kind === "result" && x.done);
export const doneCount = s => steps(s).filter(x => x.done).length;
export const share = s => passed(s) ? 1 : Math.min(doneCount(s) / steps(s).length, .85);
export const started = s => doneCount(s) > 0;
export const current = doc => doc.stages.find(s => !passed(s));
export const stateWord = (doc, s) => passed(s) ? "Passed" : failed(s) ? "Did not pass" : s === current(doc) ? (started(s) ? "In progress" : "Up next") : started(s) ? "Started" : "Not started";
export const money = n => "$" + n.toLocaleString("en-US", Number.isInteger(n) ? {} : { minimumFractionDigits: 2, maximumFractionDigits: 2 });
export const day = t => new Date(t.length === 10 ? t + "T12:00" : t).toLocaleDateString("en-US", { month: "long", day: "numeric", year: "numeric" });
export const when = t => day(t) + ", " + new Date(t).toLocaleTimeString("en-US", { hour: "numeric", minute: "2-digit" });
export const paid = s => s.parts.reduce((n, p) => n + (p.paid || 0), 0);
export const by = d => d.by === "Claude" ? "Drafted by Claude (AI)" : `Decided by ${d.by}`;

// The next step: a step set aside holds everything after it, except inside
// a group that can be done in any order.
export function nextStep(s) {
  for (const g of s.groups) {
    const left = g.steps.filter(x => !x.done);
    if (!left.length) continue;
    const step = g.anyOrder ? left.find(x => !x.aside) || left[0] : left[0];
    return { group: g, step };
  }
  return null;
}

// ---------- the chat record ----------
// One message. Words are always set as text, so nothing in them can run.
export function entry(m, extra = {}) {
  return h("li.msg" + (m.by === "Claude" ? "" : ".own") + (m.notice ? ".notice" : ""),
    h("p.by", h("b", m.by === "Claude" ? "Claude (AI)" : m.by), m.notice && " App notice", extra.when && ` ${extra.when}`, m.edited && " Edited later"),
    m.held ? h("p", h("span.gap", `Removed by ${extra.owner}`))
      : h("p.words", (m.pieces || []).map(p => p.cut ? (extra.cut || (() => h("span.gap", `removed by ${extra.owner}`)))(p) : p.text)),
    !m.held && m.files?.length > 0 && h("p.by", "Files: ", m.files.map((f, i) => [i > 0 && ", ", f.cut ? (extra.cut || (() => h("span.gap", `removed by ${extra.owner}`)))(f) : f.text])),
    !m.held && m.reactions?.length > 0 && h("p.by", m.reactions.map(r => `${r.by === "Claude" ? "Claude (AI)" : r.by} reacted ${r.emoji}`).join(". ")),
    extra.tools);
}

// What was written under one message, folded away until someone opens it.
export function thread(title, count, open, toggled, list) {
  const d = h("details", { open, ontoggle: () => toggled?.(d.open) }, h("summary", h("b", title || "Thread"), ` ${count === 1 ? "1 message" : `${count} messages`}`), list);
  return h("li.thread", d);
}

// ---------- the name in the top bar ----------
// The project, then who it is by and how to say that name.
export function nameplate(doc) {
  const m = doc.maker;
  return h("div.name", h("b", doc.project), m && h("small", `by ${m.name}`,
    m.ipa && h("span.say", `${m.word}: `, m.script && [h("bdi", { lang: m.lang }, m.script), " "], h("span.ipa", { lang: m.lang && `${m.lang}-fonipa` }, m.ipa))));
}

// ---------- the split circle ----------
// The same view the instrument gives: the left half is the fixed yellow, the
// right half brightens to meet it, and the line vanishes when they match.
export function field(part, label, small) {
  const ns = "http://www.w3.org/2000/svg", svg = document.createElementNS(ns, "svg");
  svg.setAttribute("viewBox", "0 0 200 200");
  svg.setAttribute("class", small ? "glyph" : "field");
  if (label) { svg.setAttribute("role", "img"); svg.setAttribute("aria-label", label); }
  else svg.setAttribute("aria-hidden", "true");
  const gap = part >= 1 ? -.3 : small ? 7 : 2;
  const half = (d, fill) => {
    const p = document.createElementNS(ns, "path");
    p.setAttribute("d", d); p.style.fill = fill; svg.append(p);
  };
  half(`M${100 - gap} 6A94 94 0 0 0 ${100 - gap} 194Z`, "var(--sodium)");
  half(`M${100 + gap} 6A94 94 0 0 1 ${100 + gap} 194Z`, `color-mix(in oklab, var(--sodium) ${Math.round(part * 100)}%, var(--field-dim))`);
  return svg;
}

// ---------- planned against paid ----------
export function bars(doc) {
  const top = Math.max(...doc.stages.map(s => Math.max(s.budget, paid(s))));
  return [h("div.key", h("span", h("i"), "Planned"), h("span", h("i.p"), "Paid")),
  h("div.bars", doc.stages.map(s => {
    const span = Math.max(s.budget, paid(s)), plan = h("div.plan", { title: `Stage ${s.id}: planned about ${money(s.budget)}, paid ${money(paid(s))}` });
    plan.style.width = span / top * 70 + "%";
    if (paid(s)) { const p = h("div.paid"); p.style.width = paid(s) / span * 100 + "%"; plan.append(p); }
    return h("div.bar-row", h("div", `${s.id}. ${s.title}`), h("div.track", plan, h("span.num", paid(s) ? `${money(paid(s))} of ${money(s.budget)}` : money(s.budget))));
  }))];
}

// ---------- AI use ----------
export const phases = [["planning", "Planning"], ["execution", "Execution"], ["review", "Review"]];
const near = n => n < 10 ? Math.round(n * 10) / 10 : Math.round(n);
export const estimate = (low, high) => near(low) === near(high) ? money(near(high)) : near(low) === 0 ? `under ${money(near(high))}` : `${money(near(low))} to ${money(near(high))}`;
const sum = list => ({ low: list.reduce((n, u) => n + u.low, 0), high: list.reduce((n, u) => n + u.high, 0) });
const priced = u => u.high != null;
export const stageName = (doc, id) => id ? `${id}. ${doc.stages.find(s => s.id === id)?.title || "Stage"}` : "Whole project";
export function aiTotal(uses) {
  const t = sum(uses.filter(priced));
  return estimate(t.low, t.high);
}
// Stages down the side, kind of work across the top.
export function aiTable(doc, uses) {
  const known = uses.filter(priced), missing = uses.length - known.length;
  const cell = list => { const t = sum(list); return list.length ? estimate(t.low, t.high) : ""; };
  const rows = [0, ...doc.stages.map(s => s.id)].map(id => ({ id, list: known.filter(u => u.stage === id) }));
  const top = Math.max(...rows.map(r => sum(r.list).high), 1);
  const bar = list => { const b = h("div.use"); b.style.width = sum(list).high / top * 100 + "%"; return b; };
  return [h("div.scroll", h("table.ai", h("thead", h("tr", h("th", "Where it went"), phases.map(([, t]) => h("th.n", t)), h("th.n", "Total"), h("th", h("span.away", "Compared")))),
    h("tbody", rows.map(r => h("tr", h("th", { scope: "row" }, stageName(doc, r.id)), phases.map(([p]) => h("td.n.num", cell(r.list.filter(u => u.phase === p)))), h("td.n.num", h("b", cell(r.list) || "None yet")), h("td.span", r.list.length > 0 && bar(r.list))))),
    h("tfoot", h("tr", h("th", { scope: "row" }, "All"), phases.map(([p]) => h("td.n.num", cell(known.filter(u => u.phase === p)) || "None yet")), h("td.n.num", h("b", cell(known) || "None yet")), h("td"))))),
    missing > 0 && h("p.soft", `${missing} ${missing === 1 ? "entry has" : "entries have"} no estimate and ${missing === 1 ? "is" : "are"} not counted.`)];
}
export const aiLine = (doc, u) => [h("h3", u.text), h("p", [stageName(doc, u.stage), phases.find(p => p[0] === u.phase)?.[1], priced(u) && (u.low < .05 ? `Under ${money(near(u.high))}` : `About ${estimate(u.low, u.high)}`)].filter(Boolean).join(". ") + "."),
  h("p.by", [u.date && day(u.date), u.how && `${u.how}, by ${u.by === "Claude" ? "Claude (AI)" : u.by}`].filter(Boolean).join(". ") + ".")];
export const aiMeaning = "Rough estimates of what this work would cost at pay-per-use prices. They are not a bill.";
