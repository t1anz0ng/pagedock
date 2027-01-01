// Runs at a page's new address, and saves what collect.js found at an old one. If something else was
// saved here since, the person chooses. TRIP is set above this script.
(async () => {
  const text = document.getElementById('data').textContent
  const data = JSON.parse(text)
  const hash = new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(text)))
  const seen = [...hash].map(b => b.toString(16).padStart(2, '0')).join('')
  // Nothing changed there since the last visit, so there is nothing new to bring or to ask.
  if (document.cookie.split('; ').includes(TRIP.seen + '=' + seen)) data.local = data.cookies = data.databases = []
  function unpack({ roots, nodes }) {
    const made = new Array(nodes.length)
    const bytes = text => Uint8Array.from(atob(text), c => c.charCodeAt(0))
    function one(v) {
      if (!Array.isArray(v)) return v
      switch (v[0]) {
        case 'n': return Number(v[1])
        case 'u': return undefined
        case 'i': return BigInt(v[1])
      }
      const at = v[1]
      if (at in made) return made[at]
      const [type, a, b, c, d] = nodes[at]
      const put = (to, k, x) => Object.defineProperty(to, k, { value: one(x), writable: true, enumerable: true, configurable: true })
      switch (type) {
        case 'array': made[at] = new Array(a); for (const [k, x] of b) put(made[at], k, x); break
        case 'object': made[at] = {}; for (const [k, x] of a) put(made[at], k, x); break
        case 'map': made[at] = new Map(); for (const [k, x] of a) made[at].set(one(k), one(x)); break
        case 'set': made[at] = new Set(); for (const [k] of a) made[at].add(one(k)); break
        case 'date': made[at] = new Date(one(a)); break
        case 'regexp': made[at] = new RegExp(a, b); break
        case 'buffer': made[at] = bytes(a).buffer; break
        case 'view': made[at] = new window[a](one(b), c, d); break
        case 'blob': made[at] = new Blob([bytes(b)], { type: a }); break
        case 'file': made[at] = new File([bytes(b)], c, { type: a, lastModified: d }); break
        default: throw new Error('unknown type ' + type)
      }
      return made[at]
    }
    return roots.map(one)
  }
  // Everything happens in the transaction that creates the database, so it is copied whole or not at all.
  const restore = (d, exists) => new Promise((ok, no) => {
    const stores = d.stores.map(s => ({ ...s, keys: unpack(s.keys), values: unpack(s.values) }))
    if (exists) indexedDB.deleteDatabase(d.name).onerror = () => no(new Error("can't replace")) // the next request waits for it
    const r = indexedDB.open(d.name, d.version)
    r.onupgradeneeded = e => {
      if (e.oldVersion) return // it exists here by now
      try {
        for (const s of stores) {
          const store = r.result.createObjectStore(s.name, { keyPath: s.keyPath, autoIncrement: s.autoIncrement })
          for (const i of s.indexes) store.createIndex(i.name, i.keyPath, { unique: i.unique, multiEntry: i.multiEntry })
          s.values.forEach((v, i) => s.keyPath === null ? store.put(v, s.keys[i]) : store.put(v))
        }
      } catch (err) { r.transaction.abort(); no(err) }
    }
    r.onsuccess = () => { r.result.close(); ok() }
    r.onerror = () => no(r.error)
    r.onblocked = () => no(new Error('blocked'))
  })

  const choose = () => new Promise(ok => {
    document.head.insertAdjacentHTML('beforeend', '<meta name="viewport" content="width=device-width"><style>body{font:15px/1.5 system-ui,sans-serif;max-width:420px;margin:18vh auto;padding:0 20px}h1{font-size:20px}button{font:inherit;padding:6px 14px;margin:4px 8px 4px 0}</style>')
    const add = (tag, text, to = document.body) => { const e = document.createElement(tag); e.textContent = text; to.append(e); return e }
    document.title = 'Choose saved data'
    add('h1', 'This page has saved data from two addresses')
    add('p', `It also saved data at ${TRIP.from}, its address for a while. Which one do you want to use here?`)
    add('button', `Use the data from ${TRIP.from}`).onclick = () => ok(true)
    add('button', 'Keep the data that is here').onclick = () => ok(false)
  })

  let whole = true
  try {
    const here = data.databases.length ? (await indexedDB.databases()).map(d => d.name) : []
    const same = async d => { try { return JSON.stringify(await database(d.name)) === JSON.stringify(d) } catch { return false } }
    let clash = data.local.some(([k, v]) => ![null, v].includes(localStorage.getItem(k)))
    for (const d of data.databases) if (!clash && here.includes(d.name)) clash = !await same(d)
    const replace = clash && await choose()
    for (const d of data.databases) {
      const exists = here.includes(d.name)
      if (!exists || replace && !await same(d)) await restore(d, exists)
    }
    for (const [k, v] of data.local) if (replace || localStorage.getItem(k) === null) localStorage.setItem(k, v)
    const names = document.cookie.split('; ').map(c => c.split('=')[0])
    for (const c of data.cookies) if (!names.includes(c.split('=')[0])) document.cookie = c + '; path=/; max-age=31536000; SameSite=Lax'
  } catch (e) { whole = false }
  if (!whole && TRIP.stay) return location.replace(TRIP.stay + location.hash)
  await fetch(TRIP.done + '&seen=' + seen, { method: 'POST' }).catch(() => {})
  // Without cookies there is no way to remember this, so say it in the address instead.
  const to = TRIP.path + (navigator.cookieEnabled ? '' : (TRIP.path.includes('?') ? '&' : '?') + 'pagedock=kept')
  location.replace(to + location.hash)
})()
