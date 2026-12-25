// Scrying Pool extension: hands each finished game to the app on this computer
// (scry web). A game the app didn't take waits here, in "queue", and goes out with
// the next game, when the browser starts or when the button is pressed.
const APP = "http://127.0.0.1:18765";

const badge = (n) => {
  chrome.action.setBadgeBackgroundColor({ color: "#8a6100" });
  chrome.action.setBadgeText({ text: n ? String(n) : "" });
};

// One change to the storage at a time, so two games can't overwrite each other.
let last = Promise.resolve();
const inTurn = (f) => (last = last.then(f, f));

// Gives the app the client's log templates and card tables, unless it has this version's.
async function sendClient() {
  const { client } = await chrome.storage.local.get("client");
  if (!client) return;
  const { versions } = await (await fetch(APP + "/api/client")).json();
  if (!versions.includes(client.version)) await fetch(APP + "/api/client", { method: "POST", headers: { "Content-Type": "text/plain" }, body: JSON.stringify(client) });
}

// Sends the waiting games. A game the app refuses stays, with the reason.
async function flush() {
  await sendClient().catch(() => {}); // first: the app reads the games with it
  const { queue = {}, unseen = 0 } = await chrome.storage.local.get(["queue", "unseen"]);
  let sent = 0;
  for (const id of Object.keys(queue)) {
    let res;
    try {
      res = await fetch(APP + "/api/games", { method: "POST", headers: { "Content-Type": "text/plain" }, body: JSON.stringify(queue[id].record) });
    } catch (e) {
      break; // the app isn't running
    }
    if (res.ok) {
      delete queue[id];
      sent++;
    } else {
      queue[id].error = (await res.json().catch(() => ({}))).error || `the app answered ${res.status}`;
    }
  }
  await chrome.storage.local.set({ queue, unseen: unseen + sent });
  badge(unseen + sent);
}

async function keep(record) {
  if (!record || !/^\d{1,12}$/.test(record.id) || typeof record.log !== "string") return;
  const { queue = {} } = await chrome.storage.local.get("queue");
  queue[record.id] = { record };
  await chrome.storage.local.set({ queue });
}

chrome.runtime.onMessage.addListener((msg, sender, sendResponse) => {
  if (!msg) return;
  if (msg.type === "live" && sender.tab) chrome.storage.session.set({ liveAt: msg.live ? Date.now() : 0 });
  if (msg.type === "client" && sender.tab) inTurn(() => chrome.storage.local.set({ client: msg.client })).then(() => inTurn(flush));
  if (msg.type === "game" && sender.tab) inTurn(() => keep(msg.record)).then(() => inTurn(flush));
  if (msg.type === "flush" && !sender.tab) { // the popup is open: what was new is seen
    inTurn(flush).then(() => chrome.storage.local.set({ unseen: 0 })).then(() => badge(0)).finally(() => sendResponse({ done: true }));
    return true;
  }
});
chrome.runtime.onStartup.addListener(() => inTurn(flush));
