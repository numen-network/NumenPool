'use strict';
const $ = id => document.getElementById(id);
const en = {
 overview:'Overview',miners:'Miners',connect:'Connect',title:'Pool overview',subtitle:'Proof of Scan · NUMN',refresh:'Refresh',poolRate:'Pool hashrate',avg5:'5-minute average',activeMiners:'Active miners',registered:'Registered:',activeWorkers:'Active workers',connections:'Connections:',networkRate:'Network hashrate (est.)',networkShare:'Pool network share:',history:'Hashrate history',chartDetail:'Calculated from accepted shares',periodAvg:'Period average',peak:'Peak',loading:'Loading…',acceptedWork:'Accepted work',shareQuality:'Share quality',shareResults:'Share submission results',total:'All time',acceptance:'Acceptance rate',accepted:'Accepted',invalid:'Invalid',stale:'Stale',unavailable:'RPC / verifier unavailable',rejection:'Total rejection rate',recentNote:'Last 10 minutes',allNote:'Includes historical accepted / invalid totals.',network:'Network status',difficulty:'Difficulty',height:'Finalized height',blockTime:'Avg. block time',rateWindows:'Hashrate averages',minerLookup:'Miner lookup',lookupDetail:'View worker and hashrate details by NUMN wallet address.',wallet:'Reward wallet',lookup:'Look up',lookupHint:'Enter a miner address to view its details.',rate1:'1 min hashrate',rate5:'5 min hashrate',rate10:'10 min hashrate',worker:'Worker',state:'Status',previous:'Previous',next:'Next',connectHeading:'Connect to the pool',connectDetail:'Use Numen Desktop Miner or a compatible Stratum miner.',stratumPorts:'Stratum ports',username:'Username',walletWorker:'WALLET_ADDRESS.worker',password:'Password',beta:'Release candidate',betaDetail:'Check the payout status. Block and reward accounting must be verified before accepting external miners.',connecting:'Connecting',live:'Live',offline:'Offline',partial:'Partial data',lastUpdate:'Last update',apiFail:'Pool API is unreachable. Displayed data may be outdated; check that the pool is running.',partialData:'Some share statistics could not be retrieved. Missing values are not shown.',networkStale:'Stale data',networkUnavailable:'No sample',networkLive:'Current',sample:'block intervals',seconds:'s',bucket:'min / point',historyFail:'History unavailable. Retrying.',historyEmpty:'No accepted shares in this period.',noShares:'No shares recorded',invalidWallet:'Enter a valid Numen SS58 wallet address.',searching:'Looking up…',minerNotFound:'No recorded or connected workers for this address yet.',minerFail:'Miner lookup failed. Try again.',minerStale:'The last miner data may be outdated.',active:'Connected',inactive:'Offline',unknown:'Unknown',noWorkers:'No workers found.',copy:'Copy',copied:'Copied',copyFail:'Unable to copy',portsFail:'Port configuration unavailable.',portDiff:'Share difficulty',page:'Page'
};
Object.assign(en,{blocksNav:'Blocks',blocksHeading:'Pool blocks',blocksDetail:'PoScan candidates and chain finality',blockCandidates:'Candidates',blockPending:'Awaiting confirmation',blockCanonical:'Best chain',blockFinalized:'Finalized',blockNotCanonical:'Non-canonical',blockHeight:'Height',blockHash:'Block hash / candidate',blockSubmitted:'Node response',blockChain:'Chain status',rewardEvidence:'Reward evidence',blockFoundAt:'Found',blockNote:'Only blocks verified against GRANDPA finality are finalized. Reward evidence is retained; no miner balances are credited yet.',blockIdle:'Idle',blockChecking:'Checking chain',blockDegraded:'Chain check failed',blockReady:'Checked',blockNoRows:'No block candidates yet. Shares meeting the network difficulty will appear here.',blockError:'Block data could not be refreshed. Displayed status is the last recorded state.',blockLast:'Last finalized block',blockAwait:'Pending',blockImported:'Imported',blockRejected:'Rejected',blockUnknown:'Uncertain reply',blockEvidencePending:'Evidence pending',blockEvidenceCaptured:'Evidence captured'});
Object.assign(en,{accountNav:'Rewards',accountHeading:'Reward accounting',accountDetail:'Calculated from finalized chain events',totalReward:'Verified block subsidy',distributed:'Miner allocation',poolFee:'Pool fee',eligible:'Above threshold (preview)',scheme:'Distribution method',feeRate:'Fee rate',minPayment:'Payment threshold',accountedBlocks:'Accounted blocks',reviewBlocks:'Review / pending',autoPayment:'Automatic payments',paymentOff:'Disabled',preview:'Preview',accountReview:'Review required',accountError:'Accounting is unavailable or requires review.',previewNote:'Preview balances are not payments. Transaction fees are excluded; signing and transfers are disabled.',minerBalance:'Accounted preview',paid:'Paid',blockReward:'Reward',blockNote:'Reward is calculated only from verified chain events. Payments are disabled.',varDiff:'VarDiff',fixedDiff:'Fixed'});
Object.assign(en,{totalReward:'Verified total reward',eligible:'Eligible for payment',minerBalance:'Total earned',preview:'Accounting',previewNote:'Only chain-confirmed transfers count as paid. Ambiguous fees are excluded.',blockNote:'Only GRANDPA-finalized blocks with verified reward events are credited.',betaDetail:'Check the payout status. Complete live tests before accepting external miners.',nativeFees:'Verified transaction fees',outstanding:'Unreserved balance',pendingPayment:'Reserved for payment',feeReview:'Fee reviews',finalPayments:'Finalized batches',selfCredit:'Pool wallet earnings',paymentHistory:'Finalized payments',paymentEmpty:'No finalized payments yet.',amount:'Amount',txHash:'Transaction hash',paymentReady:'Ready',paymentPending:'Awaiting finality',paymentChecking:'Checking',paymentDegraded:'Check failed',payoutSchema:'Payout call schema'});
Object.assign(en,{runtimeProbe:'Chain reward probe',runtimeSample:'Sample network block (not pool revenue)',runtimeOK:'Verified',runtimeChecking:'Checking'});
const t=key=>en[key]||key;
const locale=()=> 'en-US';
const state={accounting:null,accountError:false,minerAccounting:null,blocks:null,blocksError:false,pool:null,poolError:false,lastPoolAt:0,history:null,historyWindow:'1h',historyError:false,historyPending:false,shareWindow:'recent',ports:null,portError:false,miner:null,wallet:'',minerError:false,minerBusy:false,minerAt:0,workerRows:[],page:0,request:0};
const num=(v,maximumFractionDigits=0)=>typeof v==='number'&&Number.isFinite(v)?new Intl.NumberFormat(locale(),{maximumFractionDigits}).format(v):'—';
function exact(v){try{return typeof v==='string'&&/^\d+$/.test(v)?new Intl.NumberFormat(locale()).format(BigInt(v)):num(v)}catch{return '—'}}
function rate(v,unit='H/s',decimals=2){
 if(typeof v!=='number'||!Number.isFinite(v)||v<0)return '—';
 const prefix=['','K','M','G','T','P','E']; let i=0;
 while(v>=1000&&i<prefix.length-1){v/=1000;i++}
 return num(v,i===0?Math.min(1,decimals):decimals)+' '+prefix[i]+unit;
}
const percent=v=>typeof v==='number'&&Number.isFinite(v)?new Intl.NumberFormat(locale(),{style:'percent',maximumFractionDigits:2}).format(v/100):'—';
const time=v=>v?new Intl.DateTimeFormat(locale(),{hour:'2-digit',minute:'2-digit',second:'2-digit'}).format(new Date(v)):'—';
const shortTime=v=>new Intl.DateTimeFormat(locale(),{...(["7d","30d","90d"].includes(state.historyWindow)?{day:"2-digit",month:"2-digit"}:{}),hour:'2-digit',minute:'2-digit'}).format(new Date(v));
const text=(id,value)=>{const el=$(id);if(el)el.textContent=value};
function status(id,kind,key){$(id).className='status '+kind;text(id+'-text',t(key))}
function message(node,key){node.textContent=t(key);node.classList.remove('hidden')}
function hasData(obj){return obj&&typeof obj==='object'&&!Array.isArray(obj)}
async function get(path){
 const controller=new AbortController();const timeout=setTimeout(()=>controller.abort(),8000);
 try{const response=await fetch(path,{signal:controller.signal,cache:'no-store',credentials:'same-origin',headers:{Accept:'application/json'}});
 if(!response.ok)throw new Error('HTTP '+response.status);
 const result=await response.json();if(!hasData(result))throw new Error('Invalid JSON');return result;
 }finally{clearTimeout(timeout)}
}
function initializeLabels(){
 document.querySelectorAll('[data-i18n]').forEach(el=>{el.textContent=t(el.dataset.i18n)});
}
function renderPool(){
 const p=state.pool;
 if(state.poolError){status('api-status','offline','offline');message($('api-warning'),'apiFail')}
 else if(!p){status('api-status','pending','connecting');$('api-warning').classList.add('hidden')}
 else if(!p.shareStats||!p.shareStats10min){status('api-status','warning','partial');message($('api-warning'),'partialData')}
 else{status('api-status','','live');$('api-warning').classList.add('hidden')}
 text('updated',state.lastPoolAt?t('lastUpdate')+': '+time(state.lastPoolAt):'—');
 if(!p)return;
 const u=p.hashrateUnit||'H/s';
 text('pool-rate',rate(p.hashrate5min,u));text('active-miners',num(p.activeMinerCount));text('active-workers',num(p.activeWorkerCount));text('connections',num(p.activeConnectionCount));
 
 const n=p.network;
 const fresh=n?.status==='available'&&Date.now()/1000-Number(n.updatedAt)<45&&!state.poolError;
 const stale=n?.status==='stale'||(n?.updatedAt&&!fresh);
 status('network-status',fresh?'':stale?'warning':'pending',fresh?'networkLive':stale?'networkStale':'networkUnavailable');
 text('network-rate',rate(n?.hashrate,n?.hashrateUnit||'H/s'));
 const networkShare=fresh&&Number.isFinite(n.hashrate)&&n.hashrate>0&&Number.isFinite(p.hashrate5min)&&p.hashrate5min>=0&&u===n.hashrateUnit?p.hashrate5min/n.hashrate*100:null;
 const shareLabel=percent(networkShare);
 text('network-share',shareLabel);
 $('network-share-fill').style.width=(Number.isFinite(networkShare)?Math.min(100,networkShare):0)+'%';
 $('network-share-meter').setAttribute('aria-label',shareLabel==='—'?'Network share unavailable':'Pool network share '+shareLabel);
 text('block-time',typeof n?.averageBlockTime==='number'?num(n.averageBlockTime,2)+' '+t('seconds'):'—');
 text('network-updated',n?.updatedAt?num(n.sampleBlocks)+' '+t('sample')+' · '+time(n.updatedAt*1000):'—');
}
let poolBusy=false;
async function refreshPool(){
 if(poolBusy)return;poolBusy=true;
 try{const p=await get('/api/pool');if(typeof p.hashrate5min!=='number')throw new Error('Invalid pool statistics');state.pool=p;state.poolError=false;state.lastPoolAt=Date.now()}
 catch{state.poolError=true}
 finally{poolBusy=false;renderPool()}
}
function selectSegment(container,attr,value){container.querySelectorAll('button').forEach(b=>{const selected=b.dataset[attr]===value;b.classList.toggle('selected',selected);b.setAttribute('aria-pressed',String(selected))})}
$('history-window').addEventListener('click',e=>{const b=e.target.closest('button[data-window]');if(!b||b.dataset.window===state.historyWindow)return;state.historyWindow=b.dataset.window;state.history=null;state.historyError=false;selectSegment($('history-window'),'window',state.historyWindow);renderHistory();refreshHistory()});
let historySeq=0;
async function refreshHistory(){
 const seq=++historySeq,window=state.historyWindow;state.historyPending=true;
 try{const h=await get('/api/pool/history?window='+encodeURIComponent(window));
 if(!Array.isArray(h.points)||h.points.length!==60||!h.points.every(p=>typeof p.time==='number'&&Number.isFinite(p.hashrate)&&p.hashrate>=0))throw new Error('Invalid history');
 if(seq!==historySeq)return;state.history=h;state.historyError=false}
 catch{if(seq!==historySeq)return;state.historyError=true}
 finally{if(seq===historySeq){state.historyPending=false;renderHistory()}}
}
const canvas=$('chart');let chartGeom=null,hover=-1;
function drawChart(){
 const h=state.history;
 const rect=canvas.getBoundingClientRect();const w=Math.round(rect.width),height=Math.round(rect.height);
 if(w<1||height<1)return;
 const dpr=Math.min(window.devicePixelRatio||1,2);canvas.width=w*dpr;canvas.height=height*dpr;
 const c=canvas.getContext('2d');c.scale(dpr,dpr);c.clearRect(0,0,w,height);chartGeom=null;
 if(!h)return;
 const points=h.points,values=points.map(p=>p.hashrate),unit=h.hashrateUnit||'H/s';
 const max=Math.max(...values);const raw=Math.max(1,max)/4;
 const exp=Math.pow(10,Math.floor(Math.log10(raw)));const nice=[1,2,2.5,5,10].find(x=>x*exp>=raw)*exp;const ceiling=nice*4;
 const font='11px "Segoe UI", Arial, sans-serif';c.font=font;
 const left=Math.max(48,c.measureText(rate(ceiling,unit,1)).width+12),right=10,top=10,bottom=25,base=height-bottom,plotW=Math.max(1,w-left-right),plotH=Math.max(1,base-top);
 const x=i=>left+i/(points.length-1)*plotW,y=v=>base-v/ceiling*plotH;
 c.strokeStyle=getComputedStyle(document.documentElement).getPropertyValue('--border').trim();c.lineWidth=1;c.fillStyle=getComputedStyle(document.documentElement).getPropertyValue('--muted').trim();c.textAlign='right';c.textBaseline='middle';
 for(let i=0;i<=4;i++){const yy=y(i*nice);c.beginPath();c.moveTo(left,yy);c.lineTo(w-right,yy);c.stroke();c.fillText(rate(i*nice,unit,1),left-7,yy)}
 const path=()=>{points.forEach((p,i)=>{if(i===0)c.moveTo(x(i),y(p.hashrate));else c.lineTo(x(i),y(p.hashrate))})};
 const gradient=c.createLinearGradient(0,top,0,base);gradient.addColorStop(0,'rgba(71,173,255,.26)');gradient.addColorStop(1,'rgba(71,173,255,.008)');
 c.beginPath();path();c.lineTo(x(points.length-1),base);c.lineTo(x(0),base);c.closePath();c.fillStyle=gradient;c.fill();
 c.beginPath();path();c.strokeStyle=getComputedStyle(document.documentElement).getPropertyValue('--accent').trim();c.lineWidth=2;c.lineJoin='round';c.stroke();
 c.font=font;c.fillStyle=getComputedStyle(document.documentElement).getPropertyValue('--muted').trim();c.textBaseline='top';
 const slots=w<430?3:5;
 for(let j=0;j<slots;j++){let i=Math.round(j*(points.length-1)/(slots-1));c.textAlign=j===0?'left':j===slots-1?'right':'center';c.fillText(shortTime(points[i].time*1000),x(i),base+9)}
 if(hover>=0&&hover<points.length){const px=x(hover),py=y(points[hover].hashrate);c.strokeStyle='#6c8b92';c.lineWidth=1;c.beginPath();c.moveTo(px,top);c.lineTo(px,base);c.stroke();c.fillStyle=getComputedStyle(document.documentElement).getPropertyValue('--accent').trim();c.beginPath();c.arc(px,py,4,0,2*Math.PI);c.fill()}
 const markers=[];gx=c;const first=points[0].time,last=points.at(-1).time+ h.bucketSeconds;
 for(const b of state.blocks?.blocks||[]){if(b.submission!=='imported'||b.foundAt<first||b.foundAt>last)continue;const i=Math.min(points.length-1,Math.max(0,(b.foundAt-first)/(points.at(-1).time-first)*(points.length-1)));const px=x(i),py=y(points[Math.round(i)].hashrate);const color=b.status==='not_canonical'?'#d85c66':b.status==='finalized'?'#36a87e':'#9871e8';c.save();c.strokeStyle=color;c.fillStyle=color;c.beginPath();c.moveTo(px,py-7);c.lineTo(px+6,py);c.lineTo(px,py+7);c.lineTo(px-6,py);c.closePath();c.fill();c.restore();markers.push({px,b});const at=effects.get(b.id||b.hash);if(at!==undefined&&!reduced.matches){const t=(performance.now()-at)/1000;if(t<8)discovery(Math.max(left+35,Math.min(w-40,px)),Math.max(45,Math.min(base-35,py)),t,b.height||0,color,k=>getComputedStyle(document.documentElement).getPropertyValue(k).trim(),'found');}}
 chartGeom={left,plotW,points,markers};
}
function renderHistory(){
 const h=state.history;
 const placeholder=$('chart-placeholder');$('chart-tooltip').classList.add('hidden');hover=-1;
 if(!h){placeholder.classList.remove('hidden');text('chart-placeholder',t(state.historyError?'historyFail':'loading'));text('chart-average','—');text('chart-peak','—');text('chart-interval','—');drawChart();return}
 placeholder.classList.add('hidden');
 const values=h.points.map(p=>p.hashrate);
 const avg=values.reduce((a,b)=>a+b,0)/values.length,peak=Math.max(...values);
 text('chart-average',rate(avg,h.hashrateUnit));text('chart-peak',rate(peak,h.hashrateUnit));
 text('chart-interval',state.historyError?t('historyFail'):num(h.bucketSeconds/60)+' '+t('bucket')+' · '+t('lastUpdate')+' '+shortTime(h.updatedAt*1000));
 text('chart-subtitle',['30d','90d'].includes(state.historyWindow)?t('longRC'):peak===0?t('historyEmpty'):t('chartDetail'));
 canvas.setAttribute('aria-label',t('history')+' — '+t('periodAvg')+' '+rate(avg,h.hashrateUnit)+', '+t('peak')+' '+rate(peak,h.hashrateUnit));
 drawChart();
}
canvas.addEventListener('pointermove',e=>{
 if(!chartGeom)return;
 const {left,plotW,points}=chartGeom;
 const rect=canvas.getBoundingClientRect();const offset=e.clientX-rect.left;
 hover=Math.max(0,Math.min(points.length-1,Math.round((offset-left)/plotW*(points.length-1))));
 const p=points[hover];text('chart-tooltip',shortTime(p.time*1000)+'–'+shortTime((p.time+state.history.bucketSeconds)*1000)+' · '+rate(p.hashrate,state.history.hashrateUnit));const marker=chartGeom.markers?.find(m=>Math.abs(m.px-offset)<8);if(marker)text('chart-tooltip','#'+marker.b.height+' · '+marker.b.status+' · '+stamp(marker.b.foundAt));$('chart-tooltip').classList.remove('hidden');drawChart();
});
canvas.addEventListener('pointerleave',()=>{hover=-1;$('chart-tooltip').classList.add('hidden');drawChart()});
new ResizeObserver(()=>drawChart()).observe(canvas);
const pageSize=10;
function node(tag,content,cls){const n=document.createElement(tag);if(content!==undefined)n.textContent=content;if(cls)n.className=cls;return n}
function workerState(active){const span=node('span',undefined,'worker-state'+(active===true?' online':''));span.append(node('i',undefined,'dot'),document.createTextNode(t(active===true?'active':active===false?'inactive':'unknown')));return span}
function allRigs(miner){return [...new Set([...(Array.isArray(miner.rigs)?miner.rigs:[]),...(Array.isArray(miner.activeRigs)?miner.activeRigs:[])].filter(r=>typeof r==='string'))].sort((a,b)=>a.localeCompare(b))}
Object.assign(en,{thresholdRC:'Payout threshold',earnRC:'Estimated gross / day',longRC:'Historical hashrate from accepted shares.'});
const minerList={mode:'pool',page:1,limit:10,sort:'hashrate',order:'desc',q:'',seq:0,busy:false,total:0,searchTimer:null};
function connectionAge(since){
 if(!since||since<0)return '—';
 const mins=Math.floor(Math.max(0,Date.now()/1000-since)/60);
 if(mins===0)return '<1 min';
 if(mins<60)return mins+' min';
 if(mins<1440)return Math.floor(mins/60)+'h '+mins%60+'m';
 return Math.floor(mins/1440)+'d '+Math.floor(mins%1440/60)+'h';
}
function compactMinerReward(value){
 if(typeof value!=='string'||!/^\d+$/.test(value))return '—';
 const unit=1000000000000000000n,n=BigInt(value),whole=exact((n/unit).toString());
 const part=(n%unit).toString().padStart(18,'0').slice(0,4).replace(/0+$/,'');
 if(n>0n&&n<100000000000000n)return '<0.0001';
 return whole+(part?'.'+part:'');
}
function minerMessage(message){
 const tr=node('tr'),td=node('td',message,'miner-empty quiet');td.colSpan=5;tr.append(td);$('connected-miner-rows').replaceChildren(tr);
}
function minerPagination(){
 const {page,limit,total,busy}=minerList;
 const pages=Math.max(1,Math.ceil(total/limit));
 text('miner-page-info',total?num((page-1)*limit+1)+'–'+num(Math.min(page*limit,total))+' of '+num(total):'0 miners');
 text('miner-page-number',num(page)+' / '+num(pages));
 $('miner-prev').disabled=busy||page<=1;
 $('miner-next').disabled=busy||page>=pages;
}
function openMinerDetail(address){
 const minersTab=document.querySelector('.pool-tabs button[aria-controls="miners"]');
 showPanel(minersTab);
 const panel=$('earnings'),toggle=$('miner-detail-toggle'),field=$('income-address');
 panel.hidden=false;toggle.setAttribute('aria-expanded','true');
 if(typeof address==='string'){
  if(field.value.trim()!==address)$('income-save').checked=false;
  field.value=address;field.dispatchEvent(new Event('input'));
  $('income-form').requestSubmit();
 }else field.focus({preventScroll:true});
 panel.scrollIntoView({block:'nearest',behavior:'auto'});
}
function closeMinerDetail(){
 $('earnings').hidden=true;$('miner-detail-toggle').setAttribute('aria-expanded','false');
 $('miner-detail-toggle').focus({preventScroll:true});
}
$('miner-detail-toggle').addEventListener('click',()=>{$('earnings').hidden?openMinerDetail():closeMinerDetail()});
$('miner-detail-close').addEventListener('click',closeMinerDetail);
function walletCell(address){
 const td=node('td',undefined,'wallet-cell'),link=node('button',address,'wallet-link');
 link.type='button';link.title='View miner details';link.addEventListener('click',()=>openMinerDetail(address));
 td.append(link);return td;
}
function renderModeRates(modes){
 const pool=modes?.pool,solo=modes?.solo;
 text('overview-pool-rate',rate(pool?.hashrate,pool?.unit));
 text('overview-solo-rate',rate(solo?.hashrate,solo?.unit));

}
function renderConnected(data){
 const g=data.modes?.[data.mode];
 if(!g||!Array.isArray(data.rows)||data.mode!==minerList.mode||data.limit!==minerList.limit||!Number.isInteger(data.page)||data.page<1||!Number.isInteger(data.total)||data.total<0||data.rows.length>data.limit)throw Error('Invalid miner statistics');
 minerList.page=data.page;minerList.total=data.total;
 for(const mode of ['pool','solo'])text(mode+'-count',num(data.modes?.[mode]?.count));
 text('miner-mode-rate',rate(g.hashrate,g.unit));renderModeRates(data.modes);
 const body=$('connected-miner-rows'),frag=document.createDocumentFragment();
 for(const r of data.rows){
  const tr=node('tr');
  const vals=[r.miner,rate(r.hashrate,g.unit),g.hashrate>0?percent(100*r.hashrate/g.hashrate):'—',connectionAge(r.since),compactMinerReward(r.rewardAtomic)];
  ['Miner','Hashrate','Share','Connected','Earned (NUMN)'].forEach((label,i)=>{
   const td=i===0?walletCell(r.miner):node('td',vals[i]);td.dataset.label=label;
   if(i===4)td.title=numn(r.rewardAtomic);
   tr.append(td);
  });
  frag.append(tr);
 }
 body.replaceChildren(frag);
 if(!data.rows.length)minerMessage(minerList.q?'No matching miners':'No connected miners');
 $('miner-list-error').classList.add('hidden');
}
async function refreshMiner(interaction=false){
 if(!interaction&&(minerList.busy||minerList.searchTimer!==null))return;
 const seq=++minerList.seq;
 minerList.busy=true;minerPagination();
 if(interaction){
  minerMessage('Loading…');text('miner-mode-rate','—');text('miner-page-info','Loading…');
  $('miner-list-error').classList.add('hidden');
 }
 const q=new URLSearchParams({mode:minerList.mode,page:String(minerList.page),limit:String(minerList.limit),sort:minerList.sort,order:minerList.order,q:minerList.q});
 try{
  const data=await get('/api/connected-miners?'+q);
  if(seq!==minerList.seq)return;
  renderConnected(data);
 }catch{
  if(seq!==minerList.seq)return;
  if(interaction||!$('connected-miner-rows').querySelector('td[data-label]'))minerMessage('Statistics unavailable');
  renderModeRates(null);text('miner-list-error','Could not refresh miner statistics. Retrying automatically.');
  $('miner-list-error').classList.remove('hidden');
 }finally{
  if(seq===minerList.seq){minerList.busy=false;minerPagination()}
 }
}
function resetMinerPage(){minerList.page=1;minerList.total=0;refreshMiner(true)}
function applyMinerSearch(){
 if(minerList.searchTimer!==null){clearTimeout(minerList.searchTimer);minerList.searchTimer=null}
 minerList.q='';
}
$('miner-modes').addEventListener('click',e=>{
 const b=e.target.closest('button[data-mode]');if(!b||b.dataset.mode===minerList.mode)return;
 applyMinerSearch();minerList.mode=b.dataset.mode;selectSegment($('miner-modes'),'mode',minerList.mode);resetMinerPage();
});
$('miner-prev').addEventListener('click',()=>{if(minerList.page>1){minerList.page--;refreshMiner(true)}});
$('miner-next').addEventListener('click',()=>{if(minerList.page*minerList.limit<minerList.total){minerList.page++;refreshMiner(true)}});
async function copyText(value,button){
 try{if(!navigator.clipboard)throw new Error('clipboard unavailable');await navigator.clipboard.writeText(value);button.textContent=t('copied')}
 catch{button.textContent=t('copyFail')}
 setTimeout(()=>{button.textContent=t('copy')},1800)
}
function renderPorts(){
 const container=$('ports');container.replaceChildren();
 if(state.portError){container.append(node('p',t('portsFail'),'quiet'));return}
 if(!state.ports){container.append(node('p',t('loading'),'quiet'));return}
 const entries=Object.entries(state.ports).filter(([port,p])=>/^\d+$/.test(port)&&hasData(p)&&(!p.protocol||p.protocol==="stratum")).sort((a,b)=>Number(a[0])-Number(b[0]));
 if(!entries.length){container.append(node('p',t('portsFail'),'quiet'));return}
 for(const [port,p] of entries){
  const rawHost=state.branding?.publicHost||document.body.dataset.poolHost||location.hostname;
  const host=rawHost.includes(':')&&!rawHost.startsWith('[')?'['+rawHost+']':rawHost;
  const endpoint=(p.tls?'stratum+ssl://':'stratum+tcp://')+host+':'+port;
  const row=node('div',undefined,'port-row'),left=node('div');
  const fee=p.rewardMode==='solo'?state.branding?.soloFeePercent:state.branding?.poolFeePercent;
  const heading=node('h3',undefined,'port-heading');heading.append(node('span',(p.rewardMode||'pool').toUpperCase(),'port-mode'));if(fee!==undefined)heading.append(node('span',fee+'% fee','port-fee'));left.append(heading,node('code',endpoint));
  const button=node('button',t('copy'),'button subtle');button.type='button';button.addEventListener('click',()=>copyText(endpoint,button));row.append(left,button);container.append(row);
 }
}
async function refreshPorts(){try{state.ports=await get('/api/config/ports');state.portError=false}catch{state.portError=true}renderPorts()}
function stamp(v){return v?new Intl.DateTimeFormat(locale(),{dateStyle:'short',timeStyle:'short'}).format(new Date(v*1000)):'—'}
function age(v){if(!Number.isFinite(Number(v))||Number(v)<=0)return 'Unknown';const d=Math.max(0,Math.floor(Date.now()/1000-Number(v)));if(d<5)return 'Just now';for(const [n,u] of [[86400,'d'],[3600,'h'],[60,'m'],[1,'s']])if(d>=n)return Math.floor(d/n)+u+' ago';}
function ageSet(el,v){if(!el)return;el.dataset.age=Number(v)||0;el.textContent=age(v);el.title=v?stamp(v):'Timestamp unavailable';}
function ageCell(v){const el=node('td');ageSet(el,v);return el;}
setInterval(()=>document.querySelectorAll('[data-age]').forEach(el=>el.textContent=age(Number(el.dataset.age))),1000);
const blockStateLabels={pending:'blockAwait',canonical:'blockCanonical',finalized:'blockFinalized',not_canonical:'blockNotCanonical'};
const submissionLabels={pending:'blockAwait',imported:'blockImported',rejected:'blockRejected',unknown:'blockUnknown'};
const blockPageSize=10;
let blockPage=0;
$('block-prev').onclick=()=>{if(blockPage>0){blockPage--;renderBlocks()}};
$('block-next').onclick=()=>{if((blockPage+1)*blockPageSize<state.blocks?.blocks?.length){blockPage++;renderBlocks()}};
function renderBlocks(){
 const bs=state.blocks;
 if(state.blocksError){status('blocks-status','offline','offline');message($('block-warning'),'blockError')}
 else if(!bs){status('blocks-status','pending','connecting');$('block-warning').classList.add('hidden')}
 else{
  const kind=bs.status==='degraded'?'warning':bs.status==='available'?'':'pending';
  const key={idle:'blockIdle',checking:'blockChecking',degraded:'blockDegraded',available:'blockReady'}[bs.status]||'unknown';
  status('blocks-status',kind,key);
  if(bs.status==='degraded')message($('block-warning'),'blockError');else $('block-warning').classList.add('hidden');
 }
 if(!bs){if(state.blocksError){text('overview-last-block','Unavailable');text('overview-block-count','—');const row=node('tr'),cell=node('td',t('blockError'),'quiet');cell.colSpan=5;row.append(cell);$('block-rows').replaceChildren(row)}return}
 text('block-finalized',num(bs.finalized));text('overview-block-count',state.blocksError?'—':num(bs.finalized));
 const latest=Math.max(0,...bs.blocks.filter(b=>b.submission==='imported'&&b.status!=='not_canonical').map(b=>b.foundAt||0),bs.lastFinalizedFoundAt||0);
 for(const id of ['block-last','overview-last-block']){
  const el=$(id);
  if(state.blocksError){delete el.dataset.age;text(id,'Unavailable');el.title='Block service unavailable';}
  else if(latest>0)ageSet(el,latest);
  else{delete el.dataset.age;el.removeAttribute('title');text(id,bs.status==='available'&&bs.chainReady&&bs.candidates===0?'No blocks yet':'—')}
 }
 const rows=$('block-rows');rows.replaceChildren();
 const pages=Math.ceil(bs.blocks.length/blockPageSize);
 blockPage=Math.max(0,Math.min(blockPage,pages-1));
 const start=blockPage*blockPageSize;
 $('block-nav').hidden=false;
 $('block-prev').disabled=blockPage===0;
 $('block-next').disabled=blockPage+1>=pages;
 text('block-page','Page '+(blockPage+1)+' / '+Math.max(1,pages));text('block-range',bs.blocks.length?(start+1)+'–'+Math.min(start+blockPageSize,bs.blocks.length)+' of '+bs.blocks.length:'0 blocks');

 if(!bs.blocks.length){const row=node('tr'),cell=node('td',t('blockNoRows'),'quiet');cell.colSpan=5;row.append(cell);rows.append(row);return}
 for(const block of bs.blocks.slice(start,start+blockPageSize)){
  const row=node('tr');const hash=typeof block.hash==='string'?block.hash:block.id;
  const short=typeof hash==='string'&&hash.length>28?hash.slice(0,12)+'…'+hash.slice(-8):hash||'—';
  const hashCell=node('td',short);hashCell.title=hash||'';
  row.append(node('td','#'+num(block.height)),node('td',block.rewardMode?block.rewardMode.toUpperCase():'—'),
    node('td',({finalized:'Confirmed',canonical:'Confirming',pending:'Pending',not_canonical:'Not accepted'})[block.status]||'Unknown',block.status==='not_canonical'?'not-canonical':block.status),
    
    node('td',block.rewardAtomic?numn(block.rewardAtomic):block.accounting==='review'?t('accountReview'):'—'),ageCell(block.foundAt));
  rows.append(row);
 }
}
let blocksBusy=false;
async function refreshBlocks(){
 if(blocksBusy)return;blocksBusy=true;
 try{const bs=await get('/api/blocks');if(!Array.isArray(bs.blocks)||typeof bs.candidates!=='number')throw Error('invalid block stats');state.blocks=bs;state.blocksError=false;text('tip-height',bs.chainReady&&bs.finalizedHeight?'#'+Number(bs.finalizedHeight).toLocaleString('en-US'):'—')}
 catch{state.blocksError=true;text('tip-height','—')}
 finally{blocksBusy=false;renderBlocks();observeBlocks(state.blocks);drawChart()}
}
// Exact atomic-to-NUMN formatting, without conversion through JS Number.
function numn(v){
 if(typeof v!=='string'||!/^\d+$/.test(v))return '—';
 try{const n=BigInt(v),unit=1000000000000000000n;const whole=new Intl.NumberFormat(locale()).format(n/unit);const fraction=(n%unit).toString().padStart(18,'0').replace(/0+$/,'');return whole+(fraction?'.'+fraction:'')+' NUMN'}catch{return '—'}
}
function compactAmount(el){
 const exact=el.textContent;
 if(!/^[0-9,]+[.][0-9]{7,} NUMN$/.test(exact))return;
 const value=exact.split('.')[0]+'.'+exact.split('.')[1].slice(0,6);
 el.title=exact;
 el.textContent=value==='0.000000'?'<0.000001 NUMN':'≈ '+value.replace(/0+$/,'').replace(/[.]$/,'')+' NUMN';
 el.tabIndex=0;
 el.setAttribute('aria-label',exact);
 el.onclick=()=>{el.textContent=exact};
 el.onkeydown=e=>{if(e.key==='Enter')el.click()};
}
let profitPeriod='24h';
function profitAmount(v,signed=false){
 if(typeof v!=='string'||!/^[-]?\d+$/.test(v)||(!signed&&v.startsWith('-')))return null;
 const n=BigInt(v),abs=n<0n?-n:n,sign=n<0n?'−':signed&&n>0n?'+':'';
 const full=sign+numn(abs.toString()),unit=1000000000000000000n,part=abs%unit;
 if(part%1000000000000n===0n)return {full,display:full,value:n};
 const short=abs/1000000000000n*1000000000000n;
 const display=short===0n?sign+'<0.000001 NUMN':'≈ '+sign+numn(short.toString());
 return {full,display,value:n};
}
function setProfitAmount(id,amount){
 const el=$(id);el.classList.remove('profit-positive','profit-negative');el.removeAttribute('title');el.removeAttribute('aria-label');
 el.textContent=amount?.display||'—';
 if(amount){el.title=amount.full;el.setAttribute('aria-label',amount.full);}
 if(id==='profit-net'&&amount&&amount.value!==0n)el.classList.add(amount.value<0n?'profit-negative':'profit-positive');
}
function renderProfit(){
 const a=state.accounting,r=state.accountError?null:a?.profitLoss?.[profitPeriod];
 const revenue=profitAmount(r?.revenueAtomic),expenses=profitAmount(r?.expensesAtomic);
 const net=r?.complete===true?profitAmount(r.netAtomic,true):null;
 const partial=r?.complete===false&&revenue&&expenses?profitAmount((revenue.value-expenses.value).toString(),true):null;
 const shown=net||partial;
 text('profit-net-label',partial?'Recorded net · Partial':'Net P/L');
 setProfitAmount('profit-net',shown);
 setProfitAmount('profit-revenue',revenue);
 setProfitAmount('profit-expenses',expenses);
 if(!shown)text('profit-net',state.accountError||a?'Unavailable':'—');
 const base='Recorded commission less verified payout fees. Other costs excluded.';
 const reviews=a?.remainingFeeReviews;
 const reviewText=Number.isSafeInteger(reviews)&&reviews>0?reviews+' historical fee '+(reviews===1?'review':'reviews')+'. ':'';
 text('profit-note',partial?'Incomplete records. '+reviewText+'Not final. Other costs excluded.':!net&&a?'Incomplete or unavailable accounting. '+base:base+(profitPeriod==='all'?' Retained history.':''));
}
$('profit-period').addEventListener('change',e=>{if(!['24h','7d','30d','all'].includes(e.target.value))return;profitPeriod=e.target.value;renderProfit()});
function policyBadge(id,value,kind){
 const el=$(id);el.textContent=value;el.classList.remove('is-enabled','is-disabled','is-review');if(kind)el.classList.add(kind);
}
function renderAccounting(){
 const a=state.accounting,known=!!a&&!state.accountError;
 const flag=v=>!known||typeof v!=='boolean'?'Unavailable':v?'Enabled':'Disabled';
 const kind=v=>!known||typeof v!=='boolean'?'is-review':v?'is-enabled':'is-disabled';
 const off=known&&(a.autoPaymentEnabled===false||a.payoutStatus==='disabled');
 policyBadge('auto-payout-state',flag(a?.autoPaymentEnabled),kind(a?.autoPaymentEnabled));
 policyBadge('feature-daily-state',flag(a?.dailyPayoutEnabled),kind(a?.dailyPayoutEnabled));
 $('daily-policy-details').hidden=!(known&&a.dailyPayoutEnabled===true);
 text('feature-daily-minimum',known&&a.dailyPayoutEnabled?numn(a.dailyMinimumPayoutAtomic):'—');
 text('feature-daily-hour',known&&a.dailyPayoutEnabled&&Number.isInteger(a.dailyPayoutHourUTC)?String(a.dailyPayoutHourUTC).padStart(2,'0')+':00 UTC':'—');
 text('account-minimum',known?numn(a.minimumPayoutAtomic):'—');
 const interval=Number(state.branding?.payoutIntervalSeconds);
 text('payment-interval',off?'Disabled':known&&Number.isFinite(interval)&&interval>0?num(interval/60,2)+' min':'—');
 // The current engine's SOLO eligibility delay is fixed at 10 minutes, not an operator setting.
 text('solo-delay',off?'Disabled':known&&a.autoPaymentEnabled?'≥10 min after found':'—');
 const statuses={disabled:'Disabled',checking:'Checking',ready:'Ready',pending:'Awaiting finality',review:'Review required',degraded:'Check failed'};
 policyBadge('account-payments',off?'Disabled':known?statuses[a.payoutStatus]||'Unknown':'Unavailable',off?'is-disabled':known&&a.payoutStatus==='ready'?'is-enabled':'is-review');
 renderProfit();
}
let accountingBusy=false;
async function refreshAccounting(){
 if(accountingBusy)return;accountingBusy=true;
 try{const a=await get('/api/accounting');if(typeof a.rewardAtomic!=='string'||typeof a.accountedBlocks!=='number')throw Error('invalid reward stats');state.accounting=a;state.accountError=false}
 catch{state.accountError=true}finally{accountingBusy=false;renderAccounting()}
}
Object.assign(en,{theme:'Theme',analytics:'Mining analytics',estimateNote:'Estimates assume constant hashrate and independent blocks.',forecast:'Block forecast',eta:'Mean time',dailyBlocks:'Blocks / day',chance:'24-hour probability',notLuck:'This estimate is not measured Luck or Effort.',calculator:'Earnings calculator',inputHash:'Hashrate (KH/s)',inputReward:'Miner block reward (NUMN)',inputFee:'Fee (%)',day:'Day',week:'Week',month:'30 days',calcNote:'Reward defaults to the latest verified network block; editable. Clear the field to restore automatic mode.',diagnostics:'Read-only system status',chain:'Chain',finalityGap:'Finality gap'});
function applyTheme(theme){document.documentElement.dataset.theme=theme;const toggle=$('theme-toggle');
 toggle.textContent=theme==='light'?'☾  Dark':'☀  Light';
 toggle.setAttribute('aria-pressed',String(theme==='dark'));try{localStorage.setItem('numenPoolTheme',theme)}catch{}drawChart()}
