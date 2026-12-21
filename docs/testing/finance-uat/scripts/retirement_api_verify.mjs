// 退休 API 全链路回归（本地/开发环境；UATPROD-RETIRE- 前缀数据并通过 API 清理）
// 用法: RET_API_BASE=http://127.0.0.1:29090/api/v1 node docs/testing/finance-uat/scripts/retirement_api_verify.mjs
const API = process.env.RET_API_BASE || 'http://127.0.0.1:29090/api/v1'
const ts = Date.now().toString().slice(-7)
const prefix = 'UATPROD-RETIRE-' + ts
const out = { ts, checks: [], cleanup: [] }

function check(name, cond, detail) {
  if (!cond) throw new Error('CHECK FAILED: ' + name + ' :: ' + JSON.stringify(detail))
  out.checks.push(name)
  console.log('OK', name)
}
const login = await (await fetch(API + '/auth/login', {
  method: 'POST', headers: { 'content-type': 'application/json' },
  body: JSON.stringify({ username: 'uat_admin', password: 'Test123456' }),
})).json()
if (!login.data?.access_token) throw new Error('login failed ' + JSON.stringify(login))
const token = login.data.access_token
async function api(path, opts = {}) {
  const headers = { Authorization: 'Bearer ' + token, ...(opts.body ? { 'content-type': 'application/json' } : {}), ...(opts.headers || {}) }
  const r = await fetch(API + path, { ...opts, headers, body: opts.body ? JSON.stringify(opts.body) : undefined })
  const ct = r.headers.get('content-type') || ''
  let body
  if (ct.includes('application/json')) body = await r.json()
  else body = await r.text()
  return { status: r.status, body, ct, headers: r.headers }
}
function dateOnly(d) { return d.toISOString().slice(0, 10) }
const now = new Date()
const baseDate = dateOnly(now)
const curYM = baseDate.slice(0, 7)
const months = []
for (let i = 11; i >= 0; i--) {
  const d = new Date(now.getFullYear(), now.getMonth() - i, 1)
  months.push(`${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`)
}

const cleanup = async () => {
  try {
    const plans = await api('/zzz-asset/retirement/plans')
    for (const p of (plans.body?.data || [])) if (p.name?.startsWith('UATPROD-RETIRE-')) {
      const r = await api(`/zzz-asset/retirement/plans/${p.id}`, { method: 'DELETE' })
      out.cleanup.push({ plan: p.id, status: r.status })
    }
  } catch (e) { out.cleanup.push({ planErr: String(e) }) }
  try {
    const goals = await api('/zzz-asset/goals?page=1&page_size=100')
    for (const g of (goals.body?.data?.items || [])) if (g.name?.startsWith('UATPROD-RETIRE-')) {
      const r = await api(`/zzz-asset/goals/${g.id}`, { method: 'DELETE' })
      out.cleanup.push({ goal: g.id, status: r.status })
    }
  } catch (e) { out.cleanup.push({ goalErr: String(e) }) }
  try {
    const pols = await api('/zzz-asset/insurance/policies?page=1&page_size=100')
    for (const p of (pols.body?.data || [])) if (p.name?.startsWith('UATPROD-RETIRE-')) {
      const r = await api(`/zzz-asset/insurance/policies/${p.id}`, { method: 'DELETE' })
      out.cleanup.push({ policy: p.id, status: r.status })
    }
  } catch (e) { out.cleanup.push({ policyErr: String(e) }) }
  try {
    const jrs = await api('/zzz-asset/journals?page=1&page_size=100')
    for (const j of (jrs.body?.data?.items || [])) if ((j.note || '').startsWith('UATPROD-RETIRE-') || String(j.external_id || '').startsWith('UATPROD-RETIRE-')) {
      const r = await api(`/zzz-asset/journals/${j.id}`, { method: 'DELETE' })
      out.cleanup.push({ journal: j.id, status: r.status })
    }
  } catch (e) { out.cleanup.push({ journalErr: String(e) }) }
  try {
    const accs = await api('/zzz-asset/accounts?page=1&page_size=100')
    for (const a of (accs.body?.data || [])) if (a.name?.startsWith('UATPROD-RETIRE-')) {
      const r = await api(`/zzz-asset/accounts/${a.id}`, { method: 'DELETE' })
      out.cleanup.push({ account: a.id, status: r.status })
    }
  } catch (e) { out.cleanup.push({ accountErr: String(e) }) }
}

