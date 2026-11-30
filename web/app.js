
const $=s=>document.getElementById(s);let askReport='',askTurns=[],askEpoch=0,askBusy=false;let state={stocks:[],reports:[]},selected=null,page='overview',range=120,stateSignature='',loading=false,reportPage=1,detailSignature='',detailData=null,detailRequest=0,pollTimer=null;const el=(tag,text,cls)=>{const x=document.createElement(tag);if(text!=null)x.textContent=text;if(cls)x.className=cls;return x};async function api(path,method='GET',data){const res=await fetch('/api/'+path,{method,headers:{'Content-Type':'application/json','X-StockPilot':'1'},...(data!==undefined?{body:JSON.stringify(data)}:{})});if(res.status===401){location.replace('/login');throw Error('会话已过期')}const v=await res.json();if(!res.ok)throw Error(v.error||'请求失败');return v}async function action(fn){try{$('message').textContent='';await fn();await load();schedulePoll()}catch(e){$('message').textContent=e.message}}function button(label,fn,disabled=false){const b=el('button',label);b.disabled=disabled;b.onclick=()=>action(fn);return b}function render(){renderPortfolio();const stocks=state.stocks||[],reports=state.reports||[];$('count').textContent=stocks.length;$('reportsCount').textContent=reports.filter(r=>r.status==='done').length;$('status').textContent=state.screening_busy?'选股中':state.busy?'分析中':'就绪';$('config').textContent=`AI ${state.ai_configured?'已配置':'未配置'} · 新闻 ${state.news_configured?'已配置':'未配置'}`;$('all').disabled=state.busy||!stocks.length;$('stocks').replaceChildren();if(!stocks.length)$('stocks').append(el('div','添加一只股票开始分析','empty'));for(const s of stocks){const row=el('div',null,'stockrow'),info=el('div');info.append(el('b',s.name),el('div',s.code,'muted'));const latest=reports.find(r=>r.stock.code===s.code&&r.status==='done'&&r.last_date);if(latest){const i=latest.indicators;info.append(el('div',Number(i.price).toFixed(2)+' · '+(i.change>0?'+':'')+Number(i.change).toFixed(2)+'% · '+latest.last_date,'stockquote '+(i.change>=0?'up':'down')))}const acts=el('div',null,'actions');acts.append(button('分析',()=>api('analyze','POST',{code:s.code}),state.busy),button('移除',()=>confirm('移除 '+s.name+'？历史报告仍保留。')?api('stocks/'+s.code,'DELETE'):Promise.resolve()));row.append(info,acts);$('stocks').append(row)}$('reports').replaceChildren();const q=$('reportSearch').value.trim().toLowerCase(),filter=$('reportFilter').value;const visible=reports.filter(r=>(page!=='history'||r.status==='done')&&(filter==='all'||r.status===filter)&&(!q||(r.stock.name+' '+r.stock.code).toLowerCase().includes(q)));if(!visible.length)$('reports').append(el('div','暂无符合条件的记录','empty'));const pageSize=15,totalPages=Math.max(1,Math.ceil(visible.length/pageSize));reportPage=Math.max(1,Math.min(reportPage,totalPages));$('pagination').hidden=!['history','tasks'].includes(page)||visible.length<=pageSize;$('pageNumber').textContent=reportPage+' / '+totalPages+' · '+visible.length+' 条';$('prevPage').disabled=reportPage<=1;$('nextPage').disabled=reportPage>=totalPages;for(const r of (page==='overview'?visible.slice(0,8):visible.slice((reportPage-1)*pageSize,reportPage*pageSize))){const b=el('button',null,'report'),line=el('div',null,'flex');line.append(el('b',r.stock.name+' · '+r.stock.code),el('span',({done:'已完成',queued:'排队中',running:'分析中',failed:'失败'})[r.status]||r.status,'tag '+r.status));b.append(line,el('small',new Date(r.created).toLocaleString('zh-CN')));b.setAttribute('aria-current',String(r.id===selected));b.onclick=()=>{selected=r.id;render()};$('reports').append(b)}if(selected&&['overview','history','tasks'].includes(page)){const r=reports.find(x=>x.id===selected);if(r){loadDetail(r);return}}detailRequest++;detailSignature='';detailData=null;if(askReport)resetAsk();$('detail').hidden=true}function show(r){$('detail').hidden=false;$('detailtitle').textContent=r.stock.name+' · '+r.stock.code;$('detaildate').textContent=[r.bars?.at(-1)?.date||new Date(r.created).toLocaleDateString(),r.source].filter(Boolean).join(' · ');$('warning').textContent=[r.error,r.warning].filter(Boolean).join('；');renderResearch(r);renderAskPanel(r);renderPositionSnapshot(r.position);renderDecisionDashboard(r.decision);renderMarketContext(r.market);renderCompanyContext(r.company);if(r.status==='failed'){$('analysis').append(document.createElement('br'),button('重试分析',()=>api('reports/'+encodeURIComponent(r.id)+'/retry','POST',{}),state.busy))}$('indicators').replaceChildren();$('news').replaceChildren();$('chart').replaceChildren();$('chart').onpointermove=null;$('chartInfo').textContent='暂无日线数据';if(r.bars?.length){drawChart(r.bars);const fields=[['收盘价','price'],['日涨跌%','change'],['MA5','ma5'],['MA10','ma10'],['MA20','ma20'],['RSI14','rsi'],['DIF','dif'],['MACD','macd']];for(const [label,key] of fields){const d=el('div');d.append(el('small',label),el('strong',Number(r.indicators[key]).toFixed(2)));$('indicators').append(d)}}if(r.news?.length){$('news').append(el('h2','参考新闻'));for(const n of r.news){const p=el('p');try{const u=new URL(n.url);if(['https:','http:'].includes(u.protocol)){const a=el('a',n.title);a.href=u.href;a.target='_blank';a.rel='noopener noreferrer';p.append(a)}else p.textContent=n.title}catch{p.textContent=n.title}if(n.provider||n.date)p.append(el('small',' · '+[n.provider,n.date].filter(Boolean).join(' · '),'muted'));$('news').append(p)}}}async function load(){if(loading){await loading;return load()}const task=(async()=>{const next=await api('state');const signature=JSON.stringify(next);if(signature!==stateSignature){state=next;stateSignature=signature;render()}})();loading=task;try{await task}finally{loading=false}}
async function loadDetail(summary){const signature=JSON.stringify(summary);if(detailSignature===signature&&detailData){show(detailData);return}if(detailSignature===signature)return;const request=++detailRequest;detailSignature=signature;detailData=null;$('detail').hidden=true;try{const full=await api('reports/'+encodeURIComponent(summary.id));if(request!==detailRequest||selected!==summary.id)return;detailData=full;show(full)}catch(e){if(request===detailRequest){detailSignature='';$('message').textContent=e.message}}}
function schedulePoll(){clearTimeout(pollTimer);if(document.hidden)return;pollTimer=setTimeout(async()=>{try{await load()}catch(e){$('message').textContent=e.message}finally{schedulePoll()}},state.busy?3000:30000)}
document.addEventListener('visibilitychange',()=>{clearTimeout(pollTimer);if(!document.hidden)load().catch(e=>$('message').textContent=e.message).finally(schedulePoll)});$('add').onsubmit=e=>{e.preventDefault();action(async()=>{await api('stocks','POST',{code:$('code').value,name:$('name').value});e.target.reset()})};$('all').onclick=()=>action(()=>api('analyze','POST',{}));async function loadAI(){const v=await api('settings/ai');$('aiBase').value=v.base_url||'';$('aiModel').value=v.model||'';$('aiAgentMode').value=v.agent_mode||'single';$('aiKey').value='';$('aiKeyStatus').textContent=v.has_key?'密钥已设置':'未设置密钥'}async function aiAction(fn){const m=$('aiMessage');$('saveAI').disabled=true;$('testAI').disabled=true;m.textContent='处理中…';try{await fn();m.textContent='操作成功'}catch(e){m.textContent=e.message}finally{$('saveAI').disabled=false;$('testAI').disabled=false}}$('aiForm').onsubmit=e=>{e.preventDefault();aiAction(async()=>{const data={base_url:$('aiBase').value,model:$('aiModel').value,agent_mode:$('aiAgentMode').value};if($('aiKey').value)data.api_key=$('aiKey').value;await api('settings/ai','PUT',data);await loadAI();await load()})};$('testAI').onclick=()=>aiAction(()=>api('settings/ai/test','POST',{}));loadAI().catch(e=>$('aiMessage').textContent=e.message);load().catch(e=>$('message').textContent=e.message);schedulePoll();

function drawChart(all){
 const svg=$('chart'),bars=all.slice(-range),offset=all.length-bars.length;
 const width=800,left=12,right=65,top=12,bottom=219,volTop=239,volBottom=294,step=(width-left-right)/bars.length;
 const prices=bars.flatMap(b=>[b.high,b.low]),min=Math.min(...prices),max=Math.max(...prices),pad=(max-min||max*.01||1)*.05;
 const lo=min-pad,hi=max+pad,py=v=>bottom-(v-lo)/(hi-lo)*(bottom-top),px=i=>left+(i+.5)*step;
 const volumeMax=Math.max(1,...bars.map(b=>b.volume));
 const node=(tag,attrs,text)=>{const n=document.createElementNS('http://www.w3.org/2000/svg',tag);for(const [k,v] of Object.entries(attrs))n.setAttribute(k,String(v));if(text!==undefined)n.textContent=text;svg.append(n);return n};
 for(let i=0;i<=4;i++){const v=lo+(hi-lo)*i/4,y=py(v);node('line',{x1:left,x2:width-right,y1:y,y2:y,stroke:'var(--line)','stroke-dasharray':'4 5'});node('text',{x:width-right+7,y:y+4,fill:'var(--muted)','font-size':11},v.toFixed(2))}
 bars.forEach((b,i)=>{const x=px(i),color=b.close>=b.open?'var(--up)':'var(--down)',body=Math.max(1,Math.abs(py(b.close)-py(b.open))),w=Math.max(1,step*.62),vh=b.volume/volumeMax*(volBottom-volTop);node('line',{x1:x,x2:x,y1:py(b.high),y2:py(b.low),stroke:color,'stroke-width':1});node('rect',{x:x-w/2,y:Math.min(py(b.open),py(b.close)),width:w,height:body,fill:color});node('rect',{x:x-w/2,y:volBottom-vh,width:w,height:vh,fill:color,opacity:.65})});
 for(const [n,color] of [[5,'#d6a84b'],[10,'#538fe3'],[20,'#b187df']]){const pts=[];bars.forEach((_,i)=>{const k=offset+i;if(k+1<n)return;const avg=all.slice(k+1-n,k+1).reduce((sum,b)=>sum+b.close,0)/n;pts.push(px(i)+','+py(avg))});if(pts.length>1)node('polyline',{points:pts.join(' '),fill:'none',stroke:color,'stroke-width':1.3})}
 const axisIndices=[...new Set([0,Math.floor((bars.length-1)/2),bars.length-1])];axisIndices.forEach((i,j)=>node('text',{x:px(i),y:312,fill:'var(--muted)','font-size':10,'text-anchor':j===0?'start':j===axisIndices.length-1?'end':'middle'},bars[i].date));
 node('text',{x:width-right+7,y:volTop+10,fill:'var(--muted)','font-size':10},'成交量');
 const cursor=node('line',{x1:0,x2:0,y1:top,y2:volBottom,stroke:'var(--muted)','stroke-dasharray':'3 3',visibility:'hidden'});
 const info=i=>{const b=bars[i];$('chartInfo').textContent=b.date+'　开 '+b.open.toFixed(2)+'　高 '+b.high.toFixed(2)+'　低 '+b.low.toFixed(2)+'　收 '+b.close.toFixed(2)+'　量 '+b.volume.toLocaleString('zh-CN')};
 info(bars.length-1);
 svg.onpointermove=e=>{const point=svg.createSVGPoint();point.x=e.clientX;point.y=e.clientY;const ctm=svg.getScreenCTM();if(!ctm)return;const p=point.matrixTransform(ctm.inverse()),i=Math.max(0,Math.min(bars.length-1,Math.floor((p.x-left)/step)));cursor.setAttribute('x1',px(i));cursor.setAttribute('x2',px(i));cursor.setAttribute('visibility','visible');info(i)};
 svg.onpointerleave=()=>{cursor.setAttribute('visibility','hidden');info(bars.length-1)};
}

