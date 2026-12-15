#!/usr/bin/env node
/* 财务域界面检查：4K / 移动端。
 * 前置：Chrome 需以 --remote-debugging-port=9223 --headless=new 启动。
 * 用法见 docs/testing/finance-uat/README.md。
 */
const fs = require('fs')
const path = require('path')

function arg(name, def) {
  const i = process.argv.indexOf('--' + name)
  return i >= 0 && process.argv[i + 1] ? process.argv[i + 1] : def
}

const BASE = arg('base', 'http://127.0.0.1:3000')
const API = arg('api', 'http://localhost:29090')
const USER = arg('user', 'uat_admin')
const PASS = arg('pass', 'Test123456')
const WIDTH = Number(arg('width', '3840'))
const HEIGHT = Number(arg('height', '2160'))
const MODE = arg('mode', 'full')
const OUT = arg('out', path.join(process.env.TEMP || '.', 'opencode', 'ui-uat'))
const CDP = 'http://127.0.0.1:' + arg('cdp-port', '9223')
const DPR = Number(arg('dpr', '1'))
fs.mkdirSync(OUT, { recursive: true })

const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

async function http(method, url) {
  const r = await fetch(CDP + url, { method })
  return r.json()
}

async function main() {
  const target = await http('PUT', '/json/new?about:blank')
  const ws = new WebSocket(target.webSocketDebuggerUrl)
  await new Promise((resolve, reject) => {
    ws.onopen = resolve
    ws.onerror = reject
  })

  let seq = 0
  const pending = new Map()
  let errors = []
  ws.onmessage = (ev) => {
    const msg = JSON.parse(ev.data)
    if (msg.id && pending.has(msg.id)) {
      const { resolve, reject } = pending.get(msg.id)
      pending.delete(msg.id)
      if (msg.error) reject(new Error(JSON.stringify(msg.error)))
      else resolve(msg.result)
      return
    }
    if (msg.method === 'Runtime.consoleAPICalled' && msg.params.type === 'error') {
      errors.push(msg.params.args.map((a) => a.value ?? a.description ?? '').join(' '))
    }
    if (msg.method === 'Runtime.exceptionThrown') {
      const d = msg.params.exceptionDetails
      errors.push(d.exception?.description || d.text || 'exception')
    }
    if (msg.method === 'Log.entryAdded' && msg.params.entry.level === 'error') {
      errors.push(msg.params.entry.text)
    }
  }

  const send = (method, params = {}) =>
    new Promise((resolve, reject) => {
      const id = ++seq
      pending.set(id, { resolve, reject })
      ws.send(JSON.stringify({ id, method, params }))
      setTimeout(() => {
        if (pending.has(id)) {
          pending.delete(id)
          reject(new Error('CDP timeout: ' + method))
        }
      }, 45000)
    })

  const evaluate = async (expression) => {
    const r = await send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true })
    if (r.exceptionDetails) throw new Error(r.exceptionDetails.text + ' ' + (r.exceptionDetails.exception?.description || ''))
    return r.result?.value
  }

  const shot = async (name) => {
    const r = await send('Page.captureScreenshot', { format: 'png' })
    const file = path.join(OUT, name + '.png')
    fs.writeFileSync(file, Buffer.from(r.data, 'base64'))
    return file
  }

  await send('Page.enable')
  await send('Runtime.enable')
  await send('Log.enable')
  await send('Emulation.setDeviceMetricsOverride', {
    width: WIDTH,
    height: HEIGHT,
    deviceScaleFactor: DPR,
    mobile: WIDTH < 800,
  })

  const login = await (
    await fetch(API.replace(/\/$/, '') + '/api/v1/auth/login', {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ username: USER, password: PASS }),
    })
  ).json()
  if (!login.data || !login.data.access_token) {
    throw new Error('登录失败: ' + JSON.stringify(login))
  }
  const token = login.data.access_token
  const refresh = login.data.refresh_token

  await send('Page.navigate', { url: BASE + '/' })
  await sleep(2000)
  await evaluate(`localStorage.setItem('go_admin_access_token', ${JSON.stringify(token)});
    localStorage.setItem('go_admin_refresh_token', ${JSON.stringify(refresh)});
    localStorage.setItem('go_admin_user', JSON.stringify({id:${Number(login.data.user_id) || 0},username:${JSON.stringify(USER)}})); true`)

  const metricsScript = `(() => {
    const w = innerWidth
    const bad = []
    for (const el of document.querySelectorAll('body *')) {
      const r = el.getBoundingClientRect()
      if (r.width > 2 && r.height > 2 && r.right > w + 20) {
        bad.push({ tag: el.tagName, cls: String(el.className || '').slice(0, 70), right: Math.round(r.right) })
      }
    }
    return {
      w, h: innerHeight, dpr: devicePixelRatio,
      docW: document.documentElement.scrollWidth,
      bodyW: document.body.scrollWidth,
      overflow: bad.slice(0, 8),
      text: document.body.innerText.slice(0, 120).replace(/\\s+/g, ' '),
    }
  })()`

  const results = []
  async function inspect(name, url) {
    errors = []
    await send('Page.navigate', { url })
    await sleep(3500)
    const metrics = await evaluate(metricsScript)
    const file = await shot(name.replace(/[\\/:*?"<>|]/g, '_'))
    results.push({
      name,
      url,
      viewport: `${metrics.w}x${metrics.h} dpr=${metrics.dpr}`,
      docWidth: metrics.docW,
      pageOverflow: metrics.docW > metrics.w + 1,
      overflow: metrics.overflow.length,
      overflowSample: metrics.overflow.slice(0, 3),
      errors: [...new Set(errors)].slice(0, 8),
      text: metrics.text,
      screenshot: file,
    })
  }

  await inspect('00-asset', BASE + '/modules/zzz/asset')

  if (MODE === 'full') {
    const assetTabs = await evaluate(`[...document.querySelectorAll('[role=tab]')].map((x) => x.textContent.trim()).filter(Boolean)`)
    for (const tab of assetTabs) {
      errors = []
      const clicked = await evaluate(`(() => {
        const t = [...document.querySelectorAll('[role=tab]')].find((x) => x.textContent.trim() === ${JSON.stringify(tab)})
        if (!t) return false
        t.click(); return true
      })()`)
      await sleep(1500)
      const metrics = await evaluate(metricsScript)
      const file = await shot('asset-' + String(assetTabs.indexOf(tab) + 1).padStart(2, '0'))
      results.push({
        name: '资产-' + tab,
        clicked,
        viewport: `${metrics.w}x${metrics.h} dpr=${metrics.dpr}`,
        docWidth: metrics.docW,
        pageOverflow: metrics.docW > metrics.w + 1,
        overflow: metrics.overflow.length,
        overflowSample: metrics.overflow.slice(0, 3),
        errors: [...new Set(errors)].slice(0, 8),
        text: metrics.text,
        screenshot: file,
      })
    }
    const iaTabs = [
      ['总览', 'overview'],
      ['持仓', 'positions'],
      ['买卖建议', 'advice'],
      ['账户', 'accounts'],
      ['标的', 'assets'],
      ['资产配置', 'allocations'],
      ['交易记录', 'transactions'],
      ['资金与费用', 'cash-fees'],
      ['定投计划', 'dca'],
      ['收益与风险', 'performance'],
      ['交易与费用', 'trade-reports'],
      ['汇率', 'fx-rates'],
      ['价格告警', 'alerts'],
      ['选股与指数', 'market-tools'],
      ['数据与任务', 'data-tools'],
    ]
    for (const [name, tab] of iaTabs) {
      await inspect('ia-' + name, BASE + '/modules/zzz/ia?tab=' + tab)
    }
  }

  fs.writeFileSync(path.join(OUT, 'result.json'), JSON.stringify(results, null, 2))
  console.log(JSON.stringify(results, null, 2))

  const bad = results.filter((r) => r.pageOverflow || r.errors.length > 0)
  if (bad.length > 0) {
    console.error(`FAIL ${bad.length} 个页面存在页面级横向溢出或控制台错误`)
    process.exit(1)
  }
  const notes = results.filter((r) => r.overflow > 0).length
  console.log(`PASS ${results.length} 个页面，视口 ${WIDTH}x${HEIGHT} dpr=${DPR}；页面级横向溢出 0，控制台错误 0；${notes} 个页面含可滚动/裁切元素（见 result.json）`)
  ws.close()
}

main().catch((e) => {
  console.error('FATAL', e)
  process.exit(1)
})
