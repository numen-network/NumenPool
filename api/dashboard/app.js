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
 text('pool-rate',rate(p.hashrate5min,u));text('active-miners',num(p.activeMinerCount));text('active-workers',num(p.activeWorkerCount));text('registered-miners',num(p.minerCount));text('connections',num(p.activeConnectionCount));
 for(const k of ['1min','5min','10min','30min','1h','6h','1d'])text('rate-'+k,rate(p['hashrate'+k],u));
 const n=p.network;
 const fresh=n?.status==='available'&&Date.now()/1000-Number(n.updatedAt)<45&&!state.poolError;
 const stale=n?.status==='stale'||(n?.updatedAt&&!fresh);
 status('network-status',fresh?'':stale?'warning':'pending',fresh?'networkLive':stale?'networkStale':'networkUnavailable');
 text('network-rate',rate(n?.hashrate,n?.hashrateUnit||'H/s'));
 text('network-share',fresh&&n.hashrate>0&&typeof p.hashrate5min==='number'&&u===n.hashrateUnit?percent(p.hashrate5min/n.hashrate*100):'—');
 text('network-diff',exact(n?.difficulty));text('network-height',num(n?.finalizedHeight));text('block-time',typeof n?.averageBlockTime==='number'?num(n.averageBlockTime,2)+' '+t('seconds'):'—');
 text('network-updated',n?.updatedAt?num(n.sampleBlocks)+' '+t('sample')+' · '+time(n.updatedAt*1000):'—');
}
function renderShares(){
 const s=state.pool?.[state.shareWindow==='recent'?'shareStats10min':'shareStats'];
 text('share-percent',percent(s?.acceptanceRatePercent));text('reject-percent',percent(s?.rejectionRatePercent));
 $('share-progress').value=typeof s?.acceptanceRatePercent==='number'?s.acceptanceRatePercent:0;
 for(const key of ['accepted','rejected','stale','unavailable'])text(key,num(s?.[key]));
 text('share-note',s&&s.acceptanceRatePercent==null?t('noShares'):t(state.shareWindow==='recent'?'recentNote':'allNote'));
}
let poolBusy=false;
async function refreshPool(){
 if(poolBusy)return;poolBusy=true;
 try{const p=await get('/api/pool');if(typeof p.hashrate5min!=='number')throw new Error('Invalid pool statistics');state.pool=p;state.poolError=false;state.lastPoolAt=Date.now()}
 catch{state.poolError=true}
 finally{poolBusy=false;renderPool();renderShares()}
}
function selectSegment(container,attr,value){container.querySelectorAll('button').forEach(b=>{const selected=b.dataset[attr]===value;b.classList.toggle('selected',selected);b.setAttribute('aria-pressed',String(selected))})}
$('share-window').addEventListener('click',e=>{const b=e.target.closest('button[data-shares]');if(!b)return;state.shareWindow=b.dataset.shares;selectSegment($('share-window'),'shares',state.shareWindow);renderShares()});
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
 const gradient=c.createLinearGradient(0,top,0,base);gradient.addColorStop(0,'rgba(126,92,204,.18)');gradient.addColorStop(1,'rgba(126,92,204,.015)');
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
function renderConnected(data){
 const g=data.modes?.[data.mode];
 if(!g||!Array.isArray(data.rows)||data.mode!==minerList.mode||data.limit!==minerList.limit||!Number.isInteger(data.page)||data.page<1||!Number.isInteger(data.total)||data.total<0||data.rows.length>data.limit)throw Error('Invalid miner statistics');
 minerList.page=data.page;minerList.total=data.total;
 for(const mode of ['pool','solo'])text(mode+'-count',num(data.modes?.[mode]?.count));
 text('miner-mode-rate',rate(g.hashrate,g.unit));
 const body=$('connected-miner-rows'),frag=document.createDocumentFragment();
 for(const r of data.rows){
  const tr=node('tr');
  const vals=[r.miner,rate(r.hashrate,g.unit),g.hashrate>0?percent(100*r.hashrate/g.hashrate):'—',connectionAge(r.since),compactMinerReward(r.rewardAtomic)];
  ['Miner','Hashrate','Share','Connected','Earned (NUMN)'].forEach((label,i)=>{
   const td=node('td',vals[i]);td.dataset.label=label;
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
  text('miner-list-error','Could not refresh miner statistics. Retrying automatically.');
  $('miner-list-error').classList.remove('hidden');
 }finally{
  if(seq===minerList.seq){minerList.busy=false;minerPagination()}
 }
}
function resetMinerPage(){minerList.page=1;minerList.total=0;refreshMiner(true)}
function applyMinerSearch(){
 if(minerList.searchTimer!==null){clearTimeout(minerList.searchTimer);minerList.searchTimer=null}
 minerList.q=$('miner-search').value.trim();
}
$('miner-modes').addEventListener('click',e=>{
 const b=e.target.closest('button[data-mode]');if(!b||b.dataset.mode===minerList.mode)return;
 applyMinerSearch();minerList.mode=b.dataset.mode;selectSegment($('miner-modes'),'mode',minerList.mode);resetMinerPage();
});
$('miner-search').addEventListener('input',()=>{
 if(minerList.searchTimer!==null)clearTimeout(minerList.searchTimer);
 minerList.searchTimer=setTimeout(()=>{applyMinerSearch();resetMinerPage()},250);
});
$('miner-sort').addEventListener('change',e=>{
 applyMinerSearch();[minerList.sort,minerList.order]=e.target.value.split(':');resetMinerPage();
});
$('miner-limit').addEventListener('change',e=>{
 applyMinerSearch();minerList.limit=Number(e.target.value);resetMinerPage();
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
  const rawHost=state.branding?.publicHost||location.hostname;
  const host=rawHost.includes(':')&&!rawHost.startsWith('[')?'['+rawHost+']':rawHost;
  const endpoint=(p.tls?'stratum+ssl://':'stratum+tcp://')+host+':'+port;
  const row=node('div',undefined,'port-row'),left=node('div');
  const fee=p.rewardMode==='solo'?state.branding?.soloFeePercent:state.branding?.poolFeePercent;
  left.append(node('h3',(p.rewardMode||'pool').toUpperCase()+(fee!==undefined?' · '+fee+'% fee':''))); left.append(node('code',endpoint),node('small',(p.rewardMode?p.rewardMode.toUpperCase()+' · ':'')+t('portDiff')+': '+num(p.diff,2)+(p.varDiff?' · '+t('varDiff')+' '+num(p.varDiff.minDiff)+'–'+num(p.varDiff.maxDiff):' · '+t('fixedDiff'))));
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
 if(!bs){if(state.blocksError){const row=node('tr'),cell=node('td',t('blockError'),'quiet');cell.colSpan=5;row.append(cell);$('block-rows').replaceChildren(row)}return}
 for(const [id,key] of [['block-candidates','candidates'],['block-pending','pending'],['block-canonical','canonical'],['block-finalized','finalized'],['block-not-canonical','notCanonical']])text(id,num(bs[key]));
 const latest=Math.max(0,...bs.blocks.filter(b=>b.submission==='imported'&&b.status!=='not_canonical').map(b=>b.foundAt||0),bs.lastFinalizedFoundAt||0);for(const id of ['block-last','overview-last-block'])ageSet($(id),latest);
 const rows=$('block-rows');rows.replaceChildren();
 if(!bs.blocks.length){const row=node('tr'),cell=node('td',t('blockNoRows'),'quiet');cell.colSpan=5;row.append(cell);rows.append(row);return}
 for(const block of bs.blocks){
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
 try{const bs=await get('/api/blocks');if(!Array.isArray(bs.blocks)||typeof bs.candidates!=='number')throw Error('invalid block stats');state.blocks=bs;state.blocksError=false}
 catch{state.blocksError=true}
 finally{blocksBusy=false;renderBlocks();observeBlocks(state.blocks);drawChart()}
}
// Exact atomic-to-NUMN formatting, without conversion through JS Number.
function numn(v){
 if(typeof v!=='string'||!/^\d+$/.test(v))return '—';
 try{const n=BigInt(v),unit=1000000000000000000n;const whole=new Intl.NumberFormat(locale()).format(n/unit);const fraction=(n%unit).toString().padStart(18,'0').replace(/0+$/,'');return whole+(fraction?'.'+fraction:'')+' NUMN'}catch{return '—'}
}
function renderAccounting(){
 const a=state.accounting;
 const error=state.accountError||a?.status==='degraded'||a?.status==='review'||a?.runtimeStatus==='review'||a?.payoutStatus==='review'||a?.payoutStatus==='degraded';
 status('account-status',error?'warning':a?'pending':'pending',error?'accountReview':a?'preview':'connecting');
 if(error)message($('account-warning'),'accountError');else $('account-warning').classList.add('hidden');
 for(const [id,k] of [['account-reward','rewardAtomic'],['account-allocated','allocatedAtomic'],['account-fee','feeAtomic'],['account-eligible','eligibleAtomic'],['account-minimum','minimumPayoutAtomic'],['account-native-fees','nativeFeeAtomic'],['account-outstanding','outstandingAtomic'],['account-pending-payment','pendingPaymentAtomic'],['account-paid','paidAtomic'],['account-self-credit','selfCreditAtomic']])text(id,numn(a?.[k]));
 try{text('account-pending-total',a?numn((BigInt(a.outstandingAtomic)+BigInt(a.pendingPaymentAtomic)).toString()):'—')}catch{text('account-pending-total','—')}
 text('account-mode',a?.mode==='mixed'?'POOL + SOLO · '+a.poolMultiplier+'×':a?.mode==='pool'?'POOL · '+a.poolMultiplier+'×':a?.mode==='solo'?'SOLO':'—');
 text('account-fee-rate',a?percent(a.feeBps/100):'—');
 text('account-count',num(a?.accountedBlocks));
 text('account-review',a?num(a.reviewBlocks+a.pendingBlocks):'—');
 const mode={disabled:'paymentOff',checking:'paymentChecking',ready:'paymentReady',pending:'paymentPending',review:'accountReview',degraded:'paymentDegraded'};
 text('account-payments',a?t(mode[a.payoutStatus]||'unknown'):'—');
 text('account-fee-review',num(a?.feeReviewEvents));text('account-payment-count',num(a?.finalizedPayments));
 text('account-runtime',a?.runtimeStatus==='ready'?t('runtimeOK')+' · '+a.runtimeSpecVersion:a?.runtimeStatus==='review'?t('accountReview')+(a.runtimeSpecVersion?' · '+a.runtimeSpecVersion:''):a?t('runtimeChecking'):'—');
 text('account-payout-schema',a?.payoutCallReady?t('runtimeOK'):a?.payoutSchemaStatus==='review'?t('accountReview'):'—');
 text('account-sample',a?.sampleRewardAtomic?numn(a.sampleRewardAtomic)+' · #'+num(a.sampleHeight):'—');
}
let accountingBusy=false;
async function refreshAccounting(){
 if(accountingBusy)return;accountingBusy=true;
 try{const a=await get('/api/accounting');if(typeof a.rewardAtomic!=='string'||typeof a.accountedBlocks!=='number')throw Error('invalid reward stats');state.accounting=a;state.accountError=false}
 catch{state.accountError=true}finally{accountingBusy=false;renderAccounting()}
}
Object.assign(en,{theme:'Theme',analytics:'Mining analytics',estimateNote:'Estimates assume constant hashrate and independent blocks.',forecast:'Block forecast',eta:'Mean time',dailyBlocks:'Blocks / day',chance:'24-hour probability',notLuck:'This estimate is not measured Luck or Effort.',calculator:'Earnings calculator',inputHash:'Hashrate (KH/s)',inputReward:'Miner block reward (NUMN)',inputFee:'Fee (%)',day:'Day',week:'Week',month:'30 days',calcNote:'Reward defaults to the latest verified network block; editable. Clear the field to restore automatic mode.',diagnostics:'Read-only system status',chain:'Chain',finalityGap:'Finality gap'});
function applyTheme(theme){document.documentElement.dataset.theme=theme;$('theme-toggle').textContent=theme==='light'?'☾':'☀';try{localStorage.setItem('numenPoolTheme',theme)}catch{}drawChart()}
$('theme-toggle').addEventListener('click',()=>applyTheme(document.documentElement.dataset.theme==='light'?'dark':'light'));
try{applyTheme(localStorage.getItem('numenPoolTheme')==='light'?'light':'dark')}catch{}

$('refresh').addEventListener('click',()=>{refreshPool();refreshHistory();refreshMiner();refreshPorts();refreshBlocks();refreshAccounting()});
initializeLabels();routePage();refreshMiner();refreshPool();refreshHistory();refreshPorts();refreshBlocks();refreshAccounting();
setInterval(()=>{if(!document.hidden){refreshPool();refreshBlocks();refreshAccounting()}},5000);
setInterval(()=>{if(!document.hidden&&!state.historyPending)refreshHistory()},30000);
setInterval(()=>{if(!document.hidden)refreshMiner()},15000);
document.addEventListener('visibilitychange',()=>{if(!document.hidden){refreshPool();refreshHistory();refreshMiner();refreshBlocks();refreshAccounting()}});

function routePage(){for(const section of document.querySelectorAll('main > section'))section.hidden=false;requestAnimationFrame(drawChart)}
get('/api/branding').then(b=>{state.branding=b;renderPorts();text('payment-interval',b.payoutIntervalSeconds?num(Number(b.payoutIntervalSeconds)/60)+' min':'—');}).catch(()=>{});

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


// Finalized-only public receipts; recipient addresses are masked at the server.
let payoutPage=0,payoutBusy=false;
async function refreshPayouts(){if(payoutBusy)return;payoutBusy=true;$('payout-prev').disabled=true;$('payout-next').disabled=true;try{const data=await get('/api/recent-payouts?page='+payoutPage);const rows=$('payout-rows');if(payoutPage===0){const latest=data.rows?.[0];for(const id of ['last-payment','overview-last-payment'])ageSet($(id),latest?.paidAt);text('last-payment-amount',latest?numn(latest.amountAtomic):'—');}rows.replaceChildren();if(!data.rows?.length){const td=node('td','No finalized payouts yet.','quiet');td.colSpan=5;const tr=node('tr');tr.append(td);rows.append(tr)}for(const p of data.rows||[]){const tr=node('tr'),tx=node('td');const hash=String(p.txHash||'');if(/^0x[0-9a-fA-F]{64}$/.test(hash)){const a=node('a',hash.slice(0,10)+'…'+hash.slice(-6),'tx-link');a.title=hash;a.href='https://explorer.numen-network.org/';a.target='_blank';a.rel='noopener noreferrer';tx.append(a)}else tx.textContent=hash||'—';tr.append(node('td',p.recipient,'mono'),node('td',numn(p.amountAtomic)),ageCell(p.paidAt),tx,node('td',p.rewardMode==='solo'?'SOLO · Confirmed':p.rewardMode==='pool'?'POOL · Confirmed':'Confirmed','finalized'));rows.append(tr)}text('payout-page','Page '+(payoutPage+1));$('payout-prev').disabled=payoutPage===0;$('payout-next').disabled=!data.hasNext;text('payout-list-status','Confirmed payments')}catch{ text('payout-list-status','Unavailable');if(!$('payout-rows').querySelector('.finalized')){const tr=node('tr'),td=node('td','Payment history unavailable.','quiet');td.colSpan=5;tr.append(td);$('payout-rows').replaceChildren(tr)}$('payout-prev').disabled=payoutPage===0}finally{payoutBusy=false}}
$('payout-prev').onclick=()=>{if(!payoutBusy&&payoutPage>0){payoutPage--;refreshPayouts()}};$('payout-next').onclick=()=>{if(!payoutBusy){payoutPage++;refreshPayouts()}};refreshPayouts();setInterval(()=>{if(!document.hidden)refreshPayouts()},15000);
const legalPages={
guide:['Connection guide','Use a compatible Numen PoScan Stratum miner. Enter your public NUMN wallet address, optionally followed by a dot and worker name. If the miner requires a password, use x. Select POOL or SOLO according to the desired reward mode. Never enter your wallet recovery phrase or private key.'],
notice:['Legal notice','This service is operated independently using open-source Numen Pool software. It provides mining connectivity and blockchain statistics. Operator and hosting details depend on the deployment. Numen Network developers are not automatically the operators of independent pools.'],
privacy:['Privacy policy','Mining and website operation involve wallet addresses, worker names, share records, network addresses and technical logs. Finalized payment information is public on-chain; this dashboard masks recipient addresses. Theme preference is stored in your browser. Retention, hosting and contact information depend on the independent operator.'],
mining:['Mining & payment policy','POOL closes reward periods every 10 minutes from startup. Each verified POOL block is allocated by contributed share work, and net allocations in closed periods are combined per wallet. An empty period creates no reward or transfer; unpaid prior entitlements remain owed. The POOL minimum payout still applies. SOLO pays only the block finder, less the SOLO fee, without a POOL minimum. Each SOLO block is eligible no earlier than 10 minutes after discovery and only after finality and reward verification. Wallet limits, signer availability and chain confirmation can delay transfers. Invalid and stale work is not eligible for payment.'],
disclaimer:['Disclaimer','Mining rewards are variable and are not guaranteed. Hardware, electricity, wallet security and correct payout addresses are the miner’s responsibility. Network, maintenance and software failures can interrupt service. Statistics are informational and are not investment advice.']
};
document.querySelectorAll('[data-legal]').forEach(b=>b.onclick=()=>{const [title,copy]=legalPages[b.dataset.legal];text('legal-title',title);const body=$('legal-body');body.replaceChildren(node('p',copy));const custom=state.branding?.[b.dataset.legal+'Text'];if(custom)body.append(node('p',custom));const contact=state.branding?.operatorContact;if(contact)body.append(node('p','Contact: '+contact));$('legal-dialog').showModal()});$('legal-close').onclick=()=>$('legal-dialog').close();