let screeningData=null,screeningRefreshBusy=false,screeningViewedRun=null,screeningSelectedCodes=new Set();
function currentScreeningRun(){return screeningViewedRun||screeningData?.latest||null}
function screeningMoney(v){if(!Number.isFinite(Number(v)))return '—';const n=Number(v);return n>=100000000?(n/100000000).toFixed(2)+' 亿':n>=1000000?(n/1000000).toFixed(1)+' 百万':Math.round(n).toLocaleString('zh-CN')}
function renderScreening(data){
 $('screeningRun').disabled=!!data.busy;
 const status=$('screeningStatus'),results=$('screeningResults'),history=$('screeningHistory');
 status.replaceChildren();results.replaceChildren();history.replaceChildren();
 const run=screeningViewedRun||data.latest;
 $('screeningLatest').hidden=!screeningViewedRun;
 if(!run){status.append(el('p','尚无选股记录。设置成交额门槛后，可以开始第一次全市场选股。','muted'))}
 else{
  const labels={queued:'排队中',running:'进行中',completed:'已完成',failed:'失败',interrupted:'服务重启中断'};
  const stages={queued:'等待执行',snapshot:'获取完整市场快照',hard_filter:'硬过滤与预评分',daily_factors:'计算候选日线因子',completed:'完成',failed:'失败'};
  const meta=el('div',null,'screening-summary');
  meta.append(el('strong',(labels[run.status]||run.status)+' · '+(stages[run.stage]||run.stage)));
  meta.append(el('p','快照 '+Number(run.snapshot_count||0).toLocaleString('zh-CN')+' 只 · 支持代码 '+Number(run.supported_count||0).toLocaleString('zh-CN')+' 只 · 通过硬过滤 '+Number(run.filtered_count||0).toLocaleString('zh-CN')+' 只 · 日线进度 '+Number(run.progress_done||0)+'/'+Number(run.progress_total||0)+' · 已评分 '+Number(run.evaluated_count||0)+' 只 · 历史缺失 '+Number(run.missing_history_count||0)+' 只','muted'));
  if(run.as_of)meta.append(el('p','行情时间：'+new Date(run.as_of).toLocaleString('zh-CN')+' · 来源：'+(run.source||'—'),'muted'));
  if(run.error)meta.append(el('p','失败原因：'+run.error,'error'));
  for(const warning of run.warnings||[])meta.append(el('p','提示：'+warning,'muted'));
  if(screeningViewedRun)meta.append(el('p','当前正在查看历史选股记录；自动刷新不会切换当前结果。','muted'));
  status.append(meta);
  const candidates=run.candidates||[];
  if(candidates.length){
   const wrap=el('div',null,'screening-table-wrap'),table=el('table',null,'screening-table'),head=el('thead'),hr=el('tr');
   for(const label of ['选择','排名','股票','综合分','现价','涨跌幅','成交额','因子覆盖','入选理由 / 风险'])hr.append(el('th',label));
   head.append(hr);table.append(head);const body=el('tbody');
   for(const c of candidates){
    const row=el('tr'),checkCell=el('td');
    const check=el('input');check.type='checkbox';check.name='screeningCandidate';check.value=c.stock.code;check.checked=screeningSelectedCodes.has(c.stock.code);check.disabled=run.status!=='completed';check.onchange=()=>{if(check.checked)screeningSelectedCodes.add(c.stock.code);else screeningSelectedCodes.delete(c.stock.code);updateScreeningSelection()};checkCell.append(check);row.append(checkCell);
    for(const value of [String(c.rank),c.stock.name+' · '+c.stock.code,Number(c.score).toFixed(1),Number(c.price).toFixed(2),(Number(c.change_pct)>0?'+':'')+Number(c.change_pct).toFixed(2)+'%',screeningMoney(c.amount_cny),String(c.factor_coverage||0)+'/5']){
     const cell=el('td',value);row.append(cell)
    }
    const explain=el('td'),parts=[];
    for(const reason of c.reasons||[])parts.push('入选：'+reason);
    for(const risk of c.risks||[])parts.push('风险：'+risk);
    explain.append(el('small',parts.join('；')||'暂无补充说明','muted'));
    const factor=Object.entries(c.factor_scores||{}).map(([k,v])=>k+' '+Number(v).toFixed(0)).join(' · ');
    if(factor)explain.append(el('small',factor,'muted'));
    row.append(explain);body.append(row)
   }
   table.append(body);wrap.append(table);results.append(wrap);
   results.append(el('p','因子分为横截面相对分或技术因子分，缺失因子不按 0 分计入；综合分不是上涨概率。','muted'));
  }else if(run.status==='completed'){
   results.append(el('p','本次没有可展示的有效候选。请查看上方数据质量提示，或适当降低最低成交额。','muted'))
  }else{
   results.append(el('p','任务执行中，完成后会显示候选排名。','muted'))
  }
 }
 for(const item of data.history||[]){
  const b=el('button',null,'screening-history');b.type='button';
  b.append(el('strong',(item.status==='completed'?'已完成':item.status==='failed'?'失败':item.status==='interrupted'?'已中断':'进行中')+' · '+new Date(item.created_at).toLocaleString('zh-CN')));
  b.append(el('small','快照 '+Number(item.snapshot_count||0)+' · 评分 '+Number(item.evaluated_count||0)+' · '+(item.as_of?new Date(item.as_of).toLocaleString('zh-CN'):'时间未知'),'muted'));
  b.onclick=async()=>{try{const selected=await api('screening/runs/'+encodeURIComponent(item.id));screeningViewedRun=selected;screeningSelectedCodes.clear();renderScreening(screeningData)}catch(e){$('screeningMessage').textContent=e.message}};
  history.append(b)
 }
 updateScreeningSelection();
}
function updateScreeningSelection(){
 const run=currentScreeningRun(),count=screeningSelectedCodes.size;
 $('screeningSelectedCount').textContent=count?('已选择 '+count+' 只'):'尚未选择候选';
 $('screeningPromote').disabled=count===0||!run||run.status!=='completed';
}
async function refreshScreening(){
 if(screeningRefreshBusy)return;screeningRefreshBusy=true;
 try{const data=await api('screening');if(page!=='screening')return;const previousLatest=screeningData?.latest?.id;screeningData=data;if(!screeningViewedRun&&previousLatest&&data.latest?.id!==previousLatest)screeningSelectedCodes.clear();renderScreening(data)}
 catch(e){if(page==='screening')$('screeningMessage').textContent=e.message}
 finally{screeningRefreshBusy=false}
}
$('screeningRefresh').onclick=()=>refreshScreening();
$('screeningLatest').onclick=()=>{screeningViewedRun=null;screeningSelectedCodes.clear();refreshScreening()};
$('screeningForm').onsubmit=async e=>{
 e.preventDefault();const run=$('screeningRun');run.disabled=true;
 try{
  const candidateLimit=Number($('screeningLimit').value),minAmount=Number($('screeningMinAmount').value);
  screeningViewedRun=null;screeningSelectedCodes.clear();
  await api('screening/run','POST',{candidate_limit:candidateLimit,min_amount_cny:minAmount});
  $('screeningMessage').textContent='选股任务已提交，正在获取全市场快照。';await refreshScreening()
 }catch(err){$('screeningMessage').textContent=err.message}
 finally{run.disabled=!!screeningData?.busy}
};
$('screeningPromote').onclick=async()=>{
 const run=currentScreeningRun(),codes=[...screeningSelectedCodes];
 if(!codes.length||!run)return;
 const b=$('screeningPromote');b.disabled=true;
 try{
  const result=await api('screening/promote','POST',{run_id:run.id,codes});
  screeningSelectedCodes.clear();
  $('screeningMessage').textContent='已加入自选 '+(result.added||[]).length+' 只；已存在 '+(result.already_present||[]).length+' 只。可返回自选股提交 AI 深度分析。';
  await load();await refreshScreening()
 }catch(err){$('screeningMessage').textContent=err.message;updateScreeningSelection()}
};

