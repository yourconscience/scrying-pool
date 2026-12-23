// Scrying Pool extension: passes each finished game, and whether a game is on, from
// page.js to background.js. Page scripts can't reach the extension's APIs; this one can.
window.addEventListener("message", (e) => {
  if (e.source !== window || !e.data) return;
  if (e.data.scrySaveLogs === "game") chrome.runtime.sendMessage({ type: "game", record: e.data.record });
  if (e.data.scrySaveLogs === "live") chrome.runtime.sendMessage({ type: "live", live: e.data.live });
});
