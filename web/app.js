// The whole page is drawn from one document, fetched from the Go side.
import { h, steps, lastResult, passed, failed, doneCount, share, started, current, stateWord, money, day, when, paid, by, nextStep, field, bars, entry, phases, stageName, aiTable, aiTotal, aiLine, aiMeaning, nameplate, thread } from "./shared.js";

const inApp = /wails/.test(location.href);
let doc, page = "now", stageId = null, asking = null, toast = null, scene = 0;
let chat = null, chatError = "", showing = null;
const openThreads = new Set();
const drafts = new Map(), opened = new Map();
const $ = id => document.getElementById(id);

// ---------- talking to Go ----------
async function call(path, body) {
  const r = await fetch(path, body && { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
  const d = await r.json().catch(() => ({ error: "The tracker did not answer." }));
  if (!r.ok) throw new Error(d.error);
  return d;
}
async function op(change, said) {
  try {
    doc = await call("/api/op", change);
    toast = said ? { text: said, undo: change.op !== "undo" } : null;
    asking = null;
    draw();
    return true;
  } catch (e) {
    toast = { text: "Not saved. " + (e instanceof TypeError ? "The tracker program is closed. Open it again." : e.message) };
    drawToast();
    return false;
  }
}
async function refresh() {
  if (document.hidden) return;
  try {
    const d = await call("/api/state");
    const typing = document.activeElement?.matches("input[type=text], input[type=number], textarea, select");
    if (doc && (d.rev === doc.rev || typing)) return;
    doc = d; draw();
  } catch (e) {
    if (!doc) $("main").replaceChildren(h("div.head", h("h1", "The tracker could not open"), h("p", e.message)));
  }
}

// ---------- small pieces ----------
const go = (p, then) => { page = p; if (p === "chat" || p === "public") loadChat(); asking = null; toast = null; then?.(); draw(); scrollTo(0, 0); $("main").focus({ preventScroll: true }); };
function link(url, text) {
  return h("a", { href: url, target: "_blank", rel: "noreferrer", onclick: e => {
    if (!inApp) return;
    e.preventDefault();
    fetch("/app/open?url=" + encodeURIComponent(url), { method: "POST" });
  } }, text);
}
function text(id, label, tag = "input", extra = {}) {
  const e = h(tag, { id, ...(tag === "input" ? { type: "text" } : {}), value: drafts.get(id) || "", maxlength: 2000, oninput: x => drafts.set(id, x.target.value), ...extra });
  return [h("label", { for: id }, label), e];
}
const take = id => (drafts.get(id) || "").trim();
function lineForm(id, label, button, submit) {
  const [l, input] = text(id, label);
  return h("form", { onsubmit: async e => { e.preventDefault(); if (take(id) && await submit(take(id))) { drafts.delete(id); draw(); $(id)?.focus(); } } },
    l, h("div.inline-form", input, h("button", { type: "submit" }, button)));
}
// Says whether viewers see something, and changes it.
const sharing = (id, on, what, more) => h("div.row.by", h("span", `${what ? what + ": " : ""}${on ? "On the website." : "Private."}`),
  h("button.quiet", { onclick: () => op({ op: "public", id, on: !on }, on ? "Now private." : "It will show the next time you publish.") }, on ? "Make it private" : "Show it publicly"), more);
const warn = t => t && h("div.warn", h("b", "Stop and read"), t);
const claudeTag = x => x.who === "claude" && h("span.tag", "Claude (AI) does this");

// ---------- Now ----------
function nowPage() {
  const s = current(doc);
  if (!s) return h("div.now", h("div.field-side", field(1, "The two halves match")), h("div.step-side", h("h1", "All eight stages passed."), h("p.detail", "The two halves match.")));
  const n = nextStep(s), count = `${doneCount(s)} of ${steps(s).length} steps done`;
  let body;
  if (failed(s)) {
    const g = s.groups[s.repeatFrom - 1];
    body = [h("p.where", `Stage ${s.id}: ${s.title}`), h("h1", "This try did not pass."), h("p.detail", s.ifFails),
      lastResult(s).text && h("p.soft", `What you wrote: ${lastResult(s).text}`),
      h("div.row", h("button.main.big", { onclick: () => op({ op: "stage.repeat", stage: s.id, group: s.repeatFrom }, `Ready to start again from "${g.title}".`) }, `Start again from "${g.title}"`))];
  } else if (!n) body = [h("h1", "Every step is ticked."), h("p.detail", "Record the result on the Stages page.")];
  else body = stepBody(s, n.group, n.step);

  const rest = steps(s).filter(x => !x.done && !x.aside && x !== n?.step).slice(0, 2);
  const parked = steps(s).filter(x => x.aside && !x.done && x !== n?.step);
  const last = doc.history.at(-1);
  return [h("div.now",
    h("div.field-side", field(share(s), `Stage ${s.id}: ${count}`), h("div", h("h2.num", count), h("p.soft", `Stage ${s.id} of ${doc.stages.length}. The halves match when it passes.`))),
    h("div.step-side", body,
      !failed(s) && rest.length > 0 && h("div.after", h("h3", "After this"), h("ol.stack", rest.map(x => h("li.soft", x.text)))),
      parked.length > 0 && h("div.after", h("h3", "Set aside"), parked.map(x => h("div.row", h("span", x.text, h("span.soft", ` (${x.aside})`)), h("button.quiet", { onclick: () => op({ op: "step.aside", id: x.id, on: false }, "Picked back up.") }, "Pick it back up")))))),
  h("div.park",
    lineForm("park", "A thought to deal with later", "Keep it", t => op({ op: "note.add", text: t }, "Kept. It is on the Notes page.")),
    h("div", h("h3", "Where you left off"), h("p.soft", last ? `${last.text} (${when(last.at)})` : "Nothing ticked yet. This is the first step.")))];
}
function stepBody(s, g, x) {
  const head = [h("p.where", `Stage ${s.id}: ${s.title}. ${g.title}.`), h("h1", x.text)];
  if (x.aside) return [...head, h("p.detail", `Set aside: ${x.aside}`), h("p.soft", "The steps after this one need it first."),
    h("div.row", h("button.main.big", { onclick: () => op({ op: "step.aside", id: x.id, on: false }, "Picked back up.") }, "Pick it back up"))];
  if (x.kind === "result") return [...head, resultForm(s)];
  if (x.kind === "wait") {
    const out = s.parts.filter(p => p.status !== "arrived");
    return [...head, h("p.detail", "Nothing to do here until then."), out.length > 0 && h("ul.stack", out.map(p => h("li", p.name, h("span.tag", p.status === "ordered" ? "On its way" : "Not ordered")))),
      h("div.row", h("button.main.big", { onclick: () => op({ op: "step.done", id: x.id, on: true }, "Everything is here.") }, "Everything is here"))];
  }
  if (asking === x.id) return [...head, h("form.aside-form", { onsubmit: async e => { e.preventDefault(); if (await op({ op: "step.aside", id: x.id, on: true, text: take("why") }, "Set aside.")) drafts.delete("why"); } },
    h("div", text("why", "What is it waiting for? (optional)")),
    h("div.row", h("button.main", { type: "submit" }, "Set it aside"), h("button", { type: "button", onclick: () => { asking = null; draw(); } }, "Keep it here")))];
  return [...head, x.who === "claude" && h("p", claudeTag(x)), x.detail && h("p.detail", x.detail), warn(x.warn), x.link && h("p", link(x.link, "Open the store page")), x.note && h("p", `Your note: ${x.note}`),
    h("div.row", h("button.main.big", { onclick: () => op({ op: "step.done", id: x.id, on: true }, "Done.") }, "Done"),
      h("button.big", { onclick: () => { asking = x.id; draw(); $("why").focus(); } }, "Set it aside"))];
}
function resultForm(s) {
  const id = "result" + s.id, send = v => async () => { if (await op({ op: "stage.result", stage: s.id, value: v, text: take(id) }, v === "pass" ? `Stage ${s.id} passed.` : "Recorded.")) drafts.delete(id); };
  return h("div.aside-form", h("p", h("b", "It passes if: "), s.passIf), h("div", text(id, "What you measured (optional)", "textarea")),
    h("div.row", h("button.main", { onclick: send("pass") }, "It passed"), h("button", { onclick: send("fail") }, "It did not pass")));
}

// ---------- Stages ----------
function stagesPage() {
  const cur = current(doc), s = doc.stages.find(x => x.id === stageId) || cur || doc.stages[0], n = nextStep(s);
  return [h("div.head", h("h1", "Eight stages"), h("p.soft", "Each stage has to pass before the next one is bought.")),
  h("div.stages",
    h("nav.stage-list", { "aria-label": "Stages" }, doc.stages.map(x => h("button", { "aria-current": x === s && "true", onclick: () => { stageId = x.id; draw(); } },
      field(share(x), "", true), h("b", `${x.id}. ${x.title}`), h("small.num", `${stateWord(doc, x)}, about ${money(x.budget)}`)))),
    h("div.stage", h("div.head", h("h2", `Stage ${s.id}: ${s.title}`), h("p", s.why)),
      h("div.limits", h("div", h("h3", "It passes if"), h("p", s.passIf)), h("div", h("h3", "If it does not"), h("p", s.ifFails))),
      s.results.length > 0 && h("div", h("h3", `Results, measured by ${doc.owner}`), h("ul", s.results.map((r, i) => h("li", h("p", `${day(r.at)}: ${r.outcome === "pass" ? "passed" : "did not pass"}. ${r.text || ""}`), r.text && sharing(`result-${s.id}-${i}`, r.public, "What you wrote"))))),
      h("div", s.groups.map((g, i) => groupBox(s, g, i, n))))),
  ];
}
function groupBox(s, g, i, n) {
  const key = s.id + "." + i, done = g.steps.filter(x => x.done).length;
  const id = "add" + key;
  return h("details", { open: opened.get(key) ?? (n?.group === g), ontoggle: e => opened.set(key, e.target.open) },
    h("summary", g.title, h("span.num", `${done} of ${g.steps.length} done`)),
    h("div.body", h("ul.steps", g.steps.map(x => {
      const isNow = n?.step === x;
      return h("li" + (x.done ? ".is-done" : isNow ? ".is-now" : ""),
        h("input", { type: "checkbox", id: x.id, checked: !!x.done, disabled: x.kind === "result" && !x.done, onchange: e => op({ op: "step.done", id: x.id, on: e.target.checked }, e.target.checked ? "Done." : "Unticked.").then(ok => { if (!ok) draw(); $(x.id)?.focus(); }) }),
        h("label", { for: x.id }, x.text, isNow && h("span.tag", "Now"), x.aside && h("span.tag", "Set aside"), claudeTag(x)),
        h("div.extra", x.detail && h("p", x.detail), x.warn && h("p", h("b", "Stop: "), x.warn), x.aside && h("p", `Waiting for: ${x.aside}`), x.done && h("p", `Done ${day(x.done)}`),
          x.kind === "result" && !x.done && (asking === x.id ? resultForm(s) : h("div", h("button", { onclick: () => { asking = x.id; draw(); } }, "Record the result"))),
          x.own && h("div", h("button.quiet", { onclick: () => op({ op: "step.delete", id: x.id }, "Step removed.") }, "Remove this step"))));
    })),
      h("div.add", lineForm(id, "Add your own step", "Add", t => op({ op: "step.add", stage: s.id, group: i + 1, text: t }, "Step added."))),
      done > 0 && !passed(s) && h("button.quiet", { onclick: () => op({ op: "stage.repeat", stage: s.id, group: i + 1 }, `Starting again from "${g.title}".`) }, "Untick this part and everything after it")));
}

// ---------- Parts ----------
function partsPage() {
  const total = doc.stages.reduce((n, s) => n + s.budget, 0), all = doc.stages.reduce((n, s) => n + paid(s), 0), cur = current(doc);
  return [h("div.head", h("h1.num", `${money(all)} paid of about ${money(total)}`), doc.partsNote && h("p.soft", doc.partsNote)),
    bars(doc),
    doc.stages.map(s => {
      const key = "parts" + s.id;
      return h("details", { open: opened.get(key) ?? s === cur, ontoggle: e => opened.set(key, e.target.open) },
        h("summary", `Stage ${s.id}: ${s.title}`, h("span.num", `${s.parts.filter(p => p.status === "arrived").length} of ${s.parts.length} arrived`)),
        h("div.body.scroll", h("table", h("thead", h("tr", h("th", "Part"), h("th.n", "Planned"), h("th", "Status"), h("th.n", "Paid, in dollars"))),
          h("tbody", s.parts.map(p => h("tr",
            h("td", p.where ? link(p.where, p.name) : p.name, p.note && h("small", p.note)),
            h("td.n.num", p.price == null ? "Not listed" : money(p.price)),
            h("td", h("select", { "aria-label": `Status of ${p.name}`, onchange: e => op({ op: "part.status", id: p.id, value: e.target.value }, `${p.name}: ${e.target.value}.`) },
              [["to order", "To order"], ["ordered", "Ordered"], ["arrived", "Arrived"]].map(([v, t]) => h("option", { value: v, selected: v === p.status }, t)))),
            h("td.n", h("input", { type: "number", min: 0, step: .01, value: p.paid?.toFixed(2) ?? "", "aria-label": `Paid for ${p.name}`, onchange: e => op({ op: "part.paid", id: p.id, paid: e.target.value === "" ? null : +e.target.value }, "Price saved.") }))))))));
    })];
}

// ---------- Decisions ----------
function decisionsPage() {
  return [h("div.head", h("h1", "Decisions"), h("p.soft", `${doc.owner} decides. Drafts by Claude, an AI, are marked and open to change.`), doc.planLink && h("p", link(doc.planLink, "Open the live plan"))),
  h("div.two",
    h("section.stack", h("h2", `Still open: ${doc.questions.length}`),
      h("ul.list", doc.questions.map(q => h("li", h("h3", q.text), q.detail && h("p.soft", q.detail), sharing(q.id, q.public),
        asking === q.id ? lineForm("a" + q.id, "Your decision", "Decide", t => op({ op: "question.answer", id: q.id, text: t }, "Decided."))
          : h("div", h("button", { onclick: () => { asking = q.id; draw(); $("a" + q.id).focus(); } }, "Decide this"))))),
      lineForm("newq", "Add an open question", "Add", t => op({ op: "question.add", text: t }, "Question added."))),
    h("section.stack", h("h2", `Decided: ${doc.decisions.length}`),
      lineForm("newd", "Add a decision", "Add", t => op({ op: "decision.add", text: t }, "Decision added.")),
      h("ul.list", doc.decisions.map(d => h("li", h("h3", d.text), d.why && h("p.soft", d.why), h("p.by", [by(d), d.topic, d.date && day(d.date)].filter(Boolean).join(". ") + "."), sharing(d.id, d.public))))))];
}

// ---------- Notes ----------
// Asks where the step goes, starting from the part in progress.
function stepForm(n) {
  const cur = current(doc), at = nextStep(cur)?.group || cur.groups.at(-1);
  const place = h("select", { id: "where" }, doc.stages.filter(s => !passed(s)).map(s => h("optgroup", { label: s.title },
    s.groups.map((g, i) => h("option", { value: `${s.id}.${i + 1}`, selected: g === at }, `Stage ${s.id}: ${g.title}`)))));
  return h("form.aside-form", { onsubmit: e => {
    e.preventDefault();
    const [stage, group] = place.value.split(".").map(Number), s = doc.stages.find(x => x.id === stage);
    op({ op: "note.step", id: n.id, stage, group }, `Added to stage ${stage}, at the end of "${s.groups[group - 1].title}". It stays private.`);
  } }, h("div", h("label", { for: "where" }, "Which part should it go in?"), place),
    h("div.row", h("button.main", { type: "submit" }, "Add the step"), h("button", { type: "button", onclick: () => { asking = null; draw(); } }, "Keep it as a note")));
}
function notesPage() {
  const open = doc.notes.filter(n => !n.done), done = doc.notes.filter(n => n.done);
  const item = n => h("li", h("p", n.text), h("p.by", when(n.at)), asking === n.id ? stepForm(n) : h("div.row",
    !n.done && current(doc) && h("button", { onclick: () => { asking = n.id; draw(); $("where").focus(); } }, "Turn into a step"),
    h("button", { onclick: () => op({ op: "note.done", id: n.id, on: !n.done }, n.done ? "Back on the list." : "Dealt with.") }, n.done ? "Put it back" : "Dealt with"),
    h("button.quiet", { onclick: () => op({ op: "note.delete", id: n.id }, "Note deleted.") }, "Delete")));
  return [h("div.head", h("h1", "Notes"), h("p.soft", "Park a thought here and get back to the step you were on.")),
  h("div.two",
    h("section.stack", lineForm("park", "A thought to deal with later", "Keep it", t => op({ op: "note.add", text: t }, "Kept.")),
      open.length ? h("ul.list", open.map(item)) : h("p.soft", "No thoughts parked."),
      done.length > 0 && h("details", h("summary", `Dealt with: ${done.length}`), h("ul.list", done.map(item)))),
    h("section.stack", h("h2", "What happened"),
      doc.history.length ? h("ul.list", doc.history.slice(-60).reverse().map(e => h("li", h("p", e.text), h("p.by", when(e.at))))) : h("p.soft", "Finished steps, results and decisions show up here by themselves.")))];
}

// ---------- AI use ----------
function choose(id, label, list, first) {
  if (!drafts.has(id)) drafts.set(id, first);
  return h("div", h("label", { for: id }, label), h("select", { id, onchange: e => drafts.set(id, e.target.value) }, list.map(([v, t]) => h("option", { value: v, selected: drafts.get(id) === String(v) }, t))));
}
function aiPage() {
  const { uses, paid } = doc.ai, shown = uses.filter(u => u.public).length;
  const remove = x => h("button.quiet", { onclick: () => op({ op: "ai.delete", id: x.id }, "Removed.") }, "Remove");
  const add = async e => {
    e.preventDefault();
    if (take("aitext") && await op({ op: "ai.add", text: take("aitext"), stage: +drafts.get("aistage"), value: drafts.get("aiphase"), size: drafts.get("aisize") }, "Added. It is private.")) { drafts.delete("aitext"); draw(); $("aitext").focus(); }
  };
  const pay = async e => {
    e.preventDefault();
    if (take("paytext") && take("payamount") && await op({ op: "ai.paid", text: take("paytext"), paid: +take("payamount") }, "Added. It is private.")) { drafts.delete("paytext"); drafts.delete("payamount"); draw(); }
  };
  return [h("div.head", h("h1.num", uses.length ? `AI use so far: about ${aiTotal(uses)}` : "AI use"), h("p", aiMeaning)),
    h("div.first", aiTable(doc, uses)),
    h("div.two",
      h("section.stack", h("h2", "Add AI use"),
        h("form.aside-form", { onsubmit: add }, h("div", text("aitext", "What was it for?")),
          choose("aistage", "Which stage?", [[0, "Whole project"], ...doc.stages.map(s => [s.id, stageName(doc, s.id)])], String(current(doc)?.id || 0)),
          choose("aiphase", "What kind of work?", phases, "planning"),
          choose("aisize", "How big was it?", [["small", "Small: a few questions, under $1"], ["medium", "Medium: one job, $1 to $5"], ["large", "Large: a long job, $5 to $15"], ["unsure", "Not sure"]], "medium"),
          h("div", h("button.main", { type: "submit" }, "Add it"))),
        h("h2", "What you really paid"), h("p.soft", "A monthly plan or a bill goes here. It is kept apart from the estimates."),
        h("form.aside-form", { onsubmit: pay }, h("div", text("paytext", "What was it? For example, Claude plan, December")), h("div", text("payamount", "Amount in dollars", "input", { type: "number", min: 0, step: .01 })), h("div", h("button", { type: "submit" }, "Add it"))),
        paid.length > 0 && h("p.num", h("b", `${money(paid.reduce((n, p) => n + p.amount, 0))} paid so far`)),
        paid.length > 0 && h("ul.list", paid.map(p => h("li", h("h3", `${p.text}: ${money(p.amount)}`), h("p.by", day(p.date) + "."), sharing(p.id, p.public, "", remove(p)))))),
      h("section.stack", h("h2", `Entries: ${uses.length}`),
        uses.length > 0 && h("div.row", h("span", shown === uses.length ? "All of them are on the website." : shown ? `${shown} of ${uses.length} are on the website.` : "All private."),
          h("button", { onclick: () => op({ op: "public", id: "ai-all", on: shown < uses.length }, shown < uses.length ? "They will show the next time you publish." : "Now private.") }, shown < uses.length ? "Show them all publicly" : "Make them all private")),
        h("ul.list", uses.map(u => h("li", aiLine(doc, u), sharing(u.id, u.public, "", remove(u))))))) ];
}

// ---------- Publish ----------
const PREVIEW = "http://127.0.0.1:5890/preview/";
const openOutside = url => e => { if (inApp) { e.preventDefault(); fetch("/app/open?url=" + encodeURIComponent(url), { method: "POST" }); } };
let saved = null, sending = "";
async function publish() {
  sending = "Sending it now. A GitHub sign-in window may open the first time.";
  draw();
  try {
    const r = await call("/api/publish", {});
    if (r.folder) { saved = r.folder; sending = ""; draw(); return; }
    doc = r;
    sending = "Sent. Waiting for the website to change over, usually a minute or two.";
    draw();
    for (let i = 0; i < 30; i++) {
      await new Promise(done => setTimeout(done, 10000));
      if ((await call("/api/live")).live) { sending = "Done. The website now shows this version."; draw(); return; }
    }
    sending = "Sent, but the website has not changed after 5 minutes. Ask Claude to check it.";
  } catch (e) {
    sending = "It did not publish. " + (e instanceof TypeError ? "The tracker program is closed. Open it again." : e.message);
  }
  draw();
}
const busy = () => /^(Sending|Sent\.)/.test(sending);
function publicPage() {
  const hidden = [...doc.decisions, ...doc.questions].filter(x => !x.public), to = doc.publish;
  const own = doc.stages.flatMap(steps).filter(x => x.own).length;
  return [h("div.head", h("h1", "Publish the website"),
    h("p", to ? ["This updates ", link(to.site, new URL(to.site).host), ", which anyone can see and nobody can change."] : "This saves a copy of the website in a folder, for you to put online."),
    to && h("p.soft", to.sent ? `Last published from here ${when(to.sent)}.` : "Not published from here yet.")),
  h("div.stack.first",
    h("div.row", h("button.main.big", { onclick: publish, disabled: busy() }, to ? "Publish now" : "Save the website files"),
      h("a.button.big", { href: PREVIEW, target: "_blank", rel: "noreferrer", onclick: openOutside(PREVIEW) }, "Look at it first")),
    h("p", { role: "status" }, sending || (saved ? `Saved in ${saved}` : ""))),
  h("div.two",
    h("section.stack.wide",
      h("fieldset", h("legend", "Prices"), [[true, "Show planned and paid prices"], [false, "Leave out every price"]].map(([v, t]) =>
        h("label.choice", h("input", { type: "radio", name: "prices", checked: doc.settings.publicPrices === v, onchange: () => op({ op: "settings", set: { ...doc.settings, publicPrices: v } }) }), t))),
      chat?.onSite && h("div.stack", h("h2", "Chat record"), h("p.soft", chat.lines.some(l => l.approved) ? "Approved. It goes online with the rest." : "Not approved, so nothing from the chat will be published."), h("div", h("button", { onclick: () => go("chat") }, "Look it over"))),
      h("div.stack", h("h2", `Private decisions and questions: ${hidden.length}`),
        hidden.length ? h("ul.list", hidden.map(x => h("li", h("h3", x.text), sharing(x.id, false)))) : h("p.soft", "Everything on the Decisions page is public. New ones start private."))),
    h("section.stack", h("h2", "Never published"),
      h("ul.stack", ["Your notes and parked thoughts", "The record of what happened, and exact times", "Why you set a step aside", `Steps you added yourself (${own} now)`, chat?.onSite ? "Chat messages you have not approved, and the words you hold back" : "The saved chat", "AI use you have not chosen to show"].map(t => h("li", t)))))];
}

// ---------- Chat record ----------
async function loadChat() {
  try { chat = await call("/api/chat"); chatError = ""; } catch (e) { chatError = e.message; }
  if (page === "chat" || page === "public") draw();
}
async function chatOp(change, said) {
  try { chat = await call("/api/chat", { ...change, rev: chat.rev }); toast = { text: said }; }
  catch (e) { toast = { text: "Not saved. " + (e instanceof TypeError ? "The tracker program is closed. Open it again." : e.message) }; loadChat(); }
  draw();
}
// The words selected inside one message, exactly as stored.
function selectedIn(id) {
  const s = getSelection(), box = document.querySelector(`[data-words="${id}"] .words`);
  if (!s.rangeCount || !box) return "";
  const r = s.getRangeAt(0);
  return box.contains(r.startContainer) && box.contains(r.endContainer) ? r.toString() : "";
}
const short = t => { const s = t.replace(/\s+/g, " ").trim(); return s.length > 48 ? s.slice(0, 45) + "..." : s; };
const threadName = l => l.thread && chat.lines.find(x => x.id === l.thread)?.title;
// The whole chat, with each thread folded under the message that started it.
function chatTree() {
  const under = Map.groupBy(chat.lines.filter(l => l.thread), l => l.thread);
  return chat.lines.filter(l => !l.thread).flatMap(l => {
    const kids = under.get(l.id);
    if (!kids) return [chatItem(l)];
    const fold = thread(l.title, kids.length, openThreads.has(l.id), open => open ? openThreads.add(l.id) : openThreads.delete(l.id), h("ul", kids.map(chatItem)));
    return [chatItem(l), fold];
  });
}
function chatItem(l) {
  const act = (o, said, text) => () => chatOp({ op: o, id: l.id, text }, said);
  const see = chat.onSite ? "Viewers see" : "Viewers would see";
  const state = l.state === "new" ? "Not looked at yet. It stays private." : l.state === "hold" ? `${see} "Removed by ${doc.owner}".` : l.cuts?.length ? `${see} "removed by ${doc.owner}" in place of the crossed-out words.` : `${see} all of it.`;
  const who = l.markedBy && (l.markedBy === "Claude" ? "Claude's suggestion" : `${l.markedBy}'s choice`);
  const li = entry(l, { when: when(l.at) + (threadName(l) && showing !== "all" ? `, in the thread "${threadName(l)}"` : ""), cut: p => h("mark", p.text), tools: [
    h("p.state", state), who && h("p.by", `${who}${l.why ? ": " + l.why : ""}.${l.approved ? " Approved." : ""}`),
    l.cuts?.length > 0 && l.state === "show" && h("div.row", l.cuts.map(c => h("button.quiet", { onclick: act("uncut", "Put back.", c) }, `Put back "${short(c)}"`))),
    l.state === "show" && l.files?.some(f => !f.cut) && h("div.row", l.files.filter(f => !f.cut).map(f => h("button.quiet", { onclick: act("cut", "That file name is held back.", f.text) }, `Hold back the name "${short(f.text)}"`))),
    h("div.row",
      l.check && h("button.main", { onclick: act("checked", "Kept as it is.") }, "Keep it like this"),
      (l.state !== "show" || l.cuts?.length > 0) && h("button", { onclick: act("show", "None of it is held back.") }, "Show all of it"),
      l.state !== "hold" && h("button", { onclick: act("hold", "Held back.") }, "Hold all of it back"),
      h("button.quiet", { onmousedown: e => e.preventDefault(), onclick: () => { const t = selectedIn(l.id); if (t.trim()) chatOp({ op: "cut", id: l.id, text: t }, "Those words are held back."); else { toast = { text: "Select some words in this message first, then click that button." }; drawToast(); } } }, "Hold back the words I select"))] });
  li.dataset.words = l.id;
  return li;
}
function chatPage() {
  if (chatError) return h("div.head", h("h1", "Chat record"), h("p", chatError));
  if (!chat) return h("div.head", h("h1", "Chat record"), h("p", "No chat has been saved here yet. Ask Claude to save it."));
  const all = chat.lines, ok = all.filter(l => l.approved).length;
  const lists = { check: ["Please check", all.filter(l => l.check || l.state === "new")], held: ["Held back", all.filter(l => l.state === "hold" || l.cuts?.length)], all: ["Everything", all] };
  showing ??= lists.check[1].length ? "check" : "held";
  const list = lists[showing][1], fresh = all.filter(l => l.state === "new").length;
  return h("div.chat",
    h("div.head", h("h1", "Chat record"),
      h("p", `${all.length} messages, threads included, are saved word for word on this computer. ${!chat.onSite ? "This page is private. The chat is not part of the website, and publishing cannot put it there." : ok ? `${ok} are approved for the website.` : "None are approved for the website, so nothing from the chat is public."}`),
      h("p.soft", !chat.onSite ? "What you choose to hold back is kept, in case the chat goes on the website later. You would look it over and approve it again first." : "Approving changes nothing online until you click Publish now. After that, treat it as permanent: people can copy it, and old versions stay visible on GitHub.")),
    chat.onSite && h("div.row.first",
      ok < all.length - fresh && h("button.main.big", { onclick: () => chatOp({ op: "approve" }, "Approved. It goes online the next time you publish.") }, "Approve for the website"),
      ok > 0 && h("a.button.big", { href: PREVIEW + "chat.html", target: "_blank", rel: "noreferrer", onclick: openOutside(PREVIEW + "chat.html") }, "See what viewers get"),
      ok > 0 && h("button.quiet", { onclick: () => chatOp({ op: "withdraw" }, "Approval taken back. Publish to take it off the website.") }, "Take the approval back")),
    h("div.row.picks", { role: "group", "aria-label": "Choose what to list" }, Object.entries(lists).map(([k, [t, x]]) => h("button", { "aria-pressed": String(k === showing), onclick: () => { showing = k; draw(); } }, `${t}: ${x.length}`))),
    list.length ? h("ul", showing === "all" ? chatTree() : list.map(chatItem)) : h("p.soft", showing === "check" ? "Nothing left to check." : "Nothing here."));
}

// ---------- Settings ----------
function settingsPage() {
  const set = c => op({ op: "settings", set: { ...doc.settings, ...c } });
  const pick = (name, legend, list) => h("fieldset", h("legend", legend), list.map(([v, t]) => h("label.choice", h("input", { type: "radio", name, checked: doc.settings[name] === v, onchange: () => set({ [name]: v }) }), t)));
  return [h("div.head", h("h1", "Settings")), h("div.stack.wide",
    pick("theme", "Brightness", [["dusk", "Dusk: dark and warm"], ["day", "Day: light and warm"]]),
    pick("text", "Text size", [["normal", "Normal"], ["large", "Large"], ["largest", "Largest"]]),
    h("fieldset", h("legend", "On camera"), h("label.choice", h("input", { type: "checkbox", checked: doc.settings.hideMoney, onchange: e => set({ hideMoney: e.target.checked }) }), "Leave out all prices")),
    h("div.head", h("h2", "Where this came from"), h("p", `The stages, parts and decisions were loaded from ${doc.source}. If the live plan changes, ask Claude to update the tracker.`), h("p", `Claude, an AI, drafted the design, the calculations, the steps and this dashboard. ${doc.owner} makes the decisions, builds and measures.`)))];
}

// ---------- On camera ----------
const scenes = [["Progress", progressScene], ["Eight stages", stagesScene], ["Money", moneyScene], ["Who does what", whoScene]];
const activeScenes = () => scenes.filter(s => s[0] !== "Money" || !doc.settings.hideMoney);
function progressScene() {
  const s = current(doc), n = s && !failed(s) && nextStep(s);
  if (!s) return h("div.scene.s-progress", field(1), h("div", h("h1", "All eight stages passed."), h("p", "The two halves match.")));
  return h("div.scene.s-progress", field(share(s)), h("div", h("p.soft", `Stage ${s.id} of ${doc.stages.length}`), h("h1", s.title), h("p", s.why),
    h("p.num", h("b", `${doneCount(s)} of ${steps(s).length} steps done`)), n && h("div.next", h("p.soft", "Next"), h("p", n.step.text))));
}
function stagesScene() {
  return h("div.scene.s-stages", h("h1", `${doc.stages.filter(passed).length} of ${doc.stages.length} stages passed`),
    h("ol", doc.stages.map(s => h("li", field(share(s), "", true), h("b", `${s.id}. ${s.title}`), h("span", stateWord(doc, s))))));
}
function moneyScene() {
  const total = doc.stages.reduce((n, s) => n + s.budget, 0), all = doc.stages.reduce((n, s) => n + paid(s), 0), [key, b] = bars(doc);
  return h("div.scene.s-money", h("h1.num", `${money(all)} paid of about ${money(total)}`), key, b);
}
function whoScene() {
  const mine = doc.decisions.filter(d => d.by !== "Claude").length, tested = doc.stages.filter(s => s.results.length).length;
  return h("div.scene.s-who", h("h1", "Who does what"), h("div",
    h("section", h("h2", doc.owner), h("p", "Decides, buys, builds and measures."), h("p.num", `${mine} decisions made`), h("p.num", `${tested} of ${doc.stages.length} stages measured so far`)),
    h("section", h("h2", "Claude, an AI"), h("p", "Drafted the design, the calculations, the steps and this dashboard."), h("p.num", `${doc.decisions.length - mine} design choices listed here, open to change`))));
}
let idle;
function wake() {
  const c = $("camera"); c.classList.remove("still"); clearTimeout(idle);
  idle = setTimeout(() => { if (!c.contains(document.activeElement) || !document.activeElement.matches(":focus-visible")) c.classList.add("still"); }, 3000);
}
function drawCamera() {
  const list = activeScenes(); scene = (scene + list.length) % list.length;
  const at = list[scene];
  $("camera").replaceChildren(at[1](), h("div.row.controls", list.map((s, i) => h("button", { "aria-current": i === scene && "true", onclick: () => { scene = i; drawCamera(); } }, i === scene ? `Showing: ${s[0]}` : s[0])), h("button", { onclick: closeCamera }, "Close")));
}
function openCamera() {
  $("camera").hidden = false; $("bar").inert = $("main").inert = $("toast").inert = true; drawCamera(); wake();
  if (inApp) fetch("/app/fullscreen?on=1", { method: "POST" }); else document.documentElement.requestFullscreen?.().catch(() => {});
}
function closeCamera() {
  if ($("camera").hidden) return;
  $("camera").hidden = true; $("bar").inert = $("main").inert = $("toast").inert = false; clearTimeout(idle);
  if (inApp) fetch("/app/fullscreen?on=0", { method: "POST" }); else if (document.fullscreenElement) document.exitFullscreen();
  document.querySelector(".cam").focus();
}
document.addEventListener("fullscreenchange", () => { if (!document.fullscreenElement) closeCamera(); });
document.addEventListener("mousemove", () => { if (!$("camera").hidden) wake(); });
document.addEventListener("keydown", e => {
  if ($("camera").hidden) return;
  if (e.key === "Escape") closeCamera();
  if (e.key === "ArrowRight" || e.key === "PageDown") { scene++; drawCamera(); }
  if (e.key === "ArrowLeft" || e.key === "PageUp") { scene--; drawCamera(); }
});

// ---------- drawing ----------
const pages = { now: ["Now", nowPage], stages: ["Stages", stagesPage], parts: ["Parts", partsPage], decisions: ["Decisions", decisionsPage], notes: ["Notes", notesPage], ai: ["AI use", aiPage], chat: ["Chat record", chatPage], public: ["Publish website", publicPage], settings: ["Settings", settingsPage] };
function drawToast() {
  $("toast").replaceChildren(...(toast ? [h("div", h("span", toast.text), toast.undo && h("button", { onclick: () => op({ op: "undo" }, "Undone.") }, "Undo"), h("button.quiet", { onclick: () => { toast = null; drawToast(); } }, "Close"))] : []));
}
function draw() {
  document.documentElement.dataset.theme = doc.settings.theme;
  document.documentElement.dataset.text = doc.settings.text;
  $("bar").replaceChildren(nameplate(doc), h("nav", { "aria-label": "Pages" }, Object.entries(pages).filter(([k]) => k !== "public").map(([k, [t]]) => h("button", { "aria-current": k === page && "page", onclick: () => go(k) }, t))), h("button.pub", { "aria-current": page === "public" && "page", onclick: () => go("public") }, "Publish website"), h("button.cam", { onclick: openCamera }, "On camera"));
  $("main").replaceChildren(...[pages[page][1]()].flat(9).filter(Boolean));
  drawToast();
  if (!$("camera").hidden) drawCamera();
}
refresh();
setInterval(refresh, 4000);
addEventListener("focus", refresh);