const pages={screening:['全市场选股','基于完整市场快照和确定性量化因子筛选候选股票。'],backtest:['策略回测','以历史日线重算策略，模拟资金、仓位、费用与交易限制。'],ledger:['交易流水','手动记录成交、成本及已实现盈亏。'],evaluation:['历史验证','追踪报告完成后实际走势与规则表现。'],monitor:['市场监控','盘后市场复盘、自选股异动与历史记录。'],portfolio:['持仓管理','记录持股数量与成本，查看参考盈亏。'],overview:['今日投研','跟踪自选股，沉淀每一次分析。'],watchlist:['自选股','管理你关注的沪深股票，查看最近一次分析行情。'],history:['投研报告','查看已完成的历史分析及行情依据。'],tasks:['分析任务','查看排队、运行、成功及失败任务，并重试失败记录。'],settings:['系统设置','配置 AI 服务及模型。']};
function route(){const target=location.hash.slice(1);page=Object.hasOwn(pages,target)?target:'overview';selected=null;reportPage=1;$('pageTitle').textContent=pages[page][0];$('pageSubtitle').textContent=pages[page][1];$('metrics').hidden=page!=='overview';$('lists').hidden=['settings','portfolio','monitor','evaluation','ledger','backtest','screening'].includes(page);$('screening').hidden=page!=='screening';if(page==='screening')refreshScreening();$('ledger').hidden=page!=='ledger';if(page==='ledger')refreshLedger();$('backtest').hidden=page!=='backtest';if(page==='backtest')refreshBacktest(true);$('evaluation').hidden=page!=='evaluation';if(page==='evaluation')refreshEvaluation(true);$('monitor').hidden=page!=='monitor';if(page==='monitor')refreshMonitor(true);$('portfolio').hidden=page!=='portfolio';$('watchlist').hidden=!['overview','watchlist'].includes(page);$('history').hidden=!['overview','history','tasks'].includes(page);$('settings').hidden=page!=='settings';if(page==='settings')refreshSourceHealth();$('filters').hidden=page==='overview';$('reportFilter').hidden=page==='history';$('reportFilter').value='all';$('reportSearch').value='';$('historyTitle').textContent=page==='tasks'?'任务记录':page==='history'?'历史报告':'最近分析';$('lists').classList.toggle('single',page!=='overview');$('all').hidden=['settings','history','portfolio','monitor','evaluation','ledger','backtest','screening'].includes(page);document.querySelectorAll('.nav a').forEach(a=>{const active=a.getAttribute('href')==='#'+page;a.classList.toggle('active',active);if(active)a.setAttribute('aria-current','page');else a.removeAttribute('aria-current')});render();window.scrollTo(0,0)}
function setTheme(theme){document.documentElement.dataset.theme=theme;$('theme').textContent=theme==='light'?'深色模式':'浅色模式';try{localStorage.setItem('stockpilot-theme',theme)}catch{}}
let initial='dark';try{initial=localStorage.getItem('stockpilot-theme')||'dark'}catch{}setTheme(initial==='light'?'light':'dark');$('theme').onclick=()=>setTheme(document.documentElement.dataset.theme==='light'?'dark':'light');
$('reportSearch').oninput=()=>{selected=null;reportPage=1;render()};$('reportFilter').onchange=()=>{selected=null;reportPage=1;render()};$('prevPage').onclick=()=>{reportPage--;selected=null;render()};$('nextPage').onclick=()=>{reportPage++;selected=null;render()};document.querySelectorAll('[data-range]').forEach(b=>b.onclick=()=>{range=Number(b.dataset.range);document.querySelectorAll('[data-range]').forEach(c=>c.setAttribute('aria-pressed',String(c===b)));if(detailData&&detailData.id===selected)show(detailData)});window.addEventListener('hashchange',route);

$('logout').onclick=async()=>{try{await api('auth/logout','POST',{});location.replace('/login')}catch(e){$('message').textContent=e.message}};

async function loadRuntime(){const v=await api('settings/runtime');$('scheduleEnabled').checked=v.schedule_enabled;const cal=v.calendar;if(cal)$('calendarStatus').textContent=cal.calendar_verified?cal.calendar_year+' 年官方休市日历已内置'+(cal.extra_closed_days?' · 额外休市 '+cal.extra_closed_days+' 天':''):cal.calendar_year+' 年官方日历未覆盖，暂按周一至周五及手动休市日期执行';$('scheduleTime').value=v.schedule_time||'08:00';$('tavilyKey').value='';$('braveKey').value='';$('clearBrave').checked=false;$('braveStatus').textContent=v.has_brave_key?'Brave 密钥已保存':'Brave 未配置';for(const id of ['bocha','serpapi','minimax']){$(id+'Key').value='';$('clear'+id[0].toUpperCase()+id.slice(1)).checked=false;$(id+'Status').textContent=v['has_'+id+'_key']?'密钥已保存':'未配置'}$('searxngStatus').textContent=v.has_searxng?'SearXNG 已通过部署环境配置':'SearXNG 未配置（部署环境 SEARXNG_URL）';$('newsOrder').value=v.news_order||'tavily,brave,bocha,serpapi,minimax,searxng';$('telegramToken').value='';$('telegramChat').value=v.telegram_chat||'';$('clearTavily').checked=false;$('clearTelegram').checked=false;$('newsStatus').textContent=v.has_tavily_key?'Tavily 已配置':'Tavily 未配置';$('telegramStatus').textContent=v.telegram_configured?'Telegram 已配置':'Telegram 未配置'}
async function runtimeAction(fn){const m=$('runtimeMessage');const buttons=['saveRuntime','testNews','testTelegram'].map($);buttons.forEach(b=>b.disabled=true);m.textContent='处理中…';try{await fn();m.textContent='操作成功'}catch(e){m.textContent=e.message}finally{buttons.forEach(b=>b.disabled=false)}}
$('runtimeForm').onsubmit=e=>{e.preventDefault();runtimeAction(async()=>{const data={schedule_enabled:$('scheduleEnabled').checked,schedule_time:$('scheduleTime').value,telegram_chat:$('telegramChat').value};if($('tavilyKey').value)data.tavily_key=$('tavilyKey').value;if($('telegramToken').value)data.telegram_token=$('telegramToken').value;if($('clearTavily').checked)data.tavily_key='';if($('braveKey').value)data.brave_key=$('braveKey').value;if($('clearBrave').checked)data.brave_key='';for(const id of ['bocha','serpapi','minimax']){if($(id+'Key').value)data[id+'_key']=$(id+'Key').value;if($('clear'+id[0].toUpperCase()+id.slice(1)).checked)data[id+'_key']=''}data.news_order=$('newsOrder').value;if($('clearTelegram').checked){data.telegram_token='';data.telegram_chat=''}await api('settings/runtime','PUT',data);await loadRuntime();await load()})};
$('testNews').onclick=()=>runtimeAction(async()=>{const v=await api('settings/runtime/test-news','POST',{provider:$('newsTestProvider').value});if(v.source)$('newsStatus').textContent='测试成功 · '+v.source});$('testTelegram').onclick=()=>runtimeAction(()=>api('settings/runtime/test-telegram','POST',{}));loadRuntime().catch(e=>$('runtimeMessage').textContent=e.message);

function renderResearch(r){
 const root=$('analysis');root.replaceChildren();
 if(r.model)root.append(el('div','分析模型：'+r.model,'research-model muted'));
 const v=r.research;
 if(!v){root.append(el('div',r.analysis||'暂无完整报告','research-plain'));return}
 const summary=el('section',null,'research-section research-summary');summary.append(el('h3','核心结论'),el('p',v.summary));root.append(summary);
 const trend=el('section',null,'research-section');trend.append(el('h3','趋势与技术面'),el('p',v.trend));root.append(trend);
 const grid=el('div',null,'research-grid');
 for(const [title,key,cls] of [['已知利好','positives','research-positive'],['已知利空','negatives','research-negative'],['关键风险','risks','research-risk'],['后续观察条件','watch','research-watch']]){
  const section=el('section',null,'research-section '+cls);section.append(el('h3',title));const items=Array.isArray(v[key])?v[key]:[];
  if(!items.length)section.append(el('p','暂无明确依据','muted'));else{const ul=el('ul');for(const item of items)ul.append(el('li',item));section.append(ul)}grid.append(section);
 }root.append(grid);
 const limits=el('section',null,'research-section research-limits');limits.append(el('h3','数据局限'),el('p',v.limitations));root.append(limits);
}

function renderMarketContext(m){
 const root=$('marketContext');root.replaceChildren();root.hidden=!m;if(!m)return;
 root.append(el('h2','市场数据快照'),el('p',m.source+' · 采集时间 '+new Date(m.fetched_at).toLocaleString('zh-CN')+'（非交易所时间）','muted'));
 function group(title,values){const valid=values.filter(x=>typeof x[1]==='number'&&Number.isFinite(x[1]));if(!valid.length)return;root.append(el('h3',title));const grid=el('div',null,'numbers');for(const [label,n,unit='',scale=1] of valid){const d=el('div');d.append(el('small',label),el('strong',(n/scale).toFixed(2)+unit));grid.append(d)}root.append(grid)}
 const q=m.quote;if(q){root.append(el('p','个股行情来源：'+(q.source||m.source)+(q.as_of?' · 行情时间 '+q.as_of:''),'muted'));group('个股行情与估值',[['最新价',q.price,'元'],['涨跌幅',q.change_pct,'%'],['成交额',q.amount_cny,'亿',1e8],['换手率',q.turnover_pct,'%'],['量比',q.volume_ratio],['动态 PE',q.pe_dynamic],['PB',q.pb],['总市值',q.market_cap_cny,'亿',1e8]]);if(q.industry)root.append(el('p','行业：'+q.industry,'muted'));const sector=m.sector_linkage;if(sector){root.append(el('h3','个股所属行业联动'),el('p',sector.industry+' · '+sector.board_code+' · 行业数据日期 '+sector.day,'muted'));group('个股与行业相对表现',[['个股当日涨跌幅',sector.stock_change_pct,'%'],['行业当日涨跌幅',sector.industry_change_pct,'%'],['个股相对行业差',sector.relative_day_pct,'百分点'],['行业近5日',sector.return_5d_pct,'%'],['行业近10日',sector.return_10d_pct,'%']])}}
 group('大盘指数涨跌幅',(m.indices||[]).map(x=>[x.name||x.code,x.change_pct,'%']));
 group('行业涨幅前列',(m.leading_industries||[]).map(x=>[x.name||x.code,x.change_pct,'%']));
 group('最近交易日主力净流入（供应商估算）',(m.flows||[]).map(x=>[x.date,x.main_net_cny,'万',1e4]));
 for(const w of m.warnings||[])root.append(el('p',w,'muted'));
}

