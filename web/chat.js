'use strict';
const $=id=>document.getElementById(id);
const make=(tag,text,cls)=>{const e=document.createElement(tag);if(text!=null)e.textContent=text;if(cls)e.className=cls;return e};
let current=null,busy=false,epoch=0,skills=new Map();
async function request(path,method='GET',body){
 const res=await fetch('/api/chat/'+path,{method,headers:{'Content-Type':'application/json','X-StockPilot':'1'},...(body===undefined?{}:{body:JSON.stringify(body)})});
 if(res.status===401){location.replace('/login');throw Error('会话已过期')}
 const v=await res.json();if(!res.ok)throw Error(v.error||'请求失败');return v;
}
function status(t){$('chatStatus').textContent=t}
function skillLabel(s){
 if(s?.skill_ids?.length)return s.skill_ids.map(id=>skills.get(id)||id).join(' + ');
 return skills.get(s?.skill_id)||s?.skill_id||'通用问股';
}
function syncMode(){
 const multi=$('chatMultiMode').checked;
 $('chatSingleWrap').hidden=multi;$('chatStrategyWrap').hidden=!multi;
}
function lock(v){
 busy=v;$('chatNew').disabled=v;$('chatSend').disabled=v||((current?.rounds||[]).length>=20);
 $('chatDelete').disabled=v||!current;$('chatCode').disabled=v||!!current;
 $('chatSkill').disabled=v||!!current;$('chatMultiMode').disabled=v||!!current;
 for(const b of $('chatHistory').querySelectorAll('button'))b.disabled=v;
 for(const c of $('chatStrategyPicker').querySelectorAll('input'))c.disabled=v||!!current;
}
function renderDebate(root,d){
 if(!d)return;
 const details=make('details',null,'debate-details');
 details.append(make('summary','多策略协商详情 · '+({ready:'复核通过',guarded:'风控拦截',conflict:'观点冲突',incomplete:'协商未完成',insufficient:'证据不足'}[d.status]||d.status)));
 details.append(make('p','最终方向：'+({buy:'偏多观察',sell:'偏空观察',hold:'观望'}[d.final_signal]||'观望')+' · 共识：'+(d.consensus_level||'不足')+' · 版本：'+d.version,'chat-meta'));
 for(const stage of d.stages||[]){
  const item=make('section',null,'debate-stage');
  item.append(make('b',stage.display_name+' · '+(stage.status==='ok'?'独立研判完成':stage.status)));
  if(stage.initial){item.append(make('p','第一轮：'+stage.initial.signal+' · 置信度 '+Math.round(stage.initial.confidence*100)+'%'),make('p',stage.initial.summary));}
  if(stage.review){item.append(make('p','第二轮交叉质询：'+stage.review.challenge),make('p','复核字段：'+(stage.review.evidence_refs||[]).join('、')+' · 修正观点：'+stage.review.revised_signal+' · 风险：'+stage.review.risk_level));}
  details.append(item);
 }
 for(const reason of d.reasons||[])details.append(make('p','复核限制：'+reason,'chat-meta'));
 details.append(make('p','Agent 观点、置信度及字段引用均为模型输出，不是独立统计证据；共识不代表上涨概率。','chat-meta'));
 root.append(details);
}
function render(s){
 current=s;
 $('chatTitle').textContent=s?s.stock.name+' · '+s.stock.code+' · '+skillLabel(s):'新会话';
 $('chatCode').value=s?.stock.code||'';
 $('chatSkill').value=s?.skill_id||'';
 $('chatMultiMode').checked=!!s?.skill_ids?.length;
 const selected=new Set(s?.skill_ids||[]);
 for(const c of $('chatStrategyPicker').querySelectorAll('input[type=checkbox]'))c.checked=selected.has(c.value);
 syncMode();
 $('chatRounds').replaceChildren();
 for(const r of s?.rounds||[]){
  const card=make('article',null,'chat-round');
  card.append(make('b','你的问题'),make('p',r.question),make('b',r.debate?'多策略协商结论':'AI 分析'),make('p',r.answer),make('p','日线：'+r.data_date+' · '+r.source+' · '+new Date(r.created).toLocaleString(),'chat-meta'));
  if(r.warning)card.append(make('p',r.warning,'chat-meta'));
  renderDebate(card,r.debate);
  $('chatRounds').append(card);
 }
 for(const b of $('chatHistory').querySelectorAll('button'))b.setAttribute('aria-current',String(b.dataset.id===s?.id));
 lock(busy);
}
async function history(){
 const rows=await request('sessions');$('chatHistory').replaceChildren();
 if(!rows.length)$('chatHistory').append(make('p','暂无历史会话','muted'));
 for(const s of rows){
  const b=make('button',s.stock.name+' · '+skillLabel(s)+' · '+new Date(s.updated).toLocaleDateString());
  b.dataset.id=s.id;b.type='button';
  b.onclick=async()=>{if(busy)return;const e=++epoch;lock(true);try{const full=await request('sessions/'+s.id);if(e===epoch){render(full);$('chatQuestion').value='';status('')}}catch(err){status(err.message)}finally{lock(false)}};
  $('chatHistory').append(b);
 }
 lock(busy);for(const b of $('chatHistory').querySelectorAll('button'))b.setAttribute('aria-current',String(b.dataset.id===current?.id));
}
$('chatMultiMode').onchange=syncMode;
$('chatNew').onclick=()=>{if(busy)return;++epoch;render(null);$('chatQuestion').value='';status('')};
$('chatDelete').onclick=async()=>{if(busy||!current||!confirm('确认删除此会话的全部问答？'))return;lock(true);try{await request('sessions/'+current.id,'DELETE');render(null);$('chatQuestion').value='';await history();status('会话已删除')}catch(e){status(e.message)}finally{lock(false)}};
$('chatForm').onsubmit=async e=>{
 e.preventDefault();if(busy)return;
 const q=$('chatQuestion').value.trim();if(!q)return;
 const multi=$('chatMultiMode').checked;
 const ids=Array.from($('chatStrategyPicker').querySelectorAll('input:checked')).map(x=>x.value);
 if(multi&&(ids.length<2||ids.length>3)){status('多策略协商需要选择 2–3 种策略');return}
 const body={session_id:current?.id||'',code:$('chatCode').value.trim(),skill_id:multi?'':$('chatSkill').value,skill_ids:multi?ids:[],question:q};
 lock(true);status(multi?'正在采集证据，执行独立研判与交叉质询…':'正在采集行情并分析…');
 try{const s=await request('turn','POST',body);render(s);$('chatQuestion').value='';status('问答已保存');try{await history()}catch(err){status('问答已保存，但历史列表刷新失败：'+err.message)}}
 catch(err){status(err.message)}finally{lock(false)}
};
function theme(t){document.documentElement.dataset.theme=t;try{localStorage.setItem('stockpilot-theme',t)}catch{}}
try{theme(localStorage.getItem('stockpilot-theme')==='light'?'light':'dark')}catch{}
$('chatTheme').onclick=()=>theme(document.documentElement.dataset.theme==='light'?'dark':'light');
(async()=>{
 lock(true);
 try{
  for(const s of await request('skills')){
   skills.set(s.id,s.name);
   const o=make('option',s.name);o.value=s.id;o.title=s.description;$('chatSkill').append(o);
   const label=make('label');const cb=document.createElement('input');cb.type='checkbox';cb.value=s.id;
   label.append(cb,make('span',s.name));$('chatStrategyPicker').append(label);
  }
  await history();
 }catch(e){status(e.message)}finally{lock(false)}
})();
