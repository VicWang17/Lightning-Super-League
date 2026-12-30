import type { Meta } from './types'

// The fixed orthographic camera lets us bake the pitch, terraces and netting
// once at native device resolution. Every layer uses the same projection.
export class Projection {
  readonly sin = .765
  readonly cos = Math.sqrt(1-this.sin*this.sin)
  readonly depth:number
  readonly span:number
  readonly scale:number
  readonly h:number
  readonly w:number
  constructor(public pitch:Meta['pitch'], w:number, h:number) {
    this.w=w; this.h=h
    this.span=pitch[0]+9.8
    this.depth=this.span*h/w
    this.scale=w/this.span
  }
  x(x:number){return this.w*.5+(x-this.pitch[0]*.5)*this.scale}
  y(z:number,h=0){return this.h*.5+((z-this.pitch[1]*.5)*this.sin-h*this.cos)*this.scale}
}

function random(seed:number) {
  return ()=>{seed=(Math.imul(1664525,seed)+1013904223)>>>0;return seed/4294967296}
}

type Ctx=CanvasRenderingContext2D
function terraces(c:Ctx,p:Projection,near:boolean){
  const {w,h,scale:s}=p
  const rng=random(near?164:744)
  const sign=near?1:-1
  const edge=near?p.y(p.pitch[1]+2.15):p.y(-2.15)
  c.save()
  c.fillStyle='#112035'
  c.fillRect(0,near?edge:0,w,near?h-edge:edge)
  const rail=.66*s
  const size=s*.31
  const fan=(x:number,y:number,home:boolean)=>{
    const crowd=home?['#ba3d51','#de4941','#f67a52','#842c4d']:['#4c76c0','#3470cc','#6eabec','#1e4492']
    const shade=['#354862','#182a3d','#f1dbbf','#466581','#7f9aae','#e2e7e3','#e4ae54',...crowd,...crowd]
    c.fillStyle='#131f32';c.fillRect(x-size*.15,y-size*.35,size*1.25,size*1.35)
    c.fillStyle=shade[Math.floor(rng()*shade.length)]
    c.fillRect(x,y,size,size)
    c.fillStyle=rng()>.4?'#eaa783':'#b77e61'
    c.fillRect(x+size*.18,y-size*.32,size*.63,size*.53)
    c.fillStyle=rng()>.12?'#302539':'#f1c768'
    c.fillRect(x+size*.14,y-size*.49,size*.73,size*.27)
  }
  for(let r=0;r<11;r++){
    const row=near?r:10-r
    const y=edge+sign*(rail+(row+.88)*s*.48)
    if(y < -2*s || y>h+2*s) continue
    c.fillStyle='#314961'
    c.fillRect(0,y-s*.22,w,s*.30)
    c.fillStyle='#13243a'
    for(let x=-2*s+(row%2)*size; x<w+s; x+=s*.58){
      if(Math.abs(x/s%10-5)<.52){c.fillStyle='#61718b'; c.fillRect(x,y,size*1.8,size);continue}
      if(rng()>.11)fan(x,y+rng()*size*.27,x<w*.5)
    }
  }
  const panelY=near?edge:edge-rail
  c.fillStyle='#0a172b'
  c.fillRect(0,panelY-2,w,rail+4)
  // LED rail with small pixel chevrons in the two clubs' colours.
  for(let k=0;k<14;k++){
    const base=w/14*k, tone=k%2?'#24436a':'#1d3855'
    c.fillStyle=tone;c.fillRect(base+1,panelY,w/14-2,rail)
    const unit=rail/7
    c.fillStyle=k%3===1?'#86f1ce':k%3===2?'#7ba5dd':'#ffdb7e'
    for(let j=0;j<4;j++){
      for(let r=0;r<5;r++)c.fillRect(base+s*1.23+unit*(j*7+2-Math.abs(2-r)),panelY+unit*(r+1),unit*2,unit)
    }
  }
  c.fillStyle='#c0d4e6';c.fillRect(0,panelY-2,w,1)
  c.restore()
}

