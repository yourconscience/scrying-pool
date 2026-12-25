// Scrying Pool extension: the file system the engine sees (Node's fs, as Go's
// WebAssembly build calls it), kept in IndexedDB. Sizes and times are in memory; contents
// are read when a file is opened and written when it is closed.
{
  const F = { O_RDONLY: 0, O_WRONLY: 1, O_RDWR: 2, O_CREAT: 64, O_EXCL: 128, O_TRUNC: 512, O_APPEND: 1024, O_DIRECTORY: 65536 };
  const stats = new Map(); // path -> {size, mtime}
  const dirs = new Set(["/"]);
  const fds = new Map();
  let nextFD = 10;
  const fail = (code) => Object.assign(new Error(code), { code });
  const stat = (path) => {
    const s = stats.get(path), dir = !s && dirs.has(path);
    if (!s && !dir) throw fail("ENOENT");
    const { size, mtime } = s || { size: 0, mtime: 0 };
    return { dev: 0, ino: 0, mode: dir ? 0o40755 : 0o100644, nlink: 1, uid: 0, gid: 0, rdev: 0, size, blksize: 4096, blocks: 0, atimeMs: mtime, mtimeMs: mtime, ctimeMs: mtime, isDirectory: () => dir };
  };
  const parent = (path) => path.slice(0, path.lastIndexOf("/")) || "/";
  const addDirs = (path) => { for (let d = parent(path); !dirs.has(d); d = parent(d)) dirs.add(d); };
  const get = (fd) => { const f = fds.get(fd); if (!f) throw fail("EBADF"); return f; };
  // A call as Node makes it: the last argument takes (error, result).
  const call = (fn) => (...args) => {
    const done = args.pop();
    new Promise((ok) => ok(fn(...args))).then((v) => done(null, v), (e) => done(e.code ? e : fail("EIO")));
  };
  const line = { 1: "", 2: "" };
  globalThis.fs = {
    constants: F,
    open: call(async (path, flags) => {
      const has = stats.has(path), dir = dirs.has(path), writes = flags & (F.O_WRONLY | F.O_RDWR);
      if (dir && writes) throw fail("EISDIR");
      if (!has && !dir && !(flags & F.O_CREAT)) throw fail("ENOENT");
      if (has && flags & F.O_CREAT && flags & F.O_EXCL) throw fail("EEXIST");
      const f = { path, dir, at: 0, data: new Uint8Array(0), size: 0, dirty: false };
      if (has && !(flags & F.O_TRUNC)) { f.data = await store.tx(["files"], "readonly", (s) => s.get(path)); f.size = f.data.length; }
      else if (!dir) f.dirty = true;
      if (flags & F.O_APPEND) f.at = f.size;
      fds.set(++nextFD, f);
      return nextFD;
    }),
    close: call(async (fd) => {
      const f = get(fd);
      fds.delete(fd);
      if (!f.dirty) return;
      const s = { size: f.size, mtime: Date.now() };
      await store.tx(["files", "stat"], "readwrite", (files, stat) => { files.put(f.data.slice(0, f.size), f.path); stat.put(s, f.path); });
      stats.set(f.path, s);
      addDirs(f.path);
    }),
    read: call((fd, buf, offset, length, position) => {
      const f = get(fd), at = position === null ? f.at : position, n = Math.max(0, Math.min(length, f.size - at));
      buf.set(f.data.subarray(at, at + n), offset);
      if (position === null) f.at += n;
      return n;
    }),
    writeSync(fd, buf) { // what the engine prints
      const lines = (line[fd] + new TextDecoder().decode(buf)).split("\n");
      line[fd] = lines.pop();
      for (const l of lines) console.log(l);
      return buf.length;
    },
    write: call((fd, buf, offset, length, position) => {
      if (fd <= 2) return globalThis.fs.writeSync(fd, buf);
      const f = get(fd), at = position === null ? f.at : position, end = at + length;
      if (end > f.data.length) { const d = new Uint8Array(Math.max(end, 2 * f.data.length)); d.set(f.data); f.data = d; }
      f.data.set(buf.subarray(offset, offset + length), at);
      f.size = Math.max(f.size, end);
      f.dirty = true;
      if (position === null) f.at = end;
      return length;
    }),
    stat: call(stat),
    lstat: call(stat),
    fstat: call((fd) => { const f = get(fd); return f.dir || !f.dirty ? stat(f.path) : { ...stat("/"), mode: 0o100644, size: f.size, isDirectory: () => false }; }),
    readdir: call((path) => {
      if (!dirs.has(path)) throw fail(stats.has(path) ? "ENOTDIR" : "ENOENT");
      return [...stats.keys(), ...dirs].filter((p) => p !== "/" && parent(p) === path).map((p) => p.slice(p.lastIndexOf("/") + 1));
    }),
    mkdir: call((path) => {
      if (stats.has(path) || dirs.has(path)) throw fail("EEXIST");
      if (!dirs.has(parent(path))) throw fail("ENOENT");
      dirs.add(path);
    }),
    unlink: call(async (path) => {
      if (!stats.delete(path)) throw fail("ENOENT");
      await store.tx(["files", "stat"], "readwrite", (files, stat) => { files.delete(path); stat.delete(path); });
    }),
    rename: call(async (from, to) => {
      const s = stats.get(from);
      if (!s) throw fail("ENOENT");
      const data = await store.tx(["files"], "readonly", (files) => files.get(from));
      await store.tx(["files", "stat"], "readwrite", (files, stat) => { files.put(data, to); stat.put(s, to); files.delete(from); stat.delete(from); });
      stats.set(to, s);
      stats.delete(from);
      addDirs(to);
    }),
    fsync: call(() => {}),
  };
  for (const name of ["chmod", "chown", "fchmod", "fchown", "ftruncate", "lchown", "link", "readlink", "rmdir", "symlink", "truncate", "utimes"]) globalThis.fs[name] = call(() => { throw fail("ENOSYS"); });
  globalThis.fsReady = store.entries("stat").then((all) => { for (const [path, s] of all) { stats.set(path, s); addDirs(path); } });
}