function renderCompanyContext(c){
 const root=$('companyContext');root.replaceChildren();root.hidden=!c;if(!c)return;
 root.append(el('h2','财务指标与公司公告'),el('p',c.source+' · 采集时间 '+new Date(c.fetched_at).toLocaleString('zh-CN'),'muted'));
 const metrics=[['营业总收入','revenue_cny','亿',1e8],['归母净利润','parent_net_profit_cny','亿',1e8],['营收同比','revenue_yoy_pct','%',1],['归母净利润同比','profit_yoy_pct','%',1],['加权 ROE','weighted_roe_pct','%',1],['基本 EPS','basic_eps_cny','元',1],['毛利率','gross_margin_pct','%',1],['每股经营现金流','operating_cash_flow_per_share_cny','元',1],['每股净资产','book_value_per_share_cny','元',1]];
 const periods=c.financials||[];
 if(periods.length){
  root.append(el('h3','最近披露的财务指标（报告期累计）'));
  for(const [i,p] of periods.entries()){
   const section=el('details');section.open=i===0;
   section.append(el('summary',p.period+' · 披露 '+p.disclosure_date));
   const grid=el('div',null,'numbers');
   for(const [label,key,unit,scale] of metrics){const d=el('div');const n=p[key];d.append(el('small',label),el('strong',typeof n==='number'&&Number.isFinite(n)?(n/scale).toFixed(2)+unit:'—'));grid.append(d)}
   section.append(grid);if(p.supplement){const s=p.supplement;const fmt=(n,scale,unit)=>typeof n==='number'&&Number.isFinite(n)?(n/scale).toFixed(2)+unit:'—';appendPositionMetrics(section,[['资产负债率',fmt(s.debt_assets_pct,1,'%')],['经营现金流净额（累计）',fmt(s.operating_cash_flow_cny,1e8,'亿')],['销售净利率',fmt(s.net_margin_pct,1,'%')],['利息保障倍数',fmt(s.interest_coverage,1,'倍')]]);section.append(el('p',s.source+' · '+(s.disclosure_date?'披露 '+s.disclosure_date:'补充接口未提供披露日期，修订版本可能不同'),'muted'))}root.append(section);
  }
 }
 if(c.announcements?.length){
  root.append(el('h3','最近公司公告'),el('p','优先核查公告最多五条尽力获取第一页正文摘录，其余仅有索引；不代表阅读完整公告。','muted'));
  for(const n of c.announcements){const p=el('p');p.append(el('small',n.date+' · '));try{const u=new URL(n.url);if(u.protocol==='https:'&&u.hostname==='data.eastmoney.com'){const a=el('a',n.title);a.href=u.href;a.target='_blank';a.rel='noopener noreferrer';p.append(a)}else p.append(el('span',n.title))}catch{p.append(el('span',n.title))}root.append(p);if(n.excerpt){const d=el('details');d.append(el('summary','正文第一页摘录（不完整）'),el('div',n.excerpt,'reporttext'));root.append(d)}else if(n.excerpt_status==='unavailable')root.append(el('p','正文摘录暂不可用','muted'))}
 }
 for(const w of c.warnings||[])root.append(el('p',w,'muted'));
}

let stockSearchTimer=null,stockSearchRequest=null,stockSearchSequence=0;
$('stockQuery').addEventListener('input',()=>{
 clearTimeout(stockSearchTimer);stockSearchRequest?.abort();const seq=++stockSearchSequence;
 const q=$('stockQuery').value.trim(),root=$('stockSearchResults'),status=$('stockSearchStatus');
 root.replaceChildren();status.textContent='';if(!q)return;
 status.textContent='搜索中…';
 stockSearchTimer=setTimeout(async()=>{
  const controller=new AbortController();stockSearchRequest=controller;
  try{
   const res=await fetch('/api/stocks/search?q='+encodeURIComponent(q),{headers:{'X-StockPilot':'1'},signal:controller.signal});
   if(seq!==stockSearchSequence)return;
   if(res.status===401){location.replace('/login');return}
   const data=await res.json();if(seq!==stockSearchSequence)return;
   if(!res.ok)throw Error(data.error||'搜索暂不可用');
   status.textContent=data.length?'选择结果后点击添加':'未找到股票，可手动添加';
   for(const s of data){
    const b=el('button',s.name+' · '+s.code,'stock-search-option');b.type='button';
    b.onclick=()=>{++stockSearchSequence;stockSearchRequest?.abort();clearTimeout(stockSearchTimer);$('code').value=s.code;$('name').value=s.name;$('stockQuery').value='';root.replaceChildren();status.textContent='已填入，点击添加确认'};
    root.append(b);
   }
  }catch(e){if(seq===stockSearchSequence&&e.name!=='AbortError')status.textContent=e.message+'，也可手动添加'}
 },350);
});

