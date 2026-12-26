// The view-only site. It reads state.json and has no way to change anything.
import { h, steps, lastResult, failed, passed, doneCount, share, current, stateWord, money, day, by, nextStep, field, bars, aiTable, aiTotal, aiLine, aiMeaning } from "./shared.js";

const $ = id => document.getElementById(id);
const root = document.documentElement;
let doc, stageId;

const link = (url, text) => /^https:\/\//.test(url || "") ? h("a", { href: url, rel: "noreferrer" }, text) : text;

const total = what => doc.stages.reduce((n, s) => n + (what === "paid" ? s.parts.reduce((m, p) => m + (p.paid || 0), 0) : s.budget), 0);

function hero() {
  const s = current(doc);
  if (!s) return h("div.now.hero", h("div.field-side", field(1, "The two halves match")), h("div.step-side", h("h1", `All ${doc.stages.length} stages passed.`), h("p.detail", doc.about)));
  const n = !failed(s) && nextStep(s), count = `${doneCount(s)} of ${steps(s).length} steps done`;
  return h("div.now.hero",
    h("div.field-side", field(share(s), `Stage ${s.id}: ${count}`), h("div", h("p.num", h("b", count)), h("p.soft", "The halves match when the stage passes."))),
    h("div.step-side", h("p.detail", h("b", doc.project + ". "), doc.about), h("p.where", `Now on stage ${s.id} of ${doc.stages.length}`), h("h1", s.title), h("p.detail", s.why),
      h("div.after", h("h3", failed(s) ? "The last try did not pass" : "Next step"), h("p", failed(s) ? s.ifFails : n?.step.text || "Recording the result."))));
}
function stages() {
  const s = doc.stages.find(x => x.id === stageId) || current(doc) || doc.stages[0], now = s === current(doc) && nextStep(s)?.step;
  return h("section", { id: "stages" }, h("h2", `${doc.stages.length} stages`), h("p.soft.lead", "Each stage has to pass before the next one is bought."),
    h("div.stages",
      h("div.stage-list", { role: "group", "aria-label": "Choose a stage" }, doc.stages.map(x => h("button", { "aria-current": x === s && "true", "data-stage": x.id, onclick: () => { stageId = x.id; draw(); document.querySelector(`[data-stage="${x.id}"]`).focus({ preventScroll: true }); } },
        field(share(x), "", true), h("b", `${x.id}. ${x.title}`), h("small", stateWord(doc, x) + (doc.prices ? `, about ${money(x.budget)}` : ""))))),
      h("div.stage", h("div.head", h("h3", `Stage ${s.id}: ${s.title}`), h("p", s.why)),
        h("div.limits", h("div", h("h3", "It passes if"), h("p", s.passIf)), h("div", h("h3", "If it does not"), h("p", s.ifFails))),
        s.results.length > 0 && h("div", h("h3", `Results, measured by ${doc.owner}`), h("ul", s.results.map(r => h("li", `${day(r.date)}: ${r.outcome === "pass" ? "passed" : "did not pass"}. ${r.text || ""}`)))),
        h("div", s.groups.map(g => h("details", { open: g.steps.includes(now) },
          h("summary", g.title, h("span.num", `${g.steps.filter(x => x.done).length} of ${g.steps.length} done`)),
          h("div.body", h("ul.steps", g.steps.map(x => h("li" + (x === now ? ".is-now" : ""), h("span.mark", x.done ? "Done" : x === now ? "Next" : "To do"),
            h("div", x === now ? h("b", x.text) : x.text, x.who === "claude" && h("span.tag", "Claude (AI) does this")),
            h("div.extra", x.detail && h("p", x.detail), x.warn && h("p", h("b", "Stop: "), x.warn)))))))),
          h("details", h("summary", "Parts", h("span.num", String(s.parts.length))), h("div.body", h("ul.steps", s.parts.map(p => h("li", h("span.mark", doc.prices ? p.price == null ? "Not listed" : money(p.price) : "Part"), h("div", link(p.where, p.name)), (p.note || p.paid != null) && h("div.extra", p.note && h("p", p.note), p.paid != null && h("p", `Paid ${money(p.paid)}`)))))))))));
}
function decisions() {
  return h("section", { id: "decisions" }, h("h2", "Decisions"), h("p.soft.lead", `${doc.owner} decides. Drafts by Claude, an AI, are marked and open to change.`),
    h("div.two",
      h("div", h("h3", `Decided: ${doc.decisions.length}`), h("ul.list", doc.decisions.map(d => h("li", h("h3", d.text), d.why && h("p.soft", d.why), h("p.by", [by(d), d.topic, d.date && day(d.date)].filter(Boolean).join(". ") + "."))))),
      h("div", h("h3", `Still open: ${doc.questions.length}`), h("ul.list", doc.questions.map(q => h("li", h("h3", q.text), q.detail && h("p.soft", q.detail)))))));
}
function who() {
  const tested = doc.stages.filter(s => lastResult(s)).length;
  return h("section", { id: "who" }, h("h2", "Who does what"), h("div.two",
    h("div.stack", h("h3", doc.owner), h("p", "Decides, buys, builds and measures."), h("p.num", `${tested} of ${doc.stages.length} stages measured so far.`)),
    h("div.stack", h("h3", "Claude, an AI"), h("p", "Drafted the design, the calculations, the steps and this page."))));
}
function ai() {
  const { uses, paid = [] } = doc.ai, known = uses.some(u => u.high != null);
  return h("section", { id: "ai" }, h("h2", known ? `AI use listed here: about ${aiTotal(uses)}` : "AI use"), h("p.soft.lead", doc.prices ? aiMeaning : "What Claude, an AI, was used for."),
    known && aiTable(doc, uses),
    paid.length > 0 && h("div.stack", h("h3", "Really paid"), h("ul", paid.map(p => h("li", `${p.text}: ${money(p.amount)}`)))),
    uses.length > 0 && h("details", h("summary", "Every entry", h("span.num", String(uses.length))), h("ul.list", uses.map(u => h("li", aiLine(doc, u))))));
}
function draw() {
  const day = root.dataset.theme === "day";
  $("bar").replaceChildren(h("span.name", doc.project), h("nav.row", { "aria-label": "On this page" }, h("a", { href: "#stages" }, "Stages"), doc.prices && h("a", { href: "#money" }, "Money"), h("a", { href: "#decisions" }, "Decisions"), h("a", { href: "#who" }, "Who does what"), doc.ai && h("a", { href: "#ai" }, "AI use"), doc.chat && h("a", { href: "chat.html" }, "Chat record")),
    h("button.cam", { onclick: () => { root.dataset.theme = day ? "dusk" : "day"; try { localStorage.theme = root.dataset.theme; } catch {} draw(); document.querySelector(".cam").focus(); } }, day ? "Darker" : "Lighter"));
  $("main").replaceChildren(hero(), stages(), ...(doc.prices ? [h("section", { id: "money" }, h("h2", `${money(total("paid"))} paid of about ${money(total("budget"))}`), doc.partsNote && h("p.soft.lead", doc.partsNote), bars(doc))] : []), decisions(), who(), ...(doc.ai ? [ai()] : []));
}
try {
  if (localStorage.theme === "day") root.dataset.theme = "day";
} catch {}
try {
  const r = await fetch("state.json");
  if (!r.ok) throw new Error();
  doc = await r.json();
  document.title = `${doc.project}: build tracker`;
  draw();
  $("foot").replaceChildren(h("p", `Updated ${day(doc.updated)}.`));
} catch {
  $("main").replaceChildren(h("p.loading", "The tracker could not load. Try again in a few minutes."));
}