$('theme-toggle').addEventListener('click',()=>applyTheme(document.documentElement.dataset.theme==='light'?'dark':'light'));
try{applyTheme(localStorage.getItem('numenPoolTheme')==='light'?'light':'dark')}catch{applyTheme('light')}

$('refresh').addEventListener('click',()=>{refreshPool();refreshHistory();refreshMiner();refreshPorts();refreshBlocks();refreshAccounting()});
initializeLabels();routePage();refreshMiner();refreshPool();refreshHistory();refreshPorts();refreshBlocks();refreshAccounting();
setInterval(()=>{if(!document.hidden){refreshPool();refreshBlocks();refreshAccounting()}},5000);
setInterval(()=>{if(!document.hidden&&!state.historyPending)refreshHistory()},30000);
setInterval(()=>{if(!document.hidden)refreshMiner()},15000);
document.addEventListener('visibilitychange',()=>{if(!document.hidden){refreshPool();refreshHistory();refreshMiner();refreshBlocks();refreshAccounting()}});

function poolTabs(){return document.querySelectorAll('.pool-tabs button')}
function showPanel(active){
 for(const tab of poolTabs()){
  tab.setAttribute('aria-pressed',String(tab===active));
  $(tab.getAttribute('aria-controls')).hidden=tab!==active;
 }
}
for(const tab of poolTabs())tab.onclick=()=>showPanel(tab);
function routePage(){const tab=[...poolTabs()].find(t=>t.getAttribute('aria-controls')===location.hash.slice(1));if(tab)showPanel(tab);for(const section of document.querySelectorAll('main > section'))section.hidden=false;requestAnimationFrame(drawChart)}
get('/api/branding').then(b=>{state.branding=b;if(b.name)text('overview-heading',b.name);renderPorts();renderAccounting();}).catch(()=>{});

