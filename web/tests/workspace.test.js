import test from 'node:test'
import assert from 'node:assert/strict'
import { randomUUID } from 'node:crypto'
import { mkdir } from 'node:fs/promises'
import { join } from 'node:path'
import { chromium } from 'playwright-core'

// Run against a disposable Compose deployment with mock-ai -demo-outage.
test('三角色通过浏览器处理工单与 AI 建议', { timeout: 240000 }, async t => {
  const { E2E_URL: base, E2E_ADMIN_EMAIL, E2E_ADMIN_PASSWORD, E2E_SCREENSHOTS } = process.env
  assert.ok(base && ['localhost','127.0.0.1'].includes(new URL(base).hostname) &&
    E2E_ADMIN_EMAIL && E2E_ADMIN_PASSWORD && process.env.E2E_LOCAL_MOCK === '1',
    'Configure an isolated local mock environment before running this test.')
  const browser = await chromium.launch({
    channel: process.env.E2E_BROWSER || 'msedge', headless: true,
  })
  t.after(() => browser.close())
  const errors = []
  async function page() {
    const context = await browser.newContext({ baseURL: base, viewport: { width: 1400, height: 960 }, locale: 'zh-CN' })
    const p = await context.newPage()
    p.setDefaultTimeout(9000)
    p.on('pageerror', e => errors.push(e.name))
    return p
  }
  const button = (p,name) => p.getByRole('button', { name, exact:true })
  const field = (p,name) => p.getByLabel(name, { exact:true })
  const tid = (p,id) => p.getByTestId(id)
  async function act(p,method,path,status,click) {
    const [response] = await Promise.all([
      p.waitForResponse(r => new URL(r.url()).pathname === '/api/v1'+path && r.request().method() === method),
      click(),
    ])
    assert.equal(response.status(), status, method+' '+path)
    return response.json()
  }
  async function screenshot(p,file) {
    if (!E2E_SCREENSHOTS) return
    await mkdir(E2E_SCREENSHOTS,{recursive:true})
    await p.locator('.el-message').first().waitFor({state:'hidden'})
    await p.evaluate(() => window.scrollTo(0,0))
    await p.screenshot({path:join(E2E_SCREENSHOTS,file+'.png'),fullPage:file==='agent-analysis',animations:'disabled'})
  }
  const suffix=randomUUID().slice(0,8)
  const pass=randomUUID()
  async function login(p,email,password) {
    await p.goto('/login')
    await field(p,'邮箱').fill(email)
    await field(p,'密码').fill(password)
    const me=await act(p,'GET','/users/me',200,()=>button(p,'登录').click())
    await p.waitForURL('**/tickets')
    return me
  }
  const admin=await page()
  await login(admin,E2E_ADMIN_EMAIL,E2E_ADMIN_PASSWORD)
  await admin.getByRole('link',{name:'工作人员'}).click()
  async function staff(name,role='agent') {
    await button(admin,'创建工作人员').click()
    const dialog=admin.getByRole('dialog')
    const email=randomUUID().slice(0,12)+'@example.test'
    await field(dialog,'显示名称').fill(name)
    await field(dialog,'邮箱').fill(email)
    await field(dialog,'密码').fill(pass)
    await dialog.getByRole('combobox').selectOption(role)
    const result=await act(admin,'POST','/admin/staff',201,()=>button(dialog,'创建账号').click())
    assert.equal(result.role,role)
    await dialog.waitFor({state:'hidden'})
    return result
  }
  const first=await staff('林清')
  const second=await staff('陈辰')
  await staff('演示主管','admin')
  const a=await page(), b=await page(), u=await page()
  await login(a,first.email,pass); await login(b,second.email,pass)
  const email='user-'+suffix+'@example.test'
  await u.goto('/register')
  await field(u,'显示名称').fill('许诺')
  await field(u,'邮箱').fill(email)
  await field(u,'密码').fill(pass)
  await act(u,'POST','/auth/register',201,()=>button(u,'注册账号').click())
  await u.waitForURL('**/login')
  const owner=await login(u,email,pass)
  await u.goto('/staff')
  await u.waitForURL('**/tickets')
  assert.equal(await u.getByRole('link',{name:'未分配队列'}).count(),0)
  async function create(title,category='billing') {
    await u.goto('/tickets')
    await button(u,'新建工单').click()
    const form=u.getByRole('dialog')
    await field(form,'工单标题').fill(title)
    await form.getByRole('combobox').selectOption(category)
    await field(form,'问题描述').fill('已完成付款，账单中心尚未显示可下载的文件，请协助核实。')
    const row=await act(u,'POST','/tickets',201,()=>button(form,'提交工单').click())
    await u.waitForURL('**/tickets/'+row.id)
    await tid(u,'ticket-title').waitFor()
    return '/tickets/'+row.id
  }
  async function claim(path,title) {
    await a.goto('/queue')
    const row=a.getByRole('row').filter({hasText:title}).filter({hasText:'#'+path.split('/').pop()})
    assert.equal(await row.getByRole('link').count(),0)
    await act(a,'POST',path+'/claim',200,()=>button(row,'认领').click())
    await a.waitForURL('**'+path); await tid(a,'ticket-title').waitFor()
  }
  async function reply(p,path,text,author){
    await field(p,'撰写回复').fill(text)
    const msg=await act(p,'POST',path+'/messages',201,()=>tid(p,'send-reply').click())
    assert.equal(msg.author_id,author); assert.equal(msg.content,text)
  }
  const title='付款完成后未收到电子发票'
  const path=await create(title)
  assert.equal(await tid(u,'ai-panel').count(),0)
  await claim(path,title)
  await reply(a,path,'您好，我来协助核实这张账单。',first.id)
  const runs=path+'/ai-runs'
  const analyze=()=>act(a,'POST',runs,201,()=>tid(a,'generate-ai').click())
  // Simulate the two safe API codes at the same HTTP status and route.
  const runURL='**/api/v1'+runs
  for (const [code,message] of [
    ['database_timeout','数据库操作超时，请刷新并核对当前状态。'],
    ['ai_timeout','模型响应超时，仍可继续人工回复。'],
  ]) {
    await a.route(runURL,route=>route.fulfill({status:504,json:{code,message:'timeout',request_id:'fixture'}}))
    await tid(a,'generate-ai').click()
    await a.getByText(message,{exact:true}).waitFor()
    await a.unroute(runURL)
  }
  const old=await analyze()
  assert.equal(old.is_stale,false);assert.equal(old.model,process.env.E2E_MODEL || 'local-demo')
  await tid(a,'copy-ai').click()
  await reply(u,path,'已检查邮件和账单中心，仍未找到发票。',owner.id)
  await tid(a,'send-reply').click()
  await a.getByText('已过期 · 对话已更新',{exact:true}).waitFor()
  const fresh=await analyze()
  assert.notEqual(fresh.id,old.id);assert.equal(fresh.is_stale,false)
  await tid(a,'copy-ai').waitFor()
  await screenshot(a,'agent-analysis')
  await tid(a,'copy-ai').click()
  assert.equal(await field(a,'撰写回复').inputValue(),fresh.result.reply_suggestion)
  await reply(a,path,'请确认开票月份，我会协助核对账单记录。',first.id)
  await tid(a,'priority-select').click()
  await a.getByRole('option',{name:'高优先级'}).click()
  await act(a,'PATCH',path+'/priority',200,()=>tid(a,'save-priority').click())
  await analyze()
  await a.getByText('当前快照',{exact:true}).waitFor()
  await screenshot(a,'agent-analysis')
  await act(a,'POST',path+'/resolve',200,()=>tid(a,'resolve-ticket').click())
  await u.reload()
  await act(u,'POST',path+'/reopen',200,()=>tid(u,'reopen-ticket').click())
  await a.reload()
  await act(a,'POST',path+'/resolve',200,()=>tid(a,'resolve-ticket').click())
  await u.reload()
  await tid(u,'close-ticket').click()
  await act(u,'POST',path+'/close',200,()=>button(u,'确认关闭').click())

  const outage=await create('A3 synthetic provider outage','technical')
  await claim(outage,'A3 synthetic provider outage')
  await act(a,'POST',outage+'/ai-runs',502,()=>tid(a,'generate-ai').click())
  await reply(a,outage,'已接手此问题，可以继续提供补充信息。',first.id)

  const handoff=await create('权限变更后无法访问团队空间','account')
  await admin.goto(handoff)
  await tid(admin,'ticket-title').waitFor()
  assert.equal(await tid(admin,'generate-ai').count(),0)
  assert.equal(await tid(admin,'send-reply').count(),0)
  async function assign(agent){
    await tid(admin,'assignee-select').click()
    const option = admin.getByRole('option',{name:agent.display_name+' #'+agent.id,exact:true})
    while (!await option.count()) {
      await admin.keyboard.press('Escape')
      const next = admin.locator('.properties .btn-next')
      assert.ok(await next.isEnabled(), 'created agent must appear in the directory')
      await act(admin,'GET','/admin/agents',200,()=>next.click())
      await tid(admin,'assignee-select').click()
    }
    await option.click()
    await act(admin,'PUT',handoff+'/assignee',200,()=>tid(admin,'assign-ticket').click())
  }
  await assign(first)
  await a.goto(handoff);await tid(a,'ticket-title').waitFor()
  await assign(second)
  await act(a,'GET',handoff,404,()=>tid(a,'refresh-ticket').click())
  await tid(a,'ticket-title').waitFor({state:'hidden'})
  await b.goto(handoff); await tid(b,'reply-input').waitFor()
  await admin.goto(path)
  await field(admin,'查询分析记录').fill(String(old.id))
  await act(admin,'GET',runs+'/'+old.id,200,()=>tid(admin,'lookup-ai').click())
  await admin.getByText('已过期 · 对话已更新',{exact:true}).waitFor()

  await create('修改开票资料后需要重新提交吗？')
  await create('移动端通知没有及时送达','technical')
  await create('如何导出本月的账单明细？')
  await u.goto('/tickets');await u.getByRole('link',{name:title,exact:true}).waitFor()
  await screenshot(u,'user-tickets')
  await admin.goto('/tickets')
  await field(admin,'负责客服').selectOption('unassigned')
  await admin.getByRole('link',{name:'如何导出本月的账单明细？',exact:true}).first().waitFor()
  await field(admin,'负责客服').selectOption('')
  await admin.getByRole('link',{name:'权限变更后无法访问团队空间',exact:true}).first().waitFor()
  await screenshot(admin,'admin-tickets')
  await admin.getByRole('button',{name:'退出登录',exact:true}).click()
  await admin.waitForURL('**/login')
  await b.evaluate(()=>sessionStorage.setItem('supportflow.session','invalid-test-token'))
  await b.reload();await b.waitForURL('**/login')
  assert.equal(await b.evaluate(()=>sessionStorage.getItem('supportflow.session')),null)
  assert.deepEqual(errors,[])
})
