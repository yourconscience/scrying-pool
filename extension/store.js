// Scrying Pool extension: its storage, an IndexedDB database shared by the background
// script and the engine. "files" and "stat" are the engine's files (fs.js); "inbox" has
// the finished games and the client's tables until the engine takes them.
const store = {
  open() {
    return (this.db ||= new Promise((ok, fail) => {
      const r = indexedDB.open("scrying-pool", 1);
      r.onupgradeneeded = () => { for (const name of ["files", "stat", "inbox"]) r.result.createObjectStore(name); };
      r.onsuccess = () => ok(r.result);
      r.onerror = () => fail(r.error);
    }));
  },
  // Runs fn(...stores) in one transaction; resolves with its request's result once all is written.
  async tx(names, mode, fn) {
    const db = await this.open();
    return new Promise((ok, fail) => {
      const t = db.transaction(names, mode), req = fn(...names.map((n) => t.objectStore(n)));
      t.oncomplete = () => ok(req && req.result);
      t.onerror = t.onabort = () => fail(t.error);
    });
  },
  // [[key, value]] of a small store.
  async entries(name) {
    const keys = await this.tx([name], "readonly", (s) => s.getAllKeys()), values = await this.tx([name], "readonly", (s) => s.getAll());
    return keys.map((k, i) => [k, values[i]]);
  },
};
