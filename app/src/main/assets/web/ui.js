'use strict'

const $ = selector => document.querySelector(selector)
const api = window.Damda
const queue = new Map()
let audioOnly = false
let running = false
let stopping = false
let presets = []
let toastTimer
const preferences = { quality: '', video: '', audio: '', format: 'MP3', rate: '' }

function toast(message) {
  clearTimeout(toastTimer)
  $('#toast').textContent = String(message)
  $('#toast').hidden = false
  toastTimer = setTimeout(() => { $('#toast').hidden = true }, 3200)
}

function icon(button, name, label) {
  button.querySelector('use').setAttribute('href', '#' + name)
  if (label) {
    button.title = label
    button.setAttribute('aria-label', label)
  }
}

function theme(dark) {
  document.documentElement.classList.toggle('dark', dark)
  icon($('#theme'), dark ? 'sun' : 'moon', dark ? '라이트 모드' : '다크 모드')
  api.theme(dark)
  localStorage.setItem('theme', dark ? 'dark' : 'light')
}

function showFolder(folder) {
  $('#path').textContent = folder
  $('#open').title = '폴더 열기 · ' + folder
}

function formatTime(value) {
  if (!value) return ''
  const s = Math.floor(value)
  const h = Math.floor(s / 3600)
  const m = Math.floor(s / 60) % 60
  return (h ? h + ':' + String(m).padStart(2, '0') : m) + ':' + String(s % 60).padStart(2, '0')
}

function bytes(value) {
  const unit = value >= 1e9 ? 3 : value >= 1e6 ? 2 : value >= 1e3 ? 1 : 0
  return Number((value / 1000 ** unit).toFixed(1)) + ' ' + ['B', 'KB', 'MB', 'GB'][unit]
}

function videoId(text) {
  try {
    const url = new URL(text.includes('://') ? text : 'https://' + text)
    if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password || url.port) return ''
    const path = url.pathname.replace(/^\/+|\/+$/g, '').split('/')
    let id
    if (['youtu.be', 'www.youtu.be'].includes(url.hostname) && path.length === 1) id = path[0]
    if (/^(?:(?:www|m|music)\.)?youtube\.com$|^(?:www\.)?youtube-nocookie\.com$/.test(url.hostname)) {
      if (path[0] === 'watch' && path.length === 1) id = url.searchParams.get('v')
      if (['shorts', 'embed', 'live', 'v'].includes(path[0]) && path.length === 2) id = path[1]
    }
    return /^[\w-]{11}$/.test(id || '') ? id : ''
  } catch {
    return ''
  }
}

function ingest(text) {
  if (running) return
  const parts = text.trim().split(/[\s,]+/).filter(Boolean)
  const added = []
  let invalid = 0
  let duplicate = 0
  for (const part of parts) {
    const id = videoId(part)
    if (!id) { invalid++; continue }
    if (queue.has(id)) { duplicate++; continue }
    const row = $('#row').content.firstElementChild.cloneNode(true)
    const item = { id, row, state: 'reading', media: null, option: null }
    queue.set(id, item)
    added.push(item)
    row.querySelector('.remove').onclick = () => remove(item)
    row.querySelector('.retry').onclick = () => inspect(item)
    const image = row.querySelector('img')
    image.onerror = () => { image.hidden = true }
    image.src = 'https://i.ytimg.com/vi/' + id + '/mqdefault.jpg'
    $('#list').append(row)
  }
  if (!added.length && !duplicate) {
    toast('YouTube 영상 링크를 확인해 주세요.')
    $('#links').focus()
    return
  }
  $('#links').blur()
  $('#links').value = ''
  updateEntry()
  if (invalid || duplicate) {
    toast([invalid && '잘못된 링크 ' + invalid + '개', duplicate && '중복 링크 ' + duplicate + '개'].filter(Boolean).join(', ') + '를 제외했습니다.')
  }
  refresh()
  for (const item of added) inspect(item)
  if (added.length) added[0].row.scrollIntoView({ block: 'nearest' })
}

async function inspect(item) {
  if (running) return
  item.state = 'reading'
  item.error = ''
  item.media = null
  item.option = null
  renderRow(item)
  updateAction()
  try {
    item.media = await api.Inspect(item.id)
    item.state = 'ready'
  } catch (error) {
    item.state = 'failed'
    item.error = String(error)
  }
  if (queue.get(item.id) === item) refresh()
}

function remove(item, repaint = true) {
  if (running) return
  queue.delete(item.id)
  item.row.remove()
  api.Stop(item.id, true).catch(toast)
  if (!queue.size) {
    preferences.quality = ''
    preferences.video = ''
    preferences.audio = ''
  }
  if (repaint) refresh()
}