function renderDecisionDashboard(d){
 const root=$('decisionDashboard');root.replaceChildren();root.hidden=!d;if(!d)return;
 root.append(el('h2','规则决策仪表盘'),el('p','日线 '+d.date+' · '+d.version+' · 规则评分并非上涨概率，未经回测校准。','muted'));
 const num=x=>typeof x==='number'&&Number.isFinite(x)?x.toFixed(2):'—';
 const metrics=[['综合规则评分',d.score==null?'数据不足':d.score+'/100'],['规则输入完整度',d.coverage_pct+'%'],['短期均线趋势',d.short_trend],['中期均线趋势',d.medium_trend],['20日区间下沿（潜在支撑）',num(d.range_low)],['20日区间上沿（潜在压力）',num(d.range_high)],['ATR14（简单均值）',num(d.atr14)],['ATR14 / 收盘价',num(d.atr_pct)+'%'],['波动提示',d.risk_level]];
 const t=d.technical_context;if(t){const pct=x=>x==null?'—':num(x)+'%';metrics.push(['MA5乖离率',pct(t.bias_ma5_pct)],['MA10乖离率',pct(t.bias_ma10_pct)],['MA20乖离率',pct(t.bias_ma20_pct)],['日线放量倍数（前5根均量）',t.daily_volume_ratio==null?'—':num(t.daily_volume_ratio)+'×'],['均线排列',t.ma_alignment||'—'],['追高风险（MA5）',t.chase_risk==null?'数据不足':t.chase_risk?'超过5%阈值':'未触发5%阈值'])}
 const grid=el('div',null,'numbers');for(const [label,val] of metrics){const node=el('div');node.append(el('small',label),el('strong',val));grid.append(node)}root.append(grid);
 root.append(el('p','区间、ATR及乖离率采用历史日线复权口径；放量倍数不同于盘中量比。5%为固定规则阈值，不是买卖指令。','muted'));
 const q=d.quant_factors;if(q){root.append(el('h3','量化多因子引擎（独立快照）'),el('p',q.version+' · '+q.data_date+' · '+q.price_basis+' · '+q.bars_analyzed+' 根有效日线'+(q.data_source?' · '+q.data_source:''),'muted'));if(!q.sufficient_data){root.append(el('p','有效日线少于20根，量化因子数据不足。','muted'))}else{const pct=x=>x==null?'—':num(x)+'%';const fmt=x=>x==null?'—':num(x);appendPositionMetrics(root,[['独立因子分数（非概率）',q.quant_composite_score+'/100'],['量化状态',q.quant_regime],['BOLL 下/中/上轨',num(q.boll_lower)+' / '+num(q.boll_mid)+' / '+num(q.boll_upper)],['BOLL %B / 带宽',num(q.boll_pct_b)+' / '+pct(q.boll_bandwidth_pct)],['BOLL 收缩/前一日收缩/突破',[q.boll_squeeze,q.boll_squeeze_prior,q.boll_squeeze_breakout].map(v=>v?'是':'否').join(' / ')],['Donchian 20日高/低',fmt(q.donchian_high_20)+' / '+fmt(q.donchian_low_20)],['Donchian 10日高/低',num(q.donchian_high_10)+' / '+num(q.donchian_low_10)],['Donchian 信号',q.donchian_signal],['ATR14 / ATR%',num(q.atr_14)+' / '+pct(q.atr_pct)],['ATR 2倍止损 / 2R目标',num(q.atr_stop_loss_long)+' / '+num(q.atr_take_profit_2r)],['ATR 追踪止损',fmt(q.atr_trailing_stop_long)+(q.atr_trailing_stop_breached?'（已触发）':'')],['HV20 年化波动率',pct(q.hv_20_annualized_pct)],['VCP 收缩比',q.vcp_contraction_ratio==null?'—':num(q.vcp_contraction_ratio)+'×'],['KDJ K / D / J',num(q.kdj_k)+' / '+num(q.kdj_d)+' / '+num(q.kdj_j)],['KDJ 状态',q.kdj_status],['ADX14 / +DI / -DI',fmt(q.adx_14)+' / '+fmt(q.plus_di_14)+' / '+fmt(q.minus_di_14)],['ADX 趋势强度/方向',q.adx_regime+' / '+q.adx_direction],['OBV / OBV MA20',num(q.obv)+' / '+num(q.obv_ma20)],['OBV 趋势/背离',q.obv_trend+' / '+q.obv_divergence],['VWAP20 / 偏离',fmt(q.vwap_20)+' / '+pct(q.vwap_bias_pct)],['MFI14 / 状态',fmt(q.mfi_14)+' / '+q.mfi_status],['ROC 5/20/60日',pct(q.roc_5_pct)+' / '+pct(q.roc_20_pct)+' / '+pct(q.roc_60_pct)],['60日最大回撤',pct(q.max_drawdown_60_pct)],['距60日最高价',pct(q.dist_from_high_60_pct)],['Sharpe60（无风险利率0）',fmt(q.sharpe_60)]]);if(q.factor_signals?.length){root.append(el('p','因子观察：'+q.factor_signals.join('；'),'muted'))}}root.append(el('p','量化因子基于历史前复权日线；Donchian 通道排除当前K线，60日风险指标需足够样本。独立因子分数是规则启发式，不是收益概率、策略回测或交易指令。','muted'))}
 const ss=d.strategy_snapshot;if(ss){const names={buy:'偏多观察',sell:'偏空观察',hold:'观望',unavailable:'数据不足',blocked:'已拦截',insufficient:'证据不足',conflict:'观点冲突',ready:'已合成'};const label=v=>names[v]||v||'—';root.append(el('h3','多策略决策（规则观察）'),el('p',ss.version+' · '+ss.data_date+' · 前复权日线 · 未回测','muted'));appendPositionMetrics(root,[['综合方向',label(ss.final_signal)],['状态',label(ss.status)],['有效策略',ss.valid_count+'/'+(ss.opinions||[]).length],['同向比例',ss.agreement_pct==null?'—':num(ss.agreement_pct)+'%']]);for(const reason of ss.blockers||[])root.append(el('p','风控：'+reason,'muted'));for(const op of ss.opinions||[]){root.append(el('h4',op.name+' · '+label(op.signal)));for(const reason of op.reasons||[])root.append(el('p',reason,'muted'))}root.append(el('p','同向比例不是预测胜率；策略共享行情数据，不能作为独立统计证据。不自动交易，不生成实盘委托价。','muted'))}
 const at=d.agent_trace;if(at){const dirs={up:'偏多',down:'偏空',uncertain:'不确定'},states={ok:'完成',missing:'证据缺失',failed:'失败',timeout:'超时',skipped:'预算不足'};root.append(el('h3','AI 多 Agent 研究'),el('p',at.version+' · '+at.model+' · 成功 '+at.completed+'/'+at.stages.length+' · '+(at.forced_uncertain?'风险或证据限制：方向不确定':'可供综合分析')+'；同模型分域观点，不是独立统计证据','muted'));for(const reason of at.guard_reasons||[])root.append(el('p','限制：'+reason,'muted'));const audit=at.decision_audit;if(audit){root.append(el('h4','方向决策审计'),el('p','模式 '+(at.mode||'—')+' · 综合模型原始方向 '+(dirs[audit.model_forecast]||'—')+' → 最终 '+(dirs[audit.final_forecast]||'—')+' · '+(audit.overridden?'已拦截/调整':audit.status==='failed'?'综合失败':'未调整'),'muted'));for(const [label,ids] of [['偏多',audit.up_roles],['偏空',audit.down_roles],['不确定',audit.uncertain_roles]])root.append(el('p',label+'：'+(ids||[]).map(id=>at.stages.find(s=>s.id===id)?.name||id).join('、'),'muted'));for(const x of audit.degraded||[])root.append(el('p','降级：'+(at.stages.find(s=>s.id===x.role)?.name||x.role)+' · '+(states[x.status]||x.status),'muted'))}for(const s of at.stages){const detail=el('details',null,'decision-dimension');detail.append(el('summary',s.name+' · '+(states[s.status]||s.status)+' · '+(dirs[s.direction]||'—')+' · '+s.duration_ms+'ms'));if(s.summary)detail.append(el('p',s.summary));if(s.risk_level)detail.append(el('p','风险意见：'+s.risk_level,'muted'));if(s.tool)detail.append(el('p','只读工具 '+s.tool.name+' · '+({read:'快照读取成功',rejected:'调用拒绝',failed:'请求失败'}[s.tool.status]||s.tool.status)+' · '+s.tool.result_bytes+' bytes','muted'));root.append(detail)}const sr=at.skill_runtime;if(sr){root.append(el('h4','策略 Skill 协作'),el('p','市场状态 '+(sr.regime||'未识别')+' · 选中 '+(sr.selected_ids||[]).length+' 个 · 并发 '+sr.max_concurrency+' · 成功 '+sr.completed+' · 失败/缺失 '+sr.failed,'muted'));const sy=sr.synthesis;if(sy){root.append(el('p','合成方向 '+(sy.final_signal||'—')+' · 共识 '+(sy.consensus_level||'—')+' · 冲突 '+(sy.conflict_severity||'—')+' · 有效观点 '+sy.valid_count+'/'+sy.total_count,'muted'));if(sy.summary)root.append(el('p',sy.summary,'muted'));for(const [title,items] of [['支持观点',sy.supporting_skills],['异议观点',sy.opposing_skills]]){if(items?.length)root.append(el('p',title+'：'+items.map(x=>x.display_name+'（'+x.signal+'，置信度 '+num(x.confidence*100)+'%）').join('；'),'muted'))}}const skillStates={queued:'排队中',ok:'完成',missing:'证据缺失',failed:'失败',timeout:'超时'};for(const skill of sr.stages||[]){const detail=el('details',null,'decision-dimension');detail.append(el('summary',skill.display_name+' · '+(skillStates[skill.status]||skill.status)+' · '+(skill.signal||'—')+' · '+skill.duration_ms+'ms'));if(skill.summary)detail.append(el('p',skill.summary));for(const item of skill.evidence||[])detail.append(el('p','依据：'+item,'muted'));for(const item of skill.risks||[])detail.append(el('p','风险：'+item,'muted'));root.append(detail)}for(const diagnostic of sr.diagnostics||[])root.append(el('p','Skill 诊断：'+(diagnostic.skill_id?diagnostic.skill_id+' · ':'')+diagnostic.reason+(diagnostic.message?' · '+diagnostic.message:''),'muted'))}}
 const chip=d.chip_distribution;if(chip){const rawCYQ=chip.method==='tushare-cyq-chips-v1';root.append(el('h3',rawCYQ?'筹码分布（Tushare 原始 CYQ）':'筹码分布（模型估算）'));const pct=x=>num(x)+'%';const chipMetrics=[['获利比例'+(rawCYQ?'':'（估算）'),pct(chip.profit_pct)],['平均成本'+(rawCYQ?'':'（估算）'),num(chip.average_cost)],['70%成本区间',num(chip.low70)+' – '+num(chip.high70)],['70%集中度',pct(chip.concentration70_pct)],['90%成本区间',num(chip.low90)+' – '+num(chip.high90)],['90%集中度',pct(chip.concentration90_pct)]];if(!rawCYQ)chipMetrics.push(['初始分布残留权重',pct(chip.seed_residual_pct)]);appendPositionMetrics(root,chipMetrics);root.append(el('p',chip.source+' · '+chip.date+' · '+(rawCYQ?'单日原始价位占比':' '+chip.days+' 根日线')+' · '+chip.method+'；'+(rawCYQ?'指标按原始价格占比计算，图形为价格分布展示':'均匀分布及换手衰减假设')+'；不代表真实持仓，不作为确定性支撑压力。','muted'));if(chip.warning)root.append(el('p','筹码数据源提示：'+chip.warning,'muted'));const bars=el('div');for(const bin of chip.bins||[]){const line=el('div',null,'stockrow');const label=el('span',num(bin.price)+' 元');const meter=el('progress');meter.max=Math.max(1,...chip.bins.map(b=>b.weight_pct));meter.value=bin.weight_pct;meter.setAttribute('aria-label',num(bin.price)+' 元 '+pct(bin.weight_pct));line.append(label,meter,el('span',pct(bin.weight_pct)));bars.append(line)}root.append(bars)}else{root.append(el('p','筹码分布：未取得有效数据或历史报告未包含该模块。','muted'))}
 const levels=d.action_levels;if(levels){root.append(el('h3','买卖参考区间（历史复权场景）'),el('p',levels.reason,'muted'));for(const s of levels.scenarios||[]){const section=el('details',null,'decision-dimension');section.open=true;section.append(el('summary',(s.kind==='ideal'?'MA5 理想回踩观察':'MA10 次优回踩观察')+' · '+num(s.entry_low)+' – '+num(s.entry_high)));appendPositionMetrics(section,[['参考中心',num(s.entry)],['止损参考',num(s.stop_loss)],['止盈参考（20日高点）',num(s.take_profit)],['假设风险幅度',num(s.risk_pct)+'%'],['假设目标幅度',num(s.reward_pct)+'%'],['收益风险比（中心价）',num(s.reward_risk_ratio)+':1']]);root.append(section)}root.append(el('p','同一报告历史前复权口径，不是当前委托价格。未计入跳空、涨跌停、T+1、费用及滑点，目标未必达到，实际亏损可能超过参考风险。','muted'))}
 const checklist=d.trading_checklist;if(checklist){root.append(el('h3','交易纪律与操作检查清单'));const counts=checklist.counts||{};appendPositionMetrics(root,[['满足',counts.pass??0],['注意',counts.watch??0],['不满足',counts.fail??0],['数据不足',counts.unknown??0]]);const states={pass:['满足','up'],watch:['注意','muted'],fail:['不满足','down'],unknown:['数据不足','muted']};for(const item of checklist.items||[]){const section=el('details',null,'decision-dimension');section.open=true;const summary=el('summary');const s=states[item.status]||states.unknown;summary.append(el('strong',s[0]+' · ',s[1]),document.createTextNode(item.label));section.append(summary,el('p',item.detail,'muted'));root.append(section)}root.append(el('p',checklist.version+' · 单项规则独立判断，不构成交易信号；缺失不等于不满足，满足不等于安全。','muted'))}
 const fundamental=d.fundamental_review;if(fundamental){root.append(el('h3','基本面与估值观察'));const fmt=(v,unit='')=>v==null?'—':num(v)+unit;appendPositionMetrics(root,[['动态PE（行情源）',fmt(fundamental.pe_dynamic,'倍')],['PB（行情源）',fmt(fundamental.pb,'倍')],['经营现金流/归母净利润（参考）',fmt(fundamental.cash_profit_ratio,'倍')],['同期营收变化',fmt(fundamental.revenue_change_pct,'%')],['同期归母净利润变化',fmt(fundamental.profit_change_pct,'%')],['同期ROE变化',fmt(fundamental.roe_change_pp,'个百分点')],['同期毛利率变化',fmt(fundamental.gross_margin_change_pp,'个百分点')]]);root.append(el('p','财务报告期 '+(fundamental.period||'—')+' · 上年同期 '+(fundamental.previous_period||'—')+' · 估值来源 '+(fundamental.quote_source||'—')+' · 快照日期 '+(fundamental.quote_as_of||'未知'),'muted'));for(const note of fundamental.notes||[])root.append(el('p',note,'muted'))}
 const notices=d.notice_review;if(notices){root.append(el('h3','公告事件分类与优先核查'));appendPositionMetrics(root,[['公告索引',notices.total],['优先核查',notices.priority_count],['已取得第一页摘录',notices.excerpt_count]]);root.append(el('p','标题关键词匹配，不代表事件已经发生或确定利好利空；请核查原文及计划、终止、解除等状态。','muted'));for(const n of notices.events||[]){const section=el('details',null,'decision-dimension');section.open=n.priority==='high';section.append(el('summary',(n.priority==='high'?'优先核查 · ':n.priority==='normal'?'关注 · ':'未分类 · ')+n.date+' · '+n.title));for(const t of n.tags||[])section.append(el('p',t.label+' · 标题匹配：'+t.keyword,'muted'));try{const u=new URL(n.url);if(u.protocol==='https:'&&u.hostname==='data.eastmoney.com'){const a=el('a','查看公告原文');a.href=u.href;a.target='_blank';a.rel='noopener noreferrer';section.append(a)}}catch{}section.append(el('p',n.has_excerpt?'已取得第一页摘录，详见公司公告':'仅有公告索引，正文待核查','muted'));root.append(section)}}
 const names={technical:'技术面（40%）',fundamental:'财务面（30%）',flow:'资金面（20%）',market:'市场面（10%）'};
 for(const x of d.dimensions||[]){const section=el('details',null,'decision-dimension');const name=names[x.key]||x.key;
 section.append(el('summary',name+' · '+(x.score==null?'数据不足':x.score+'/100')+' · '+x.available+'/'+x.total+' 项输入'));
 if(x.score!=null){const progress=el('progress');progress.max=100;progress.value=x.score;progress.setAttribute('aria-label',name+'规则评分');section.append(progress)}
 for(const s of x.signals||[])section.append(el('p',s,'muted'));root.append(section)}
 if(d.risks?.length){root.append(el('h3','风险与缺失数据提示'));for(const s of d.risks)root.append(el('p',s,'muted'))}
}

