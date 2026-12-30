import {useEffect, useRef, useState, type MutableRefObject} from 'react'
import { Projection, paintGround } from './ground'
import { Models, graphics, type Pose } from './players'
import type { Meta, Point, Sample } from './types'

function lerp(a:number,b:number,t:number){return a+(b-a)*t}
function between<T extends Point>(a:T,b:T,t:number):T {
  return {...a,x:lerp(a.x,b.x,t),y:lerp(a.y,b.y,t),z:lerp(a.z,b.z,t),vx:lerp(a.vx,b.vx,t),vy:lerp(a.vy,b.vy,t)}
}
function scene(samples:Sample[],info:Meta,now:number,speed:number){
  const latest=samples[samples.length-1]
  if(!latest) return null
  // A short fixed delay brackets the presentation time with two authoritative
  // packets. Never run the ball or a player ahead of the newest simulation.
  const target=now-135
  const index=samples.findIndex(s=>s.received>target)
  const next=index<0?latest:samples[index]
  const older=index>0?samples[index-1]:next
  const a=older.frame, b=next.frame
  const continuous=next!==older&&next.received-older.received<420&&a.stage===b.stage&&b.tick-a.tick<=Math.max(8,info.hz*speed*.4)
  const t=continuous?Math.min(1,Math.max(0,(target-older.received)/(next.received-older.received))):1
  const tick=lerp(a.tick,b.tick,t)
  const actors:Pose[]=(t>=1?b:a).actors.map(actor=>{
    const to=continuous?b.actors.find(v=>v.i===actor.i):undefined
    if(!to||Math.hypot(to.x-actor.x,to.y-actor.y)>5.8) return {...actor,bio:info.players[actor.i]}
    const d=to.angle-actor.angle
    const action=to.started>actor.started&&to.started<=tick?to:actor
    return {...between(actor,to,t),bio:info.players[actor.i],angle:actor.angle+t*Math.atan2(Math.sin(d),Math.cos(d)),
      started:action.started,duration:action.duration,pose:action.pose}
  })
  const short=Math.hypot(a.ball.x-b.ball.x,a.ball.y-b.ball.y)<=5.8
  const ball=t===1?b.ball:short?between(a.ball,b.ball,t):a.ball
  return {actors,ball:{...ball,angle:tick*.36},tick}
}

type View=NonNullable<ReturnType<typeof scene>>
function shadow(c:CanvasRenderingContext2D,p:Projection,view:View){
  c.clearRect(0,0,p.w,p.h)
  for(const actor of view.actors){
    const x=p.x(actor.x),y=p.y(actor.y)
    c.beginPath()
    c.ellipse(x+p.scale*.28,y-p.scale*.10,p.scale*.69,p.scale*.36,-.24,0,Math.PI*2)
    c.fillStyle='rgba(4,31,39,'+(.51-.24*actor.z)+')';c.fill()
    if(actor.i===view.ball.owner){
      c.beginPath()
      c.ellipse(x,y,p.scale*.91,p.scale*.62,0,0,Math.PI*2)
      c.strokeStyle='#ffe581';c.lineWidth=p.scale*.13;c.stroke()
    }
  }
  const ball=view.ball
  c.beginPath();c.ellipse(p.x(ball.x),p.y(ball.y),p.scale*.27,p.scale*.15,0,0,Math.PI*2)
  c.fillStyle='#0a2530ac';c.fill()
}

function labels(c:CanvasRenderingContext2D,p:Projection,view:View,show:boolean,hover:number){
  c.clearRect(0,0,p.w,p.h)
  c.save()
  const scale=p.scale
  c.textAlign='center';c.textBaseline='middle';c.lineJoin='round'
  const placed:{x:number,y:number}[]=[]
  const selection=hover>=0?hover:view.ball.owner
  const highlighted=view.actors.find(a=>a.i===selection)
  if(show) for(const a of view.actors){
    if(a===highlighted)continue
    const x=p.x(a.x),y=p.y(a.y)+.87*scale
    if(placed.some(v=>Math.abs(v.x-x)<1.15*scale&&Math.abs(v.y-y)<.9*scale))continue
    placed.push({x,y})
    const text=String(a.bio.number)
    c.font='bold '+Math.max(10,Math.round(.86*scale))+'px Arial, sans-serif'
    c.strokeStyle='#0a1829ed';c.lineWidth=.25*scale;c.strokeText(text,x,y)
    c.fillStyle='#ffffff';c.fillText(text,x,y)
  }
  // Broadcast markers must not conceal nearby players or the football.
  const bx=p.x(view.ball.x),by=p.y(view.ball.y,view.ball.z)
  if(highlighted){
    const a=highlighted, text=a.bio.number+'  '+a.bio.name
    const height=1.52*scale
    c.font='bold '+Math.round(scale*.9)+'px "PingFang SC", sans-serif'
    const w=c.measureText(text).width+scale*1.2
    const px=p.x(a.x),py=p.y(a.y,a.z)
    const choices=[
      [px,py+.9*scale], [px,py-3.7*scale],
      [px+(w/2+scale),py-1.5*scale], [px-(w/2+scale),py-1.5*scale],
    ]
    let best=Infinity,x=px,y=py
    for(const [cx,cy] of choices) {
      const u=Math.max(w/2+4,Math.min(cx,p.w-w/2-4))
      const v=Math.max(2,Math.min(p.h-height-2,cy))
      let cost=Math.abs(u-cx)+Math.abs(v-cy)
      if(Math.abs(bx-u)<w/2+scale*.6&&by>v-scale*.5&&by<v+height+scale*.5)cost+=500
      for(const other of view.actors) {
        const z=p.y(other.y,other.z)
        if(Math.abs(p.x(other.x)-u)<w/2+.65*scale&&z+scale*.39>v&&z-2.05*scale<v+height)cost+=100
      }
      if(cost<best){best=cost;x=u;y=v}
    }
    if(a.i===view.ball.owner){
      c.fillStyle='#ffe174';c.beginPath()
      c.moveTo(px-.31*scale,py-2.43*scale);c.lineTo(px+.31*scale,py-2.43*scale)
      c.lineTo(px,py-2.04*scale);c.closePath();c.fill()
    }
    c.fillStyle='#091827ef';c.fillRect(x-w/2,y,w,height)
    c.fillStyle=a.bio.side?'#81caff':'#ff8377';c.fillRect(x-w/2,y,.22*scale,height)
    c.fillStyle='#fff9e9';c.fillText(text,x,y+height*.52)
  }
  if(view.ball.owner>=0&&view.ball.z<.5) {
    // At a carrier's feet the torso can occlude the entire ball in this view.
    // Highlight its exact projection, keeping the depth shadow on the turf.
    c.fillStyle='#fffdf4';c.strokeStyle='#182536';c.lineWidth=scale*.065
    c.beginPath();c.arc(bx,by,.247*scale,0,Math.PI*2);c.fill();c.stroke()
    c.fillStyle='#243650';c.fillRect(bx-.091*scale,by-.07*scale,.18*scale,.18*scale)
  }
  if(view.ball.z>1.5&&view.ball.owner<0){
    const x=p.x(view.ball.x),y=p.y(view.ball.y,view.ball.z)
    c.beginPath();c.arc(x,y,.44*scale,0,Math.PI*2)
    c.lineWidth=Math.max(1,scale*.069);c.strokeStyle='#fffdd8bb';c.stroke()
  }
  c.restore()
}

