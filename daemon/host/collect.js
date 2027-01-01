// Runs at an address that a page had before. It copies what the page saved in this browser to the
// page's new address, and leaves the original alone. TRIP is set above this script.
(async () => {
  const maxSize = 64 << 20
  const stayCookie = 'pagedock-stay-' + TRIP.page
  const cookies = document.cookie ? document.cookie.split('; ') : []
  const stay = () => {
    document.cookie = stayCookie + '=1; path=/; max-age=34560000; SameSite=Lax'
    location.replace(TRIP.path + location.hash)
  }
  // At a page's own old port the page can simply go on, so nothing is left behind.
  const fail = () => { if (TRIP.own) { stay(); return true } }
  if (TRIP.own && (TRIP.stay || cookies.some(c => c.startsWith(stayCookie + '=')))) return stay()

  const data = { local: [], cookies: [], databases: [] }
  try {
    for (let i = 0; i < localStorage.length; i++) data.local.push([localStorage.key(i), localStorage.getItem(localStorage.key(i))])
  } catch { /* this browser keeps nothing */ }
  // Ports share cookies, so the page's own can't be told apart from the rest. It could read all of them here too.
  if (TRIP.own) data.cookies = cookies.filter(c => !c.startsWith('pagedock-'))
  try {
    if (TRIP.own) {
      if (window.caches && (await caches.keys()).length) return stay()
      if (navigator.storage && navigator.storage.getDirectory) {
        let files = false
        try { for await (const _ of (await navigator.storage.getDirectory()).keys()) { files = true; break } } catch { /* not in private windows */ }
        if (files) return stay()
      }
    }
    if (window.indexedDB) {
      for (const { name } of await indexedDB.databases()) {
        try { data.databases.push(await database(name)) } catch (e) { if (fail()) return }
      }
    }
  } catch (e) { if (fail()) return }
  let text = JSON.stringify(data)
  if (text.length > maxSize) {
    if (fail()) return
    text = JSON.stringify({ ...data, databases: [] })
  }
  const form = document.createElement('form')
  form.method = 'post'
  form.enctype = 'multipart/form-data'
  form.action = TRIP.keep + location.hash
  for (const [name, value] of [['trip', TRIP.id], ['data', text]]) {
    const field = document.createElement('textarea')
    field.name = name
    field.value = value
    form.append(field)
  }
  form.hidden = true
  document.body.append(form)
  form.submit()
})()