function positionMoney(n){return typeof n==='number'&&Number.isFinite(n)?n.toFixed(2)+' 元':'—'}
function appendPositionMetrics(root,values){const grid=el('div',null,'numbers');for(const [label,value] of values){const d=el('div');d.append(el('small',label),el('strong',value));grid.append(d)}root.append(grid)}
function renderPortfolio(){
 const p=state.portfolio||{rows:[],total_cost_cny:0,quoted_count:0},rows=p.rows||[],totals=$('portfolioTotals'),root=$('portfolioRows');
 totals.replaceChildren();root.replaceChildren();
 for(const [label,val] of [['记录总成本',positionMoney(p.total_cost_cny)],['有报价持仓市值',p.quoted_count?positionMoney(p.quoted_value_cny):'—'],['有报价持仓浮盈亏',p.quoted_count?positionMoney(p.quoted_profit_cny):'—'],['报价覆盖',p.quoted_count+'/'+rows.length],['流水已实现盈亏',p.ledger_count?positionMoney(p.realized_fen/100):'—'],['最大持仓市值占比',p.largest_weight_pct==null?'报价不完整':p.largest_weight_pct.toFixed(2)+'%']]){const d=el('div');d.append(el('small',label),el('strong',val));totals.append(d)}
 const select=$('positionCode'),old=select.value;select.replaceChildren();
 for(const s of state.stocks||[]){const o=el('option',s.name+' · '+s.code);o.value=s.code;select.append(o)}
 if([...select.options].some(o=>o.value===old))select.value=old;
 $('positionForm').querySelector('button[type=submit]').disabled=!select.options.length;
 if(!rows.length)root.append(el('p','暂无持仓，先添加自选股，再记录持股数量和成本。','muted'));
 for(const row of rows){const v=row.snapshot,s=row.stock,div=el('div',null,'position-row');
  const head=el('div',null,'flex');head.append(el('b',s.name+' · '+s.code));
  const acts=el('div',null,'actions'),edit=el('button','编辑');edit.type='button';edit.onclick=()=>{select.value=s.code;fillPosition()};if(row.ledger_managed){const link=el('a','流水管理');link.href='#ledger';acts.append(link)}else{acts.append(edit,button('清除',()=>confirm('清除 '+s.name+' 的持仓记录？历史报告仍保留。')?api('positions/'+s.code,'DELETE'):Promise.resolve()))}head.append(acts);div.append(head);
  appendPositionMetrics(div,[['市值占比',row.weight_pct==null?'—':row.weight_pct.toFixed(2)+'%'],['股数',String(v.position.shares)],['成本价',positionMoney(v.position.cost_price)],['参考现价',positionMoney(v.price)],['参考市值',positionMoney(v.market_value_cny)],['浮动盈亏',positionMoney(v.profit_cny)],['浮动盈亏率',v.profit_pct==null?'—':v.profit_pct.toFixed(2)+'%']]);
  div.append(el('p',v.price==null?'暂无未复权快照，请分析该股票':(v.quote_source||'行情快照')+' · '+(v.quote_as_of?'行情时间 '+v.quote_as_of:'行情时间未提供')+(v.collected_at?' · 采集 '+new Date(v.collected_at).toLocaleString('zh-CN'):''),'muted'));root.append(div);
 }
}
function fillPosition(){const v=(state.portfolio?.rows||[]).find(x=>x.stock.code===$('positionCode').value)?.snapshot?.position;$('positionShares').value=v?.shares??'';$('positionCost').value=v?.cost_price??'';$('positionAI').checked=!!v?.include_in_ai}
$('positionCode').onchange=fillPosition;
$('positionForm').onsubmit=e=>{e.preventDefault();action(async()=>{await api('positions/'+$('positionCode').value,'PUT',{shares:Number($('positionShares').value),cost_price:Number($('positionCost').value),include_in_ai:$('positionAI').checked});$('positionShares').value='';$('positionCost').value='';$('positionAI').checked=false})};
function renderPositionSnapshot(v){const root=$('positionSnapshot');root.replaceChildren();root.hidden=!v;if(!v)return;root.append(el('h2','分析时的持仓快照'),el('p','历史快照，不代表当前实际持仓；未计交易费用。','muted'));appendPositionMetrics(root,[['持股数量',String(v.position.shares)],['每股成本',positionMoney(v.position.cost_price)],['参考价',positionMoney(v.price)],['浮动盈亏',positionMoney(v.profit_cny)]]);}

async function refreshMonitor(config=false){
 try{
  const v=await api('monitor');if(page!=='monitor')return;
  if(config){$('reviewEnabled').checked=v.config.review_enabled;$('reviewTime').value=v.config.review_time;$('alertsEnabled').checked=v.config.alerts_enabled;$('alertThreshold').value=v.config.threshold_pct}
  const root=$('monitorEvents');root.replaceChildren();
  if(!v.events?.length)root.append(el('p','暂无复盘或异动记录','muted'));
  for(const item of v.events||[]){
   const d=el('details',null,'decision-dimension');d.open=item.status==='running';
   const label=item.kind==='review'?'大盘复盘':(item.stock?.name||'股票')+' 异动';
   d.append(el('summary',item.day+' · '+label+' · '+({done:'已完成',running:'运行中',failed:'失败',interrupted:'中断'}[item.status]||item.status)));
   for(const q of [...(item.indices||[]),...(item.quote?[item.quote]:[])])d.append(el('p',(q.name||q.code)+' · '+positionMoney(q.price)+' · '+(q.change_pct==null?'—':q.change_pct.toFixed(2)+'%')+' · '+(q.as_of||'时间未知')));
   if(item.breadth?.length){d.append(el('h3','指数成分涨跌统计（不可相加）'));for(const b of item.breadth)d.append(el('p',b.name+' · 涨 '+b.up+' / 跌 '+b.down+' / 平 '+b.flat+' · '+b.as_of))}
   for(const [title,rows] of [['行业涨幅前列',item.leading],['行业跌幅前列',item.lagging]])if(rows?.length){d.append(el('h3',title));for(const q of rows)d.append(el('p',q.name+' · '+q.change_pct.toFixed(2)+'%'))}
   const pulse=item.market_pulse;if(pulse){d.append(el('h3','市场情绪与板块观察'),el('p',pulse.source+' · 采集 '+new Date(pulse.fetched_at).toLocaleString('zh-CN'),'muted'));const fmt=(n,scale=1,unit='')=>typeof n==='number'&&Number.isFinite(n)?(n/scale).toFixed(2)+unit:'—';appendPositionMetrics(d,[['涨停池家数',pulse.limit_up==null?'—':String(pulse.limit_up)],['跌停池家数',pulse.limit_down==null?'—':String(pulse.limit_down)]]);if(pulse.market_stats){const s=pulse.market_stats;d.append(el('h3','全市场涨跌与成交额（沪深京A股）'));appendPositionMetrics(d,[['上涨家数',String(s.up)],['下跌家数',String(s.down)],['平盘家数',String(s.flat)],['无成交',String(s.no_trade)],['涨停',String(s.limit_up)],['跌停',String(s.limit_down)],['成交额',fmt(s.total_amount_cny,1e8,'亿元')],['活跃股票',String(s.active)]]);d.append(el('p','股票总数 '+s.total+' · 数据源 '+(s.source||'—')+' · '+(s.as_of||'交易所时间未核实')+' · '+(s.timestamp_verified?'时间戳已核实':'时间戳未完全核实'),'muted'))}d.append(el('p','涨跌停池按请求日期 '+pulse.day+' 查询，供应商覆盖口径，非交易所全市场统计。','muted'));for(const s of pulse.sentiment||[]){d.append(el('p',s.name+' · 成分上涨占比 '+fmt(s.up_pct,1,'%')+' · '+s.label))}for(const rank of pulse.rankings||[]){d.append(el('h3',rank.label));for(const b of rank.rows||[]){d.append(el('p',b.name+' · '+fmt(b.change_pct,1,'%')+' · 成交额 '+fmt(b.amount_cny,1e8,'亿')+' · 主力净流入 '+fmt(b.main_net_cny,1e8,'亿')+' · '+(b.as_of||'行情日期未核实'))) }}const rot=pulse.industry_rotation;if(rot){d.append(el('h3','行业近5/10日轮动'));d.append(el('p','有效行业 '+rot.covered_count+'/'+rot.universe_count+' · 覆盖率 '+fmt(rot.coverage_pct,1,'%')+' · 数据日期 '+rot.day,'muted'));for(const [title,rows,key] of [['近5日领涨',rot.top_5d,'return_5d_pct'],['近5日领跌',rot.bottom_5d,'return_5d_pct'],['近10日领涨',rot.top_10d,'return_10d_pct'],['近10日领跌',rot.bottom_10d,'return_10d_pct']]){if(rows?.length){d.append(el('h4',title));for(const b of rows)d.append(el('p',b.name+' · '+fmt(b[key],1,'%')+' · 当日 '+fmt(b.change_today_pct,1,'%'))) }}for(const w of pulse.warnings||[])d.append(el('p',w,'muted'))}}
   if(item.analysis)d.append(el('div',item.analysis,'reporttext'));
   if(item.warning)d.append(el('p',item.warning,'muted'));
   if(item.notification)d.append(el('p','Telegram：'+({sent:'已发送',not_configured:'未配置',failed_or_unknown:'失败或结果未知',unknown:'结果未知',pending:'待发送',not_sent:'未发送'}[item.notification]||item.notification),'muted'));
   root.append(d);
  }
 }catch(e){if(page==='monitor')$('monitorMessage').textContent=e.message}
}
$('monitorForm').onsubmit=async e=>{e.preventDefault();try{await api('monitor','PUT',{review_enabled:$('reviewEnabled').checked,review_time:$('reviewTime').value,alerts_enabled:$('alertsEnabled').checked,threshold_pct:Number($('alertThreshold').value)});$('monitorMessage').textContent='已保存';await refreshMonitor()}catch(e){$('monitorMessage').textContent=e.message}};
$('reviewNow').onclick=async()=>{const b=$('reviewNow');b.disabled=true;try{await api('monitor/review','POST',{});$('monitorMessage').textContent='复盘任务已提交';await refreshMonitor()}catch(e){$('monitorMessage').textContent=e.message}finally{b.disabled=false}};
setInterval(()=>{if(page==='monitor'&&!document.hidden)refreshMonitor()},15000);