export function paintGround(c:Ctx,p:Projection){
  const [length,width,goal,bar]=p.pitch
  const {w,h,scale:s}=p
  const rng=random(64)
  c.fillStyle='#142b38';c.fillRect(0,0,w,h)
  c.save()
  c.translate(p.x(0),p.y(0));c.scale(s,s*p.sin)
  c.fillStyle='#1a4d44';c.fillRect(-4,-2.5,length+8,width+5)
  // Perimeter lanes and marked coaching areas.
  c.fillStyle='#245d48';c.fillRect(-2.8,-1.75,length+5.6,width+3.5)
  c.fillStyle='#2a7950';c.fillRect(-1.2,-.85,length+2.4,width+1.7)
  for(let i=0;i<12;i++){
    c.fillStyle=i%2?'#35975b':'#308e54'
    c.fillRect(i*length/12,0,length/12+.018,width)
  }
  const grain=.16
  for(let i=0;i<30000;i++){
    const x=Math.floor(rng()*length/grain)*grain,y=Math.floor(rng()*width/grain)*grain
    c.fillStyle=rng()>.5?'#073b3420':'#c5ee7d14'
    c.fillRect(x,y,grain*(rng()>.6?2:1),grain)
  }
  const tint=c.createLinearGradient(0,0,0,width)
  tint.addColorStop(0,'#0b3b3927')
  tint.addColorStop(.54,'#a3da6812')
  tint.addColorStop(1,'#103d4228')
  c.fillStyle=tint;c.fillRect(0,0,length,width)
  c.strokeStyle='#e5f5da';c.lineWidth=.135
  c.fillStyle='#f1faeb'
  const line=(x:number,y:number,x2:number,y2:number)=>{
    c.beginPath();c.moveTo(x,y);c.lineTo(x2,y2);c.stroke()
  }
  const arc=(x:number,y:number,r:number,start=0,end=Math.PI*2,fill=false)=>{
    c.beginPath();c.arc(x,y,r,start,end);if(fill)c.fill();else c.stroke()
  }
  c.strokeRect(0,0,length,width)
  line(length/2,0,length/2,width)
  arc(length/2,width/2,5.8)
  arc(length/2,width/2,.21,0,Math.PI*2,true)
  for(const end of [0,1]){
    c.save();c.translate(end*length,0);c.scale(end?-1:1,1)
    c.strokeRect(0,width/2-10,10,20)
    c.strokeRect(0,width/2-5.3,3.7,10.6)
    arc(9,width/2,.18,0,Math.PI*2,true)
    const half=Math.acos(1/4)
    arc(9,width/2,4,-half,half)
    arc(0,0,.95,0,Math.PI/2);arc(0,width,.95,-Math.PI/2,0)
    c.lineWidth=.08;c.strokeStyle='#bdd7c6ab'
    c.setLineDash([.36,.36])
    c.strokeRect(length/2-15,width+.55,10,1.35)
    c.restore()
    // The goal-mouth and board shadows fall away from the floodlights.
    c.fillStyle='#0b2d3c40'
    c.fillRect(end*length-(end?0:1.6),width/2-goal*.5,1.6,goal+.55)
  }
  c.restore()
  // Stands at each end behind the goals.
  for(const end of [0,1]){
    const x=end?w-1.88*s:0
    c.fillStyle='#0c1b30';c.fillRect(x,0,s*1.88,h)
    c.fillStyle='#7896a4';c.fillRect(end?x:x+1.81*s,0,.07*s,h)
    for(let y=0;y<h;y+=.63*s){
      for(let j=0;j<3;j++){
        const px=x+(.06+.55*j)*s,py=y+rng()*.13*s
        c.fillStyle=['#485f7c','#213753','#335278','#a5c0ca',end?'#416fba':'#ca4b53'][Math.floor(rng()*5)]
        c.fillRect(px,py,.43*s,.4*s)
        c.fillStyle='#cd9269';c.fillRect(px+.085*s,py-.07*s,.22*s,.22*s)
        c.fillStyle='#382b38';c.fillRect(px+.055*s,py-.12*s,.27*s,.11*s)
      }
    }
  }
  terraces(c,p,false);terraces(c,p,true)
  for(const end of [0,1]){
    const x=end*length,sign=end?1:-1
    for(const z of [0,width]){
      c.fillStyle='#f8e7b1';c.fillRect(p.x(x),p.y(z,1.45),.08*s,.98*s)
      c.fillStyle=end?'#9ccbff':'#ff5757';c.fillRect(p.x(x),p.y(z,1.45),sign*.58*s,.29*s)
    }
    const front=p.x(x),back=p.x(x+sign*1.32)
    const min=(width-goal)*.5, max=min+goal
    const draw=(x:number,y:number,u:number,v:number)=>{c.beginPath();c.moveTo(x,y);c.lineTo(u,v);c.stroke()}
    c.lineWidth=s*.044;c.strokeStyle='#d0e9f097'
    for(let i=0;i<=15;i++){
      const z=min+i*goal/15
      draw(back,p.y(z),back,p.y(z,bar*.88))
      draw(back,p.y(z,bar*.88),front,p.y(z,bar))
    }
    for(let i=0;i<=6;i++){
      draw(back,p.y(min,bar*.88*i/6),back,p.y(max,bar*.88*i/6))
      for(const z of [min,max])draw(front,p.y(z,bar*i/6),back,p.y(z,bar*.88*i/6))
    }
    c.lineWidth=.102*s;c.strokeStyle='#dcebea'
    for(const z of [min,max]){
      draw(front,p.y(z),front,p.y(z,bar))
      draw(front,p.y(z,bar),back,p.y(z,bar*.88))
    }
    c.lineWidth=.155*s;c.strokeStyle='#ffffff'
    draw(front,p.y(min,bar),front,p.y(max,bar))
  }
  const shade=c.createRadialGradient(w*.5,h*.44,h*.21,w*.5,h*.44,w*.58)
  shade.addColorStop(0,'#0b193500');shade.addColorStop(.65,'#0b19350a');shade.addColorStop(1,'#0b19356e')
  c.fillStyle=shade;c.fillRect(0,0,w,h)
}
