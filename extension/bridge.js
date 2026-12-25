// Scrying Pool extension, in each of its pages: sends what the page asks of /api/ to the
// engine (engine.js), and reaches the dominion.games tab for the engine.
{
  const port = new SharedWorker("engine.js").port;
  const waiting = new Map();
  let asked = 0;
  const viaTabs = async ({ tabs, tab, method, args }) => {
    if (tabs) return { ok: (await chrome.tabs.query({ url: "https://dominion.games/*" })).map((t) => t.id) };
    // no answer: the tab was open before the extension, or it's reloading
    return (await chrome.tabs.sendMessage(tab, { scryCall: { method, args: JSON.parse(args) } }).catch(() => null)) || { gone: true };
  };
  port.onmessage = async ({ data }) => {
    if (data.call) return port.postMessage({ answer: data.call, json: JSON.stringify(await viaTabs(data).catch((e) => ({ error: e.message }))) });
    waiting.get(data.id)(new Response(data.body, { status: data.status, headers: { "Content-Type": data.type } }));
    waiting.delete(data.id);
  };
  const web = window.fetch.bind(window);
  window.fetch = (url, opts = {}) => {
    if (typeof url !== "string" || !url.startsWith("/api/")) return web(url, opts);
    return new Promise((ok) => {
      waiting.set(++asked, ok);
      port.postMessage({ id: asked, method: opts.method || "GET", path: url, body: opts.body || "" });
    });
  };
  // A link to a file the engine makes.
  addEventListener("click", async (e) => {
    const a = e.target.closest && e.target.closest('a[href^="/api/"]');
    if (!a) return;
    e.preventDefault();
    const file = document.createElement("a");
    file.href = URL.createObjectURL(await (await fetch(a.getAttribute("href"))).blob());
    file.download = a.download;
    file.click();
    setTimeout(() => URL.revokeObjectURL(file.href), 60000);
  });
}