// Real block observations only. Geometry is an illustrative, seeded mesh.
let gx; const reduced=matchMedia('(prefers-reduced-motion: reduce)');
let blockBaseline=false; const seenBlocks=new Set(), effects=new Map();
function observeBlocks(bs){if(!bs||state.blocksError)return;for(const b of bs.blocks){const id=b.id||b.hash;if(!id||b.submission!=='imported'||b.status==='not_canonical')continue;if(blockBaseline&&!seenBlocks.has(id)&&Math.abs(Date.now()/1000-b.foundAt)<120){effects.set(id,performance.now());const notice=$('block-discovery');notice.textContent='Block found · #'+num(b.height)+' · '+String(b.rewardMode||'').toUpperCase();notice.hidden=false;const toast=$('block-toast');toast.textContent='New block found! · #'+num(b.height)+' · '+String(b.rewardMode||'').toUpperCase();toast.hidden=false;}seenBlocks.add(id);}blockBaseline=true;}
const phi=(1+Math.sqrt(5))/2;
const baseVertices=[[-1,phi,0],[1,phi,0],[-1,-phi,0],[1,-phi,0],[0,-1,phi],[0,1,phi],[0,-1,-phi],[0,1,-phi],[phi,0,-1],[phi,0,1],[-phi,0,-1],[-phi,0,1]];
const baseFaces=[[0,11,5],[0,5,1],[0,1,7],[0,7,10],[0,10,11],[1,5,9],[5,11,4],[11,10,2],[10,7,6],[7,1,8],[3,9,4],[3,4,2],[3,2,6],[3,6,8],[3,8,9],[4,9,5],[2,4,11],[6,2,10],[8,6,7],[9,8,1]];
const unit=v=>{const h=Math.hypot(...v);return v.map(x=>x/h)};
const midpoint=(a,b)=>unit(a.map((x,i)=>(x+b[i])/2));
const asteroidFaces=baseFaces.flatMap(f=>{const [a,b,c]=f.map(i=>unit(baseVertices[i])),ab=midpoint(a,b),bc=midpoint(b,c),ca=midpoint(c,a);return [[a,ab,ca],[b,bc,ab],[c,ca,bc],[ab,bc,ca]]});
const clamp01=x=>Math.max(0,Math.min(1,x));
const ease=x=>1-Math.pow(1-clamp01(x),3);
function asteroid(x,y,r,phase,seed,color,surface,opacity){
 const yaw=phase*.9,pitch=.48+Math.sin(phase*.45)*.24,cy=Math.cos(yaw),sy=Math.sin(yaw),cp=Math.cos(pitch),sp=Math.sin(pitch);
 const project=v=>{let [a,b,c]=v;const rough=1+.17*Math.sin(a*12+b*7+c*9+seed)+.05*Math.cos(c*19+seed);[a,b,c]=[a*rough,b*rough,c*rough];const u=a*cy+c*sy,z=-a*sy+c*cy,vv=b*cp-z*sp,zz=b*sp+z*cp,k=3.9/(3.9-zz);return [x+u*r*k,y+vv*r*k,zz]};
 const tris=asteroidFaces.map(f=>f.map(project)).sort((a,b)=>a.reduce((q,v)=>q+v[2],0)-b.reduce((q,v)=>q+v[2],0));
 gx.save();gx.lineJoin='round';gx.lineWidth=.8;
 for(const f of tris){const [a,b,c]=f,dx=b[0]-a[0],dy=b[1]-a[1],ex=c[0]-a[0],ey=c[1]-a[1];if(dx*ey-dy*ex<=0)continue;const light=clamp01(.48+(a[2]+b[2]+c[2])*.16+(y-a[1])/(r*5));gx.beginPath();gx.moveTo(a[0],a[1]);gx.lineTo(b[0],b[1]);gx.lineTo(c[0],c[1]);gx.closePath();gx.fillStyle=surface;gx.globalAlpha=opacity;gx.fill();gx.fillStyle=color;gx.globalAlpha=opacity*(.08+light*.48);gx.fill();gx.globalAlpha=opacity*(.34+light*.56);gx.strokeStyle=color;gx.stroke();}
 gx.restore();
}
function discovery(x,y,t,seed,color,c,kind){
 const arrive=ease(t/1.25),fade=1-ease((t-5.8)/2.2),pulse=kind==='found'?1:1.2,r=(13+17*arrive)*pulse;
 gx.save();gx.globalAlpha=fade;
 const halo=gx.createRadialGradient(x,y,2,x,y,78);halo.addColorStop(0,color+'55');halo.addColorStop(.5,color+'13');halo.addColorStop(1,color+'00');gx.fillStyle=halo;gx.fillRect(x-78,y-78,156,156);
 for(let i=0;i<3;i++){const wave=(t*.76+i/3)%1;gx.globalAlpha=fade*(1-wave)*.58;gx.strokeStyle=color;gx.lineWidth=i===0?2:1;gx.beginPath();gx.ellipse(x,y,20+wave*57,9+wave*28,-.32,0,Math.PI*2);gx.stroke();}
 for(let i=0;i<44;i++){const a=i*2.399963+t*.55,dist=13+((i*17)%60)*(1-arrive)+Math.sin(t*2+i)*5;const px=x+Math.cos(a)*dist,py=y+Math.sin(a)*dist*.68;gx.globalAlpha=fade*(.35+(.5*(1-arrive)));gx.fillStyle=color;gx.beginPath();gx.arc(px,py,1+(i%3)*.35,0,Math.PI*2);gx.fill();}
 asteroid(x,y,r,t,seed,color,c('--surface'),fade*arrive);
 // One inclined orbit and scanning plane wrap around the faceted object.
 gx.globalAlpha=fade*.85;gx.strokeStyle=color;gx.lineWidth=1.5;gx.beginPath();gx.ellipse(x,y,r*1.48,r*.5,-.52,t,t+Math.PI*1.48);gx.stroke();
 const scan=(t*.85)%1,sy=y-r+scan*r*2;gx.globalAlpha=fade*.65;gx.beginPath();gx.ellipse(x,sy,r*Math.sqrt(Math.max(.02,1-Math.pow(scan*2-1,2))),r*.15,-.22,0,Math.PI*2);gx.stroke();gx.restore();
}
let liveSource=null;
function connectLive(){if(document.hidden||liveSource)return;const source=new EventSource('/api/live/events');liveSource=source;source.onmessage=()=>{text('history-live','Live');};source.onerror=()=>text('history-live','Reconnecting');}
function closeLive(){liveSource?.close();liveSource=null;}
document.addEventListener('visibilitychange',()=>document.hidden?closeLive():connectLive());window.addEventListener('pagehide',closeLive);window.addEventListener('pageshow',connectLive);connectLive();
function historyFrame(){if(!document.hidden&&effects.size){for(const [id,at] of effects)if(performance.now()-at>8000)effects.delete(id);drawChart();if(!effects.size){$('block-discovery').hidden=true;$('block-toast').hidden=true;}}requestAnimationFrame(historyFrame);}requestAnimationFrame(historyFrame);


