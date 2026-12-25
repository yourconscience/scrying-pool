// Scrying Pool extension, in the background: keeps each finished game until the engine
// takes it (engine.js), counts the new ones on the button and gives the pages the cards'
// pictures.
importScripts("store.js");

const badge = (n) => {
  chrome.action.setBadgeBackgroundColor({ color: "#8a6100" });
  chrome.action.setBadgeText({ text: n ? String(n) : "" });
};

// One change to the storage at a time, so two games can't overwrite each other's count.
let last = Promise.resolve();
const inTurn = (f) => (last = last.then(f, f));

const APP = "http://127.0.0.1:18765"; // scry web, if you allowed it: the Games page asks
const allowed = () => chrome.permissions.contains({ origins: [APP + "/*"] });
const toApp = (path, record) => fetch(APP + path, { method: "POST", headers: { "Content-Type": "text/plain" }, body: JSON.stringify(record) }).catch(() => {}); // it isn't running

async function keep(record) {
  if (!record || !/^\d{1,12}$/.test(record.id) || typeof record.log !== "string") return;
  await store.tx(["inbox"], "readwrite", (s) => { s.put({ record }, record.id); });
  const { unseen = 0 } = await chrome.storage.local.get("unseen");
  await chrome.storage.local.set({ unseen: unseen + 1 });
  badge(unseen + 1);
  if (await allowed()) await toApp("/api/games", record);
}

// The client's log templates and card tables, which the logs are read with.
async function keepClient(client) {
  const { version } = await chrome.storage.local.get("version");
  if (version === client.version) return;
  await store.tx(["inbox"], "readwrite", (s) => { s.put({ record: client }, "client"); });
  await chrome.storage.local.set({ version: client.version });
  if (await allowed()) await toApp("/api/client", client);
}

chrome.runtime.onMessage.addListener((msg, sender) => {
  if (!msg) return;
  if (msg.type === "live" && sender.tab) chrome.storage.session.set({ liveAt: msg.live ? Date.now() : 0 });
  if (msg.type === "client" && sender.tab) inTurn(() => keepClient(msg.client));
  if (msg.type === "game" && sender.tab) inTurn(() => keep(msg.record));
  if (msg.type === "seen") inTurn(() => chrome.storage.local.set({ unseen: 0 })).then(() => badge(0));
});
chrome.runtime.onInstalled.addListener(({ reason }) => { if (reason === "install") chrome.tabs.create({ url: "index.html" }); });

// ---- the cards' pictures: /card-image/<name> in the pages, from KingdomCreator the first
// time and from the browser's cache after that

let files = null; // a card's name in lower-case letters and digits -> its file
async function picture(name) {
  files ||= fetch("card-images.json").then((r) => r.json());
  const { base, cards } = await files, file = cards[name.toLowerCase().replace(/[^a-z0-9]+/g, "")];
  if (!file) return new Response("", { status: 404 });
  const cache = await caches.open("card-images"), url = base + file, had = await cache.match(url);
  if (had) return had;
  const r = await fetch(url);
  if (r.ok) await cache.put(url, r.clone());
  return r;
}
addEventListener("fetch", (e) => {
  const path = new URL(e.request.url).pathname;
  if (path.startsWith("/card-image/")) e.respondWith(picture(decodeURIComponent(path.slice(12))).catch(() => new Response("", { status: 503 })));
});
