// Dependency-free regression for recorded/partial profit rendering.
'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const src = fs.readFileSync(require('node:path').join(__dirname,'../api/dashboard/app.js'),'utf8');
const extract = (from,to) => {
  const start=src.indexOf(from), end=src.indexOf(to,start);
  assert(start>=0 && end>start);
  return src.slice(start,end);
};
const elements = new Map();
const $=id=>{
  if(!elements.has(id)) {
    const classes=new Set(), attrs=new Map();
    elements.set(id,{textContent:'',classes,attrs,
      classList:{add:v=>classes.add(v),remove:(...vs)=>vs.forEach(v=>classes.delete(v))},
      setAttribute:(k,v)=>attrs.set(k,v),removeAttribute:k=>attrs.delete(k)});
  }
  return elements.get(id);
};
const state={accounting:null,accountError:false};
const ctx=vm.createContext({$,state,locale:()=>'en-US',text:(id,value)=>{$(id).textContent=value}});
vm.runInContext(extract('function numn(v){','function compactAmount(el){')+
  extract("let profitPeriod='24h';","$('profit-period').addEventListener"),ctx);
const unit=10n**18n, atomic=n=>(BigInt(n)*unit).toString();
function render(row,extra={},error=false){
  state.accounting={profitLoss:{'24h':row},...extra};
  state.accountError=error;
  vm.runInContext('renderProfit()',ctx);
}
render({revenueAtomic:atomic(5),expensesAtomic:atomic(1),complete:false},{remainingFeeReviews:1});
assert.equal($('profit-net').textContent,'+4 NUMN');
assert.equal($('profit-net-label').textContent,'Recorded net · Partial');
assert.match($('profit-note').textContent,/Incomplete records.*1 historical fee review.*Not final/);
assert($('profit-net').classes.has('profit-positive'));
render({revenueAtomic:atomic(1),expensesAtomic:atomic(5),complete:false});
assert.equal($('profit-net').textContent,'−4 NUMN');
assert($('profit-net').classes.has('profit-negative'));
render({revenueAtomic:atomic(1),expensesAtomic:atomic(1),complete:false});
assert.equal($('profit-net').textContent,'0 NUMN');
assert.equal($('profit-net').classes.size,0);
render({revenueAtomic:'27200064950659590000',expensesAtomic:'757620478405000000',complete:false},{remainingFeeReviews:1});
assert.equal($('profit-net').textContent,'≈ +26.442444 NUMN');
assert.equal($('profit-net').attrs.get('aria-label'),'+26.44244447225459 NUMN');
render({revenueAtomic:atomic(5),expensesAtomic:atomic(1),netAtomic:atomic(4),complete:true});
assert.equal($('profit-net-label').textContent,'Net P/L');
assert.equal($('profit-net').textContent,'+4 NUMN');
for (const invalid of [
  {revenueAtomic:'bad',expensesAtomic:atomic(1),complete:false},
  {revenueAtomic:atomic(5),expensesAtomic:'-1',complete:false},
  {revenueAtomic:atomic(5),expensesAtomic:atomic(1)},
  {revenueAtomic:atomic(5),expensesAtomic:atomic(1),complete:true},
]){
  render(invalid);
  assert.equal($('profit-net').textContent,'Unavailable');
  assert.equal($('profit-net-label').textContent,'Net P/L');
}
render({revenueAtomic:atomic(5),expensesAtomic:atomic(1),complete:false},{},true);
assert.equal($('profit-net').textContent,'Unavailable');
assert.equal($('profit-revenue').textContent,'—');
console.log('PASS: complete, partial positive/negative/zero, exact BigInt, stale and invalid data');
