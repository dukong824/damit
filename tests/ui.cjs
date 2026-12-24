// The same static UI as the executable, with a local stand-in for the Android
// bridge. No network or system clipboard access is needed for these tests.
const { chromium } = require('playwright')
const assert = require('node:assert/strict')
const path = require('node:path')
const fs = require('node:fs')
const output = process.env.CAPTURE_DIR

async function test() {
  const browser = await chromium.launch({ executablePath: process.env.CHROMIUM || undefined })
  try {
    const page = await browser.newPage({ viewport: { width: 390, height: 796 }, deviceScaleFactor: 1 })
    page.setDefaultTimeout(5000)
    const errors = []
    page.on('pageerror', e => errors.push(e.message))
    page.on('console', m => { if (m.type() === 'error') errors.push(m.text()) })
    await page.route('https://i.ytimg.com/**', route => route.fulfill({
      contentType: 'image/svg+xml',
      body: '<svg xmlns="http://www.w3.org/2000/svg" width="320" height="180"><rect fill="#424055" width="320" height="180"/><path d="M0 165Q130 70 320 90v100H0" fill="#f8786a"/><circle cx="94" cy="75" r="25" fill="#fdd7ad"/></svg>'
    }))
    await page.addInitScript(() => {
      const presets = [
        { audio: 'MP3', rate: '192 kbps', ext: 'mp3', encodeAudio: true },
        { audio: 'MP3', rate: '320 kbps', ext: 'mp3', encodeAudio: true },
        { audio: 'AAC', rate: '원본 · 128 kbps', ext: 'm4a', encodeAudio: false },
        { audio: 'AAC', rate: '256 kbps', ext: 'm4a', encodeAudio: true },
        { audio: 'FLAC', rate: '무손실 변환', ext: 'flac', encodeAudio: true }
      ]
      window.results = []
      window.clipboard = 'https://youtu.be/aaaaaaaaaaa\nhttps://youtube.com/shorts/bbbbbbbbbbb?si=ok https://www.youtube.com/watch?v=aaaaaaaaaaa'
      const failures = new Set()
      const active = new Map()
      const api = {
        clipboard: () => window.clipboard,
        ready() {}, theme() {}, begin: () => '다운로드 / Damda', end() {},
        Folder: async () => '다운로드 / Damda',
        Defaults: async () => presets,
        ChooseFolder: async () => '내장 저장공간 / 음악',
        OpenFolder: async () => { window.opened = true },
        Inspect: async id => {
          if (id === 'ccccccccccc' && !failures.has(id)) {
            failures.add(id)
            throw '연결에 실패했습니다.'
          }
          const options = []
          for (const quality of (id === 'bbbbbbbbbbb' ? ['720p', '360p'] : ['2160p', '1080p', '720p'])) {
            for (const video of ['H.264', 'AV1', 'H.265']) {
              for (const audio of ['AAC', 'Opus']) {
                options.push({ video, audio, quality, encodeVideo: video === 'H.265', ext: audio === 'AAC' ? 'mp4' : 'mkv', size: 17400000 })
              }
            }
          }
          return { id, title: id === 'aaaaaaaaaaa' ? '바다 위로 떠오르는 아침 해' : '가을 산책과 피아노 연주곡', channel: '영상 테스트', duration: 214, options: [...options, ...presets] }
        },
        Download: (id, index) => new Promise((resolve, reject) => {
          window.results.push([id, index])
          window.report(id, { stage: '다운로드 중', percent: 46, speed: 2541000 })
          active.set(id, { reject, timer: setTimeout(() => { active.delete(id); resolve('결과 파일.mp3') }, window.delay || 180) })
        }),
        Stop: async (id) => {
          const job = active.get(id)
          if (job) { clearTimeout(job.timer); active.delete(id); job.reject('취소') }
        }
      }
      window.Android = {
        async send(json) {
          const { op, seq, id, index, forget } = JSON.parse(json)
          const cmd = { folder: 'Folder', choose: 'ChooseFolder', open: 'OpenFolder',
            inspect:'Inspect', download:'Download', stop:'Stop', defaults:'Defaults' }[op] || op
          const reply = (type,data) => window.Damda.receive({seq,id,type,data})
          if(op === 'download') window.report = (id,p) => reply('progress',p)
          try { reply('result', await api[cmd](id,op==='download' ? index : forget)) }
          catch (error) { reply('error', String(error)) }
        }
      }
    })
    await page.route('http://127.0.0.1:3965/**', route => {
      const file = path.basename(new URL(route.request().url()).pathname)
      return route.fulfill({path: path.resolve(__dirname, '../app/src/main/assets/web', file)})
    })
    await page.goto('http://127.0.0.1:3965/index.html')
    await page.waitForSelector('#opt-quality')
    const snap = async name => {
      if (!output) return
      fs.mkdirSync(output, { recursive: true })
      await page.evaluate(() => document.fonts.ready)
      await page.mouse.move(1,1)
      await page.screenshot({ path: path.join(output, name + '.png'), animations: 'disabled' })
    }
    await snap('Home')
    await page.click('#audioMode')
    await page.selectOption('#opt-rate','320 kbps')
    await page.click('#theme')
    await snap('Audio')
    await page.click('#theme')
    await page.click('#videoMode')
    await page.click('#paste')
    await page.waitForSelector('li[data-state=ready]')
    assert.equal(await page.locator('li').count(), 2)
    await page.selectOption('#opt-quality','1080')
    assert.match(await page.locator('.description').first().textContent(), /1080p/)
    assert.match(await page.locator('.description').last().textContent(), /720p/)
    await page.selectOption('#opt-video','H.265')
    assert.match(await page.locator('.description').last().textContent(), /영상 변환/)
    await page.evaluate(() => document.querySelector('#toast').hidden = true)
    await snap('Batch')
    await page.click('#choose')
    assert.equal(await page.textContent('#path'), '내장 저장공간 / 음악')
    await page.click('#audioMode')
    assert.equal(await page.inputValue('#opt-rate'), '320 kbps')
    await page.fill('#links','https://youtube.com/watch?v=ccccccccccc')
    await page.press('#links','Enter')
    await page.waitForSelector('li[data-state=failed]')
    await page.click('button.retry:visible')
    await page.waitForSelector('li:nth-child(3)[data-state=ready]')
    await page.evaluate(() => window.delay = 10000)
    await page.click('#download')
    await page.waitForSelector('li[data-state=waiting]')
    assert.equal(await page.locator('li[data-state=active]').count(), 2)
    await snap('Progress')
    await page.click('#download')
    await page.waitForSelector('#download[data-action=start]')
    assert.equal(await page.evaluate(() => window.results.length), 2)
    await page.evaluate(() => window.delay = 90)
    await page.click('#download')
    await page.waitForSelector('#download[data-action=open]')
    assert.deepEqual(await page.evaluate(() => window.results.slice(2)), [['aaaaaaaaaaa',19],['bbbbbbbbbbb',13],['ccccccccccc',19]])
    await page.click('#download')
    assert(await page.evaluate(() => window.opened))
    await page.click('#clear')
    await page.waitForSelector('#empty')
    await page.click('#videoMode')
    await page.fill('#links','https://youtu.be/aaaaaaaaaaa')
    await page.press('#links','Enter')
    await page.waitForSelector('li[data-state=ready]')
    await page.selectOption('#opt-quality','720p')
    await page.selectOption('#opt-video','AV1')
    assert.match(await page.textContent('.description'), /720p.*AV1/)
    await page.click('.remove')
    await page.evaluate(() => document.querySelector('#toast').hidden = true)
    await page.evaluate(() => window.Damda.receive({type:'shared',data:'https://youtu.be/aaaaaaaaaaa'}))
    await page.waitForSelector('li[data-state=ready]')
    assert.equal(await page.locator('li').count(), 1)
    await page.click('#clear')
    for (const [width,height] of [[320,540],[360,668],[393,800],[432,935],[812,365],[720,706]]) {
      await page.setViewportSize({width,height})
      assert.equal(await page.evaluate(() => document.querySelector('main').scrollWidth),width)
      assert(await page.locator('#download').isVisible())
    }
    await page.setViewportSize({width:360,height:640})
    await snap('Compact')
    await page.setViewportSize({width:900,height:800})
    await snap('Large')
    assert.deepEqual(errors,[])
    console.log('UI tests passed')
  } finally {
    await browser.close()
  }
}
test().catch(e => { console.error(e); process.exitCode = 1 })
