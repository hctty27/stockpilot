const assert = require('node:assert/strict');
const {chromium} = require('playwright');
(async()=>{
 const browser=await chromium.launch({headless:true});
 try{
  const context=await browser.newContext({baseURL:'http://127.0.0.1:18081'});
  const response=await context.request.post('/api/auth/login',{headers:{'X-StockPilot':'1'},data:{password:'verify-only-test-password'}});
  assert.equal(response.status(),200);
  const stock=await context.request.post('/api/stocks',{headers:{'X-StockPilot':'1'},data:{code:'600105',name:'测试股票'}});
  assert.equal(stock.status(),201);
  const page=await context.newPage();const errors=[];
  page.on('pageerror',e=>errors.push(e.message));
  await page.goto('/#ledger');
  await page.locator('#ledgerCode option[value="600105"]').waitFor({state:'attached'});
  await page.locator('#ledgerInit').waitFor({state:'visible'});
  page.once('dialog',d=>d.accept());
  await page.locator('#ledgerInit button').click();
  await page.locator('#tradeForm').waitFor({state:'visible'});
  await page.locator('#tradeShares').fill('100');
  await page.locator('#tradePrice').fill('10');
  await page.locator('#tradeFee').fill('5');
  await page.locator('#tradeForm button').click();
  await page.waitForFunction(()=>document.querySelector('#tradeRows').textContent.includes('买入 100 股'));
  const ledger=await context.request.get('/api/ledger');
  assert.equal(ledger.status(),200);
  assert.equal((await ledger.json())[0].balance.cost_fen,100500);
  for(const [hash,id] of [['overview','metrics'],['watchlist','watchlist'],['portfolio','portfolio'],['history','history'],['tasks','history'],['monitor','monitor'],['evaluation','evaluation'],['ledger','ledger'],['settings','settings']]){
   await page.goto('/#'+hash);
   await page.locator('#'+id).waitFor({state:'visible'});
   await page.reload();
   await page.locator('#'+id).waitFor({state:'visible'});
   if(hash==='ledger')await page.locator('#ledgerCode option[value="600105"]').waitFor({state:'attached'});
  }
  await page.goto('/#settings');
  await page.locator('#newsOrder').waitFor({state:'visible'});
  await page.waitForFunction(()=>document.querySelector('#newsOrder').value.includes('searxng'));
  const order='bocha,serpapi,minimax,searxng,tavily,brave';
  await page.locator('#newsOrder').fill(order);
  await page.locator('#bochaKey').fill('fixture-only-key');
  await page.locator('#saveRuntime').click();
  await page.waitForFunction(()=>document.querySelector('#runtimeMessage').textContent==='操作成功');
  const saved=await context.request.get('/api/settings/runtime');
  const cfg=await saved.json();assert.equal(cfg.news_order,order);assert.equal(cfg.has_bocha_key,true);assert.ok(!JSON.stringify(cfg).includes('fixture-only-key'));
  await page.reload();
  await page.waitForFunction(()=>document.querySelector('#bochaStatus').textContent==='密钥已保存');
  assert.equal(await page.locator('#bochaKey').inputValue(),'');
  await page.locator('#clearBocha').check();
  await page.locator('#saveRuntime').click();
  await page.waitForFunction(()=>document.querySelector('#runtimeMessage').textContent==='操作成功');
  assert.equal((await (await context.request.get('/api/settings/runtime')).json()).has_bocha_key,false);
  const state=await context.request.get('/api/state');
  assert.equal((await state.json()).portfolio.rows[0].snapshot.position.shares,100);
  assert.deepEqual(errors,[]);
  await context.close();
  console.log('Browser route and ledger smoke test passed');
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1});
