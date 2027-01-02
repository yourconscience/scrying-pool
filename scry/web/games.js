// Games page: every saved game by day and match, and the review of the one you pick.
//
// In the local app the list is every saved game (/api/insights) and a review comes
// from /api/report when it's needed. The published copy (scry site) lists the latest
// games with their results and tempo (data/recent.json), beside the usual numbers of
// the published profile.
//
// The address says what's open: #GAME, or #GAME,GAME,... for a match.
"use strict";

const $ = (id) => document.getElementById(id);
const STATIC = document.querySelector('meta[name="scry-data"]').content === "static";
if (STATIC) document.body.classList.add("static");
const WORD = { 1: ["W", "win", "Won"], 0.5: ["T", "tie", "Tied"], 0: ["L", "loss", "Lost"] };
const NS = "http://www.w3.org/2000/svg";

let games = []; // newest first
let history = []; // the games records are counted over
let blocks = []; // {day, games, match}, newest first
const reviews = new Map(); // id -> the report's game
const byID = new Map();

function el(tag, cls, ...kids) {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  e.append(...kids.filter((k) => k !== null && k !== undefined));
  return e;
}
function svg(tag, attrs) {
  const e = document.createElementNS(NS, tag);
  for (const k in attrs) e.setAttribute(k, attrs[k]);
  return e;
}
async function getJSON(path, body) {
  const res = await fetch(path, body === undefined ? {} : { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
  const d = await res.json().catch(() => ({ error: `${path}: ${res.status}` }));
  if (!res.ok) throw new Error(d.error || res.statusText);
  return d;
}
function showError(msg) {
  $("error").textContent = msg;
  $("error").hidden = !msg;
}
const num = (x) => String(Math.round(x * 10) / 10);
const pct = (x) => Math.round(100 * x) + "%";
const sign = (n) => (n > 0 ? "+" + n : n < 0 ? "−" + -n : "0");
const count = (n, word) => `${n} ${word}${n === 1 ? "" : "s"}`;
const sum = (list, f) => list.reduce((a, x) => a + f(x), 0);
const mean = (list) => (list.length ? sum(list, (x) => x) / list.length : null);
const scoreOf = (g) => g.final || [g.my_vp, g.opp_vp];
const vpText = (g) => { const [a, b] = scoreOf(g); return (a < 0 || b < 0 ? `${a} to ${b}` : `${a}–${b}`).replace(/-/g, "−"); };
// where you stand: "4 behind"
const stand = (n) => (n > 0 ? `${n} ahead` : n < 0 ? `${-n} behind` : "level");
// a match's score, "2–4"
const tally = (list) => { const s = sum(list, (g) => g.result); return `${num(s)}–${num(list.length - s)}`; };
const expected = (list) => (list.every((g) => g.my_level && g.opp_level) ? sum(list, chance) : null);
const chance = (g) => 1 / (1 + Math.exp(-(g.my_level - g.opp_level) / 7.5)); // advisor.WinChance

const when = (g) => (g.played ? new Date(g.played) : new Date(g.date.replace(/-/g, " ")));
const dayOf = (g) => when(g).toLocaleDateString("en-GB", { day: "numeric", month: "long", year: "numeric" }).replace(" " + new Date().getFullYear(), "");

// ---- cards

function picture(card) {
  const i = el("img", "");
  i.alt = "";
  i.loading = "lazy";
  i.src = "/card-image/" + encodeURIComponent(card);
  return i;
}
// The whole card. A card without a picture shows its name.
function face(card, wide) {
  const b = el("button", "face" + (wide ? " wide" : ""), picture(card), el("span", "", card)), i = b.firstChild;
  b.type = "button";
  b.title = card;
  i.addEventListener("load", () => b.classList.add("has"));
  i.addEventListener("error", () => i.remove());
  b.addEventListener("click", () => zoom(card));
  return b;
}
// A card as its art, with how many and its name on it.
function tile(card, n, kind) {
  const b = el("button", "pic " + (kind || ""), picture(card), el("span", "", n > 1 ? el("b", "", `${n} `) : null, card));
  b.type = "button";
  b.firstChild.addEventListener("error", (e) => e.target.remove());
  b.addEventListener("click", () => zoom(card));
  return b;
}
// "Groom, 2× Horse" as [{card, n}]
const cardsOf = (text) => (text || "").split(", ").filter(Boolean).map((x) => { const m = /^(\d+)× (.+)$/.exec(x); return m ? { card: m[2], n: +m[1] } : { card: x, n: 1 }; });

// Your games where you took a kingdom card, and those where you left it.
const withCard = (card) => history.filter((h) => h.took && h.took[card]);
const without = (card) => history.filter((h) => h.took && !h.took[card] && (h.kingdom || []).includes(card));

// The card in full, with your record.
function zoom(card) {
  const d = $("card"), took = withCard(card), left = without(card), text = el("div", "", el("h2", "", card));
  const line = (gs, how) => el("p", "", el("b", "", pct(mean(gs.map((h) => h.result)))), ` in ${count(gs.length, "game")} ${how}`);
  if (took.length) text.append(line(took, "where you took it"));
  if (left.length) text.append(line(left, "where you left it"));
  if (took.length + left.length) {
    text.append(el("p", "hint", `You score ${pct(mean(history.map((h) => h.result)))} overall.`));
    const all = el("button", "", "Show every game with it");
    all.type = "button";
    all.addEventListener("click", () => { d.close(); $("q").value = card; list(); scrollTo(0, 0); $("list").scrollTop = 0; if (narrow()) location.hash = ""; });
    text.append(all);
  }
  const close = el("button", "", "Close");
  close.type = "button";
  close.addEventListener("click", () => d.close());
  text.append(close);
  const i = picture(card);
  i.addEventListener("error", () => i.remove());
  d.replaceChildren(i, text);
  d.showModal();
}

// ---- the lead: your VP minus theirs after each turn

// The area between the lead and zero, as steps, in a w by h box.
function leadShapes(gap, w, h, pad) {
  const hi = Math.max(3, ...gap.map((p) => p.gap)), lo = Math.min(-3, ...gap.map((p) => p.gap));
  const y = (v) => pad + ((hi - v) / (hi - lo)) * (h - 2 * pad), step = w / gap.length;
  const area = (keep) => {
    let d = `M0 ${y(0)}`;
    gap.forEach((p, i) => { const v = y(keep(p.gap)); d += `L${i * step} ${v}L${(i + 1) * step} ${v}`; });
    return d + `L${w} ${y(0)}Z`;
  };
  return { up: area((v) => Math.max(v, 0)), down: area((v) => Math.min(v, 0)), y, step, hi, lo };
}
function smallLead(gap) {
  const s = svg("svg", { class: "lead", viewBox: "0 0 100 30", preserveAspectRatio: "none", "aria-hidden": "true" });
  drawSmall(s, gap);
  return s;
}
function drawSmall(s, gap) {
  if (!gap || !gap.length) return s.replaceChildren(svg("line", { class: "z", x1: 0, x2: 100, y1: 15, y2: 15 }));
  const c = leadShapes(gap, 100, 30, 1);
  s.replaceChildren(svg("path", { class: "u", d: c.up }), svg("path", { class: "d", d: c.down }), svg("line", { class: "z", x1: 0, x2: 100, y1: c.y(0), y2: c.y(0) }));
}

// The large one: point at it, or use the arrow keys, to read a turn.
function river(g) {
  const gap = g.view.gap, W = 800, H = 230, L = 34;
  const box = el("div", "river"), out = el("p", "at-turn"), got = el("div", "pics");
  const s = svg("svg", { viewBox: `0 0 ${W} ${H}`, tabindex: 0, role: "slider", "aria-label": "Turn", "aria-valuemin": 1, "aria-valuemax": gap.length });
  let at = 0;
  gap.forEach((p, i) => { if (Math.abs(p.gap - (i ? gap[i - 1].gap : 0)) > Math.abs(gap[at].gap - (at ? gap[at - 1].gap : 0))) at = i; });
  let c, dot, line;
  const draw = () => {
    // drawn in the box's own pixels, so the text keeps its size on a phone
    const w = s.clientWidth || W, h = H, inner = w - L;
    s.setAttribute("viewBox", `0 0 ${w} ${h}`);
    c = leadShapes(gap, inner, h - 22, 8);
    const plot = svg("g", { transform: `translate(${L} 0)` });
    plot.append(svg("path", { class: "u", d: c.up }), svg("path", { class: "d", d: c.down }), svg("line", { class: "z", x1: 0, x2: inner, y1: c.y(0), y2: c.y(0) }));
    line = svg("line", { class: "at", y1: 4, y2: h - 20 });
    dot = svg("circle", { class: "dot", r: 5 });
    plot.append(line, dot);
    const label = (x, y, t, anchor) => { const e = svg("text", { x, y, "text-anchor": anchor }); e.textContent = t; return e; };
    const ys = [Math.max(...gap.map((p) => p.gap)), 0, Math.min(...gap.map((p) => p.gap))].filter((v, i) => i === 1 || Math.abs(c.y(v) - c.y(0)) > 16);
    s.replaceChildren(plot, ...ys.map((v) => label(L - 8, c.y(v) + 4, sign(v), "end")));
    const every = Math.ceil(gap.length / 2 / (w / 60));
    let last = 0;
    gap.forEach((p, i) => {
      if (p.turn === last || (p.turn - 1) % every) return;
      last = p.turn;
      s.append(label(L + i * c.step + 2, h - 4, p.turn === 1 ? "turn 1" : String(p.turn), "start"));
    });
    pick(at);
  };
  const pick = (i) => {
    at = Math.max(0, Math.min(gap.length - 1, i));
    const p = gap[at], x = (at + 0.5) * c.step, before = at ? gap[at - 1].gap : 0;
    line.setAttribute("x1", x); line.setAttribute("x2", x);
    dot.setAttribute("cx", x); dot.setAttribute("cy", c.y(p.gap));
    const who = p.mine ? "you" : g.opponent;
    out.replaceChildren(el("b", "", `Turn ${p.turn}, ${who}: `), `$${p.coins}${p.gained ? "" : ", gained nothing"}. You ${p.gap === before ? `stayed ${stand(p.gap)}` : `went from ${stand(before)} to ${stand(p.gap)}`}.`);
    got.replaceChildren(...cardsOf(p.gained).map((c) => tile(c.card, c.n)));
    s.setAttribute("aria-valuenow", at + 1);
    s.setAttribute("aria-valuetext", out.textContent + (p.gained ? ` Gained ${p.gained}.` : ""));
  };
  const point = (e) => pick(Math.floor((e.clientX - s.getBoundingClientRect().left - L) / c.step));
  s.addEventListener("pointerdown", point);
  s.addEventListener("pointermove", (e) => (e.pointerType === "mouse" || e.buttons) && point(e));
  s.addEventListener("keydown", (e) => {
    const d = { ArrowLeft: -1, ArrowRight: 1, Home: -1e3, End: 1e3 }[e.key];
    if (d) { e.preventDefault(); pick(at + d); }
  });
  new ResizeObserver(draw).observe(s);
  box.append(s, out, got);
  return box;
}

// ---- the list

// Games of a day against one opponent in a row are a match.
function group(list) {
  const out = [];
  for (const g of list) {
    const day = dayOf(g), b = out[out.length - 1];
    if (b && b.day === day && b.games[0].opponent === g.opponent) b.games.push(g);
    else out.push({ day, games: [g] });
  }
  for (const b of out) b.games.reverse(); // in the order they were played
  return out;
}

function query() {
  const q = $("q").value.trim().toLowerCase(), days = +$("period").value;
  const from = days ? Date.now() - days * 864e5 : 0;
  const period = games.filter((g) => !from || when(g) >= from);
  if (!q) return { list: period };
  const names = new Set(games.flatMap((g) => g.kingdom || []));
  const card = [...names].find((n) => n.toLowerCase() === q) || (q.length > 2 && !games.some((g) => g.opponent.toLowerCase().includes(q)) && [...names].find((n) => n.toLowerCase().includes(q)));
  if (card) return { card, list: period.filter((g) => (g.kingdom || []).includes(card)) };
  return { opponent: q, list: period.filter((g) => g.opponent.toLowerCase().includes(q)) };
}

function mark(g) {
  const [m, cls, word] = WORD[g.result];
  const e = el("span", "mark " + cls, m);
  e.title = word;
  return e;
}
const seen = new IntersectionObserver((entries) => {
  const ids = entries.filter((e) => e.isIntersecting).flatMap((e) => { seen.unobserve(e.target); return e.target.ids; });
  if (ids.length) review(ids).then(() => fill(ids), () => {}); // a row without its curve still opens
}, { rootMargin: "300px" });
const curves = new Map(); // id -> the list's small svg
const fill = (ids) => ids.forEach((id) => curves.has(id) && drawSmall(curves.get(id), gapOf(id)));
const gapOf = (id) => { const r = reviews.get(id); return r && r.view && r.view.gap; };

function open(ids) {
  if (location.hash.slice(1) === ids.join(",")) return route();
  location.hash = ids.join(",");
}
function button(cls, ids, label, ...kids) {
  const b = el("button", cls, ...kids);
  b.type = "button";
  b.dataset.ids = ids.join(",");
  if (label) b.setAttribute("aria-label", label);
  b.addEventListener("click", () => open(ids));
  return b;
}
function curve(g) {
  const s = smallLead(gapOf(g.id));
  curves.set(g.id, s);
  return s;
}
// who resigned: the published games only say that someone did, so there it's the loser
const quit = (g) => (g.resigned ? (g.resigned === g.opponent ? "they" : "you") : STATIC && g.ending === "resign" ? { 1: "they", 0: "you" }[g.result] : "");
const say = (g) => `${WORD[g.result][2]} ${vpText(g)} against ${g.opponent}${{ they: ", who resigned", you: ", you resigned" }[quit(g)] || ""}`;
const sub = (g) => `${vpText(g)}, ${quit(g) ? quit(g) + " resigned" : count(g.turns, "turn")}`;

const gameRow = (g) => button(STATIC ? "row static-row" : "row", [g.id], say(g), mark(g), el("span", "", el("span", "who", g.opponent), el("span", "sub", sub(g))), curve(g));
// A day's matches, each a block, and its single games in a row, which share one.
function blockNodes(bs) {
  const out = [];
  let singles = null;
  for (const b of bs) {
    const gs = b.games;
    if (gs.length === 1) {
      if (!singles) out.push((singles = el("div", "block")));
      singles.append(gameRow(gs[0]));
      continue;
    }
    singles = null;
    const x = expected(gs), box = el("div", "block");
    box.append(button("mh", gs.map((g) => g.id), "", el("span", "who", gs[0].opponent), el("span", "ms", tally(gs), el("span", "hint", x === null ? "" : `, expected ${num(x)}`))));
    box.append(el("div", "strip", ...gs.map((g) => button("", [g.id], say(g), mark(g), curve(g)))));
    out.push(box);
  }
  return out;
}

function list() {
  const q = query(), days = new Map();
  blocks = group(q.list);
  for (const b of blocks) days.set(b.day, [...(days.get(b.day) || []), b]);
  curves.clear();
  seen.disconnect();
  $("days").replaceChildren(...[...days].map(([day, bs]) => {
    const all = bs.flatMap((b) => b.games);
    const d = el("div", "day", el("h2", "", day, el("span", "", tally(all))), ...blockNodes(bs));
    d.ids = all.map((g) => g.id);
    if (!STATIC) seen.observe(d);
    return d;
  }));
  const n = q.list.length, s = $("sum");
  if (!n) return s.replaceChildren(games.length ? "No saved game matches." : "No saved games yet. Finish one with the extension on, or load your latest.");
  const rate = (gs) => `${pct(sum(gs, (g) => g.result) / gs.length)} of ${gs.length}`;
  s.replaceChildren(el("b", "", count(n, "game")), `, you scored ${pct(sum(q.list, (g) => g.result) / n)}`);
  if (q.card) {
    const took = q.list.filter((g) => g.took && g.took[q.card]), not = q.list.filter((g) => !took.includes(g));
    s.replaceChildren(el("b", "", q.card), `: ${took.length ? "you took it and scored " + rate(took) : "you never took it"}${not.length ? `, without it ${rate(not)}` : ""}.`);
  } else {
    const x = expected(q.list);
    s.append(x === null ? "." : `, the levels expected ${pct(x / n)}.`);
  }
  current();
}
function current() {
  for (const b of $("days").querySelectorAll("button")) b.setAttribute("aria-current", String(b.dataset.ids === location.hash.slice(1)));
}

// ---- reviews

// Gets the reviews this page hasn't yet; answers with the whole report when asked for one.
async function review(ids, whole) {
  if (STATIC) return null;
  const need = whole ? ids : ids.filter((id) => !reviews.has(id));
  if (!need.length) return null;
  const r = await getJSON("/api/report?ids=" + need.join(","));
  for (const g of r.games) reviews.set(g.id, g);
  return r;
}

// Your record in some games against your overall one: clear only when its 80% Wilson
// range leaves out your overall rate, the rule the Stats page uses.
function record(list, base) {
  const n = list.length, p = sum(list, (g) => g.result) / n, z = 1.2816;
  const mid = (p + (z * z) / (2 * n)) / (1 + (z * z) / n);
  const half = (z * Math.sqrt((p * (1 - p)) / n + (z * z) / (4 * n * n))) / (1 + (z * z) / n);
  return { n, p, cls: mid - half > base ? "up" : mid + half < base ? "down" : "" };
}

function kingdom(g) {
  const base = mean(history.map((h) => h.result));
  const copies = (side, card) => { const c = side.deck.find((x) => x.card === card); return c ? c.n : 0; };
  const cards = [...(g.kingdom || [])].sort((a, b) => !!g.took[b] - !!g.took[a] || copies(g.view.you, b) - copies(g.view.you, a) || a.localeCompare(b));
  const grid = el("div", "k-grid", ...cards.map((card) => {
    const past = withCard(card), box = el("div", g.took[card] ? "" : "skip", face(card), el("p", "", `You ${copies(g.view.you, card)}, they ${copies(g.view.them, card)}`));
    if (past.length) {
      const r = record(past, base), bar = el("span", "bar", el("i", r.cls), el("b"));
      bar.firstChild.style.width = pct(r.p);
      bar.lastChild.style.left = pct(base);
      box.append(el("p", "rec", el("b", r.cls, pct(r.p)), ` of ${r.n}`, bar));
    } else box.append(el("p", "rec", "never taken"));
    return box;
  }));
  const lands = (g.landscapes || []).map((c) => face(c, true));
  return el("section", "", el("h2", "", "Kingdom"), grid, lands.length ? el("div", "k-lands", ...lands) : null,
    el("p", "hint", `Copies are from the final decks. The percent is your score in every saved game where you took the card, the mark on the bar is your overall ${pct(base)}; green and orange are clear differences. Press a card to read it.`));
}

// What each player had to spend on turns 1 and 2 and what they bought.
function openings(g) {
  return el("div", "two", ...[["You opened", g.opening, g.opening_buys], [`${g.opponent} opened`, g.them.opening, g.them.opening_buys]].map(([who, split, buys]) =>
    el("section", "", el("h2", "", who + (split && split !== "other" ? " with $" + split.replace("/", ", then $") : "")),
      buys && buys.length ? el("div", "pics", ...buys.map((c) => tile(c, 1))) : el("p", "g-facts", "The log doesn't show what they bought."))));
}

function versus(g) {
  const v = g.view, t = g.them, turn = (n) => (n ? "turn " + n : "none");
  const usual = (f) => { const m = mean(history.map(f).filter((x) => x > 0)); return m === null ? "" : num(m); };
  const mid = (c) => (c && c.length > 2 ? mean(c.slice(2, 12)) : 0);
  const rows = [
    ["First Gold", turn(g.first_gold), turn(t.first_gold), usual((h) => h.first_gold)],
    ["First Province", turn(g.first_province), turn(t.first_province), usual((h) => h.first_province)],
    ["$ a turn, turns 3 to 12", "$" + num(g.coins_mid), "$" + num(t.coins_mid), "$" + usual((h) => mid(h.coins))],
    ["Coppers and Estates trashed", v.you.thinned, v.them.thinned, ""],
    ["Curses taken", v.you.curses_received, v.them.curses_received, ""],
    ["Actions in the final deck", v.you.actions, v.them.actions, ""],
  ];
  const tr = (cells, tag) => el("tr", "", ...cells.map((c, i) => el(i && !tag ? "td" : "th", "", c instanceof Node ? c : String(c))));
  return el("table", "vs", el("thead", "", tr(["", "You", g.opponent, "Your usual"], "th")), el("tbody", "", ...rows.map((r) => tr(r))));
}

// A published game: its tempo beside your usual.
function tempo(g) {
  if (!g.turns) return el("p", "hint", "This game has no log here, only its result.");
  const turn = (n) => (n ? "turn " + num(n) : "none"), first = (c) => mean((c || []).slice(0, 10));
  const usual = (f) => mean(history.map(f).filter((x) => x > 0));
  const rows = [
    ["$ a turn, turns 1 to 10", "$" + num(first(g.coins)), "$" + num(usual((h) => first(h.coins)))],
    ["First Gold", turn(g.first_gold), turn(usual((h) => h.first_gold))],
    ["First Province", turn(g.first_province), turn(usual((h) => h.first_province))],
    ["Length", count(g.turns, "turn"), count(Math.round(usual((h) => h.turns)), "turn")],
    ["Opening Coppers", g.opening || "unknown", ""],
  ];
  const tr = (cells, tag) => el("tr", "", ...cells.map((c, i) => el(i && !tag ? "td" : "th", "", c)));
  return el("table", "vs", el("thead", "", tr(["", "This game", "Your usual"], "th")), el("tbody", "", ...rows.map((r) => tr(r))));
}

function decks(g) {
  return el("div", "two", ...["you", "them"].map((k) => {
    const s = g.view[k];
    return el("section", "", el("h2", "", k === "you" ? "Your final deck" : `${g.opponent}'s final deck`),
      el("p", "g-facts", `${count(s.cards, "card")}, ${count(s.total, "point")}${s.vp.length ? ": " + s.vp.map((x) => `${x.label} ${x.vp}`).join(", ") : ""}.`),
      el("div", "pics", ...s.deck.map((c) => tile(c.card, c.n, c.kind))));
  }));
}

const HANDS = {
  draw: "Your hands were far below what your deck's Treasure gives on average.",
  deck: "Your hands were about what your deck's Treasure gives on average.",
};
function why(g) {
  const ul = el("ul", "why");
  for (const p of [...g.view.points].sort((a, b) => (a.good === b.good ? 0 : a.good === (g.result === 1) ? -1 : 1))) ul.append(el("li", p.good ? "good" : "bad", p.text));
  if (HANDS[g.verdict]) ul.append(el("li", "", HANDS[g.verdict]));
  ul.append(el("li", "", g.view.end.text));
  return ul;
}
// The last positions in which the game was close to ending, and what ending it took.
function closing(g) {
  return el("section", "", el("h2", "", "Close to the end"), el("ul", "why", ...g.view.close.map((c) => {
    const at = c.text.indexOf(". ") + 1; // "After your turn 17: 28 to 24."
    return el("li", "", el("b", "", c.text.slice(0, at)), c.text.slice(at));
  })));
}

const back = () => {
  const b = el("button", "back", "All games");
  b.type = "button";
  b.addEventListener("click", () => { location.hash = ""; });
  return b;
};
const matchOf = (id) => group(games).find((b) => b.games.some((g) => g.id === id));

function gamePage(g) {
  const out = [back(), el("h1", "", say(g))], light = byID.get(g.id) || g;
  const facts = [when(light).toLocaleString("en-GB", light.played ? { day: "numeric", month: "long", hour: "2-digit", minute: "2-digit" } : { day: "numeric", month: "long" }), g.first ? "you went first" : "you went second", count(g.turns, "turn")];
  if (g.my_level && g.opp_level) facts.push(`your chance was ${pct(chance(g))} at levels ${num(g.my_level)} and ${num(g.opp_level)}`);
  out.push(el("p", "g-facts", facts.join(", ") + "."));
  const m = matchOf(g.id);
  if (m && m.games.length > 1) {
    const jump = el("div", "g-jump", button("", m.games.map((x) => x.id), "", `Match ${tally(m.games)}`));
    m.games.forEach((x, i) => { const b = button("", [x.id], say(x), `${i + 1} `, mark(x)); b.setAttribute("aria-current", String(x.id === g.id)); jump.append(b); });
    out.push(jump);
  }
  if (!g.view) return [...out, tempo(g)];
  out.push(why(g), river(g));
  if (g.view.close.length) out.push(closing(g));
  if (g.view.note) out.push(el("p", "hint", g.view.note));
  if (!STATIC) {
    const a = el("a", "", "Replay it turn by turn");
    a.href = "analyze.html#" + g.id;
    out.push(el("p", "g-more", a));
  }
  out.push(kingdom(g), openings(g), decks(g), el("section", "", el("h2", "", "You against them"), versus(g)));
  return out;
}

function matchPage(gs, report) {
  const opp = gs[0].opponent, s = sum(gs, (g) => g.result), half = gs.length / 2, x = expected(gs);
  const out = [back(), el("h1", "", `${s > half ? "Won" : s < half ? "Lost" : "Tied"} ${tally(gs)} against ${opp}`)];
  const before = games.filter((g) => g.opponent === opp && !gs.some((y) => y.id === g.id));
  out.push(el("p", "g-facts", `${dayOf(gs[0])}. ${x === null ? "" : `The levels expected ${num(x)} of ${gs.length}. `}${before.length ? `Your other saved games against them: ${tally(before)}.` : "No other saved games against them."}`));
  out.push(el("div", "multi", ...gs.map((g, i) => {
    const r = reviews.get(g.id) || g, worst = r.view && [...r.view.points].find((p) => p.good === (g.result === 1));
    return button("", [g.id], "", el("span", "who", `${i + 1}. ${WORD[g.result][2]} ${vpText(g)}`), smallLead(gapOf(g.id)), el("span", "sub", worst ? worst.text : r.view ? r.view.end.text : ""));
  })));
  const found = (report && report.findings) || [];
  const seat = (first) => { const y = gs.filter((g) => g.first === first); return y.length ? `${num(sum(y, (g) => g.result))} of ${y.length} going ${first ? "first" : "second"}` : ""; };
  const ul = el("ul", "why", ...found.map((f) => el("li", f.good ? "good" : "bad", f.text)), el("li", "", `You scored ${[seat(true), seat(false)].filter(Boolean).join(" and ")}.`));
  out.push(el("div", "two", el("section", "", el("h2", "", "Across the match"), ul)));
  return out;
}

const narrow = () => matchMedia("(max-width: 860px)").matches;
let asked = 0;
async function route() {
  const mine = ++asked, box = $("review");
  let ids = location.hash.slice(1).split(",").filter((x) => /^\d+$/.test(x));
  document.body.classList.toggle("reading", ids.length > 0);
  current();
  if (!ids.length) {
    if (narrow() || !games.length) return;
    ids = [games[0].id];
  }
  try {
    if (!STATIC && ids.some((id) => !byID.has(id))) await load(); // a game saved since the page loaded
    const report = await review(ids, ids.length > 1);
    if (mine !== asked) return;
    const gs = ids.map((id) => reviews.get(id) || byID.get(id)).filter(Boolean);
    if (!gs.length) return box.replaceChildren(back(), el("p", "", "That game isn't saved."));
    box.replaceChildren(...(ids.length > 1 ? matchPage(gs, report) : gamePage(gs[0])));
    document.title = `${box.querySelector("h1").textContent} | Scrying Pool`;
    if (narrow()) scrollTo(0, 0);
  } catch (e) {
    if (mine === asked) box.replaceChildren(back(), el("p", "", e.message));
  }
}

// ---- loading

async function load() {
  if (STATIC) {
    const players = await getJSON("data/players.json");
    const [latest, profile] = await Promise.all([getJSON("data/recent.json"), getJSON(players.players[0].file)]);
    games = latest.games;
    history = profile.games;
  } else {
    const d = await getJSON("/api/insights");
    games = history = d.games || [];
  }
  games = [...games].sort((a, b) => b.id.length - a.id.length || (a.id < b.id ? 1 : -1));
  if (games.length) $("start").hidden = true; // the first one can come from a load
  byID.clear();
  for (const g of games) byID.set(g.id, g);
  $("names").replaceChildren(...[...new Set([...games.map((g) => g.opponent), ...games.flatMap((g) => g.kingdom || [])])].sort((a, b) => a.localeCompare(b)).map((n) => { const o = el("option"); o.value = n; return o; }));
  list();
}

// Games the extension saves while this page is open show up when you come back to it.
async function refresh() {
  if (STATIC || document.hidden) return;
  if (!games.length) return begin();
  const r = await getJSON("/api/recent").catch(() => null);
  if (r && r.games.length && r.games[0].id !== games[0].id) { await load(); route(); }
}

// Load missed games: `scry games` in the dominion.games tab of the computer the app runs on.
let following = false, stopping = false;
async function follow() {
  const run = await getJSON("/api/report/load").catch(() => null);
  $("fetch").hidden = !run || !run.can;
  if (run && run.auto !== undefined) {
    $("auto").hidden = false;
    $("auto").querySelector("input").checked = run.auto;
  }
  if (!run || !run.started) return;
  $("load").textContent = run.running ? "Stop after this game" : "Load missed games";
  $("load").disabled = stopping = stopping && run.running;
  const last = run.log[run.log.length - 1] || "";
  if (run.running || following) $("load-note").textContent = run.running ? (stopping ? "Stopping after this game. " : "Loading. ") + last : run.error ? "It stopped: " + run.error : "Done. " + last;
  if (run.running) { following = true; return setTimeout(follow, 2000); }
  if (following) { following = false; await load(); route(); }
}
if (STATIC) $("q").placeholder = "Opponent";
else {
  $("load").addEventListener("click", async () => {
    $("load").disabled = true;
    if (!following) $("load-note").textContent = "Starting.";
    try { await getJSON("/api/report/load", following ? { stop: true } : { last: "25", ids: $("ids").value }); } catch (e) { $("load-note").textContent = e.message; $("load").disabled = false; return; }
    if (following) stopping = true;
    else follow();
  });
  $("auto").querySelector("input").addEventListener("change", async (e) => {
    try { await getJSON("/api/report/load", { auto: e.target.checked }); } catch (err) { e.target.checked = !e.target.checked; $("load-note").textContent = err.message; }
  });
  follow();
  $("keep").hidden = false;
  $("restore").addEventListener("change", async () => {
    const file = $("restore").files[0], say = (text) => { $("keep-note").textContent = text; };
    if (!file) return;
    try {
      say("Adding the games…");
      const res = await fetch("/api/backup", { method: "POST", headers: { "Content-Type": "application/json" }, body: await file.text() }), d = await res.json();
      if (!res.ok) throw new Error(d.error);
      say(`Added ${d.added} games. Reading them takes about 30 seconds for 1,000 games.`);
      await begin();
      say(`Added ${d.added} games.`);
    } catch (e) { say(e.message); }
    $("restore").value = "";
  });
  // The extension can hand each new game to `scry web` too, for the pages on a phone.
  const app = { origins: ["http://127.0.0.1:18765/*"] }, box = $("to-app").querySelector("input");
  if (window.chrome && chrome.permissions) chrome.permissions.contains(app).then((on) => {
    $("to-app").hidden = false;
    box.checked = on;
    box.addEventListener("change", async () => { box.checked = box.checked ? await chrome.permissions.request(app) : !(await chrome.permissions.remove(app)); });
  });
}

let typing;
$("q").addEventListener("input", () => { clearTimeout(typing); typing = setTimeout(list, 150); });
$("period").addEventListener("change", list);
addEventListener("hashchange", route);
document.addEventListener("visibilitychange", refresh);
// Before the first game: what's left to set up. It looks again when you come back.
async function begin() {
  const { versions } = await getJSON("/api/client");
  await load().catch((e) => { if (versions.length) throw e; });
  $("start").hidden = games.length > 0;
  $("start-ext").classList.toggle("done", versions.length > 0);
  if (games.length) route();
}
(STATIC ? load().then(route) : begin()).catch((e) => { $("sum").textContent = ""; showError(e.message); });
