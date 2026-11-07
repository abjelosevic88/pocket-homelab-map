// README screenshots and a browser smoke test, against a demo instance
// (DEMO_DATA=true makes up five months of journeys, places, trips, photos
// and payments around Sarajevo, and a few spots, lines and views):
//
//   DATA_DIR=/tmp/map-demo DEMO_DATA=true ADMIN_EMAIL=demo@example.com ADMIN_PASSWORD=demodemo1 ADMIN_NAME=Amar PORT=18255 ./pocket-map
//   CDP=http://127.0.0.1:9346 BASE=http://127.0.0.1:18255 node scripts/screenshots.mjs   # any Chrome with remote debugging
//   SHOTS=0 … node scripts/screenshots.mjs                                                # checks only
// playwright-core comes from web/node_modules, or set PW_FROM to a package.json next to an install of it.
import { createRequire } from 'node:module'
import assert from 'node:assert/strict'

const require = createRequire(process.env.PW_FROM || new URL('../web/package.json', import.meta.url))
let pw
try { pw = require('playwright') } catch { pw = require('playwright-core') }
const { chromium } = pw
const base = process.env.BASE || 'http://127.0.0.1:18255'
const shots = process.env.SHOTS !== '0'
const only = process.env.ONLY || ''
const dir = process.env.OUT || new URL('../docs/screenshots/', import.meta.url).pathname
const browser = process.env.CDP ? await chromium.connectOverCDP(process.env.CDP) : await chromium.launch()
const errors = []

async function session({ phone = false, dark = false } = {}) {
  const ctx = await browser.newContext({
    viewport: phone ? { width: 390, height: 844 } : { width: 1440, height: 900 },
    deviceScaleFactor: phone ? 3 : 2, isMobile: phone, hasTouch: phone, colorScheme: dark ? 'dark' : 'light',
    userAgent: phone ? 'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1' : undefined,
  })
  const page = await ctx.newPage()
  page.on('pageerror', e => errors.push(`pageerror: ${e}`))
  page.on('console', m => { if (m.type() === 'error' && !/Failed to load resource|Content Security Policy/.test(m.text())) errors.push(m.text()) })
  await page.goto(base + '/login')
  const res = await page.evaluate(() => fetch('/api/v1/auth/login', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ email: 'demo@example.com', password: 'demodemo1' }) }).then(r => r.status))
  assert.equal(res, 200, 'demo sign-in')
  return { ctx, page }
}
async function go(page, path, wait = 1500) {
  await page.goto(base + path, { waitUntil: 'networkidle' })
  // headless Chrome freezes CSS fade-ins: show everything at once
  await page.addStyleTag({ content: '*, *::before, *::after { transition: none !important; animation: none !important; }' }).catch(() => {})
  await page.evaluate(() => document.fonts.ready)
  await page.waitForTimeout(wait)
}
async function shot(page, name) { if (shots && (!only || only.split(',').includes(name))) await page.screenshot({ path: dir + name + '.png' }) }
const api = async (page, path) => page.evaluate(p => fetch('/api/v1' + p).then(r => r.json()), path)

// ---- desktop ----
{
  const { ctx, page } = await session()
  await go(page, '/?period=30d', 4000)
  assert.ok(await page.locator('.lp-row').count() >= 10, 'the panel lists the layers')
  assert.ok(await page.locator('.leaflet-marker-icon').count() > 3, 'pins on the map')
  await shot(page, 'desktop-map')
  const photos = (await api(page, '/layers/photos?period=90d')).features
  const mostar = photos.find(p => p.title.includes('Mostar')) || photos[0]
  await go(page, `/?period=90d&f=${encodeURIComponent(mostar.id)}`, 3500)
  assert.ok(await page.locator('.map-card').count() === 1, 'a photo opens its card')
  await shot(page, 'desktop-photo')
  const views = await api(page, '/views')
  const mountains = views.find(v => v.name === 'Mountains')
  await go(page, `/?view=${mountains.id}`, 3500)
  const routes = (await api(page, '/layers/trails.routes')).features
  await page.goto(base + `/?view=${mountains.id}&period=all&f=${encodeURIComponent(routes[1].id)}`, { waitUntil: 'networkidle' })
  await page.waitForTimeout(3000)
  await shot(page, 'desktop-view')
  await go(page, '/timeline?period=30d', 2500)
  assert.ok((await page.content()).includes('The day on the map'), 'the timeline lists days')
  await shot(page, 'desktop-timeline')
  await go(page, '/spots', 1500)
  assert.ok((await page.content()).includes('Want to go'), 'your spots by list')
  await shot(page, 'desktop-spots')
  await go(page, '/settings/apps', 1500)
  await shot(page, 'desktop-apps')
  await ctx.close()
}

// ---- dark ----
{
  const { ctx, page } = await session({ dark: true })
  await go(page, '/?period=30d', 4000)
  await shot(page, 'desktop-dark')
  await ctx.close()
}

// ---- phone ----
{
  const { ctx, page } = await session({ phone: true })
  await go(page, '/?period=30d', 4000)
  await shot(page, 'phone-map')
  await page.locator('.map-chip').click()
  await page.waitForTimeout(800)
  await shot(page, 'phone-layers')
  await page.keyboard.press('Escape')
  const places = (await api(page, '/layers/places')).features
  await go(page, `/?period=30d&f=${encodeURIComponent(places[0].id)}`, 3000)
  await shot(page, 'phone-card')
  await go(page, '/timeline?period=7d', 2000)
  await shot(page, 'phone-timeline')
  await ctx.close()
}

await browser.close().catch(() => {})
if (errors.length) { console.error(errors.join('\n')); process.exit(1) }
console.log('ok')
