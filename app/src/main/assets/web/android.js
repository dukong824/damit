'use strict'

// Only the packaged page can issue these calls. No raw paths or executable
// arguments are provided by the page.
window.Damda = (() => {
  let next = 0
  const pending = new Map()
  let progress, shared
  function invoke(op, args = {}) {
    const seq = ++next
    return new Promise((resolve, reject) => {
      pending.set(seq, {resolve, reject})
      try { window.Android.send(JSON.stringify({seq, op, ...args})) }
      catch (error) { pending.delete(seq); reject(error) }
    })
  }
  function receive(reply) {
    const {seq, type, data, id} = reply
    if (type === 'progress') return progress?.(id, data)
    if (type === 'shared') return shared?.(data)
    if (type === 'cancel') {
      const button = document.querySelector('#download')
      if (button.dataset.action === 'cancel') button.click()
      return
    }
    const request = pending.get(seq)
    if (!request) return
    pending.delete(seq)
    if (type === 'error') request.reject(data)
    else request.resolve(data)
  }
  return {
    receive,
    Inspect: id => invoke('inspect', {id}),
    Download: (id,index) => invoke('download', {id,index}),
    Defaults: () => invoke('defaults'),
    Stop: (id,forget) => invoke('stop', {id,forget}),
    Folder: () => invoke('folder'),
    OpenFolder: () => invoke('open'),
    ChooseFolder: () => invoke('choose'),
    clipboard: () => invoke('clipboard'),
    openFile: id => invoke('file', {id}),
    onProgress: callback => { progress = callback },
    ready: callback => { shared = callback; return invoke('ready') },
    theme: dark => invoke('theme', {dark}),
    begin: total => invoke('begin', {total}),
    end: () => invoke('end')
  }
})()
