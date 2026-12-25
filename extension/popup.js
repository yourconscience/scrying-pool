// The toolbar button: your last game, the other games of that day, and the way to
// their reviews. While a game is on it shows no reviews: dominion.games
// and the League allow no outside help during a game.
const main = document.getElementById("main");
const WORD = { 1: ["W", "win", "Won"], 0.5: ["T", "tie", "Tied"], 0: ["L", "loss", "Lost"] };

function el(tag, cls, ...kids) {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  e.append(...kids);
  return e;
}
const get = async (path) => {
  const res = await fetch(path);
  const d = await res.json();
  if (!res.ok) throw new Error(d.error || res.statusText);
  return d;
};
const vp = (g) => { const [a, b] = g.final || [g.my_vp, g.opp_vp]; return (a < 0 || b < 0 ? `${a} to ${b}` : `${a}–${b}`).replace(/-/g, "−"); };
const day = (g) => (g.played ? new Date(g.played).toDateString() : g.date);

// Opens a page of the extension in the tab that already has it, or in a new one.
async function open(hash) {
  const url = chrome.runtime.getURL("index.html") + "#" + hash;
  const [tab] = (await chrome.runtime.getContexts({ contextTypes: ["TAB"] })).filter((c) => /\/(index\.html)?(#|$)/.test(c.documentUrl));
  if (tab) {
    await chrome.tabs.update(tab.tabId, { url, active: true });
    await chrome.windows.update(tab.windowId, { focused: true });
  } else await chrome.tabs.create({ url });
  window.close();
}

// The lead after each turn, as the Games page draws it.
function lead(gap) {
  const hi = Math.max(3, ...gap.map((p) => p.gap)), lo = Math.min(-3, ...gap.map((p) => p.gap));
  const y = (v) => 1 + ((hi - v) / (hi - lo)) * 70, step = 100 / gap.length;
  const area = (keep) => `M0 ${y(0)}` + gap.map((p, i) => `L${i * step} ${y(keep(p.gap))}L${(i + 1) * step} ${y(keep(p.gap))}`).join("") + `L100 ${y(0)}Z`;
  const make = (tag, attrs) => { const e = document.createElementNS("http://www.w3.org/2000/svg", tag); for (const k in attrs) e.setAttribute(k, attrs[k]); return e; };
  const s = make("svg", { viewBox: "0 0 100 72", preserveAspectRatio: "none", role: "img", "aria-label": "Your lead by turn" });
  s.append(make("path", { class: "u", d: area((v) => Math.max(v, 0)) }), make("path", { class: "d", d: area((v) => Math.min(v, 0)) }), make("line", { class: "z", x1: 0, x2: 100, y1: y(0), y2: y(0) }));
  return s;
}

async function show() {
  const { liveAt = 0 } = await chrome.storage.session.get("liveAt");
  if (Date.now() - liveAt < 90000) { // a hidden tab reports about once a minute
    main.replaceChildren(el("p", "", "Game in progress."), el("p", "muted", "The review is here when it ends."));
    return;
  }
  const recent = await get("/api/recent").catch(() => ({ games: [] })); // no tables yet: no games either
  chrome.runtime.sendMessage({ type: "seen" });
  const left = (await store.entries("inbox")).filter(([key]) => key !== "client"), error = (left.find(([, item]) => item.error) || [0, {}])[1].error;
  const waiting = document.getElementById("waiting");
  waiting.hidden = !left.length;
  waiting.textContent = `${left.length} finished ${left.length === 1 ? "game isn't" : "games aren't"} read yet${error ? ": " + error : "."}`;
  const all = el("button", "all", "All games");
  all.addEventListener("click", () => open(""));
  if (!recent.games.length) {
    main.replaceChildren(el("p", "", "No games yet."), el("p", "muted", "Open or reload dominion.games and finish a game, or load your latest from the games page."), all);
    return;
  }
  const report = await get("/api/report?last=1");
  const g = report.games[0], today = recent.games.filter((x) => day(x) === day(g));
  const card = el("button", "last", el("b", "", `${WORD[g.result][2]} ${vp(g)} against ${g.opponent}${g.resigned ? (g.resigned === g.opponent ? ", who resigned" : ", you resigned") : ""}`));
  if (g.view) {
    const points = [...g.view.points].sort((a, b) => (b.good === (g.result === 1)) - (a.good === (g.result === 1))).slice(0, 2);
    card.append(lead(g.view.gap), el("ul", "", ...points.map((p) => el("li", p.good ? "good" : "bad", p.text)), el("li", "", g.view.end.text)));
  }
  card.addEventListener("click", () => open(g.id));
  main.replaceChildren(card);
  if (today.length > 1) {
    const won = today.reduce((a, x) => a + x.result, 0);
    main.append(el("h2", "", el("span", "", "The same day"), el("span", "", `${won}–${today.length - won}`)), el("div", "games", ...today.slice(1, 6).map((x) => {
      const [m, cls] = WORD[x.result], b = el("button", "", el("span", cls, m), el("span", "", x.opponent), el("span", "muted", vp(x)));
      b.addEventListener("click", () => open(x.id));
      return b;
    })));
  }
  main.append(all);
}
show().catch((e) => main.replaceChildren(el("p", "", e.message)));