// Finalized-only public receipts; full public wallet addresses.
// Historical state may be pruned. Use the finalized inclusion height when
// Timestamp.Now is unavailable. Never infer a payment date from block time.
function paymentWhen(el,p){
 if(!el)return;
 const seconds=Number(p?.paidAt);
 if(Number.isSafeInteger(seconds)&&seconds>0&&seconds<=Date.now()/1000+60){
  delete el.dataset.age;
  const iso=new Date(seconds*1000).toISOString();
  const utc=iso.slice(0,19).replace('T',' ')+' UTC';
  const relative=node('span');ageSet(relative,seconds);
  const date=node('time',utc,'payment-time');date.dateTime=iso;
  if(el.id==='overview-last-payment')el.replaceChildren(relative);else el.replaceChildren(relative,date);
  el.title=utc+(p.height?' · #'+num(p.height):'');
  return
 }
 delete el.dataset.age;
 const known=Number.isSafeInteger(p?.height)&&p.height>0;
 el.textContent=known?'#'+num(p.height):!p&&(el.id==='last-payment'||el.id==='overview-last-payment')?'No payments yet':'—';
 if(known && el.id==='last-payment')el.append(node('small','Time unavailable','payment-time'));
 el.title=known?'Payment block height · timestamp unavailable':'Timestamp unavailable';
}
function paymentCell(p){const cell=node('td');paymentWhen(cell,p);return cell}
let payoutPage=0,payoutBusy=false;
async function refreshPayouts(){if(payoutBusy)return;payoutBusy=true;$('payout-prev').disabled=true;$('payout-next').disabled=true;try{const data=await get('/api/recent-payouts?page='+payoutPage);const rows=$('payout-rows');{const latest=(payoutPage===0?data:await get('/api/recent-payouts?page=0')).rows?.[0];for(const id of ['last-payment','overview-last-payment'])paymentWhen($(id),latest);text('last-payment-amount',latest?numn(latest.amountAtomic):'—');text('overview-last-amount',latest?numn(latest.amountAtomic):'—');}rows.replaceChildren();if(!data.rows?.length){const td=node('td','No finalized payouts yet.','quiet');td.colSpan=5;const tr=node('tr');tr.append(td);rows.append(tr)}for(const p of data.rows||[]){const tr=node('tr'),tx=node('td');const hash=String(p.txHash||'');if(/^0x[0-9a-fA-F]{64}$/.test(hash)){const a=node('a',hash.slice(0,10)+'…'+hash.slice(-6),'tx-link');a.title=hash;a.href='https://explorer.numen-network.org/';a.target='_blank';a.rel='noopener noreferrer';tx.append(a)}else tx.textContent=hash||'—';tr.append(walletCell(p.recipient),node('td',numn(p.amountAtomic)),paymentCell(p),tx,node('td',p.rewardMode==='solo'?'SOLO · Confirmed':p.rewardMode==='pool'?'POOL · Confirmed':'Confirmed','finalized'));rows.append(tr)}text('payout-page','Page '+(payoutPage+1));$('payout-prev').disabled=payoutPage===0;$('payout-next').disabled=!data.hasNext;text('payout-list-status','Confirmed payments')}catch{ text('payout-list-status','Unavailable');for(const id of ['overview-last-payment','last-payment']){$(id).removeAttribute('data-age');text(id,'Unavailable');}text('overview-last-amount','—');if(!$('payout-rows').querySelector('.finalized')){const tr=node('tr'),td=node('td','Payment history unavailable.','quiet');td.colSpan=5;tr.append(td);$('payout-rows').replaceChildren(tr)}$('payout-prev').disabled=payoutPage===0}finally{payoutBusy=false}}
$('payout-prev').onclick=()=>{if(!payoutBusy&&payoutPage>0){payoutPage--;refreshPayouts()}};$('payout-next').onclick=()=>{if(!payoutBusy){payoutPage++;refreshPayouts()}};refreshPayouts();setInterval(()=>{if(!document.hidden)refreshPayouts()},15000);
const legalPages={
notice:['Legal notice','This service is operated independently using open-source Numen Pool software. It provides mining connectivity and blockchain statistics. Operator and hosting details depend on the deployment. Numen Network developers are not automatically the operators of independent pools.'],
privacy:['Privacy policy','Mining and website operation involve wallet addresses, worker names, share records, network addresses and technical logs. Finalized payment information is public on-chain; this dashboard publishes full connected wallet addresses and finalized payment recipients. Theme preference is stored in your browser. Retention, hosting and contact information depend on the independent operator.'],
mining:['Mining & payment policy','POOL closes reward periods every 10 minutes from startup. Each verified POOL block is allocated by contributed share work, and net allocations in closed periods are combined per wallet. An empty period creates no reward or transfer; unpaid prior entitlements remain owed. The POOL minimum payout still applies. SOLO pays only the block finder, less the SOLO fee, without a POOL minimum. Each SOLO block is eligible no earlier than 10 minutes after discovery and only after finality and reward verification. Wallet limits, signer availability and chain confirmation can delay transfers. Invalid and stale work is not eligible for payment.'],
disclaimer:['Disclaimer','Mining rewards are variable and are not guaranteed. Hardware, electricity, wallet security and correct payout addresses are the miner’s responsibility. Network, maintenance and software failures can interrupt service. Statistics are informational and are not investment advice.']
};
document.querySelectorAll('[data-legal]').forEach(b=>b.onclick=()=>{const [title,copy]=legalPages[b.dataset.legal];text('legal-title',title);const body=$('legal-body');body.replaceChildren(node('p',copy));const custom=state.branding?.[b.dataset.legal+'Text'];if(custom)body.append(node('p',custom));const contact=state.branding?.operatorContact;if(contact)body.append(node('p','Contact: '+contact));$('legal-dialog').showModal()});$('legal-close').onclick=()=>$('legal-dialog').close();

