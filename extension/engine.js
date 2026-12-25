// Scrying Pool extension: the engine, one for all its pages. A shared worker that runs
// scry (Go, compiled to engine.wasm) and answers what the pages ask of /api/. It can't
// reach the browser's tabs, so the page that asked last does that for it (bridge.js).
importScripts("build.js", "store.js", "fs.js", "wasm_exec.js");

const started = (async () => {
  await fsReady;
  const go = new Go();
  go.env = { XDG_CONFIG_HOME: "/", HOME: "/", SCRY_BUILD };
  const ready = new Promise((ok) => { globalThis.scryReady = ok; });
  const { instance } = await WebAssembly.instantiateStreaming(fetch("engine.wasm"), go.importObject);
  go.run(instance).then(() => { console.error("the engine stopped"); close(); });
  await ready;
})();

const ask = (method, path, body) => new Promise((ok) => scryRequest(method, path, body, (status, type, text) => ok({ status, type, body: text })));

// Takes in the finished games and the client's tables that background.js kept. A game
// the engine refuses stays, with the reason.
let last = Promise.resolve();
const takeIn = () => (last = last.catch(() => {}).then(async () => {
  const entries = await store.entries("inbox");
  entries.sort(([a], [b]) => (b === "client") - (a === "client")); // first: the games are read with it
  for (const [key, item] of entries) {
    const r = await ask("POST", key === "client" ? "/api/client" : "/api/games", JSON.stringify(item.record));
    await store.tx(["inbox"], "readwrite", (s) => (r.status === 200 ? s.delete(key) : s.put({ ...item, error: JSON.parse(r.body).error }, key)));
  }
}));

// ---- the browser's tabs, through a page

let page = null; // the port of the page that asked last
let calls = 0;
const waiting = new Map();
const viaPage = (msg, done) => {
  waiting.set(++calls, done);
  page.postMessage({ ...msg, call: calls });
};
globalThis.scryTabs = (done) => viaPage({ tabs: true }, done);
globalThis.scryTab = (tab, method, args, done) => viaPage({ tab, method, args }, done);

onconnect = ({ ports: [port] }) => {
  port.onmessage = async ({ data }) => {
    page = port;
    if (data.answer) {
      const done = waiting.get(data.answer);
      waiting.delete(data.answer);
      return done && done(data.json);
    }
    try {
      await started;
      await takeIn();
      port.postMessage({ id: data.id, ...(await ask(data.method, data.path, data.body)) });
    } catch (e) {
      port.postMessage({ id: data.id, status: 500, type: "application/json", body: JSON.stringify({ error: "Scrying Pool's engine didn't start: " + e.message }) });
    }
  };
};
