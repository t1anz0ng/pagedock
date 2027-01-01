// Gives a page the data it kept on claude.ai, as it was when the page was imported.
// It can be read but not changed. Made by PageDock.
(documents => {
  const freeze = v => { if (v && typeof v === "object") { Object.values(v).forEach(freeze); Object.freeze(v) } return v };
  const fail = () => Promise.reject({ code: "invalid_argument", message: "This is a saved copy, so its data can't be changed." });
  const metadata = Object.freeze({ fromCache: false, hasPendingWrites: false });
  const snaps = new Map();
  const snap = path => {
    if (!snaps.has(path)) {
      const data = Object.hasOwn(documents, path) ? freeze(documents[path]) : undefined;
      snaps.set(path, Object.freeze({ id: path.split("/").pop(), exists: data !== undefined, data: () => data, metadata }));
    }
    return snaps.get(path);
  };
  const check = (path, rest) => {
    const parts = String(path).split("/");
    if (parts.length % 2 !== rest || parts.some(p => !/^[\w\-.~:@+]+$/.test(p))) throw new TypeError("Invalid path: " + path);
    return String(path);
  };
  const listen = (read, next) => {
    let on = true;
    Promise.resolve().then(() => { if (on) next(read()) });
    return () => { on = false };
  };
  const order = (a, b) => typeof a === typeof b ? (a < b ? -1 : a > b ? 1 : 0) : (typeof a < typeof b ? -1 : 1);
  const same = (a, b) => a === b || JSON.stringify(a) === JSON.stringify(b);
  const ops = {
    "==": same, "!=": (a, b) => !same(a, b),
    "<": (a, b) => typeof a === typeof b && a < b, "<=": (a, b) => typeof a === typeof b && a <= b,
    ">": (a, b) => typeof a === typeof b && a > b, ">=": (a, b) => typeof a === typeof b && a >= b,
    "in": (a, b) => b.some(v => same(a, v)), "not-in": (a, b) => !b.some(v => same(a, v)),
    "array-contains": (a, b) => Array.isArray(a) && a.some(v => same(v, b)),
  };
  const query = (path, filters, sort, max) => {
    const read = () => {
      let docs = Object.keys(documents).filter(k => k.startsWith(path + "/") && !k.slice(path.length + 1).includes("/")).sort().map(snap)
        .filter(d => filters.every(([field, op, value]) => d.data()[field] !== undefined && ops[op](d.data()[field], value)));
      if (sort) {
        const [field, down] = sort;
        docs.sort((a, b) => {
          const x = a.data()[field], y = b.data()[field];
          if (x === undefined || y === undefined) return (x === undefined) - (y === undefined);
          return down ? order(y, x) : order(x, y);
        });
      }
      docs = docs.slice(0, max);
      return Object.freeze({
        docs, size: docs.length, empty: !docs.length, metadata,
        docChanges: () => docs.map((doc, newIndex) => ({ type: "added", doc, oldIndex: -1, newIndex })),
      });
    };
    return {
      where: (field, op, value) => {
        if (!Object.hasOwn(ops, op)) throw new TypeError("Unknown operator: " + op);
        return query(path, [...filters, [field, op, value]], sort, max);
      },
      orderBy: (field, dir) => query(path, filters, [field, dir === "desc"], max),
      limit: n => query(path, filters, sort, n),
      get: async () => read(),
      onSnapshot: next => listen(read, next),
    };
  };
  const collection = path => ({
    ...query(check(path, 1), [], null, 1000), path,
    doc: (id = Math.random().toString(36).slice(2)) => doc(path + "/" + id),
    add: fail,
  });
  const doc = path => ({
    id: check(path, 0).split("/").pop(), path,
    get: async () => snap(path),
    onSnapshot: next => listen(() => snap(path), next),
    collection: sub => collection(path + "/" + sub),
    set: fail, update: fail, delete: fail, acquire: async () => ({ acquired: false }),
  });
  const db = Object.freeze({ doc, collection });
  window.claude = Object.freeze({ use: async name => name === "db" ? db : null });
})
