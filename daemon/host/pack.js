// Comes before collect.js and keep.js: turns what a page saved into JSON.
const base64 = blob => new Promise((ok, no) => {
  const r = new FileReader()
  r.onload = () => ok(r.result.slice(r.result.indexOf(',') + 1))
  r.onerror = () => no(r.error)
  r.readAsDataURL(blob)
})
// pack turns anything IndexedDB can hold into JSON, and throws for what only this browser can keep.
// Text, numbers and so on stand for themselves. Everything else is an array that starts with its type.
async function pack(values) {
  const seen = new Map(), nodes = []
  async function one(v) {
    if (v === null || typeof v === 'string' || typeof v === 'boolean') return v
    if (typeof v === 'number') return Number.isFinite(v) && !Object.is(v, -0) ? v : ['n', Object.is(v, -0) ? '-0' : String(v)]
    if (v === undefined) return ['u']
    if (typeof v === 'bigint') return ['i', String(v)]
    if (seen.has(v)) return ['r', seen.get(v)]
    const at = nodes.push(null) - 1
    seen.set(v, at)
    const type = Object.prototype.toString.call(v).slice(8, -1)
    const pairs = async list => { const out = []; for (const [k, x] of list) out.push([await one(k), await one(x)]); return out }
    if (type === 'Array') nodes[at] = ['array', v.length, await pairs(Object.entries(v))]
    else if (type === 'Date') nodes[at] = ['date', await one(v.getTime())]
    else if (type === 'RegExp') nodes[at] = ['regexp', v.source, v.flags]
    else if (type === 'Map') nodes[at] = ['map', await pairs([...v])]
    else if (type === 'Set') nodes[at] = ['set', await pairs([...v].map(x => [x, 0]))]
    else if (type === 'ArrayBuffer') nodes[at] = ['buffer', await base64(new Blob([v]))]
    else if (ArrayBuffer.isView(v)) nodes[at] = ['view', type, await one(v.buffer), v.byteOffset, type === 'DataView' ? v.byteLength : v.length]
    else if (type === 'Blob') nodes[at] = ['blob', v.type, await base64(v)]
    else if (type === 'File') nodes[at] = ['file', v.type, await base64(v), v.name, v.lastModified]
    else if (type === 'Object' && Object.getPrototypeOf(v) === Object.prototype) nodes[at] = ['object', await pairs(Object.entries(v))]
    else throw new Error("can't copy " + type)
    return ['r', at]
  }
  const roots = []
  for (const v of values) roots.push(await one(v))
  return { roots, nodes }
}
const done = r => new Promise((ok, no) => { r.onsuccess = () => ok(r.result); r.onerror = () => no(r.error) })

async function database(name) {
  const db = await done(indexedDB.open(name))
  try {
    const out = { name, version: db.version, stores: [] }
    for (const s of db.objectStoreNames) {
      const store = db.transaction(s).objectStore(s)
      const indexes = [...store.indexNames].map(i => store.index(i))
        .map(i => ({ name: i.name, keyPath: i.keyPath, unique: i.unique, multiEntry: i.multiEntry }))
      const [keys, values] = await Promise.all([done(store.getAllKeys()), done(store.getAll())])
      out.stores.push({ name: s, keyPath: store.keyPath, autoIncrement: store.autoIncrement, indexes, keys: await pack(keys), values: await pack(values) })
    }
    return out
  } finally { db.close() }
}
