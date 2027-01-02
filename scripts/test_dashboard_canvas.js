// Optional smoke test. Install @napi-rs/canvas outside the source tree.
'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const {createCanvas} = require('@napi-rs/canvas');
const src = fs.readFileSync(require('node:path').join(__dirname, '../api/dashboard/app.js'), 'utf8');
function section(start,end) {
  const a = src.indexOf(start), b = src.indexOf(end,a);
  assert(a >= 0 && b > a, start);
  return src.slice(a,b);
}
const canvas = createCanvas(1140,310);
canvas.getBoundingClientRect = () => ({width:1140,height:310});
const nodes = {'block-discovery':{},'block-toast':{}};
const now = Math.floor(Date.now()/1000);
const state = {history:{points:[{time:now-60,hashrate:150},{time:now,hashrate:230}],bucketSeconds:60}, blocks:{blocks:[]}};
let clock = 100, light = false;
const reduced = {matches:false};
const ctx = vm.createContext({
  canvas, state, reduced, $:k=>nodes[k], window:{devicePixelRatio:1},
  document:{hidden:false,documentElement:{}}, requestAnimationFrame:()=>{},
  getComputedStyle:()=>({getPropertyValue:k=>k==='--surface'?(light?'#ffffff':'#191823'):'#876ab3'}),
  performance:{now:()=>clock}, rate:String, num:String, shortTime:String
});
vm.runInContext('let gx,chartGeom,hover=-1;'+section('let blockBaseline=', 'let liveSource=')+
  section('function drawChart(){','function renderHistory(){')+
  section('function historyFrame(){','// Finalized-only public receipts'),ctx);
function frame() {
  vm.runInContext('observeBlocks(state.blocks);drawChart()',ctx);
  return vm.runInContext('chartGeom.markers',ctx);
}
assert.equal(frame().length,0);
const b = {id:'sample',height:932659,foundAt:now-4,rewardMode:'pool',status:'canonical',submission:'imported'};
state.blocks.blocks.push(b);
assert.equal(frame().length,1);
assert.equal(nodes['block-discovery'].hidden,false);
clock += 1800;
b.status='finalized';
b.rewardAtomic='20000000000000000000';
assert.equal(frame()[0].b.status,'finalized');
if (process.env.SCREENSHOT) fs.writeFileSync(process.env.SCREENSHOT,canvas.toBuffer('image/png'));
light=true;
reduced.matches=true;
b.status='not_canonical';
assert.equal(frame()[0].b.status,'not_canonical');
clock+=8100;
vm.runInContext('historyFrame()',ctx);
assert.equal(nodes['block-toast'].hidden,true);
assert.equal(vm.runInContext('effects.size',ctx),0);
console.log('PASS: history chart, block discovery, finality, reduced motion, light theme and expiry');
