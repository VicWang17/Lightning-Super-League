// Compare the same recorded series of public 20 Hz frames in both renderers.
// Usage: node tests/models.mjs <output directory> <public feed URL or capture file>
import {chromium} from 'playwright'
import assert from 'node:assert/strict'
import {mkdir,readFile,writeFile} from 'node:fs/promises'
import {createHash} from 'node:crypto'
const baseURL=process.env.LSL_SITE||'http://127.0.0.1:28715'
const dir=process.argv[2], source=process.argv[3]
assert.equal(new URL(baseURL).hostname,'127.0.0.1')
await mkdir(dir,{recursive:true})

async function load(){
 if(!source.startsWith('http:'))return JSON.parse(await readFile(source,'utf8'))
 const url=new URL(source)
 assert.equal(url.hostname,'127.0.0.1')
 assert.match(url.pathname,/^\/api\/v1\/matches\/[\w-]+\/trial\/[\w-]+$/)
 const frame=await fetch(url)
 assert.ok(frame.ok)
 const {data:{info}}=await frame.json()
 const response=await fetch(url+'/feed',{signal:AbortSignal.timeout(30000)})
 assert.ok(response.ok)
 const frames=[]
 let raw=''
 for await (const chunk of response.body.pipeThrough(new TextDecoderStream())){
  raw+=chunk.replace(/\r/g,'')
  const packets=raw.split('\n\n')
  raw=packets.pop()
  for(const p of packets){
   const line=p.split('\n').find(t=>t.startsWith('data:'))
   if(!line)continue
   const msg=JSON.parse(line.slice(5))
   if(msg.frame&&msg.frame.tick!==frames.at(-1)?.tick)frames.push(msg.frame)
  }
  if(frames.length>=101)break
 }
 return {frames,info}
}
const data=await load()
assert.ok(data.frames.length>=80)
assert.ok(data.frames.every(f=>f.actors.length===16))
const sha=createHash('sha256').update(JSON.stringify(data)).digest('hex')
await writeFile(dir+'/capture.json',JSON.stringify(data))
const output=[]
for(const software of [false,true]){
 const browser=await chromium.launch({args:software?['--disable-webgl']:['--enable-unsafe-swiftshader']})
 try{
 const page=await browser.newPage({baseURL,viewport:{width:1440,height:900}})
 const errors=[]
 page.on('pageerror',e=>errors.push(String(e)))
 page.on('console',l=>{if(l.type()==='error')errors.push(l.text().slice(0,400))})
 await page.goto('/')
 const result=await page.evaluate(async ({info,frames,software,reference})=>{
  const {Models,graphics}=reference?await import('/tests/.model-original.ts'):await import('/src/pages/Match/live/players.ts')
  const {Projection}=await import('/src/pages/Match/live/ground.ts')
  const root=document.createElement('canvas')
  document.body.replaceChildren(root)
  document.body.style.cssText='background:#329866;display:block;margin:0;overflow:hidden'
  root.style.display='block'
  const models=new Models(info)
  const renderer=graphics(root)
  const gl=software?null:root.getContext('webgl2')
  const c=software?root.getContext('2d'):null
  const read=new Uint8Array(4)
  const flush=()=>{if(gl)gl.readPixels(0,0,1,1,gl.RGBA,gl.UNSIGNED_BYTE,read);else c.getImageData(0,0,1,1)}
  const check=[]
  const stat=v=>{v.sort((a,b)=>a-b);return [v[Math.floor(.5*v.length)],v[Math.floor(.95*v.length)]].map(n=>+n.toFixed(3))}
  let maxParts=0,draws=0
  const count=(g,name)=>{const fn=g[name].bind(g);g[name]=(...args)=>{draws++;return fn(...args)}}
  if(gl)for(const key of ['drawElementsInstanced','drawArraysInstanced','drawElements','drawArrays'])count(gl,key)
  const poses=frames.map(f=>({actors:f.actors.map(a=>({...a,bio:info.players[a.i]})),ball:{...f.ball,angle:f.tick*.36},tick:f.tick}))
  for(const w of (software?[1040]:[1040,1872])){
   const p=new Projection(info.pitch,w,Math.round(w/1.8))
   const frame=[],cpu=[],gpu=[]
   let drawCalls=0
   for(const v of [...poses.slice(0,12),...poses]){
    const start=performance.now();draws=0
    models.update(v.actors,v.ball,v.tick,info.hz)
    renderer.render(p,models)
    const sent=performance.now()
    flush()
    frame.push(performance.now()-start)
    cpu.push(sent-start)
    gpu.push(performance.now()-sent)
    maxParts=Math.max(maxParts,models.count)
    drawCalls=Math.max(drawCalls,draws)
   }
   check.push({width:w,frames:poses.length,parts:maxParts,drawCalls,ms_median_p95:stat(frame.slice(12)),js_ms_median_p95:stat(cpu.slice(12)),wait_ms_median_p95:stat(gpu.slice(12))})
  }
  // Inspection rack only. Uses the same 16 players, rig and shaders, scaled up
  // for checking silhouettes, faces, shirt numbers and joint placement.
  const actors=poses[0].actors.map((a,i)=>({...a,x:1.8+(i%8)*3.2,y:i<8?2.8:6.65,angle:(i%8)*.7854+.38,z:0,pose:'idle',vx:0,vy:0}))
  const stage=new Projection([25.8,8,5.5,2.12],1424,504)
  models.update(actors,{...poses[0].ball,x:-28},0,info.hz)
  renderer.render(stage,models)
  flush()
  return {kind:renderer.kind,checks:check,error:gl?gl.getError():0}
 },{...data,software,reference:process.env.LSL_MODEL_BASELINE==='1'})
 assert.equal(result.kind,software?'software':'webgl')
 assert.equal(result.error,0)
 if(!software)assert.ok(result.checks.every(c=>c.drawCalls===1))
 assert.deepEqual(errors,[])
 await page.locator('canvas').screenshot({path:dir+'/'+result.kind+'.png'})
 console.log(JSON.stringify(result))
 output.push(result)
 } finally {await browser.close()}
}
await writeFile(dir+'/timing.json',JSON.stringify({sha,start:data.frames[0].tick,end:data.frames.at(-1).tick,output},null,2)+'\n')

