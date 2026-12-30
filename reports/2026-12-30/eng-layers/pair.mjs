import {chromium} from '../../../frontend/node_modules/playwright/index.mjs'
import {readFile} from 'node:fs/promises'
import assert from 'node:assert/strict'
const root=process.argv[2]
const browser=await chromium.launch({args:['--enable-unsafe-swiftshader']})
try {
 const page=await browser.newPage({viewport:{width:1080,height:600}})
 page.on('pageerror',e=>console.error(e))
 await page.route('http://127.0.0.1:28921/',route=>route.fulfill({contentType:'text/html',body:'<!doctype html><html><head></head><body></body></html>'}))
 page.on('console',msg=>{if(msg.type()==='error')console.error(msg.text())})
 await page.goto('http://127.0.0.1:28921/')
 await page.evaluate(async ()=>{const r=await import('/@react-refresh');r.default.injectIntoGlobalHook(window);window.$RefreshReg$=()=>{};window.$RefreshSig$=()=>type=>type;window.__vite_plugin_react_preamble_installed__=true})
 await page.evaluate(async ()=>{
  const React=(await import('/node_modules/.vite/deps/react.js')).default
  const {createRoot}=(await import('/node_modules/.vite/deps/react-dom_client.js')).default
  const Stage=(await import('/src/pages/Match/live/Stadium.tsx')).default
  const host=document.createElement('div')
  document.body.replaceChildren(host)
  const style=document.createElement('style')
  style.textContent='body{margin:0!important;padding:0!important;display:block!important}.cast-stage{position:relative!important;width:1080px!important;height:600px!important}.cast-stage canvas{position:absolute;inset:0;width:100%;height:100%}'
  document.head.append(style)
  const r=createRoot(host)
  window.show=({info,frames,tick})=>{
   const samples={current:[]}
   window.frameset=frames
   window.setAt=index=>{samples.current=[{frame:frames[index],received:performance.now()-200}]}
   window.setAt(0)
   r.render(React.createElement(Stage,{info,samples,numbers:true,speed:1}))
  }
 })
 for(const name of process.argv.slice(3)){
  const clip=JSON.parse(await readFile(root+'/'+name+'.json','utf-8'))
  const frames=clip.frames
  const t=clip.tick??frames[0].tick
  await page.evaluate(clip=>window.show(clip),clip)
  await page.waitForSelector('[data-tick="'+frames[0].tick+'"]')
  const stage=page.locator('.cast-stage')
  assert.equal(await stage.getAttribute('data-renderer'),'webgl')
  await page.mouse.move(0,0);const {mkdir}=await import("node:fs/promises")
  const out=root+"/"+name+"Video"
  await mkdir(out,{recursive:true})
  const side=0
  await page.evaluate(({name,side})=>{
   const bar=document.getElementById("comparison")||document.createElement("div")
   bar.id="comparison"
   document.body.append(bar)
   bar.style.cssText='position:fixed;z-index:20;top:0;left:'+side+'px;box-sizing:border-box;width:1080px;height:40px;display:flex;align-items:center;justify-content:space-between;padding:0 26px;background:#091724;color:#eef6ff;font:600 21px "PingFang SC",sans-serif;border-top:4px solid '+(name.endsWith("20")?"#8ba5bd":"#fed15b")
   const captions={twice21:"第 17 场  ·  扑出后补射，门将再扑",quick21:"第 5 场  ·  扑出后立即被补射",recover21:"第 1 场  ·  弱侧回收，门前转移后再射"}
   const scene={busy:"第 13 场  ·  反弹球补射",shield:"第 25 场  ·  回防先到",risk:"第 18 场  ·  反例，丢掉第二点",line:"第 3 场  ·  反抢后的保护",turnb:"第 1 场  ·  接球后向前带",lega:"第 99 场  ·  中框后封堵"}[name.slice(0,-2)]
   const title=captions[name]??(scene+"  ·  同一起点  /  "+(name.endsWith("20")?"原版  pitch/20":"新版  pitch/21"))
   bar.innerHTML="<span>"+title+"</span><span style='font-family:monospace;letter-spacing:1px;color:#b4ccd9'></span>"
   window.clock=bar.lastChild
  },{name,side})
  const len=frames.length
  for(let i=0;i<len;i++){
   await page.evaluate(i=>{window.setAt(i);window.clock.textContent=(i/20).toFixed(2)+' s'},i)
   await page.waitForFunction(n=>Number(document.querySelector('.cast-stage').dataset.tick)===n,frames[i].tick)
   assert.equal(await stage.getAttribute('data-actors'),String(frames[i].actors.length))
   await page.screenshot({clip:{x:side,y:0,width:1080,height:600},path:out+'/'+String(i).padStart(4,"0")+".png",timeout:90000})
  }
  console.log(name,t,len)
 }
} finally {await browser.close()}