async function refreshEvaluation(config=false){
 try{
  const v=await api('evaluation');if(page!=='evaluation')return;
  if(config)$('evaluationAuto').checked=v.auto;
  $('evaluateNow').disabled=v.busy;
  const root=$('evaluationResult');root.replaceChildren();
  if(v.busy)root.append(el('p','验证运行中，完成后更新结果','muted'));
  const r=v.result;if(!r){root.append(el('p','暂无验证结果','muted'));return}
  root.append(el('p','最近验证：'+new Date(r.evaluated_at).toLocaleString('zh-CN')+' · 仅使用 '+r.cutoff_exclusive+' 之前日线 · 最近保留报告 '+r.rows.length+' 条','muted'));
  const pct=n=>typeof n==='number'?n.toFixed(2)+'%':'—';
  const names={all:'全部',high:'高分≥70',middle:'中分40–69',low:'低分<40',unscored:'无可比评分'};
  root.append(el('h3','未来收益统计（报告样本，可重叠）'));
  for(const g of r.groups||[]){if(g.group!=='all')continue;const div=el('details',null,'decision-dimension');div.append(el('summary',g.days+' 根日线 · '+g.samples+' 样本 · 平均 '+pct(g.mean_return_pct)+' · 正收益占比 '+pct(g.positive_rate_pct)));for(const x of r.groups.filter(x=>x.days===g.days&&x.group!=='all'))div.append(el('p',names[x.group]+' · '+x.samples+' 样本 · 平均 '+pct(x.mean_return_pct)+' · 正收益占比 '+pct(x.positive_rate_pct)));root.append(div)}
  root.append(el('h3','AI 五日方向验证'),el('p','明确方向且已到期 '+r.forecast.eligible+' 条 · 命中 '+r.forecast.correct+' 条 · 命中率 '+pct(r.forecast.accuracy_pct)+'（不确定、旧报告及未到期排除；平盘不算命中）','muted'));
  const se=r.strategy_evaluation;if(se){root.append(el('h3','多策略历史方向验证'),el('p',se.version+' · 每只股票每个信号日仅取最早完成报告 · 至少 '+se.min_samples+' 个方向样本才显示指标 · 未计费用、滑点、成交限制；非策略撮合回测','muted'));root.append(el('p','纳入报告 '+se.selected_reports+' 条 · 同日重复排除 '+se.duplicate_reports+' 条 · 旧版或风控阻断等排除 '+se.excluded_reports+' 条','muted'));if(!se.groups?.length)root.append(el('p','暂无可评价策略快照，请生成新版分析报告。','muted'));const by=new Map();for(const g of se.groups||[]){const key=g.strategy_version+' / '+g.name;if(!by.has(key))by.set(key,[]);by.get(key).push(g)}for(const [key,groups] of by){const div=el('details',null,'decision-dimension');div.append(el('summary',key));for(const g of groups){div.append(el('p',g.days+' 根日线 · 方向样本 '+g.evaluated+' · 命中 '+g.hits+' · 未命中 '+g.misses+' · 观望 '+g.observational+' · 等待 '+g.pending+' · 不可评估 '+g.unavailable+' · 命中率 '+pct(g.hit_rate_pct)+' · 平均方向收益 '+pct(g.mean_directional_return_pct)+(g.sample_status==='observational'?'（样本不足）':'')))}root.append(div)}}
  const status={done:'已完成',partial:'部分到期',waiting:'等待有效日线',legacy:'旧报告缺完成时间',outside_window:'超出行情覆盖',unavailable:'行情不可用'};
  for(const x of r.rows||[]){const d=el('details',null,'decision-dimension');d.append(el('summary',x.stock.name+' · '+(x.completed_at?new Date(x.completed_at).toLocaleString('zh-CN'):'旧报告')+' · '+(status[x.status]||x.status)));d.append(el('p','观察起点 '+(x.entry_date||'—')+' · 数据 '+(x.source||'—')+' · 最后有效日期 '+(x.last_bar||'—')+' · 规则分 '+(x.score??'—')));for(const o of x.outcomes)d.append(el('p',o.days+' 根日线：'+(o.return_pct==null?(status[o.status]||o.status):pct(o.return_pct)+' · '+o.end_date)));root.append(d)}
 }catch(e){if(page==='evaluation')$('evaluationMessage').textContent=e.message}
}
$('evaluationForm').onsubmit=async e=>{e.preventDefault();try{await api('evaluation','PUT',{auto:$('evaluationAuto').checked});$('evaluationMessage').textContent='已保存';await refreshEvaluation()}catch(e){$('evaluationMessage').textContent=e.message}};
$('evaluateNow').onclick=async()=>{const b=$('evaluateNow');b.disabled=true;try{await api('evaluation/run','POST',{});$('evaluationMessage').textContent='验证任务已提交';await refreshEvaluation()}catch(e){$('evaluationMessage').textContent=e.message;b.disabled=false}};
setInterval(()=>{if(page==='evaluation'&&!document.hidden)refreshEvaluation()},15000);

let ledgerRows=[],tradePending=null,ledgerSeq=0;
function ledgerSelected(){return ledgerRows.find(x=>x.stock.code===$('ledgerCode').value)}
function cnDay(){return new Intl.DateTimeFormat('sv-SE',{timeZone:'Asia/Shanghai',year:'numeric',month:'2-digit',day:'2-digit'}).format(new Date())}
async function refreshLedger(){
 const seq=++ledgerSeq;
 try{
  const rows=await api('ledger');if(page!=='ledger'||seq!==ledgerSeq)return;
  ledgerRows=rows;const select=$('ledgerCode'),old=select.value;select.replaceChildren();
  for(const v of rows){const o=el('option',v.stock.name+' · '+v.stock.code);o.value=v.stock.code;select.append(o)}
  if(rows.some(v=>v.stock.code===old))select.value=old;
  renderLedger();
 }catch(e){if(page==='ledger'&&seq===ledgerSeq)$('ledgerMessage').textContent=e.message}
}
function renderLedger(){
 const v=ledgerSelected(),info=$('ledgerInfo'),root=$('tradeRows');info.replaceChildren();root.replaceChildren();
 $('ledgerInit').hidden=!v;$('tradeForm').hidden=!v?.ledger;$('ledgerAI').checked=!!(v?.ledger?.include_in_ai??v?.manual?.include_in_ai);
 if(!v){info.append(el('p','请先添加自选股','muted'));return}
 if(!v.ledger){info.append(el('p',v.manual?'期初将采用当前手动持仓 '+v.manual.shares+' 股、成本 '+positionMoney(v.manual.cost_price)+'。请确认它代表首笔流水之前的持仓。':'尚无账本，将从零股开始。','muted'));return}
 const b=v.balance,l=v.ledger;
 appendPositionMetrics(info,[['当前股数',String(b.shares)],['剩余成本',positionMoney(b.cost_fen/100)],['已实现盈亏',positionMoney(b.realized_fen/100)],['累计登记费用',positionMoney(b.fees_fen/100)]]);
 info.append(el('p','期初 '+l.opening_shares+' 股 · '+positionMoney(l.opening_cost_fen/100)+'；历史已实现盈亏不含期初之前的成交。','muted'));
 $('tradeDay').max=cnDay();$('tradeDay').min=l.trades?.at(-1)?.day||'';
 if(!$('tradeDay').value)$('tradeDay').value=cnDay();
 for(const [i,t] of [...(l.trades||[])].reverse().entries()){
  const row=el('div',null,'position-row');row.append(el('b',t.day+' · '+(t.side==='buy'?'买入':'卖出')+' '+t.shares+' 股'),el('p','成交价 '+positionMoney(t.price_fen/100)+' · 费用 '+positionMoney(t.fee_fen/100),'muted'));
  if(i===0){const undo=el('button','撤销最后一条');undo.type='button';undo.onclick=async()=>{if(!confirm('撤销该笔流水并重新计算持仓？'))return;undo.disabled=true;try{await api('ledger/'+v.stock.code+'?id='+encodeURIComponent(t.id),'DELETE');await refreshLedger();await load()}catch(e){$('ledgerMessage').textContent=e.message;undo.disabled=false}};row.append(undo)}
  root.append(row)
 }
}
$('ledgerCode').onchange=()=>{renderLedger()};
$('ledgerInit').onsubmit=async e=>{e.preventDefault();const v=ledgerSelected();if(!v)return;if(!v.ledger&&!confirm('确认建立账本？已有手动持仓将作为期初，之后由流水计算，暂不支持退出账本。'))return;const b=e.target.querySelector('button');b.disabled=true;try{await api('ledger/'+v.stock.code,'PUT',{confirm_opening:!v.ledger,include_in_ai:$('ledgerAI').checked});$('ledgerMessage').textContent='已保存';await refreshLedger();await load()}catch(e){$('ledgerMessage').textContent=e.message}finally{b.disabled=false}};
$('tradeForm').onsubmit=async e=>{e.preventDefault();const v=ledgerSelected();if(!v?.ledger)return;const data={day:$('tradeDay').value,side:$('tradeSide').value,shares:Number($('tradeShares').value),price_fen:Math.round(Number($('tradePrice').value)*100),fee_fen:Math.round(Number($('tradeFee').value)*100)};
 const fingerprint=JSON.stringify([v.stock.code,data]);if(tradePending?.fingerprint!==fingerprint){const bytes=crypto.getRandomValues(new Uint8Array(16));tradePending={fingerprint,id:Array.from(bytes,x=>x.toString(16).padStart(2,'0')).join('')}};data.id=tradePending.id;
 const b=e.target.querySelector('button');b.disabled=true;try{await api('ledger/'+v.stock.code,'POST',data);tradePending=null;$('tradeShares').value='';$('tradePrice').value='';$('tradeFee').value='0';$('ledgerMessage').textContent='已登记';await refreshLedger();await load()}catch(e){$('ledgerMessage').textContent=e.message}finally{b.disabled=false}
};