await cleanup()
try {
  const existingSubjects = await api('/zzz-asset/subjects')
  const subject = (existingSubjects.body?.data || []).find((s) => s.name === '默认主体') || existingSubjects.body?.data?.[0]
  check('existing subject available', !!subject, existingSubjects.body)
  const subjectID = subject.id

  // 账户：CNY、USD（真实汇率折算）、ZZZ（缺失汇率）
  const mkAccount = async (suffix, currency, balance, assetClass = 'cash') => {
    const r = await api('/zzz-asset/accounts', {
      method: 'POST', body: {
        name: prefix + '-' + suffix, account_type: 'bank_card', institution: 'UATPROD',
        currency, balance, include_in_assets: true, liquidity_class: 'liquid',
        asset_class: assetClass, subject_id: subjectID, ownership: 'own',
        include_in_stats: true, share_scope: 'private', status: 'active', note: 'UATPROD retirement provider verify',
      },
    })
    check('create account ' + suffix, r.status === 200 && r.body?.code === 0 && r.body?.data?.id > 0, r)
    return r.body.data
  }
  const cnyAcc = await mkAccount('CNY', 'CNY', 100000, 'cash')
  const usdAcc = await mkAccount('USD', 'USD', 1000, 'cash')
  const zzzAcc = await mkAccount('ZZZ', 'ZZZ', 500, 'cash')

  // 12 个月已过账支出凭证，验证 SpendingBaseline SQL 金额符号与聚合
  const expenseAccRes = await api('/zzz-asset/accounts?page=1&page_size=100')
  const expenseAcc = (expenseAccRes.body?.data || []).find((a) => a.account_type === 'expense')
  check('expense account found', !!expenseAcc, expenseAccRes.body)
  const journalIDs = []
  for (const ym of months) {
    const r = await api('/zzz-asset/journals', {
      method: 'POST', body: {
        subject_id: subjectID, entry_type: 'expense', occurred_at: `${ym}-15 12:00:00`,
        note: prefix + ' living expense ' + ym, source: 'manual', external_id: prefix + '-J-' + ym,
        postings: [
          { account_id: expenseAcc.id, amount: '4000.0000', currency: 'CNY', memo: '生活费' },
          { account_id: cnyAcc.id, amount: '-4000.0000', currency: 'CNY', memo: '生活费' },
        ],
      },
    })
    check('create journal ' + ym, r.status === 200 && r.body?.code === 0 && r.body?.data?.id > 0, r)
    journalIDs.push(r.body.data.id)
  }

  // 保险保单：月缴 600 CNY
  const polRes = await api('/zzz-asset/insurance/policies', {
    method: 'POST', body: {
      subject_id: subjectID, name: prefix + '-POLICY', insurer: 'UATPROD保险', policy_type: 'medical',
      coverage_amount: '100000', premium_amount: '600', currency: 'CNY', payment_frequency: 'monthly',
      start_date: baseDate, end_date: '2027-12-31', next_payment_date: baseDate, status: 'active',
      note: 'UATPROD retirement provider verify',
    },
  })
  check('create insurance policy', polRes.status === 200 && polRes.body?.code === 0 && polRes.body?.data?.id > 0, polRes)
  const policy = polRes.body.data

  // Goals 目标 + 账户 50% 份额
  const goalRes = await api('/zzz-asset/goals', {
    method: 'POST', body: {
      subject_id: subjectID, name: prefix + '-GOAL', description: 'UATPROD retirement share conflict verify',
      goal_type: 'custom', target_amount: 100000, target_date: '2030-12-31', currency: 'CNY',
      monthly_contribution: 1000, status: 'active',
    },
  })
  check('create goal', goalRes.status === 200 && goalRes.body?.code === 0 && goalRes.body?.data?.id > 0, goalRes)
  const goal = goalRes.body.data
  const goalSharesRes = await api(`/zzz-asset/goals/${goal.id}/shares`, {
    method: 'PUT', body: { items: [{ account_kind: 'asset', account_id: String(cnyAcc.id), share_percent: 50 }] },
  })
  check('replace goal shares 50%', goalSharesRes.status === 200 && goalSharesRes.body?.code === 0, goalSharesRes)

  // 创建退休方案
  const planRes = await api('/zzz-asset/retirement/plans', {
    method: 'POST', body: {
      subject_id: subjectID, name: prefix + '-PLAN', description: 'UATPROD full chain verify',
      base_date: baseDate, birth_date: '1996-12', life_expectancy_age: 90, base_currency: 'CNY',
      target_mode: 'full_fi', planned_transition_date: '2036-12', planned_full_retirement_date: '2046-12',
      safe_withdrawal_rate: 0.03, cash_buffer_months: 18, base_inflation_rate: 0.03,
      housing_mode: 'rent', child_plan: 'none', expense_includes_insurance: false,
      mc_success_threshold: 0.9, withdrawal_strategy: 'fixed_real', rebalance_strategy: 'annual',
      rebalance_threshold: 0.05, status: 'active', note: prefix,
      stages: [
        { stage_type: 'current_job', name: '现职', start_date: curYM, end_date: '2046-11',
          monthly_employment_income: '20000.0000', monthly_living_expense: '4000.0000', work_required: true },
        { stage_type: 'full_retirement', name: '退休', start_date: '2046-12',
          monthly_living_expense: '4000.0000', work_required: false },
      ],
    },
  })
  check('create retirement plan', planRes.status === 200 && planRes.body?.code === 0 && planRes.body?.data?.id > 0, planRes)
  const planID = planRes.body.data.id

  // derive-baseline：支出符号/聚合、保险、财富、Goals 数据源
  const baseRes = await api(`/zzz-asset/retirement/plans/${planID}/derive-baseline`, {
    method: 'POST', body: { months: 12 },
  })
  check('derive-baseline success', baseRes.status === 200 && baseRes.body?.code === 0, baseRes)
  const bl = baseRes.body.data
  out.baseline = {
    data_quality: bl.data_quality, spending: bl.spending && {
      months: bl.spending.months, covered_months: bl.spending.covered_months,
      total_expense: bl.spending.total_expense, monthly_average: bl.spending.monthly_average,
      monthly_median: bl.spending.monthly_median, monthly_p75: bl.spending.monthly_p75,
      top_categories: bl.spending.top_categories,
    },
    insurance: bl.insurance && {
      policy_count: bl.insurance.policy_count, annual_premiums: bl.insurance.annual_premiums,
      premiums: bl.insurance.premiums,
    },
    suggested_expense: bl.suggested_expense, suggested_links: bl.suggested_asset_links?.length,
    sources: (bl.data_sources || []).map((s) => s.source),
  }
  check('spending baseline covers 12 months', bl.spending?.covered_months === 12, out.baseline.spending)
  check('spending total 48000 positive', bl.spending?.total_expense === '48000.0000', out.baseline.spending)
  check('spending monthly average 4000', bl.spending?.monthly_average === '4000.0000', out.baseline.spending)
  check('spending monthly median 4000', bl.spending?.monthly_median === '4000.0000', out.baseline.spending)
  check('spending monthly p75 4000', bl.spending?.monthly_p75 === '4000.0000', out.baseline.spending)
  check('suggested expense 4000', bl.suggested_expense?.amount === '4000.0000', bl.suggested_expense)
  check('insurance policy count 1', bl.insurance?.policy_count === 1, bl.insurance)
  check('insurance annual premiums 7200', bl.insurance?.annual_premiums === '7200.0000', bl.insurance)
  check('insurance monthly premium cashflow', bl.insurance?.premiums?.length === 1 && bl.insurance.premiums[0].frequency === 'monthly' && bl.insurance.premiums[0].amount === '600.0000', bl.insurance)
  check('baseline includes goals', (bl.goals?.goals || []).some((g) => g.id === goal.id), bl.goals)
  check('baseline includes wealth accounts', (bl.wealth?.accounts || []).some((a) => a.account_id === String(usdAcc.id)), bl.wealth)

  // 份额冲突：Goals 50% + 退休 60% > 100% 应拒绝
  const conflictRes = await api(`/zzz-asset/retirement/plans/${planID}/asset-links`, {
    method: 'PUT', body: { items: [
      { account_kind: 'asset', account_id: String(cnyAcc.id), share_percent: 0.6, liquidity_class: 'liquid', include_in_retirement_principal: true, asset_class: 'cash', currency: 'CNY' },
    ] },
  })
  check('retirement share conflict rejected', conflictRes.status >= 400 && conflictRes.body?.code !== 0, conflictRes)
  out.shareConflict = { status: conflictRes.status, body: conflictRes.body }

  // 合法份额：CNY 40%（与 Goals 50% 合计 90%）+ USD 100%
  const linksRes = await api(`/zzz-asset/retirement/plans/${planID}/asset-links`, {
    method: 'PUT', body: { items: [
      { account_kind: 'asset', account_id: String(cnyAcc.id), share_percent: 0.4, liquidity_class: 'liquid', include_in_retirement_principal: true, asset_class: 'cash', currency: 'CNY' },
      { account_kind: 'asset', account_id: String(usdAcc.id), share_percent: 1, liquidity_class: 'liquid', include_in_retirement_principal: true, asset_class: 'cash', currency: 'USD' },
    ] },
  })
  check('replace asset links 40/100 accepted', linksRes.status === 200 && linksRes.body?.code === 0, linksRes)

  // 缺失汇率 critical gap
  const missingFxLinks = await api(`/zzz-asset/retirement/plans/${planID}/asset-links`, {
    method: 'PUT', body: { items: [
      { account_kind: 'asset', account_id: String(cnyAcc.id), share_percent: 0.4, liquidity_class: 'liquid', include_in_retirement_principal: true, asset_class: 'cash', currency: 'CNY' },
      { account_kind: 'asset', account_id: String(usdAcc.id), share_percent: 1, liquidity_class: 'liquid', include_in_retirement_principal: true, asset_class: 'cash', currency: 'USD' },
      { account_kind: 'asset', account_id: String(zzzAcc.id), share_percent: 1, liquidity_class: 'liquid', include_in_retirement_principal: true, asset_class: 'cash', currency: 'ZZZ' },
    ] },
  })
  check('replace asset links with ZZZ', missingFxLinks.status === 200 && missingFxLinks.body?.code === 0, missingFxLinks)
  const fxSim = await api(`/zzz-asset/retirement/plans/${planID}/simulate`, {
    method: 'POST', body: { include_curve: false, include_monte_carlo: false, include_sensitivity: false, save_run: false },
  })
  check('missing FX simulate returns critical gap', fxSim.status === 200 && fxSim.body?.code === 0 && (fxSim.body.data?.data_gaps || []).some((g) => g.code === 'missing_fx' && g.severity === 'critical'), fxSim)
  out.missingFx = { gaps: fxSim.body?.data?.data_gaps, warnings: fxSim.body?.data?.warnings }

  // 恢复正常链接，无缺失汇率
  const restoreLinks = await api(`/zzz-asset/retirement/plans/${planID}/asset-links`, {
    method: 'PUT', body: { items: [
      { account_kind: 'asset', account_id: String(cnyAcc.id), share_percent: 0.4, liquidity_class: 'liquid', include_in_retirement_principal: true, asset_class: 'cash', currency: 'CNY' },
      { account_kind: 'asset', account_id: String(usdAcc.id), share_percent: 1, liquidity_class: 'liquid', include_in_retirement_principal: true, asset_class: 'cash', currency: 'USD' },
    ] },
  })
  check('restore asset links', restoreLinks.status === 200 && restoreLinks.body?.code === 0, restoreLinks)

  // 完整模拟（默认 MC 10000 paths）+ 保存快照
  const simRes = await api(`/zzz-asset/retirement/plans/${planID}/simulate`, {
    method: 'POST', body: { scenario_code: 'base', save_run: true, include_curve: true, include_monte_carlo: true, include_sensitivity: true },
  })
  check('simulate+save_run success', simRes.status === 200 && simRes.body?.code === 0 && simRes.body.data?.result && simRes.body.data?.saved_run?.id > 0, simRes)
  const sim = simRes.body.data.result
  const savedRun = simRes.body.data.saved_run
  out.simulation = {
    liquid_assets_at_base: sim.summary?.liquid_assets_at_base,
    total_net_worth_at_base: sim.summary?.total_net_worth_at_base,
    mc_paths: sim.monte_carlo?.paths, mc_success_rate: sim.monte_carlo?.success_rate,
    mc_elapsed_ms: sim.monte_carlo?.elapsed_ms, data_gaps: sim.data_gaps,
    warnings: sim.warnings, input_events: savedRun.input_snapshot?.events?.length,
    saved_run_id: savedRun.id,
  }
  // 账本 12 个月支出使 CNY 账户余额变为 52000；CNY 52000*0.4 + USD 1000*6.713031 = 27513.031
  check('real account FX conversion in liquid assets', sim.summary?.liquid_assets_at_base === '27513.0310', out.simulation)
  check('no missing_fx gap after restore', !(sim.data_gaps || []).some((g) => g.code === 'missing_fx'), sim.data_gaps)
  check('monte carlo default 10000 paths', sim.monte_carlo?.paths === 10000, sim.monte_carlo)
  check('insurance premium injected to saved run input', (savedRun.input_snapshot?.events || []).some((e) => e.event_type === 'insurance_premium' && e.amount === '600.0000'), savedRun.input_snapshot?.events)

  // 保费已含在支出时跳过注入并告警
  const updInsRes = await api(`/zzz-asset/retirement/plans/${planID}`, {
    method: 'PUT', body: { expense_includes_insurance: true },
  })
  check('update expense_includes_insurance true', updInsRes.status === 200 && updInsRes.body?.code === 0, updInsRes)
  const skipSim = await api(`/zzz-asset/retirement/plans/${planID}/simulate`, {
    method: 'POST', body: { include_curve: false, include_monte_carlo: false, include_sensitivity: false, save_run: false },
  })
  check('insurance skipped warning when included in expense', skipSim.status === 200 && skipSim.body?.code === 0 && (skipSim.body.data?.warnings || []).some((w) => w.includes('expense_includes_insurance=true')), skipSim.body?.data?.warnings)
  out.insuranceSkip = { warnings: skipSim.body?.data?.warnings, data_sources: skipSim.body?.data?.data_sources }
  await api(`/zzz-asset/retirement/plans/${planID}`, { method: 'PUT', body: { expense_includes_insurance: false } })

  // compare
  const cmpRes = await api(`/zzz-asset/retirement/plans/${planID}/compare`, {
    method: 'POST', body: { scenario_codes: ['conservative', 'base', 'optimistic', 'stress'], include_monte_carlo: false, include_curve: false },
  })
  check('compare 4 scenarios', cmpRes.status === 200 && cmpRes.body?.code === 0 && (cmpRes.body.data?.scenario_comparison || []).length === 4, cmpRes)
  out.compare = (cmpRes.body.data?.scenario_comparison || []).map((s) => ({ scenario_code: s.scenario_code, liquid_assets_at_retirement: s.summary?.liquid_assets_at_retirement, depleted: s.summary?.depleted }))

  // runs list/detail/stale
  const runsRes = await api(`/zzz-asset/retirement/plans/${planID}/runs?limit=10`)
  check('runs list contains saved run', runsRes.status === 200 && runsRes.body?.code === 0 && (runsRes.body.data || []).some((r) => r.id === savedRun.id), runsRes)
  const runDetail = await api(`/zzz-asset/retirement/plans/${planID}/runs/${savedRun.id}`)
  check('run detail success', runDetail.status === 200 && runDetail.body?.code === 0 && runDetail.body?.data?.id === savedRun.id, runDetail)
  out.run = { id: savedRun.id, stale_before: runsRes.body.data.find((r) => r.id === savedRun.id)?.stale }

  // 修改方案后 run 标 stale
  await api(`/zzz-asset/retirement/plans/${planID}`, { method: 'PUT', body: { safe_withdrawal_rate: 0.031 } })
  const runsAfter = await api(`/zzz-asset/retirement/plans/${planID}/runs?limit=10`)
  const staleRun = (runsAfter.body?.data || []).find((r) => r.id === savedRun.id)
  check('run marked stale after plan update', staleRun?.stale === true, staleRun)

  // 导出 CSV / JSON
  const csvRes = await api(`/zzz-asset/retirement/plans/${planID}/export.csv`)
  check('export csv', csvRes.status === 200 && csvRes.ct.includes('text/csv') && String(csvRes.body).includes('engine_version') && String(csvRes.body).includes('retirement-engine-1.0.0') && String(csvRes.body).includes('income,expense'), { status: csvRes.status, ct: csvRes.ct, head: String(csvRes.body).slice(0, 300) })
  const jsonRes = await api(`/zzz-asset/retirement/plans/${planID}/export.json`)
  check('export json', jsonRes.status === 200 && jsonRes.body?.code === 0 && jsonRes.body?.data?.plan?.id === planID && jsonRes.body?.data?.engine_version && jsonRes.body?.data?.simulation, { status: jsonRes.status, code: jsonRes.body?.code })
  out.export = { csv_head: String(csvRes.body).split('\n').slice(0, 3), json_keys: Object.keys(jsonRes.body?.data || {}) }

  // 旧 MCP action 契约：asset.retirement.simulate 缺 plan_id / save_run=true 应拒绝（action API 由集成模块提供）
  out.success = true
} catch (e) {
  out.success = false
  out.error = String(e?.stack || e)
  console.error('FAILED', out.error)
  process.exitCode = 1
} finally {
  await cleanup()
  console.log('SUMMARY', JSON.stringify(out, null, 2))
}
