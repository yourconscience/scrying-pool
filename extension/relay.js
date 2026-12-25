// Scrying Pool extension, between the dominion.games page and the extension: page scripts
// can't reach the extension's APIs; this one can. It passes on each finished game, whether
// a game is on and the client's tables, and takes the engine's calls to the page (page.js).
window.addEventListener("message", (e) => {
  if (e.source !== window || !e.data) return;
  if (e.data.scrySaveLogs === "game") chrome.runtime.sendMessage({ type: "game", record: e.data.record });
  if (e.data.scrySaveLogs === "client") chrome.runtime.sendMessage({ type: "client", client: e.data.client });
  if (e.data.scrySaveLogs === "live") chrome.runtime.sendMessage({ type: "live", live: e.data.live });
  if (e.data.scryAnswer && calls.has(e.data.scryAnswer)) { calls.get(e.data.scryAnswer)(e.data.result); calls.delete(e.data.scryAnswer); }
});
const calls = new Map();
let n = 0;
chrome.runtime.onMessage.addListener((msg, sender, answer) => {
  if (!msg.scryCall) return;
  calls.set(++n, answer);
  window.postMessage({ scryCall: n, ...msg.scryCall }, location.origin);
  return true;
});