function drawAsk(){
 const root=$('askMessages');root.replaceChildren();
 for(const t of askTurns){const row=el('div',null,'ask-message '+t.role);row.append(el('small',t.role==='user'?'你':'AI'),el('div',t.content,'reporttext'));root.append(row)}
 $('askForm').querySelector('button').disabled=askBusy||!askReport;
}
function resetAsk(id=''){
 askEpoch++;askReport=id;askTurns=[];askBusy=false;$('askQuestion').value='';$('askStatus').textContent='';drawAsk()
}
function renderAskPanel(r){
 const id=r.status==='done'?r.id:'';
 $('askPanel').hidden=!id;
 if(askReport!==id)resetAsk(id)
}
$('askClear').onclick=()=>resetAsk(askReport);
$('askForm').onsubmit=async e=>{
 e.preventDefault();const q=$('askQuestion').value.trim();if(!askReport||askBusy||!q||detailData?.id!==askReport||selected!==askReport)return;
 const id=askReport,epoch=askEpoch,previous=askTurns.slice(-6),turns=[...previous,{role:'user',content:q}];
 askBusy=true;$('askStatus').textContent='正在生成回答…';drawAsk();
 try{
  const v=await api('ask','POST',{report_id:id,turns});
  if(epoch!==askEpoch||selected!==id||detailData?.id!==id)return;
  askTurns=[...turns,{role:'assistant',content:v.answer}];$('askQuestion').value='';$('askStatus').textContent='';drawAsk()
 }catch(e){if(epoch===askEpoch&&selected===id)$('askStatus').textContent=e.message}
 finally{if(epoch===askEpoch){askBusy=false;drawAsk()}}
};

async function refreshSourceHealth(){
 const root=$('sourceHealth');
 try{const rows=await api('source-health');if(page!=='settings')return;root.replaceChildren();for(const v of rows){const d=el('div',null,'position-row');d.append(el('b',v.name),el('p',v.calls?'请求 '+v.calls+' · 成功 '+v.success+' · 失败 '+v.failed+' · 限流 '+v.limited:'本次进程尚未调用','muted'));if(v.calls)d.append(el('p','平均 '+v.mean_ms.toFixed(0)+' ms · 最近 '+v.last_ms+' ms · '+({ok:'响应成功',error:'请求或解码失败',limited:'限流'}[v.last_status]||v.last_status)+' · '+new Date(v.last_at).toLocaleString('zh-CN'),'muted'));root.append(d)}}catch(e){if(page==='settings')root.textContent=e.message}
}
$('sourceRefresh').onclick=refreshSourceHealth;

route();

async function refreshBacktest(config=false){
 try{
  const v=await api('backtest');if(page!=='backtest')return;
  $('backtestRun').disabled=v.busy;
  const root=$('backtestResult');root.replaceChildren();
  if(config){
   const state=await api('state'),wrap=$('backtestStocks');wrap.replaceChildren();
   if(!state.stocks?.length)wrap.append(el('p','请先添加自选股','muted'));
   else state.stocks.forEach((s,i)=>{const label=el('label',null,'backtest-stock');const input=el('input');input.type='checkbox';input.name='backtestCode';input.value=s.code;input.checked=i<10;label.append(input,document.createTextNode(' '+s.name+' · '+s.code));wrap.append(label)});
   $('backtestStart').value='2026-01-01';$('backtestEnd').value='';
  }
  if(v.busy)root.append(el('p','回测运行中：正在获取原始/前复权行情并逐日重算策略，页面可离开后再回来查看。','muted'));
  const r=v.result;if(!r){if(!v.busy)root.append(el('p','暂无撮合回测结果。请选择股票和日期范围后运行。','muted'));return}
  if(r.status==='failed'){root.append(el('p','回测失败：'+r.error,'error'));return}
  const m=r.metrics||{},pct=n=>typeof n==='number'?n.toFixed(2)+'%':'—',money=n=>'¥'+Number(n||0).toLocaleString('zh-CN',{minimumFractionDigits:2,maximumFractionDigits:2});
  root.append(el('p','完成时间 '+new Date(r.created_at).toLocaleString('zh-CN')+' · '+r.config.start_date+' 至 '+r.config.end_date+' · '+r.config.codes.join('、'),'muted'));
  const metrics=el('div',null,'numbers');
  for(const [name,value] of [['期末权益',money(m.final_equity)],['总收益',pct(m.total_return_pct)],['年化收益',pct(m.annualized_return_pct)],['最大回撤',pct(m.max_drawdown_pct)],['夏普比率',Number(m.sharpe||0).toFixed(2)],['胜率',pct(m.win_rate_pct)],['Profit Factor',m.profit_factor==null?'—':Number(m.profit_factor).toFixed(2)],['已平仓交易',String(m.closed_trades)],['总费用',money(m.total_fees)]]){const cell=el('div',null,'metric');cell.append(el('small',name),el('strong',value));metrics.append(cell)}root.append(metrics);
  if(m.benchmark_return_pct!=null)root.append(el('p','自选股等权买入持有基准：'+pct(m.benchmark_return_pct)+' · 成交信号 '+m.signals+' · 涨停未成交 '+m.skipped_limit_up+' · 跌停未成交 '+m.skipped_limit_down+' · 停牌/无成交 '+m.skipped_suspended,'muted'));
  if((r.strategy_comparisons||[]).length){root.append(el('h3','五种策略独立表现对比'),el('p','每种策略使用相同资金、仓位、费用及成交约束独立模拟；综合策略使用五种规则的合成信号。','muted'));const st=el('table'),sh=el('tr');for(const h of ['策略','总收益','最大回撤','夏普','胜率','平仓笔数','费用'])sh.append(el('th',h));const sth=el('thead');sth.append(sh);st.append(sth);const sb=el('tbody');for(const x of r.strategy_comparisons){const m=x.metrics||{},row=el('tr');for(const v of [x.name,pct(m.total_return_pct),pct(m.max_drawdown_pct),Number(m.sharpe||0).toFixed(2),pct(m.win_rate_pct),String(m.closed_trades),money(m.total_fees)])row.append(el('td',v));sb.append(row)}st.append(sb);root.append(st)}root.append(el('h3','资金曲线'));const curve=r.equity_curve||[];
  if(curve.length>1){
   const svg=document.createElementNS('http://www.w3.org/2000/svg','svg');svg.setAttribute('viewBox','0 0 800 230');svg.setAttribute('width','100%');svg.setAttribute('role','img');svg.setAttribute('aria-label','回测资金权益曲线');
   const vals=curve.map(x=>x.equity),lo=Math.min(...vals),hi=Math.max(...vals),span=hi-lo||1;
   const pts=vals.map((v,i)=>[16+i*768/(vals.length-1),205-(v-lo)/span*175]);
   const path=document.createElementNS(svg.namespaceURI,'path');path.setAttribute('d',pts.map((p,i)=>(i?'L':'M')+p[0].toFixed(2)+' '+p[1].toFixed(2)).join(' '));path.setAttribute('fill','none');path.setAttribute('stroke','var(--accent)');path.setAttribute('stroke-width','2.5');svg.append(path);
   for(const y of [30,117,205]){const line=document.createElementNS(svg.namespaceURI,'line');line.setAttribute('x1','16');line.setAttribute('x2','784');line.setAttribute('y1',String(y));line.setAttribute('y2',String(y));line.setAttribute('stroke','var(--line)');line.setAttribute('stroke-dasharray','4 5');svg.insertBefore(line,path)}
   root.append(svg,el('p',curve[0].date+' · '+money(curve[0].equity)+' → '+curve[curve.length-1].date+' · '+money(curve[curve.length-1].equity),'muted'));
  }
  root.append(el('h3','已完成交易'),el('p','每笔交易在前一交易日收盘产生信号，下一有效日线开盘执行；卖出只能发生在买入日之后。','muted'));
  const trades=r.trades||[];if(!trades.length)root.append(el('p','区间内没有完成的买卖往返；请检查策略信号和数据覆盖。','muted'));
  else{const table=el('table');const head=el('tr');for(const h of ['股票','买入日期','卖出日期','股数','买入价','卖出价','净盈亏','收益率']){const th=el('th',h);head.append(th)}const thead=el('thead');thead.append(head);table.append(thead);const body=el('tbody');for(const t of trades.slice(-100).reverse()){const row=el('tr');for(const v of [t.name+' '+t.code,t.entry_date,t.exit_date,String(t.shares),Number(t.entry_price).toFixed(2),Number(t.exit_price).toFixed(2),money(t.pnl),pct(t.return_pct)])row.append(el('td',v));body.append(row)}table.append(body);root.append(table)}
  const orders=r.orders||[];if(orders.length){root.append(el('h3','成交订单明细'));const ot=el('table'),oh=el('tr');for(const h of ['股票','方向','信号日','成交日','股数','参考开盘','成交价','总费用','滑点成本'])oh.append(el('th',h));const ohead=el('thead');ohead.append(oh);ot.append(ohead);const ob=el('tbody');for(const o of orders.slice(-100).reverse()){const row=el('tr');for(const v of [o.name+' '+o.code,o.side==='buy'?'买入':'卖出',o.signal_date,o.date,String(o.shares),Number(o.reference_price).toFixed(2),Number(o.price).toFixed(2),money(o.total_fees),money(o.slippage_cost)])row.append(el('td',v));ob.append(row)}ot.append(ob);root.append(ot)}if((r.open_positions||[]).length){root.append(el('h3','期末未平仓持仓'));for(const p of r.open_positions)root.append(el('p',p.name+' · '+p.shares+' 股 · '+money(p.market_value)+' · 浮动盈亏 '+money(p.unrealized_pnl),'muted'))}
  root.append(el('h3','数据来源与模拟边界'));for(const [code,source] of Object.entries(r.data_sources||{}))root.append(el('p',code+' · '+source,'muted'));for(const text of r.limitations||[])root.append(el('p','• '+text,'muted'));
 }catch(e){if(page==='backtest')$('backtestMessage').textContent=e.message}
}
$('backtestForm').onsubmit=async e=>{
 e.preventDefault();const b=$('backtestRun');b.disabled=true;
 try{
  const codes=[...document.querySelectorAll('input[name="backtestCode"]:checked')].map(x=>x.value);
  const pct=(id)=>Number($(id).value)/100;
  await api('backtest/run','POST',{codes,start_date:$('backtestStart').value,end_date:$('backtestEnd').value,initial_capital:Number($('backtestCapital').value),max_positions:Number($('backtestMaxPositions').value),position_pct:Number($('backtestPositionPct').value),commission_rate:pct('backtestCommission'),min_commission:Number($('backtestMinCommission').value),stamp_duty_rate:pct('backtestStamp'),transfer_fee_rate:pct('backtestTransfer'),slippage_rate:pct('backtestSlippage')});
  $('backtestMessage').textContent='回测已提交';await refreshBacktest();
 }catch(e){$('backtestMessage').textContent=e.message;b.disabled=false}
};
setInterval(()=>{if(page==='backtest'&&!document.hidden)refreshBacktest()},15000);

setInterval(()=>{const status=screeningData?.latest?.status;if(page==='screening'&&!document.hidden&&!screeningViewedRun&&['queued','running'].includes(status))refreshScreening()},5000);