function renderRow(item) {
  const { row, media, state, option: o, progress: p } = item
  row.dataset.state = state
  row.querySelector('small').textContent = formatTime(media?.duration)
  const title = row.querySelector('strong')
  title.title = title.textContent = media?.title || 'youtu.be/' + item.id
  const desc = row.querySelector('.description')
  const track = row.querySelector('.track')
  row.querySelector('.retry').hidden = running || state !== 'failed'
  row.querySelector('.remove').disabled = running
  if (state === 'done') {
    const info = row.querySelector('.info')
    info.setAttribute('role', 'button')
    info.tabIndex = 0
    info.setAttribute('aria-label', '저장한 파일 열기 ' + item.file)
    info.onclick = () => api.openFile(item.id).catch(toast)
    info.onkeydown = e => { if (e.key === 'Enter' || e.key === ' ') info.click() }
  }
  track.hidden = !['reading', 'active'].includes(state)
  if (state === 'reading') {
    desc.textContent = '영상 정보 확인 중…'
    track.firstElementChild.style.width = ''
  } else if (state === 'failed') {
    desc.textContent = item.error
  } else if (state === 'done') {
    desc.textContent = '저장 완료  ·  ' + item.file
  } else if (state === 'active' && p) {
    desc.textContent = [p.stage, Math.floor(p.percent) + '%', p.speed && bytes(p.speed) + '/s'].filter(Boolean).join('  ·  ')
    track.firstElementChild.style.width = p.percent + '%'
  } else if (state === 'waiting') {
    desc.textContent = '대기 중'
  } else if (o) {
    const info = [o.quality, o.ext.toUpperCase(), o.video, o.audio, o.encodeVideo ? '영상 변환' :
      o.encodeAudio ? '오디오 변환' : '원본 유지', o.size && '약 ' + bytes(o.size)]
    if (media.channel && media.channel.length <= 18) info.unshift(media.channel)
    desc.textContent = info.filter(Boolean).join('  ·  ')
  } else {
    desc.textContent = '영상 트랙이 없습니다. 오디오만 저장할 수 있어요.'
  }
  desc.title = desc.textContent
}

function setMode(audio) {
  if (running) return
  audioOnly = audio
  $('#videoMode').setAttribute('aria-pressed', String(!audio))
  $('#audioMode').setAttribute('aria-pressed', String(audio))
  refresh()
}

function field(key, label, options, disabled = false) {
  const box = document.createElement('div')
  const caption = document.createElement('label')
  caption.htmlFor = 'opt-' + key
  caption.textContent = label
  const wrap = document.createElement('div')
  wrap.className = 'select'
  const select = document.createElement('select')
  select.id = caption.htmlFor
  for (const [value, title] of options) select.add(new Option(title, value))
  const preferred = preferences[key]
  if (options.some(([value]) => value === preferred)) {
    select.value = preferred
  } else if (key === 'quality' && preferred) {
    // Keep the selected height when adding a second link changes the
    // single-video menu to a batch limit or vice versa.
    const match = options.find(([value]) => parseInt(value) <= parseInt(preferred))
    if (match) select.value = match[0]
  }
  select.title = select.selectedOptions[0]?.textContent || ''
  select.disabled = disabled || running || options.length < 2
  select.onchange = () => {
    preferences[key] = select.value
    if (key === 'format') preferences.rate = ''
    if (key === 'quality') preferences.video = ''
    if (key === 'video') preferences.audio = ''
    refresh()
    $('#' + select.id).focus()
  }
  const arrow = document.createElementNS('http://www.w3.org/2000/svg', 'svg')
  arrow.innerHTML = '<use href="#arrow"></use>'
  wrap.append(select, arrow)
  box.append(caption, wrap)
  $('#choices').append(box)
  return select.value
}

const unique = array => [...new Set(array)]
const common = (groups, get) => unique(groups[0].map(get)).filter(value => groups.every(group => group.some(o => get(o) === value)))
const rateKey = o => o.encodeAudio ? o.rate : 'copy'

function audioFields(items) {
  const groups = items.length ? items.map(item => item.media.options.filter(o => !o.video)) : [presets]
  if (!groups[0].length) return
  const formats = common(groups, o => o.audio)
  const format = field('format', '오디오 코덱', formats.map(name => [name, name === 'AAC' ? 'AAC (.m4a)' : name]))
  const tracks = groups.map(group => group.filter(o => o.audio === format))
  const rates = common(tracks, rateKey)
  const choices = rates.map(key => [key, key === 'copy' ?
    (items.length === 1 ? tracks[0][0].rate : '원본 유지') : key])
  const rate = field('rate', '음질', choices)
  items.forEach((item, index) => {
    item.option = tracks[index].find(o => rateKey(o) === rate)
  })
}

