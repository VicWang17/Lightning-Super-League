import type { Bio } from './types'

// Each uniform is painted once, with a front, back, side and crown.
// The 3×5 lettering stays aligned to the voxel grid even on distant players.
export const kit=[0xe83444,0x176df1]
export const keeperKit=[0xffbd2a,0x33eab2]
const trim=[0xffe7bf,0xebf8ff]
const shorts=[0x372338,0xeff5fa]
const skin=[0xe9aa7a,0xc7885c,0xa6664b,0xf2c299,0x81503a,0xd99467]
const hair=[0x301e23,0x532f29,0x36232a,0x663928,0x202035,0x43292c,0xb37b44,0x252133]
const boots=[0xffcf60,0xf5eddf,0x1e2437,0x77edce,0xf19768]
const digit=[0b111101101101111,0b010110010010111,0b111001111100111,0b111001111001111,0b101101111001001,
  0b111100111001111,0b111100111101111,0b111001001001001,0b111101111101111,0b111101111001111]
export const cell=16, columns=16, surfaces=4, stride=6
export type Look=ReturnType<typeof makeLook>
export function makeLook(p:Bio){
 const n=Array.from(p.id).reduce((v,c)=>(Math.imul(v,31)+c.charCodeAt(0))>>>0,7)
 const team=p.side
 return {skin:skin[n%skin.length],hair:hair[(n>>>5)%hair.length],cut:(n>>>9)%6,boot:boots[(n>>>14)%boots.length],
   flip:n&1?1:-1,number:p.number, shirt:kit[team],edge:trim[team],trunks:shorts[team],keeper:keeperKit[team],
   sock:team?0x215ada:0xce293d, team}
}

export function tone(col:number,by:number){
 const ch=(v:number)=>Math.round(Math.max(0,Math.min(255,(v&255)+by)))
 return (ch(col>>16)<<16)|(ch(col>>8)<<8)|ch(col)
}
export function paintKit(looks:Look[]){
 const atlas=document.createElement('canvas')
 atlas.width=cell*surfaces*columns
 atlas.height=cell*Math.ceil((1+looks.length*stride)/columns)
 const c=atlas.getContext('2d')!
 let x0=0,y0=0
 const rect=(color:number,x=0,y=0,w=16,h=16)=>{
  c.fillStyle='#'+color.toString(16).padStart(6,'0')
  c.fillRect(x0+x,y0+y,w,h)
 }
 const panel=(tile:number,side:number,base:number)=>{
  x0=(tile%columns*surfaces+side)*cell;y0=Math.floor(tile/columns)*cell
  rect(base)
 }
 const number=(num:number,color:number,shadow:number)=>{
  const label=String(num),left=label.length===1?5:1
  for(const offset of [1,0])for(let i=0;i<label.length;i++){
   const bits=digit[Number(label[i])]
   for(let k=0;k<15;k++)if(bits&(1<<(14-k)))rect(offset?shadow:color,left+i*8+(k%3)*2,3+Math.floor(k/3)*2+offset,2,2)
  }
 }
 looks.forEach((v,i)=>{
  const base=1+i*stride
  const face=v.skin,cap=v.hair,light=tone(cap,25),dark=tone(cap,-13)
  const brow=tone(cap,-18),ink=0x251f2b
  for(let side=0;side<4;side++){
   panel(base,side,face)
   if(side===0){
    rect(tone(face,-19),0,0,16,4)
    for(const col of [2,10]){
     rect(brow,col,5,4,1)
     rect(0xffffed,col,7,4,3)
     rect(ink,col===2?3:10,7,3,3)
     rect(tone(face,-17),col,10,4,1)
    }
    rect(tone(face,-32),7,10,2,2)
    rect(tone(face,-53),6,13,4,1)
    if(v.cut===4){
     rect(dark,0,13,3,3);rect(dark,13,13,3,3);rect(dark,3,15,10,1)
    }
   }else if(side===2){
    rect(cap,0,0,16,5);rect(cap,0,5,4,4)
    rect(tone(face,12),6,7,4,4);rect(tone(face,-29),7,8,2,2)
   }else rect(cap,0,0,16,10)
   panel(base+1,side,cap)
   // A distinct part and crown for each silhouette, no per-frame noise.
   const crown=side===3
   if(!crown)rect(dark,0,12,16,4)
   for(let k=0;k<4;k++){
    const shift=(v.number+side*3+k*5)%6
    rect(tone(cap,k%2?12:-8),k*4,shift+2,4,5)
    if(v.cut!==1)rect(light,k*4,shift+1,3,2)
   }
   if(crown){
    const part=v.flip>0?4:10
    if(v.cut===2||v.cut===5)rect(dark,part,1,2,12)
    rect(dark,1,14,14,2)
    rect(light,3,1,7,2)
   }
   for(let keep=0;keep<=1;keep++){
    const col=keep?v.keeper:v.shirt,edge=keep?0x152739:v.edge
    const shade=tone(col,-29),hi=tone(col,18)
    panel(base+2+keep,side,col)
    if(side===0||side===1){
     rect(shade,0,0,2,16);rect(shade,14,0,2,16);rect(hi,2,0,12,2)
     rect(edge,5,0,6,2);rect(shade,0,14,16,2)
     if(side===0){
      if(v.team===1){rect(hi,3,0,3,14);rect(hi,10,0,3,14)}
      else {rect(hi,6,4,4,10);rect(shade,7,4,2,10)}
      rect(edge,6,2,4,1);rect(edge,7,3,2,1)
      rect(0xffe384,10,4,3,3);rect(0x16273f,11,5,1,2)
      rect(edge,3,5,2,1);rect(edge,5,9,6,1)
     }else number(v.number,edge,tone(col,-61))
    }else if(side===2){rect(shade,2,2,4,14);rect(edge,2,2,1,13)}
    else {rect(hi);rect(edge,4,0,8,16)}
   }
   panel(base+4,side,v.trunks)
   rect(tone(v.trunks,-29),0,0,16,3)
   if(side===2)rect(v.shirt,4,1,3,15)
   else {rect(v.shirt,0,0,2,16);rect(tone(v.trunks,13),2,6,10,2)}
   panel(base+5,side,v.boot)
   if(side===3){rect(ink,4,1,8,9);rect(0xffffff,4,3,8,1);rect(0xffffff,4,6,8,1)}
   else {rect(ink,0,11,16,5);rect(ink,3,4,7,3);rect(ink,10,2,3,2)}
  }
 })
 return atlas
}