;(()=>{
 const addr=$('income-address'),save=$('income-save'),note=$('income-note'),result=$('income-result'),key='numenPublicAddress';
 let request=0,days=[];
 const num=n=>{const s=BigInt(n).toString().padStart(19,'0');return s.slice(0,-18)+'.'+s.slice(-18).replace(/0+$/,'').padEnd(1,'0')};
 let receipts=[],page=0,dailyEnabled=false;
 function dailyClock(){
  if(result.hidden||document.hidden)return;
  if(!dailyEnabled){text('daily-clock','');return}
  const seconds=86400-Math.floor(Date.now()/1000)%86400;
  const clock=[Math.floor(seconds/3600),Math.floor(seconds/60)%60,seconds%60].map(v=>String(v).padStart(2,'0')).join(':');
  text('daily-clock','Next check in '+clock+' · 00:00 UTC');
 }
 setInterval(dailyClock,1000);
 function when(r){
  const parts=[];
  if(r.rewardMode==='pool'||r.rewardMode==='solo')parts.push(r.rewardMode.toUpperCase());
  if(Number.isSafeInteger(r.paidAt)&&r.paidAt>0&&r.paidAt<1e11)parts.push(new Date(r.paidAt*1000).toISOString().slice(0,16).replace('T',' ')+' UTC');
  if(Number.isSafeInteger(r.height)&&r.height>0)parts.push('#'+r.height);
  return parts.join(' · ');
 }
 function showReceipts(){
  const list=$('my-list');list.replaceChildren();
  if(!receipts.length)list.textContent=$('my-last').textContent;
  for(const r of receipts.slice(page*5,page*5+5)){
   const row=node('div',undefined,'receipt-row');
   row.append(node('strong',numn(r.amountAtomic)),node('span',when(r)));
   if(/^0x[0-9a-f]{64}$/i.test(r.txHash)){
    const tx=node('details');tx.append(node('summary','Transaction'),node('code',r.txHash));row.append(tx);
   }
   list.append(row);
  }
  $('my-pages').hidden=receipts.length<=5;
  $('my-prev').disabled=page===0;
  $('my-next').disabled=(page+1)*5>=receipts.length;
  text('my-page',(page+1)+' / '+Math.ceil(receipts.length/5));
 }
 $('my-prev').onclick=()=>{if(page>0){page--;showReceipts()}};
 $('my-next').onclick=()=>{if((page+1)*5<receipts.length){page++;showReceipts()}};
 function paymentSummary(a,threshold,pool,paid){
  const fallback=state.accountError?null:state.accounting?.minimumPayoutAtomic;
  text('my-minimum',threshold!==null?numn(threshold.toString()):typeof fallback==='string'&&/^\d+$/.test(fallback)?numn(fallback)+' · Pool default':'Unavailable');
  const progress=$('my-progress');
  progress.hidden=threshold===null||threshold<=0n||pool===null;
  if(!progress.hidden)progress.value=Number((pool>threshold?threshold:pool)*10000n/threshold);
  dailyEnabled=a.dailyPayoutEnabled===true&&a.dailyPayoutHourUTC===0&&typeof a.dailyMinimumPayoutAtomic==='string'&&/^\d+$/.test(a.dailyMinimumPayoutAtomic);
  text('daily-status',dailyEnabled?'Active':'Inactive');
  text('daily-minimum',dailyEnabled?numn(a.dailyMinimumPayoutAtomic):a.dailyPayoutEnabled===false?'Disabled':'Not reported');
  page=0;
  receipts=Array.isArray(a.payments)?a.payments.filter(r=>r&&typeof r.amountAtomic==='string'&&/^\d+$/.test(r.amountAtomic)).sort((x,y)=>(y.height||0)-(x.height||0)||(y.paidAt||0)-(x.paidAt||0)):[];
  const last=receipts[0];
  text('my-last',last?numn(last.amountAtomic):paid===0n?'No payments yet':'History unavailable');
  text('my-last-info',last?when(last):'');
  text('my-count',receipts.length?(receipts.length===100?'Latest 100':String(receipts.length)):'');
  showReceipts();
 }
 const sum=d=>BigInt(d.poolAtomic)+BigInt(d.soloAtomic)+BigInt(d.otherAtomic);
 function tile(el,label,value){const box=document.createElement('div'),a=document.createElement('small'),b=document.createElement('strong');a.textContent=label;b.textContent=value;compactAmount(b);box.append(a,b);el.append(box)}
 function draw(){
  const chart=$('income-bars'),slice=days.slice(-Number($('income-days').value)),peak=slice.reduce((v,d)=>sum(d)>v?sum(d):v,1n);
  chart.replaceChildren();$('income-start').textContent=slice[0].day;
  for(const d of slice){
   const bar=document.createElement('button'),value=sum(d);
   bar.type='button';bar.style.height=(value?Math.max(3,Number(value*128n/peak)):2)+'px';bar.classList.toggle('empty',!value);
   bar.title=d.day+' · '+num(value)+' NUMN';bar.setAttribute('aria-label',bar.title);
   bar.onfocus=bar.onmouseenter=bar.onclick=()=>{$('income-focus').textContent=bar.title};
   chart.append(bar)
  }
  chart.lastChild.onclick()
 }
 $('income-days').onchange=draw;
 try{addr.value=localStorage.getItem(key)||'';save.checked=!!addr.value}catch{}
 save.onchange=()=>{if(!save.checked)try{localStorage.removeItem(key)}catch{}};
 addr.oninput=()=>{request++;text('my-miner-rate','—');text('my-worker-count','—');$('my-receipts').open=false;$('income-history').open=false;result.hidden=true;note.textContent=''};
 $('income-form').onsubmit=async ev=>{
  ev.preventDefault();const wallet=addr.value.trim(),id=++request;
  result.hidden=true;text('my-miner-rate','—');text('my-worker-count','—');
  if(!/^[1-9A-HJ-NP-Za-km-z]{40,64}$/.test(wallet)){note.textContent='Check the public address.';return}
  note.textContent='Reading finalized rewards…';
  try{
   const a=await get('/api/accounting/miner/'+wallet);
   if(id!==request)return;
   if(a.address!==wallet)throw Error();
   if(save.checked)try{localStorage.setItem(key,wallet)}catch{}
   const balances=$('my-balances');
   balances.replaceChildren();
   const value=k=>typeof a[k]==='string'&&/^\d+$/.test(a[k])?BigInt(a[k]):null;
   const money=n=>n===null?'Unavailable':num(n)+' NUMN';
   const pending=value('pendingAtomic'),paid=value('paidAtomic'),self=value('selfCreditAtomic');
   let unpaid=value('outstandingAtomic');
   if(unpaid===null&&pending!==null&&paid!==null&&self!==null&&value('accountedAtomic')!==null){
    const diff=value('accountedAtomic')-paid-pending-self;
    if(diff>=0n)unpaid=diff;
   }
   tile(balances,'Unpaid balance',money(unpaid));
   tile(balances,'In transfer',money(pending));
   tile(balances,'Total paid',money(paid));
   if(self>0n)tile(balances,'Pool wallet credit',money(self));
   const threshold=value('minimumPayoutAtomic'),pool=value('poolUnpaidAtomic');
   paymentSummary(a,threshold,pool,paid);
   const eta=$('income-eta');
   eta.textContent='';
   if(threshold!==null&&pool!==null&&threshold>0n){
    const left=threshold-pool;
    eta.textContent=left<=0n?'POOL threshold reached. Settlement depends on round closure.':num(left)+' NUMN to the '+num(threshold)+' NUMN POOL threshold';
   }
   days=Array.isArray(a.dailyUTC)?a.dailyUTC:[];
   const history=$('income-history');
   history.hidden=!days.length;
   note.textContent=a.status==='review'||a.status==='degraded'?'Accounting under review. Balances may change.':'';
   if(days.length){
    const stats=$('income-stats');stats.replaceChildren();
    for(const [n,label] of [[1,'Today'],[7,'7 UTC days'],[30,'30 UTC days']])tile(stats,label+' · NUMN',num(days.slice(-n).reduce((v,d)=>v+sum(d),0n)));
    for(const [k,l] of [['poolUnpaidAtomic','Unpaid POOL'],['soloUnpaidAtomic','Unpaid SOLO']])tile(stats,l,money(value(k)));
    $('income-found').textContent='Finalized blocks · '+(a.foundHeights?.map(h=>'#'+h).join(', ')||'None');
    draw();
   }
   result.hidden=false;dailyClock();
   const workers=$('income-workers');workers.textContent='Loading…';
   try{
    const info=await get('/api/miner/'+wallet);if(id!==request)return;
    workers.replaceChildren();
    const rigs=Array.from(new Set([...(info.activeRigs||[]),...(info.rigs||[])]));
    text('my-miner-rate',rate(info.hashrate5min,info.hashrateUnit||'H/s'));
    text('my-worker-count',(Array.isArray(info.activeRigs)?String(new Set(info.activeRigs).size):'—')+' / '+rigs.length);
    if(!rigs.length)workers.textContent='No worker history';
    for(const rig of rigs.slice(0,12)){
     const state=info.activeRigs?.includes(rig)?'Online':info.activeRigs?'Offline':'Unknown';
     tile(workers,rig,state);
     const target=workers.lastChild;
     if(!/^[\w.-]{1,64}$/.test(rig)||rig==='.'||rig==='..')continue;
     get('/api/miner/'+wallet+'/rig/'+encodeURIComponent(rig)).then(v=>{
      if(id!==request)return;
      const windows=['1min','5min','10min','30min','1h','6h','1d'];
      const peak=Math.max(1,...windows.map(x=>Number(v['hashrate'+x])||0));
      const spark=document.createElement('div');spark.className='rig-chart';
      for(const period of windows){
       const rate=Number(v['hashrate'+period]);
       const bar=document.createElement('span');bar.title=period+' · '+(Number.isFinite(rate)?rate:'—')+' '+(v.hashrateUnit||'');
       bar.style.height=Math.max(1,Math.round((rate||0)*38/peak))+'px';spark.append(bar)
      }
      target.append(spark);
      const line=document.createElement('small');line.textContent=['1min','1h','1d'].map(x=>x+' '+rate(v['hashrate'+x],v.hashrateUnit)).join(' · ');target.append(line)
     }).catch(()=>{})
    }
    if(rigs.length>12)workers.append('Showing the first 12 workers.')
   }catch{if(id===request)workers.textContent='Worker data unavailable'}
  }catch{if(id===request){result.hidden=true;note.textContent='Check the public address or try again later.'}}
 };
})();
