// Optional visual regression smoke test. Install @napi-rs/canvas outside
// the pool source tree; no network or mainnet calls are made by the test.
'use strict';
const assert=require('node:assert/strict'),fs=require('node:fs'),vm=require('node:vm');
const {createCanvas}=require('@napi-rs/canvas');
const src=fs.readFileSync(require('node:path').join(__dirname,'../api/dashboard/app.js'),'utf8');
const art=src.slice(src.indexOf('function observeBlocks('),src.indexOf('let shareSnapshot='));
const frame=src.slice(src.indexOf('function liveFrame(){'),src.indexOf('for(const btn of document.querySelectorAll(\'[data-live]\')'));
const canvas=createCanvas(1140,310),nodes={'live-state':{},'genesis-message':{}};
const now=Date.now()/1000,theme={'--surface':'#191823','--surface2':'#211f2c','--border':'#383445','--fg':'#f1eef8','--muted':'#b2adbf','--accent':'#b49af7','--live-solo':'#65d4df','--live-final':'#65d6ae','--red':'#ed6478'};
const state={blocks:null,blocksError:false};
const context=vm.createContext({assert,gc:canvas,gx:canvas.getContext('2d'),observed:new Map(),effects:new Map(),lastSnapshot:null,reduced:{matches:false},state,document:{hidden:false,documentElement:{}},getComputedStyle:()=>({getPropertyValue:k=>theme[k]}),devicePixelRatio:1,requestAnimationFrame:()=>{},performance:{now:()=>1000},$:k=>nodes[k],num:String,stamp:()=> '20:16:54',numn:v=>String(BigInt(v)/1000000000000000000n)+' NUMN',blockLabel:b=>b.status,shareError:false,shareFetched:1000,shareSnapshot:{now:now*1000,seconds:Array.from({length:60},(_,i)=>({at:Math.floor(now)-i,mode:'solo',accepted:3})),shares:Array.from({length:430},(_,i)=>({at:now*1000-i*132,mode:i%2?'pool':'solo',quality:10+(i*17)%89}))}});
canvas.clientWidth=1140;canvas.clientHeight=310;
vm.runInContext(art,context);
vm.runInContext(`
 const initial={blocks:[]};observeBlocks(initial,${now});assert.equal(effects.size,0);
 const b={id:'abcdef0123456',height:897427,foundAt:${now}-9,rewardMode:'pool',status:'canonical',submission:'imported'};
 state.blocks={blocks:[b]};observeBlocks(state.blocks,${now}-2);
 assert.equal(effects.get(b.id).kind,'found');
`,context);
vm.runInContext(frame,context);vm.runInContext('liveFrame()',context);
if(process.env.SCREENSHOT)fs.writeFileSync(process.env.SCREENSHOT,canvas.toBuffer('image/png'));
vm.runInContext(`
 state.blocks={blocks:[{...state.blocks.blocks[0],status:'finalized',rewardAtomic:'16000000000000000000'}]};
 observeBlocks(state.blocks,${now});assert.equal(effects.get('abcdef0123456').kind,'finalized');
 liveFrame();
 reduced.matches=true;liveFrame();
 state.blocks={blocks:[{...state.blocks.blocks[0],status:'not_canonical'}]};observeBlocks(state.blocks,${now});assert.equal(effects.size,0);
\n`,context);
Object.assign(theme,{'--surface':'#ffffff','--surface2':'#f5f3f9','--border':'#dedbe6','--fg':'#222128','--muted':'#65616f','--accent':'#6540b4','--live-solo':'#087b89','--live-final':'#16785b'});
vm.runInContext("reduced.matches=false;state.blocks={blocks:[{...state.blocks.blocks[0],status:'canonical',submission:'imported'}]};effects.set('abcdef0123456',{at:Date.now()/1000-2,kind:'found'});observed.set('abcdef0123456',state.blocks.blocks[0]);liveFrame()",context);
console.log('PASS: canvas rendering, simulated live event transitions, finality, reduced motion and light theme');
