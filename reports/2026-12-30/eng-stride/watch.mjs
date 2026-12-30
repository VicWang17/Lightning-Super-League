import {chromium} from '../../../frontend/node_modules/playwright/index.mjs'
import {readFile} from 'node:fs/promises'
import assert from 'node:assert/strict'
const root=process.argv[2]
const cpu=process.env.LSL_CPU==='1'
const browser=await chromium.launch({args:[cpu?'--disable-webgl':'--enable-unsafe-swiftshader']})
try {
 const page=await browser.newPage({viewport:{width:1000,height:556}})
 const errors=[]
 page.on('pageerror',e=>errors.push(e.message))
 await page.route('http://127.0.0.1:28917/',route=>route.fulfill({contentType:'text/html',body:'<!doctype html><html><head></head><body></body></html>'}))
 page.on('console',msg=>{if(msg.type()==='error')console.error(msg.text())})
 await page.goto('http://127.0.0.1:28917/')
 await page.evaluate(async ()=>{const r=await import('/@react-refresh');r.default.injectIntoGlobalHook(window);window.$RefreshReg$=()=>{};window.$RefreshSig$=()=>type=>type;window.__vite_plugin_react_preamble_installed__=true})
 await page.evaluate(async ()=>{
  const React=(await import('/node_modules/.vite/deps/react.js')).default
  const {createRoot}=(await import('/node_modules/.vite/deps/react-dom_client.js')).default
  const Stage=(await import('/src/pages/Match/live/Stadium.tsx')).default
  const host=document.createElement('div')
  document.body.replaceChildren(host)
  const style=document.createElement('style')
  style.textContent='body{margin:0!important;padding:0!important;display:block!important}.cast-stage{position:relative!important;width:1000px!important;height:556px!important}.cast-stage canvas{position:absolute;inset:0;width:100%;height:100%}'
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
  assert.equal(await stage.getAttribute('data-renderer'),cpu?'software':'webgl')
  const shots=[0,Math.floor(.34*(frames.length-1)),Math.floor(.68*(frames.length-1)),frames.length-1]
  const coords=[]
  for(let i=0;i<frames.length;i++){
   await page.evaluate(i=>window.setAt(i),i)
   await page.waitForFunction(n=>Number(document.querySelector('.cast-stage').dataset.tick)===n,frames[i].tick)
   assert.equal(await stage.getAttribute('data-actors'),String(frames[i].actors.length))
   if(shots.includes(i)){
    await stage.screenshot({path:root+'/'+(cpu?'cpu-':'')+name+shots.indexOf(i)+'.png'})
    const b=frames[i].ball
    coords.push([frames[i].tick-t,b.x,b.y,b.owner])
   }
  }
  assert.deepEqual(errors,[])
  console.log(cpu?'software':'webgl',name,frames.length,JSON.stringify(coords))
 }
} finally {await browser.close()}
