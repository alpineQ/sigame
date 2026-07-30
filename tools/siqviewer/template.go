package main

// htmlTemplate is the single-page app. It fetches pack data via the JSON API,
// lets the user mark questions, persists the selection in localStorage, and
// posts it to /api/export to build a new .siq.
const htmlTemplate = `<!doctype html>
<html lang="ru">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>SIQ Constructor</title>
<style>
  :root{
    --bg:#0d1220; --panel:#161d33; --panel2:#1e2745; --cell:#20305c;
    --cell-hover:#2c4a94; --line:#2a3358; --text:#e8ecf6; --muted:#9aa6c8;
    --accent:#f0b429; --accent2:#4f8cff; --good:#3ecf8e; --final:#c084fc;
  }
  *{box-sizing:border-box}
  body{margin:0;background:var(--bg);color:var(--text);
    font-family:"Segoe UI",system-ui,Roboto,Arial,sans-serif;line-height:1.45}
  .appbar{position:sticky;top:0;z-index:30;display:flex;gap:14px;align-items:center;
    flex-wrap:wrap;padding:12px 20px;background:linear-gradient(180deg,#182140,#111730);
    border-bottom:1px solid var(--line)}
  .appbar h1{font-size:18px;margin:0;white-space:nowrap}
  .grow{flex:1}
  .count{background:var(--panel2);border:1px solid var(--line);border-radius:999px;
    padding:5px 14px;font-size:14px}
  .count b{color:var(--good)}
  input[type=text]{background:#0d1428;border:1px solid var(--line);color:var(--text);
    border-radius:8px;padding:8px 12px;font-size:14px;min-width:200px}
  button.btn{background:var(--accent2);color:#fff;border:none;border-radius:8px;
    padding:9px 16px;font-size:14px;cursor:pointer;font-weight:600}
  button.btn:hover{filter:brightness(1.1)}
  button.btn.ghost{background:var(--panel2);color:var(--text);border:1px solid var(--line)}
  button.btn:disabled{opacity:.5;cursor:not-allowed}
  .packbar,.rbar{display:flex;gap:8px;padding:10px 20px 0;flex-wrap:wrap}
  .rbar{padding-top:6px}
  .chip{background:var(--panel);color:var(--muted);border:1px solid var(--line);
    padding:7px 14px;border-radius:8px;cursor:pointer;font-size:14px}
  .chip.active{background:var(--panel2);color:var(--text);border-color:var(--accent2)}
  .chip .n{opacity:.7;font-size:12px;margin-left:6px}
  .chip.mark{background:transparent}
  .chip.mark.on{border-color:var(--good);color:var(--good)}
  .controls{display:flex;gap:16px;align-items:center;padding:12px 20px 0;color:var(--muted);
    font-size:13px;flex-wrap:wrap}
  .controls label{cursor:pointer;user-select:none}
  main{padding:14px 20px 80px}
  .theme{margin-bottom:18px;background:var(--panel);border:1px solid var(--line);
    border-radius:10px;overflow:hidden}
  .theme-head{padding:11px 16px;background:var(--panel2);font-weight:600;font-size:15px;
    display:flex;justify-content:space-between;align-items:center;gap:10px}
  .theme-head .cnt{color:var(--muted);font-weight:400;font-size:13px}
  .cells{display:flex;flex-wrap:wrap;gap:10px;padding:14px 16px}
  .cell{position:relative;min-width:84px;flex:0 0 auto;background:var(--cell);
    border:1px solid var(--line);border-radius:8px;padding:16px 12px 12px;text-align:center;
    cursor:pointer;font-size:19px;font-weight:700;color:var(--accent);transition:.12s}
  .cell:hover{background:var(--cell-hover)}
  .cell.final{color:var(--final);font-size:14px;min-width:150px}
  .cell.sel{outline:2px solid var(--good);outline-offset:1px}
  .cell .tick{position:absolute;top:4px;left:4px;width:20px;height:20px;border-radius:5px;
    border:1px solid var(--line);background:#0d142899;display:flex;align-items:center;
    justify-content:center;font-size:13px;color:transparent;font-weight:700}
  .cell.sel .tick{background:var(--good);color:#0d1220;border-color:var(--good)}
  .cell .qtype{position:absolute;top:-7px;right:-7px;font-size:12px;background:var(--panel2);
    border:1px solid var(--line);border-radius:999px;padding:1px 6px}
  .hint{color:var(--muted);font-size:13px;margin:10px 0 0}
  .kbd{opacity:.8}
  /* modal */
  .overlay{position:fixed;inset:0;background:rgba(4,7,15,.8);display:none;
    align-items:flex-start;justify-content:center;padding:26px 14px;overflow:auto;z-index:60}
  .overlay.open{display:flex}
  .modal{width:min(880px,100%);background:var(--panel);border:1px solid var(--line);border-radius:14px;overflow:hidden}
  .modal-head{padding:14px 20px;background:var(--panel2);display:flex;justify-content:space-between;align-items:center;gap:12px}
  .modal-head .h-theme{font-size:13px;color:var(--muted)}
  .modal-head .h-price{font-size:22px;font-weight:700;color:var(--accent)}
  .modal-head .x{background:none;border:none;color:var(--muted);font-size:26px;cursor:pointer;line-height:1}
  .modal-body{padding:20px}
  .section-label{font-size:12px;text-transform:uppercase;letter-spacing:.08em;color:var(--muted);margin:0 0 8px}
  .block{margin-bottom:20px}
  .content{display:flex;flex-direction:column;gap:10px}
  .content img,.content video{max-width:100%;max-height:58vh;border-radius:8px;border:1px solid var(--line);display:block}
  .content audio{width:100%}
  .content p{margin:0;white-space:pre-wrap;font-size:17px}
  .answer-block{background:var(--panel2);border:1px solid var(--line);border-radius:10px;padding:16px}
  .right-ans{background:rgba(62,207,142,.12);border:1px solid rgba(62,207,142,.4);border-radius:10px;
    padding:12px 16px;color:var(--good);font-size:18px;font-weight:600;margin-top:12px}
  .options{display:grid;grid-template-columns:1fr 1fr;gap:8px;margin-top:6px}
  .opt{background:var(--panel2);border:1px solid var(--line);border-radius:8px;padding:8px 12px}
  .opt b{color:var(--accent2)}
  .badges{display:flex;gap:8px;flex-wrap:wrap;margin-bottom:14px}
  .qbadge{font-size:12px;border-radius:999px;padding:2px 10px;border:1px solid var(--line);color:var(--muted)}
  .comments{color:var(--muted);font-size:14px;margin-top:10px;font-style:italic}
  .missing{color:#ff8a8a;font-size:14px;border:1px dashed #ff8a8a55;border-radius:8px;padding:8px 12px}
  .mark-big{width:100%;padding:14px;font-size:16px;font-weight:700;border-radius:10px;cursor:pointer;
    border:1px solid var(--good);background:transparent;color:var(--good);margin-bottom:16px}
  .mark-big.on{background:var(--good);color:#0d1220}
  /* toast */
  #toast{position:fixed;right:20px;bottom:20px;max-width:520px;z-index:80;display:none;
    background:var(--panel);border:1px solid var(--line);border-radius:12px;padding:16px 18px;box-shadow:0 10px 40px #0008}
  #toast.open{display:block}
  #toast h3{margin:0 0 8px;font-size:16px}
  #toast a{color:var(--accent2)}
  #toast .close{float:right;cursor:pointer;color:var(--muted);border:none;background:none;font-size:18px}
  #toast code{background:#0d1428;padding:2px 6px;border-radius:4px;font-size:12px;word-break:break-all}
</style>
</head>
<body>
<div class="appbar">
  <h1>🧩 SIQ Constructor</h1>
  <span class="count">Отмечено: <b id="count">0</b></span>
  <span class="grow"></span>
  <input type="text" id="exp-name" placeholder="Название нового пака" value="Отобранный пак">
  <button class="btn ghost" id="clear-btn" title="Снять все отметки">Сбросить</button>
  <button class="btn" id="export-btn">⬇ Экспорт .siq</button>
</div>
<div class="packbar" id="packbar"></div>
<div class="rbar" id="rbar"></div>
<div class="controls">
  <label><input type="checkbox" id="only-sel"> показывать только отмеченные</label>
  <span class="hint">Клетка — открыть вопрос. Галочка на клетке — отметить. <span class="kbd">Esc — закрыть</span></span>
</div>
<main><div id="board"></div></main>

<div class="overlay" id="overlay">
  <div class="modal">
    <div class="modal-head">
      <div><div class="h-theme" id="m-theme"></div></div>
      <div class="h-price" id="m-price"></div>
      <button class="x" id="m-close" title="Закрыть">×</button>
    </div>
    <div class="modal-body" id="m-body"></div>
  </div>
</div>

<div id="toast"><button class="close" onclick="document.getElementById('toast').classList.remove('open')">×</button><div id="toast-content"></div></div>

<script>
const TYPE_LABEL={secret:'🎒 Кот в мешке',stakeAll:'💰 Ва-банк',noRisk:'🛡 Без риска',stake:'🔨 Аукцион'};
const LS_KEY='siq-selection-v1';
let packsMeta=[], curPack=null, activeRound=0, onlySel=false;
const cache={};
const selected=new Set(loadSel());
let modalQ=null;

function loadSel(){try{return JSON.parse(localStorage.getItem(LS_KEY)||'[]')}catch(e){return []}}
function saveSel(){localStorage.setItem(LS_KEY,JSON.stringify([...selected]))}
const el=(t,c,x)=>{const e=document.createElement(t);if(c)e.className=c;if(x!=null)e.textContent=x;return e};

function updateCount(){document.getElementById('count').textContent=selected.size;
  document.getElementById('export-btn').disabled=selected.size===0;}

async function init(){
  packsMeta=await (await fetch('/api/packs')).json();
  renderPackbar();
  if(packsMeta.length) selectPack(packsMeta[0].id);
  updateCount();
}

function renderPackbar(){
  const bar=document.getElementById('packbar');bar.innerHTML='';
  packsMeta.forEach(p=>{
    const c=el('div','chip'+(curPack&&curPack.id===p.id?' active':''));
    c.innerHTML=p.name+' <span class="n">'+p.questions+' в.</span>';
    c.title=p.file;
    c.onclick=()=>selectPack(p.id);
    bar.appendChild(c);
  });
}

async function selectPack(id){
  if(!cache[id]) cache[id]=await (await fetch('/api/pack/'+id)).json();
  curPack=cache[id];activeRound=0;
  renderPackbar();renderRounds();renderBoard();window.scrollTo(0,0);
}

function renderRounds(){
  const bar=document.getElementById('rbar');bar.innerHTML='';
  curPack.rounds.forEach((r,i)=>{
    const isF=r.type==='final';
    const c=el('div','chip'+(i===activeRound?' active':''),(isF?'🏁 ':'')+(r.name||('Раунд '+(i+1))));
    if(isF)c.style.color='var(--final)';
    c.onclick=()=>{activeRound=i;renderRounds();renderBoard();};
    bar.appendChild(c);
  });
}

function renderBoard(){
  const board=document.getElementById('board');board.innerHTML='';
  const round=curPack.rounds[activeRound];const isF=round.type==='final';
  let shown=0;
  round.themes.forEach((theme,ti)=>{
    const qs=theme.questions.filter(q=>!onlySel||selected.has(q.id));
    if(!qs.length)return;
    const wrap=el('div','theme');
    const head=el('div','theme-head');
    head.appendChild(el('span',null,theme.name||('Тема '+(ti+1))));
    const selCnt=theme.questions.filter(q=>selected.has(q.id)).length;
    head.appendChild(el('span','cnt',selCnt?('отмечено '+selCnt+' из '+theme.questions.length):(theme.questions.length+' вопр.')));
    wrap.appendChild(head);
    const cells=el('div','cells');
    qs.forEach(q=>{cells.appendChild(makeCell(theme,q,isF));shown++;});
    wrap.appendChild(cells);board.appendChild(wrap);
  });
  if(!shown){const p=el('p','hint',onlySel?'В этом раунде нет отмеченных вопросов.':'Пусто.');board.appendChild(p);}
}

function makeCell(theme,q,isF){
  const c=el('div','cell'+(isF?' final':'')+(selected.has(q.id)?' sel':''));
  c.dataset.id=q.id;
  const tick=el('div','tick','✓');
  tick.onclick=e=>{e.stopPropagation();toggle(q.id);};
  c.appendChild(tick);
  c.appendChild(document.createTextNode(isF?(theme.name||'Вопрос'):(q.price||'?')));
  if(TYPE_LABEL[q.type]&&!isF)c.appendChild(el('span','qtype',TYPE_LABEL[q.type].split(' ')[0]));
  c.onclick=()=>openModal(theme,q);
  return c;
}

function toggle(id){
  if(selected.has(id))selected.delete(id);else selected.add(id);
  saveSel();updateCount();
  document.querySelectorAll('.cell[data-id="'+cssq(id)+'"]').forEach(c=>c.classList.toggle('sel',selected.has(id)));
  // refresh theme counters
  renderBoard();
  if(modalQ&&modalQ.id===id)syncMarkBtn();
}
function cssq(s){return s.replace(/"/g,'\\"');}

function renderContent(items){
  const box=el('div','content');
  if(!items||!items.length){box.appendChild(el('p',null,'—'));return box;}
  items.forEach(it=>{
    if(it.missing){box.appendChild(el('div','missing','⚠ Медиа отсутствует в архиве: '+(it.name||'')));return;}
    if(it.kind==='image'){const im=el('img');im.src=it.src;im.loading='lazy';box.appendChild(im);}
    else if(it.kind==='video'){const v=el('video');v.src=it.src;v.controls=true;box.appendChild(v);}
    else if(it.kind==='audio'){const a=el('audio');a.src=it.src;a.controls=true;box.appendChild(a);}
    else box.appendChild(el('p',null,it.text||''));
  });
  return box;
}

let markBtn=null;
function openModal(theme,q){
  modalQ=q;
  document.getElementById('m-theme').textContent=(curPack.name+' · '+(theme.name||''));
  document.getElementById('m-price').textContent=q.price?(''+q.price):'';
  const body=document.getElementById('m-body');body.innerHTML='';

  markBtn=el('button','mark-big');markBtn.onclick=()=>toggle(q.id);
  body.appendChild(markBtn);syncMarkBtn();

  const badges=el('div','badges');
  if(TYPE_LABEL[q.type])badges.appendChild(el('span','qbadge',TYPE_LABEL[q.type]));
  if(q.answerType==='select')badges.appendChild(el('span','qbadge','☑ Выбор варианта'));
  if(q.priceRange)badges.appendChild(el('span','qbadge','Ставка: '+q.priceRange));
  if(badges.children.length)body.appendChild(badges);

  const qb=el('div','block');qb.appendChild(el('p','section-label','Вопрос'));qb.appendChild(renderContent(q.question));body.appendChild(qb);

  if(q.options&&q.options.length){
    const ob=el('div','block');ob.appendChild(el('p','section-label','Варианты'));
    const grid=el('div','options');
    q.options.forEach(o=>{const opt=el('div','opt');opt.innerHTML='<b>'+o.key+'.</b> ';
      opt.appendChild(document.createTextNode((o.content||[]).map(c=>c.text||c.name||'').join(' ')));grid.appendChild(opt);});
    ob.appendChild(grid);body.appendChild(ob);
  }

  const ab=el('div','block');ab.appendChild(el('p','section-label','Ответ'));
  const abox=el('div','answer-block');
  abox.appendChild(q.answer&&q.answer.length?renderContent(q.answer):el('p',null,'—'));
  if(q.right&&q.right.length)abox.appendChild(el('div','right-ans','✓ '+q.right.join('  /  ')));
  if(q.comments)abox.appendChild(el('div','comments','💬 '+q.comments));
  ab.appendChild(abox);body.appendChild(ab);

  document.getElementById('overlay').classList.add('open');
}
function syncMarkBtn(){if(!markBtn||!modalQ)return;const on=selected.has(modalQ.id);
  markBtn.className='mark-big'+(on?' on':'');markBtn.textContent=on?'✓ Отмечено — снять отметку':'Отметить как нормальный';}

function closeModal(){document.getElementById('overlay').classList.remove('open');modalQ=null;
  document.querySelectorAll('#m-body video,#m-body audio').forEach(m=>m.pause&&m.pause());}
document.getElementById('m-close').onclick=closeModal;
document.getElementById('overlay').onclick=e=>{if(e.target.id==='overlay')closeModal();};
document.addEventListener('keydown',e=>{if(e.key==='Escape')closeModal();});

document.getElementById('only-sel').onchange=e=>{onlySel=e.target.checked;renderBoard();};
document.getElementById('clear-btn').onclick=()=>{if(selected.size&&confirm('Снять все отметки ('+selected.size+')?')){selected.clear();saveSel();updateCount();renderBoard();syncMarkBtn();}};

document.getElementById('export-btn').onclick=async()=>{
  const btn=document.getElementById('export-btn');btn.disabled=true;btn.textContent='Собираю…';
  try{
    const name=document.getElementById('exp-name').value;
    const res=await (await fetch('/api/export',{method:'POST',headers:{'Content-Type':'application/json'},
      body:JSON.stringify({name,ids:[...selected]})})).json();
    showResult(res);
  }catch(e){showToast('<h3>Ошибка</h3><p>'+e+'</p>');}
  btn.disabled=selected.size===0;btn.textContent='⬇ Экспорт .siq';
};

function showResult(r){
  if(!r.ok){showToast('<h3>Не удалось</h3><p>'+(r.error||'ошибка')+'</p>');return;}
  let miss=r.missing&&r.missing.length?'<p class="missing">Пропущено медиа: '+r.missing.length+'</p>':'';
  showToast('<h3>✅ Пак собран</h3>'+
    '<p>Вопросов: <b>'+r.questions+'</b> · медиа: <b>'+r.media+'</b> · '+(r.sizeBytes/1048576).toFixed(1)+' МБ</p>'+
    miss+
    '<p><a href="'+r.downloadURL+'" download>⬇ Скачать '+r.file+'</a></p>'+
    '<p style="color:var(--muted);font-size:12px">Сохранён на диск:<br><code>'+r.path+'</code></p>');
}
function showToast(html){const t=document.getElementById('toast');document.getElementById('toast-content').innerHTML=html;t.classList.add('open');}

init();
</script>
</body>
</html>`
