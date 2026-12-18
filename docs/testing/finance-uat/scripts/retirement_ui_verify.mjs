// 退休前端 7 页签真实页面回归（本地 dev 后端+前端+Chrome CDP；管理员与 viewer × 390/1366/3840）
// 用法: RET_APP_BASE=http://127.0.0.1:3000 RET_API_BASE=http://127.0.0.1:29090/api/v1 CDP_URL=http://127.0.0.1:9223 node docs/testing/finance-uat/scripts/retirement_ui_verify.mjs
import fs from 'node:fs'
import path from 'node:path'

const BASE = process.env.RET_APP_BASE || 'http://127.0.0.1:3000'
const API = process.env.RET_API_BASE || 'http://127.0.0.1:29090/api/v1'
const CDP = process.env.CDP_URL || 'http://127.0.0.1:9223'
const OUT = path.join(process.cwd(), '.tmp', 'retire-ui-verify')
fs.mkdirSync(OUT, { recursive: true })
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
const ts = Date.now().toString().slice(-7)
const prefix = 'UATPROD-RETIRE-UI-' + ts
const viewerName = 'UATPROD-VIEWER-RET-' + ts
const viewerPass = 'Viewer@Test2026!'
const result = { ts, admin: {}, viewer: {}, cleanup: [] }

function assert(cond, msg, detail) {
  if (!cond) throw new Error('ASSERT: ' + msg + (detail ? ' :: ' + JSON.stringify(detail) : ''))
}

async function api(pathname, { method = 'GET', token, body } = {}) {
  const headers = { 'Content-Type': 'application/json' }
  if (token) headers.Authorization = 'Bearer ' + token
  const res = await fetch(API + pathname, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) })
  const text = await res.text()
  let json = null
  try { json = text ? JSON.parse(text) : null } catch {}
  return { status: res.status, json, text }
}

async function cleanupPlans(token) {
  const r = await api('/zzz-asset/retirement/plans', { token })
  for (const p of (r.json?.data || [])) {
    if (p.name?.startsWith('UATPROD-RETIRE-UI-')) {
      const d = await api(`/zzz-asset/retirement/plans/${p.id}`, { method: 'DELETE', token })
      result.cleanup.push({ plan: p.id, status: d.status })
    }
  }
}

const adminLogin = await api('/auth/login', {
  method: 'POST', body: { username: 'uat_admin', password: 'Test123456' },
})
assert(adminLogin.status === 200 && adminLogin.json?.data?.access_token, 'admin login failed', adminLogin.text.slice(0, 300))
const adminToken = adminLogin.json.data.access_token

// 查找默认主体
const subjRes = await api('/zzz-asset/subjects', { token: adminToken })
const subject = (subjRes.json?.data || []).find((s) => s.name === '默认主体') || subjRes.json?.data?.[0]
assert(subject?.id, 'default subject missing', subjRes.text.slice(0, 300))
const subjectID = subject.id

await cleanupPlans(adminToken)

// 准备 8 个月账本支出与一个 CNY 账户，供基线派生/采用测试
let seedAccountID = 0
const journalIDs = []
let viewerID = 0
const now = new Date()
const createAccount = await api('/zzz-asset/accounts', {
  method: 'POST', token: adminToken,
  body: {
    name: prefix + '-ACCOUNT', account_type: 'bank_card', institution: 'UATPROD', currency: 'CNY',
    balance: 100000, include_in_assets: true, liquidity_class: 'liquid', asset_class: 'cash',
    subject_id: subjectID, ownership: 'own', include_in_stats: true, share_scope: 'private',
    status: 'active', note: prefix,
  },
})
assert(createAccount.status === 200 && createAccount.json?.data?.id, 'seed account failed', createAccount.text.slice(0, 300))
seedAccountID = createAccount.json.data.id

