// The chat record. It reads chat.json, which holds only approved words.
import { h, day, entry, nameplate } from "./shared.js";

const $ = id => document.getElementById(id);
const root = document.documentElement;

function bar(state) {
  const light = root.dataset.theme === "day";
  $("bar").replaceChildren(nameplate(state), h("nav.row", { "aria-label": "Pages" }, h("a", { href: "./" }, "Build tracker"), h("a", { href: "chat.html", "aria-current": "page" }, "Chat record")),
    h("button.cam", { onclick: () => { root.dataset.theme = light ? "dusk" : "day"; try { localStorage.theme = root.dataset.theme; } catch {} bar(state); document.querySelector(".cam").focus(); } }, light ? "Darker" : "Lighter"));
}
function list(chat) {
  const out = [];
  let date, ul;
  for (const m of chat.messages) {
    if (m.date && m.date !== date) { date = m.date; out.push(h("h2.date", day(date))); ul = null; }
    if (!ul) out.push(ul = h("ul"));
    ul.append(m.waiting ? h("li.msg.notice", h("p", h("span.gap", `${m.waiting === 1 ? "1 message" : `${m.waiting} messages`} ${chat.owner} has not looked over yet`))) : entry(m, { owner: chat.owner }));
  }
  return out;
}
try {
  if (localStorage.theme === "day") root.dataset.theme = "day";
} catch {}
try {
  const [state, chat] = await Promise.all(["state.json", "chat.json"].map(async f => {
    const r = await fetch(f);
    if (!r.ok) throw new Error();
    return r.json();
  }));
  document.title = `${state.project}: chat record`;
  bar(state);
  $("main").replaceChildren(h("section.chat",
    h("div.head", h("h1", "Chat record"),
      h("p", `The planning chat between ${chat.owner} and Claude, an AI, in the order it was written.`),
      h("p.soft", `Nothing was reworded. Where ${chat.owner} held something back, the gap is marked. Messages are shown as typed, so marks such as ** are visible. App notices show only their wording, and days are in universal time (UTC).`)),
    list(chat)));
} catch {
  bar({ project: "Chat record" });
  $("main").replaceChildren(h("p.loading", "There is no chat record to show right now."));
}