export default function Stadium({info,samples,numbers,speed}:{
 info:Meta,samples:MutableRefObject<Sample[]>,numbers:boolean,speed:number
}){
  const root=useRef<HTMLDivElement>(null)
  const display=useRef(numbers)
  display.current=numbers
  const [failure,warn]=useState('')
  const [attempt,retry]=useState(0)
  useEffect(()=>{
    const host=root.current
    if(!host)return
    let raf=0,hover=-1,lastTick=-1,painted=false
    const [pitch,shadows,bodies,overlay]=Array.from(host.querySelectorAll('canvas'))
    const field=pitch.getContext('2d'),dark=shadows.getContext('2d'),hud=overlay.getContext('2d')
    if(!field||!dark||!hud){warn('当前浏览器无法绘制球场');return}
    const models=new Models(info)
    let backend:ReturnType<typeof graphics>
    try {backend=graphics(bodies)} catch{warn('三维显示暂时不可用，文字直播仍在继续');return}
    host.dataset.renderer=backend.kind
    let projection:Projection, view:View|null=null
    const resize=()=>{
      const rect=host.getBoundingClientRect()
      if(rect.width<=0||rect.height<=0)return
      const width=Math.min(2200,Math.round(rect.width*Math.min(2,window.devicePixelRatio||1)))
      const height=Math.round(width*rect.height/rect.width)
      projection=new Projection(info.pitch,width,height)
      for(const el of [pitch,shadows,overlay]){el.width=width;el.height=height}
      paintGround(field,projection)
      painted=false
    }
    const observer=new ResizeObserver(resize)
    resize()
    observer.observe(host)
    const focus=(e:PointerEvent)=>{
      if(!projection||!view)return
      const box=host.getBoundingClientRect()
      const x=(e.clientX-box.left)*projection.w/box.width,y=(e.clientY-box.top)*projection.h/box.height
      let dist=projection.scale*1.43
      hover=-1
      for(const p of view.actors){
        const d=Math.hypot(x-projection.x(p.x),y-projection.y(p.y,1+p.z))
        if(d<dist){dist=d;hover=p.i}
      }
      painted=false
    }
    const leave=()=>{hover=-1;painted=false}
    const lost=(e:Event)=>{e.preventDefault();warn('球场绘制中断，文字直播仍在继续');cancelAnimationFrame(raf)}
    host.addEventListener('pointermove',focus)
    host.addEventListener('pointerleave',leave)
    bodies.addEventListener('webglcontextlost',lost)
    let oldNumbers=display.current, lastPaint=0
    const draw=(now:number)=>{
      raf=requestAnimationFrame(draw)
      if(!projection||document.hidden||now-lastPaint<(backend.kind==='webgl'?14:29))return
      view=scene(samples.current,info,now,speed)
      if(!view||painted&&view.tick===lastTick&&oldNumbers===display.current)return
      models.update(view.actors,view.ball,view.tick,info.hz)
      shadow(dark,projection,view)
      backend.render(projection,models)
      labels(hud,projection,view,display.current,hover)
      host.dataset.tick=String(Math.floor(view.tick))
      host.dataset.actors=String(view.actors.length)
      lastTick=view.tick;oldNumbers=display.current;painted=true;lastPaint=now
    }
    raf=requestAnimationFrame(draw)
    return ()=>{
      cancelAnimationFrame(raf)
      bodies.removeEventListener('webglcontextlost',lost)
      host.removeEventListener('pointermove',focus)
      host.removeEventListener('pointerleave',leave)
      observer.disconnect()
      backend.dispose()
    }
  },[info,samples,speed,attempt])
  return <div className="cast-stage" ref={root} role="img" aria-label="实时三维球场，悬停球员可查看姓名">
    <canvas/><canvas/><canvas key={attempt}/><canvas/>
    {failure&&<div className="cast-failure"><p>{failure}</p><button className="ls-button" onClick={()=>{warn('');retry(v=>v+1)}}>重新加载球场</button></div>}
  </div>
}