const accs = await api('/zzz-asset/accounts?page=1&page_size=100', { token: adminToken })
const expenseAcc = (accs.json?.data || []).find((a) => a.account_type === 'expense')
assert(expenseAcc?.id, 'expense account missing')
for (let i = 7; i >= 0; i--) {
  const d = new Date(now.getFullYear(), now.getMonth() - i, 1)
  const ym = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`
  const jr = await api('/zzz-asset/journals', {
    method: 'POST', token: adminToken,
    body: {
      subject_id: subjectID, entry_type: 'expense', occurred_at: `${ym}-15 12:00:00`,
      note: prefix + ' living ' + ym, source: 'manual', external_id: prefix + '-J-' + ym,
      postings: [
        { account_id: expenseAcc.id, amount: '4000.0000', currency: 'CNY', memo: '生活费' },
        { account_id: seedAccountID, amount: '-4000.0000', currency: 'CNY', memo: '生活费' },
      ],
    },
  })
  assert(jr.status === 200 && jr.json?.data?.id, 'seed journal failed ' + ym, jr.text.slice(0, 300))
  journalIDs.push(jr.json.data.id)
}

// 创建 viewer 用户并加入主体，用于验证详情态写按钮隐藏
const vCreate = await api('/auth/users', {
  method: 'POST', token: adminToken,
  body: { username: viewerName, password: viewerPass, nickname: 'UATPROD 退休只读' },
})
assert(vCreate.status === 200 && vCreate.json?.data?.id, 'create viewer failed', vCreate.text.slice(0, 300))
viewerID = vCreate.json.data.id
const vRole = await api(`/auth/users/${viewerID}/roles`, { method: 'PUT', token: adminToken, body: { roles: ['viewer'] } })
assert(vRole.status === 200, 'assign viewer role failed', vRole.text.slice(0, 300))
const vMember = await api(`/zzz-asset/subjects/${subjectID}/members`, {
  method: 'POST', token: adminToken, body: { user_id: viewerID, role: 'viewer' },
})
assert(vMember.status === 200, 'add viewer subject member failed', vMember.text.slice(0, 300))

const viewerLogin = await api('/auth/login', { method: 'POST', body: { username: viewerName, password: viewerPass } })
assert(viewerLogin.status === 200 && viewerLogin.json?.data?.access_token, 'viewer login failed', viewerLogin.text.slice(0, 300))
const viewerToken = viewerLogin.json.data.access_token
const viewerUserID = Number(viewerLogin.json.data.user_id) || viewerID

// CDP 连接
const target = await (await fetch(CDP + '/json/new?about:blank', { method: 'PUT' })).json()
const ws = new WebSocket(target.webSocketDebuggerUrl)
await new Promise((resolve, reject) => { ws.onopen = resolve; ws.onerror = reject })
let seq = 0
const pending = new Map()
let consoleErrors = []
let apiErrors = []
let responses = []
ws.onmessage = (ev) => {
  const msg = JSON.parse(ev.data)
  if (msg.id && pending.has(msg.id)) {
    const { resolve, reject } = pending.get(msg.id)
    pending.delete(msg.id)
    if (msg.error) reject(new Error(JSON.stringify(msg.error))); else resolve(msg.result)
    return
  }
  if (msg.method === 'Runtime.consoleAPICalled' && msg.params.type === 'error') {
    consoleErrors.push(msg.params.args.map((a) => a.value ?? a.description ?? '').join(' '))
  }
  if (msg.method === 'Runtime.exceptionThrown') {
    const d = msg.params.exceptionDetails
    consoleErrors.push(d.exception?.description || d.text || 'exception')
  }
  if (msg.method === 'Log.entryAdded' && msg.params.entry.level === 'error') {
    consoleErrors.push(msg.params.entry.text)
  }
  if (msg.method === 'Network.responseReceived') {
    const url = msg.params.response.url
    if (url.includes('/api/v1/')) {
      responses.push({ url, status: msg.params.response.status, ts: Date.now() })
      if (msg.params.response.status >= 400) apiErrors.push(`${msg.params.response.status} ${url}`)
    }
  }
}
const send = (method, params = {}) => new Promise((resolve, reject) => {
  const id = ++seq
  pending.set(id, { resolve, reject })
  ws.send(JSON.stringify({ id, method, params }))
  setTimeout(() => { if (pending.has(id)) { pending.delete(id); reject(new Error('CDP timeout ' + method)) } }, 45000)
})
const evaluate = async (expression) => {
  const r = await send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true })
  if (r.exceptionDetails) throw new Error(r.exceptionDetails.text + ' ' + (r.exceptionDetails.exception?.description || ''))
  return r.result?.value
}
const navigate = async (url) => {
  await send('Page.navigate', { url })
  await sleep(1200)
}
const waitFor = async (fn, timeout = 20000, label = 'condition') => {
  const start = Date.now()
  let last
  while (Date.now() - start < timeout) {
    try { last = await fn(); if (last) return last } catch (e) { last = String(e) }
    await sleep(250)
  }
  throw new Error('waitFor timeout: ' + label + ' last=' + JSON.stringify(last))
}
const bodyText = () => evaluate('document.body.innerText')
const waitText = (text, timeout = 20000) => waitFor(async () => (await bodyText()).includes(text), timeout, 'text: ' + text)
const visibleButtonTexts = () => evaluate(`(() => [...document.querySelectorAll('button')]
  .filter((b) => { const r = b.getBoundingClientRect(); return r.width > 0 && r.height > 0; })
  .map((b) => (b.innerText || '').trim()).filter(Boolean))()`)
const clickText = async (text) => {
  for (let attempt = 0; attempt < 30; attempt++) {
    const ok = await evaluate(`(() => {
      const els = [...document.querySelectorAll('button')].filter((b) => {
        const r = b.getBoundingClientRect();
        return r.width > 0 && r.height > 0 && (b.innerText || '').trim() === ${JSON.stringify(text)} && !b.disabled;
      });
      if (!els.length) return false;
      els[0].click();
      return true;
    })()`)
    if (ok) return
    await sleep(200)
  }
  assert(false, 'button not clickable: ' + text, await visibleButtonTexts())
}
const clickTab = async (label) => {
  const ok = await evaluate(`(() => {
    const els = [...document.querySelectorAll('.rt-tab')].filter((b) => (b.innerText || '').trim() === ${JSON.stringify(label)});
    if (!els.length) return false;
    els[0].click();
    return true;
  })()`)
  assert(ok, 'tab not clickable: ' + label)
  await sleep(300)
}
const setInputByLabel = async (labelText, value) => {
  const ok = await evaluate(`(() => {
    const labels = [...document.querySelectorAll('label')].filter((l) => (l.innerText || '').includes(${JSON.stringify(labelText)}));
    const input = labels.map((l) => l.querySelector('input')).find(Boolean);
    if (!input) return false;
    const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set;
    setter.call(input, ${JSON.stringify(value)});
    input.dispatchEvent(new Event('input', { bubbles: true }));
    input.dispatchEvent(new Event('change', { bubbles: true }));
    return true;
  })()`)
  assert(ok, 'input not found: ' + labelText)
}
const metrics = () => evaluate(`(() => {
  const w = innerWidth;
  const bad = [];
  const scrollable = (el) => {
    let p = el.parentElement;
    while (p && p !== document.body) {
      const cs = getComputedStyle(p);
      if (/(auto|scroll|hidden)/.test(cs.overflowX)) return true;
      p = p.parentElement;
    }
    return false;
  };
  for (const el of document.querySelectorAll('body *')) {
    const r = el.getBoundingClientRect();
    if (r.width > 2 && r.height > 2 && r.right > w + 20 && !scrollable(el)) {
      bad.push({ tag: el.tagName, cls: String(el.className || '').slice(0, 60), right: Math.round(r.right) });
      if (bad.length >= 8) break;
    }
  }
  const page = document.querySelector('.rt-page')?.getBoundingClientRect();
  return {
    w, docW: document.documentElement.scrollWidth,
    pageOverflow: document.documentElement.scrollWidth > w + 1,
    pageRight: page ? Math.round(page.right) : null,
    overflow: bad,
  };
})()`)
const screenshot = async (name) => {
  const shot = await send('Page.captureScreenshot', { format: 'png' })
  fs.writeFileSync(path.join(OUT, name), Buffer.from(shot.data, 'base64'))
}
const setViewport = async (vp) => {
  await send('Emulation.setDeviceMetricsOverride', { width: vp.w, height: vp.h, deviceScaleFactor: 1, mobile: vp.w < 800 })
}
const injectAuth = async (token, refresh, userID, username) => {
  await navigate(BASE + '/')
  const ok = await evaluate(`localStorage.setItem('go_admin_access_token', ${JSON.stringify(token)});
    localStorage.setItem('go_admin_refresh_token', ${JSON.stringify(refresh || '')});
    localStorage.setItem('go_admin_user', ${JSON.stringify(JSON.stringify({ id: userID, username }))}); true`)
  assert(ok, 'inject auth failed')
}

async function adminViewport(vp) {
  await cleanupPlans(adminToken)
  await setViewport(vp)
  await injectAuth(adminToken, adminLogin.json.data.refresh_token, Number(adminLogin.json.data.user_id) || 19, 'uat_admin')
  consoleErrors = []; apiErrors = []; responses = []
  await navigate(BASE + '/modules/zzz/asset?tab=retirement')
  await waitText('退休规划', 20000)
  await waitText('暂无退休方案', 20000)
  const planName = prefix + '-' + vp.tag

  const step = { vp, tabs: {}, actionErrors: [] }
  // 空态默认无写权限限制管理员可见创建按钮
  const emptyButtons = await visibleButtonTexts()
  assert(emptyButtons.includes('创建示例方案'), 'admin empty create button missing', emptyButtons)
  await clickText('创建示例方案')
  await waitText('保存方案参数')
  await setInputByLabel('方案名称', planName)
  await clickText('保存方案参数')
  // 保存后会创建并自动模拟；切到概览等待结果渲染
  await waitFor(async () => (await evaluate(`(() => [...document.querySelectorAll('select option')].some((o) => o.textContent === ${JSON.stringify(planName)}))()`)), 20000, 'plan option exists')
  await clickTab('概览')
  await waitText('蒙特卡洛成功率（非保证）', 30000)
  let text = await bodyText()
  for (const s of ['退休规划', '风险门禁', '蒙特卡洛成功率', '流动本金', 'FI 总门槛']) assert(text.includes(s), 'overview missing ' + s)
  step.tabs.overview = await metrics()
  await screenshot(`${vp.tag}-01-overview.png`)

  // 方案与数据源：派生基线并采用事件/资产关联
  await clickTab('方案与数据源')
  await waitText('派生 12 个月基线')
  responses = []
  await clickText('派生 12 个月基线')
  await waitFor(async () => responses.some((r) => r.url.includes('/derive-baseline') && r.status === 200), 20000, 'derive-baseline 200')
  await sleep(800)
  text = await bodyText()
  if (!text.includes('账本支出基线')) {
    console.log('DEBUG plan tab text:', text.slice(0, 2500))
    console.log('DEBUG responses:', responses.filter((r) => r.url.includes('retirement')))
    console.log('DEBUG consoleErrors:', [...new Set(consoleErrors)])
    console.log('DEBUG apiErrors:', [...new Set(apiErrors)])
  }
  await waitText('账本支出基线', 10000)
  await waitText('数据质量', 10000)
  text = await bodyText()
  assert(text.includes('采用并写入事件'), 'adopt expense button missing')
  responses = []
  await clickText('采用并写入事件')
  await waitFor(async () => responses.some((r) => r.url.includes('/events') && r.status === 200), 20000, 'events save 200')
  await waitFor(async () => responses.some((r) => r.url.includes('/simulate') && r.status === 200), 20000, 'events simulate 200')
  await sleep(400)
  responses = []
  await clickText('采用并写入资产关联')
  await waitFor(async () => responses.some((r) => r.url.includes('/asset-links') && r.status === 200), 20000, 'asset-links save 200')
  await waitFor(async () => responses.some((r) => r.url.includes('/simulate') && r.status === 200), 20000, 'links simulate 200')
  await sleep(400)
  step.tabs.plan = await metrics()
  await screenshot(`${vp.tag}-02-plan-baseline.png`)

  // 阶段与收支
  await clickTab('阶段与收支')
  await waitText('保存阶段')
  text = await bodyText()
  for (const s of ['现职', '新增阶段']) assert(text.includes(s), 'stages missing ' + s)
  step.tabs.stages = await metrics()
  await screenshot(`${vp.tag}-03-stages.png`)

  // 延迟福利
  await clickTab('延迟福利')
  await waitText('延迟福利')
  text = await bodyText()
  for (const s of ['新增福利', '保存延迟福利']) assert(text.includes(s), 'benefits missing ' + s)
  step.tabs.benefits = await metrics()
  await screenshot(`${vp.tag}-04-benefits.png`)

  // 资产与事件
  await clickTab('资产与事件')
  await waitText('保存事件')
  text = await bodyText()
  for (const s of ['保存资产关联', '新增关联', '新增事件']) assert(text.includes(s), 'assets missing ' + s)
  step.tabs.assets = await metrics()
  await screenshot(`${vp.tag}-05-assets-events.png`)

  // 情景对比
  await clickTab('情景对比')
  await waitText('保存情景')
  text = await bodyText()
  for (const s of ['保守', '基准', '乐观', '压力']) assert(text.includes(s), 'scenarios missing ' + s)
  step.tabs.scenarios = await metrics()
  await screenshot(`${vp.tag}-06-scenarios.png`)

  // 风险与记录：保存快照、刷新、查看摘要；导出 CSV/JSON
  await clickTab('风险与记录')
  await waitText('模拟快照记录')
  responses = []
  await clickText('保存为快照')
  await waitFor(async () => responses.some((r) => r.url.includes('/simulate') && r.status === 200), 30000, 'save snapshot simulate 200')
  await sleep(800)
  await clickText('刷新记录')
  await waitText('查看摘要', 20000)
  await clickText('查看摘要')
  await waitFor(async () => (await evaluate(`!!document.querySelector('pre.rt-json')`)), 15000, 'run summary pre')
  // 导出
  responses = []
  await clickText('导出 CSV')
  await waitFor(async () => responses.some((r) => r.url.includes('/export.csv') && r.status === 200), 20000, 'export csv 200')
  await clickText('导出 JSON')
  await waitFor(async () => responses.some((r) => r.url.includes('/export.json') && r.status === 200), 20000, 'export json 200')
  await sleep(400)
  step.tabs.risk = await metrics()
  await screenshot(`${vp.tag}-07-risk-runs.png`)

  // 重新计算
  responses = []
  await clickText('重新计算')
  await waitFor(async () => responses.some((r) => r.url.includes('/simulate') && r.status === 200), 30000, 'recalculate simulate 200')
  await sleep(600)

  step.consoleErrors = [...new Set(consoleErrors)].slice(0, 10)
  step.apiErrors = [...new Set(apiErrors)].slice(0, 10)
  const allMetrics = Object.values(step.tabs)
  step.pageOverflow = allMetrics.some((m) => m.pageOverflow)
  step.overflow = allMetrics.flatMap((m) => m.overflow || []).slice(0, 10)
  assert(step.consoleErrors.length === 0, 'admin console errors', step.consoleErrors)
  assert(step.apiErrors.length === 0, 'admin api errors', step.apiErrors)
  assert(!step.pageOverflow, 'admin page overflow', step.pageOverflow)
  result.admin[vp.tag] = step
  console.log(`[admin ${vp.tag}] OK consoleErrors=0 apiErrors=0 pageOverflow=${step.pageOverflow} elementOverflow=${step.overflow.length}`)

  // 将该方案绑定主体，便于 viewer 访问详情
  const plans = await api('/zzz-asset/retirement/plans', { token: adminToken })
  const targetPlan = (plans.json?.data || []).find((p) => p.name === planName)
  assert(targetPlan?.id, 'created plan not found via API')
  const upd = await api(`/zzz-asset/retirement/plans/${targetPlan.id}`, { method: 'PUT', token: adminToken, body: { subject_id: subjectID } })
  assert(upd.status === 200 && upd.json?.code === 0, 'bind plan subject failed', upd.text.slice(0, 300))
  return targetPlan.id
}

async function viewerViewports(planID) {
  // viewer 写接口直接 403
  const direct = await api('/zzz-asset/retirement/plans', {
    method: 'POST', token: viewerToken,
    body: { name: prefix + '-VIEWER-FORBIDDEN', base_date: '2026-12-18', birth_date: '1996-12' },
  })
  assert(direct.status === 403, 'viewer create plan should 403', { status: direct.status, body: direct.text.slice(0, 200) })
  result.viewer.writeApiStatus = direct.status
  for (const vp of [{ w: 390, h: 844, tag: '390' }, { w: 1366, h: 768, tag: '1366' }, { w: 3840, h: 2160, tag: '3840' }]) {
    await setViewport(vp)
    await injectAuth(viewerToken, viewerLogin.json.data.refresh_token, viewerUserID, viewerName)
    consoleErrors = []; apiErrors = []; responses = []
    await navigate(BASE + '/modules/zzz/asset?tab=retirement')
    await waitText('退休规划', 20000)
    // viewer 应能看到共享主体下的方案详情
    await waitFor(async () => {
      const t = await bodyText()
      return t.includes('概览') && !t.includes('暂无退休方案')
    }, 20000, 'viewer sees plan')
    await waitText('蒙特卡洛成功率（非保证）', 30000)
    const v = { vp, tabs: {} }
    const checkNoWrite = async (allowed, forbidden) => {
      const buttons = await visibleButtonTexts()
      for (const s of allowed) assert(buttons.includes(s), `viewer ${vp.tag} allowed button missing: ${s}`, buttons)
      for (const s of forbidden) assert(!buttons.includes(s), `viewer ${vp.tag} write button visible: ${s}`, buttons)
    }
    await checkNoWrite(['重新计算', '导出 CSV', '导出 JSON'], ['填充示例方案', '保存为快照'])
    v.tabs.overview = await metrics()
    await screenshot(`${vp.tag}-viewer-01-overview.png`)

    await clickTab('方案与数据源')
    await waitText('派生 12 个月基线')
    await checkNoWrite(['派生 6 个月基线', '派生 12 个月基线', '派生 24 个月基线'], ['保存方案参数', '删除方案', '采用并写入事件', '采用并写入资产关联'])
    v.tabs.plan = await metrics()
    await screenshot(`${vp.tag}-viewer-02-plan.png`)

    await clickTab('阶段与收支')
    await waitText('现职', 10000)
    await checkNoWrite([], ['新增阶段', '保存阶段', '移除'])
    v.tabs.stages = await metrics()
    await screenshot(`${vp.tag}-viewer-03-stages.png`)

    await clickTab('延迟福利')
    await waitText('延迟福利', 10000)
    await checkNoWrite([], ['新增福利', '保存延迟福利'])
    v.tabs.benefits = await metrics()
    await screenshot(`${vp.tag}-viewer-04-benefits.png`)

    await clickTab('资产与事件')
    await waitText('资产与事件', 10000)
    await checkNoWrite([], ['新增关联', '保存资产关联', '新增事件', '保存事件', '新增负债', '保存负债'])
    v.tabs.assets = await metrics()
    await screenshot(`${vp.tag}-viewer-05-assets.png`)

    await clickTab('情景对比')
    await waitText('情景对比', 10000)
    await checkNoWrite([], ['保存情景'])
    v.tabs.scenarios = await metrics()
    await screenshot(`${vp.tag}-viewer-06-scenarios.png`)

    await clickTab('风险与记录')
    await waitText('模拟快照记录')
    const buttons = await visibleButtonTexts()
    assert(buttons.includes('刷新记录'), 'viewer refresh runs missing', buttons)
    assert(!buttons.includes('保存为快照'), 'viewer snapshot button visible', buttons)
    v.tabs.risk = await metrics()
    await screenshot(`${vp.tag}-viewer-07-risk.png`)
    responses = []
    await clickText('重新计算')
    await waitFor(async () => responses.some((r) => r.url.includes('/simulate') && r.status === 200), 30000, 'viewer recalc simulate 200')
    await sleep(600)

    v.consoleErrors = [...new Set(consoleErrors)].slice(0, 10)
    v.apiErrors = [...new Set(apiErrors)].slice(0, 10)
    const allMetrics = Object.values(v.tabs)
    v.pageOverflow = allMetrics.some((m) => m.pageOverflow)
    v.overflow = allMetrics.flatMap((m) => m.overflow || []).slice(0, 10)
    assert(v.consoleErrors.length === 0, 'viewer console errors', v.consoleErrors)
    assert(v.apiErrors.length === 0, 'viewer api errors', v.apiErrors)
    assert(!v.pageOverflow, 'viewer page overflow', v.pageOverflow)
    result.viewer[vp.tag] = v
    console.log(`[viewer ${vp.tag}] OK consoleErrors=0 apiErrors=0 pageOverflow=${v.pageOverflow} elementOverflow=${v.overflow.length}`)
  }
}

try {
  await send('Page.enable'); await send('Runtime.enable'); await send('Log.enable'); await send('Network.enable')
  let lastPlanID = 0
  for (const vp of [{ w: 390, h: 844, tag: '390' }, { w: 1366, h: 768, tag: '1366' }, { w: 3840, h: 2160, tag: '3840' }]) {
    lastPlanID = await adminViewport(vp)
  }
  await viewerViewports(lastPlanID)
  result.success = true
  console.log('ALL RETIREMENT UI CHECKS PASSED')
} catch (e) {
  result.success = false
  result.error = String(e?.stack || e)
  console.error('RETIREMENT UI VERIFY FAILED:', result.error)
  process.exitCode = 1
} finally {
  try { ws.close() } catch {}
  try { await cleanupPlans(adminToken) } catch (e) { result.cleanup.push({ planErr: String(e) }) }
  try {
    const jrs = await api('/zzz-asset/journals?page=1&page_size=100', { token: adminToken })
    for (const j of (jrs.json?.data?.items || [])) {
      if ((j.note || '').startsWith('UATPROD-RETIRE-UI-')) {
        const d = await api(`/zzz-asset/journals/${j.id}`, { method: 'DELETE', token: adminToken })
        result.cleanup.push({ journal: j.id, status: d.status })
      }
    }
  } catch (e) { result.cleanup.push({ journalErr: String(e) }) }
  if (seedAccountID) {
    try {
      const d = await api(`/zzz-asset/accounts/${seedAccountID}`, { method: 'DELETE', token: adminToken })
      result.cleanup.push({ account: seedAccountID, status: d.status })
    } catch (e) { result.cleanup.push({ accountErr: String(e) }) }
  }
  if (viewerID) {
    try { await api(`/zzz-asset/subjects/${subjectID}/members/${viewerID}`, { method: 'DELETE', token: adminToken }) } catch {}
    try {
      const d = await api(`/auth/users/${viewerID}`, { method: 'DELETE', token: adminToken })
      result.cleanup.push({ viewer: viewerID, status: d.status })
    } catch (e) { result.cleanup.push({ viewerErr: String(e) }) }
  }
  fs.writeFileSync(path.join(OUT, 'result.json'), JSON.stringify(result, null, 2))
  console.log('UI RESULT SUMMARY', JSON.stringify({ success: result.success, error: result.error, admin: Object.keys(result.admin), viewer: Object.keys(result.viewer), cleanup: result.cleanup.slice(-12) }, null, 2))
}