function videoFields(items) {
  const groups = items.map(item => item.media.options.filter(o => o.video))
  if (groups.some(group => !group.length)) {
    const playable = items.filter((_, i) => groups[i].length)
    for (const item of items) item.option = null
    return videoFields(playable)
  }
  if (!groups.length) {
    field('quality', '화질', [['', '최고 화질']])
    field('video', '비디오 코덱', [['', '자동']])
    field('audio', '오디오 코덱', [['', '자동']])
    return
  }
  const single = items.length === 1
  // A batch uses the closest available resolution at or below the selected
  // limit. Omit a limit when an item has no stream that small.
  const heights = unique(groups.flat().map(o => parseInt(o.quality))).sort((a,b) => b-a)
  const qualityOptions = single ? unique(groups[0].map(o => o.quality)).map(q => [q, q]) :
    [['', '최고 화질'], ...heights.filter(h => groups.every(g => g.some(o => parseInt(o.quality) <= h)))
      .map(h => [String(h), '최대 ' + h + 'p'])]
  const quality = field('quality', '화질', qualityOptions)
  const tracks = groups.map(group => {
    const q = single ? quality : group.find(o => !quality || parseInt(o.quality) <= Number(quality)).quality
    return group.filter(o => o.quality === q)
  })
  const list = common(tracks, o => o.video).map(codec => {
    const converts = tracks.some(group => group.find(o => o.video === codec).encodeVideo)
    return [codec, codec + (converts ? ' (변환)' : '')]
  })
  if (!single) list.unshift(['', '자동'])
  const video = field('video', '비디오 코덱', list)
  const combinations = tracks.map(group => group.filter(o => o.video === (video || group[0].video)))
  const audioChoices = common(combinations, o => o.audio).map(codec => {
    const converts = combinations.some(group => group.find(o => o.audio === codec).encodeAudio)
    return [codec, codec + (converts ? ' (변환)' : '')]
  })
  if (!single) audioChoices.unshift(['', '자동'])
  const audio = field('audio', '오디오 코덱', audioChoices)
  items.forEach((item, i) => {
    item.option = combinations[i].find(o => !audio || audio === o.audio)
  })
}

function refresh() {
  $('#empty').hidden = !!queue.size
  $('#items').hidden = !queue.size
  $('#count').textContent = queue.size
  const items = [...queue.values()].filter(item => item.media && item.state !== 'done' && item.state !== 'failed')
  if (!running) {
    $('#choices').replaceChildren()
    if (audioOnly) audioFields(items)
    else videoFields(items)
  }
  queue.forEach(renderRow)
  updateAction()
}

function updateAction() {
  const list = [...queue.values()]
  const count = state => list.filter(item => item.state === state).length
  const done = count('done')
  const failed = count('failed')
  const loading = count('reading')
  const ready = list.filter(item => item.state === 'ready' && item.option).length
  const unsupported = list.some(item => item.state === 'ready' && !item.option)
  $('#summary').textContent = [done && done + '개 완료', failed && failed + '개 실패', loading && loading + '개 확인 중'].filter(Boolean).join(' · ')
  $('#clear').disabled = running
  $('#choose').disabled = running
  $('#links').disabled = running
  $('#paste').disabled = running
  $('#videoMode').disabled = running
  $('#audioMode').disabled = running
  if (running) document.querySelectorAll('select').forEach(el => { el.disabled = true })
  const button = $('#download')
  button.disabled = stopping || (!!loading && !running)
  button.classList.toggle('cancel', running)
  const set = (symbol, label, action) => {
    icon(button, symbol)
    button.querySelector('span').textContent = label
    button.dataset.action = action
  }
  if (running) set('stop', stopping ? '취소 중…' : '다운로드 취소' + (list.length > 1 ? '  ·  ' + done + '/' + list.length : ''), 'cancel')
  else if (loading) set('save', '영상 정보 확인 중…', 'wait')
  else if (unsupported) set('music', '오디오만 저장하기로 전환', 'audio')
  else if (ready) set('save', list.length > 1 ? ready + '개 다운로드' : '다운로드', 'start')
  else if (failed) set('retry', '실패한 항목 다시 불러오기', 'retry')
  else if (done && done === queue.size) set('folder', '저장 폴더 열기', 'open')
  else set('save', '다운로드', 'start')
}

async function start() {
  if (running) return
  const items = [...queue.values()].filter(item => item.state === 'ready' && item.option)
  if (!items.length) {
    if ($('#links').value.trim()) return ingest($('#links').value)
    toast(queue.size ? '오디오만 모드를 선택해 주세요.' : '먼저 YouTube 링크를 추가해 주세요.')
    if (!queue.size) $('#links').focus()
    return
  }
  running = true
  refresh()
  try {
    showFolder(await api.begin(items.length))
  } catch (e) {
    running = stopping = false
    refresh()
    if (e) toast(e)
    if (queuedShares.length) ingest(queuedShares.splice(0).join(' '))
    return
  }
  items[0].row.scrollIntoView({ block: 'start' })
  for (const item of items) item.state = 'waiting'
  refresh()
  // Keep waiting items local, so cancellation never starts another transfer.
  const waiting = [...items]
  const worker = async () => {
    while (waiting.length && !stopping) {
      const item = waiting.shift()
      item.state = 'active'
      item.progress = { stage: '준비 중', percent: 0 }
      renderRow(item)
      try {
        item.file = await api.Download(item.id, item.media.options.indexOf(item.option))
        item.state = 'done'
      } catch (error) {
        item.state = stopping ? 'ready' : 'failed'
        item.error = String(error)
      }
      renderRow(item)
      updateAction()
    }
  }
  await Promise.all([worker(), worker()])
  api.end().catch(toast)
  for (const item of waiting) item.state = 'ready'
  if (stopping) toast('다운로드를 취소했습니다. 완료된 파일은 그대로 유지됩니다.')
  running = stopping = false
  refresh()
  if (queuedShares.length) ingest(queuedShares.splice(0).join(' '))
}

function cancel() {
  stopping = true
  updateAction()
  queue.forEach(item => {
    if (item.state === 'active') api.Stop(item.id, false).catch(toast)
  })
}

function updateEntry() {
  const add = !!$('#links').value.trim()
  icon($('#paste'), add ? 'plus' : 'clip')
  $('#paste span').textContent = add ? '추가' : '붙여넣기'
}

async function paste() {
  if (running) return
  try {
    const value = await api.clipboard()
    if (value?.trim()) ingest(value)
    else toast('클립보드에 링크가 없습니다.')
  } catch {
    $('#links').focus()
    toast('입력란을 길게 눌러 붙여넣어 주세요.')
  }
}

async function init() {
  theme(localStorage.getItem('theme') === 'dark')
  $('#theme').onclick = () => theme(!document.documentElement.classList.contains('dark'))
  document.querySelectorAll('header button').forEach(b => { b.title = b.getAttribute('aria-label') })
  for (let i = 0; i < 90; i++) {
    const bar = document.createElement('i')
    const x = Math.abs(i - 44.5)
    bar.style.height = (5 + (Math.sin(x * 1.08) + 1.35) * (6 + 15 * Math.cos(x / 3.6) ** 2)) + 'px'
    $('#wave').append(bar)
  }
  $('#links').oninput = updateEntry
  $('#entry').onsubmit = e => {
    e.preventDefault()
    if ($('#links').value.trim()) ingest($('#links').value)
    else paste()
  }
  document.onpaste = e => {
    if (running) return
    const text = e.clipboardData.getData('text/plain')
    if (!text) return
    e.preventDefault()
    ingest(text)
  }
  document.ondragover = e => e.preventDefault()
  document.ondrop = e => {
    e.preventDefault()
    ingest(e.dataTransfer.getData('text/plain') || e.dataTransfer.getData('text/uri-list'))
  }
  $('#empty').onclick = paste
  $('#clear').onclick = () => {
    queue.forEach(item => remove(item, false))
    refresh()
  }
  $('#videoMode').onclick = () => setMode(false)
  $('#audioMode').onclick = () => setMode(true)
  $('#choose').onclick = async () => {
    try { showFolder(await api.ChooseFolder()) } catch (e) { toast(e) }
  }
  $('#open').onclick = () => api.OpenFolder().catch(toast)
  $('#download').onclick = () => {
    switch ($('#download').dataset.action) {
      case 'audio': return setMode(true)
      case 'open': return $('#open').click()
      case 'retry': return queue.forEach(item => { if (item.state === 'failed') inspect(item) })
      case 'start': return start()
      case 'cancel': return cancel()
    }
  }
  api.onProgress((id, progress) => {
    const item = queue.get(id)
    if (item?.state === 'active') {
      item.progress = progress
      renderRow(item)
    }
  })
  const [dir, choices] = await Promise.all([api.Folder(), api.Defaults()])
  showFolder(dir)
  presets = choices
  refresh()
}

const queuedShares = []
init().then(() => api.ready(value => {
  if (running) {
    queuedShares.push(value)
    toast('다운로드가 끝나면 공유한 링크를 추가합니다.')
  } else ingest(value)
})).catch(toast)
