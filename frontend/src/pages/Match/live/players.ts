import { Euler, Matrix4 } from 'three'
import type { Actor, Bio, Meta, Point } from './types'
import type { Projection } from './ground'
import { cell, columns, makeLook, paintKit, stride, surfaces, tone, type Look } from './kit'
import { pitchMesh } from './pitchMesh'
export {kit} from './kit'

type Box = { matrix:Matrix4, color:number, tile:number }
export type Pose=Actor & {bio:Bio}
type BallView=Point & {angle:number,owner:number}

export class Models {
  readonly boxes:Box[]=[]
  readonly atlas:HTMLCanvasElement
  count=0
  private matrices=Array.from({length:9},()=>new Matrix4())
  private scale=new Matrix4()
  private rotate=new Euler()
  private appearances:Look[]
  constructor(info:Meta){
   this.appearances=info.players.map(makeLook)
   this.atlas=paintKit(this.appearances)
  }
  private joint(index:number,base:Matrix4|null,x:number,y:number,z:number,rx=0,ry=0,rz=0){
    const out=this.matrices[index].makeRotationFromEuler(this.rotate.set(rx,ry,rz,'YXZ'))
    out.setPosition(x,y,z)
    if(base) out.premultiply(base)
    return out
  }
  private box(base:Matrix4,x:number,y:number,z:number,w:number,h:number,d:number,color:number,tile=0){
    const b=this.boxes[this.count]??(this.boxes[this.count]={matrix:new Matrix4(),color,tile})
    b.color=color
    b.tile=tile
    this.scale.makeScale(w,h,d).setPosition(x,y,z)
    b.matrix.multiplyMatrices(base,this.scale)
    this.count++
  }
  update(actors:Pose[],ball:BallView,tick:number,hz:number){
    this.count=0
    for(const p of actors)this.player(p,tick,hz)
    const root=this.joint(0,null,ball.x,Math.max(.16,ball.z),ball.y,ball.angle,ball.angle*.57,.17)
    const white=0xfffdf0,ink=0x1a2230
    this.box(root,0,0,0,.435,.394,.435,white)
    for(const s of [-1,1]){
      this.box(root,0,s*.19,0,.31,.105,.31,white)
      this.box(root,s*.22,0,0,.018,.14,.14,ink)
      this.box(root,0,s*.241,0,.14,.018,.14,ink)
      this.box(root,0,0,s*.22,.14,.14,.018,ink)
    }
  }
  // +Y is height and +Z is local forward. Pelvis, shoulders and head rotate
  // independently. Supporting foot and kicking foot no longer swing together.
  private player(p:Pose,tick:number,hz:number) {
    const v=this.appearances[p.i], keeper=p.slot===0, tile=p.i*stride+1
    const shirt=keeper?v.keeper:v.shirt, edge=keeper?0x142840:v.edge, trunks=keeper?0x1d3343:v.trunks
    const speed=Math.hypot(p.vx,p.vy)
    const run=Math.min(1,speed/5.5)
    const strideAngle=tick/hz*13.4+p.i*.7
    const swing=Math.sin(strideAngle)
    const u=Math.max(0,Math.min(1,(tick-p.started)/Math.max(1,p.duration)))
    const stroke=Math.sin(u*Math.PI)
    const dive=p.pose==='dive'?stroke:0, tackle=p.pose==='tackle'?stroke:0
    const stretch=p.pose==='stretch'?stroke:0, block=p.pose==='save'?stroke:0
    const leap=p.pose==='jump'||p.pose==='header'?stroke:0
    const heading=p.pose==='header'?stroke:0
    const shot=p.pose==='shoot'||p.pose==='pass'?(p.pose==='shoot'?1.4:1.03)*Math.sin((1-u)*Math.PI*.82):0
    const trap=p.pose==='receive'?stroke:0
    // Keep the legs running. Lift from the shoulders and lower again before turning back.
    const cheer=p.pose==='celebrate'||p.pose==='join'
      ?Math.sin(Math.min(1,u*5,(1-u)*5)*Math.PI/2):0
    const lift=cheer*(p.pose==='join'?1.71:2.09+.09*swing)
    const lean=run*.20-.12*cheer+heading*.46-(shot+tackle)*.14+dive*1.26
    const yaw=Math.PI/2-(dive>.1&&speed>.5?Math.atan2(p.vy,p.vx):p.angle)
    const height=.905+p.z+Math.abs(swing)*run*.074-.44*tackle-.32*dive-.045*trap
    const step=run*(1-Math.max(leap,tackle,dive,shot*.65))
    const twist=swing*step*.12
    const root=this.joint(0,null,p.x,height,p.y,lean,yaw,stretch*.24-dive*.26)
    const torso=this.joint(6,root,0,.095,0,0,-twist+shot*.17,.045*step*Math.cos(strideAngle))
    this.box(root,0,.055,0,.66,.25,.448,trunks)
    this.box(torso,0,.436,0,.765,.752,.485,shirt,tile+(keeper?3:2))
    this.box(torso,0,.816,0,.34,.127,.339,v.skin)
    this.box(torso,0,.79,0,.438,.076,.395,edge)
    const head=this.joint(1,torso,0,1.133,.071,-lean*.47+heading*.43-.03,twist*.65,0)
    this.box(head,0,-.025,.006,.68,.61,.614,v.skin,tile)
    const cap=v.hair, cut=v.cut, flip=v.flip
    const tall=cut===3||cut===5
    this.box(head,0,.224,-.01,.723,cut===1?.147:.215,.68,cap,tile+1)
    this.box(head,0,-.017,-.236,.687,.35,.205,cap,tile+1)
    if(cut!==1){
      this.box(head,flip*(tall?.032:.081),.341,tall?.049:-.036,tall?.557:.486,tall?.166:.111,.517,cap,tile+1)
      if(cut===3)this.box(head,0,.187,-.35,.336,.293,.292,cap,tile+1)
      if(cut!==4)this.box(head,flip*.144,.16,.306,cut===2?.195:.343,.149,.12,tone(cap,9))
    }
    for(const side of [-1,1]){
      const right=side===1
      // Counter-swing the arms and let the forearms close on the catch.
      const armForward=-side*swing*.78*step*(1-.87*cheer) + dive*2.36 + block*1.54+leap*1.18 + (right?-.45:.31)*shot
      const shoulder=this.joint(2,torso,.464*side,.694,0,-armForward,0,side*(.18+lift+.62*shot+.39*stretch+.53*leap+.32*dive))
      this.box(shoulder,0,-.131,0,.278,.358,.37,shirt)
      this.box(shoulder,0,-.282,0,.282,.076,.37,edge)
      const elbow=this.joint(3,shoulder,0,-.316,0,-.26-.86*run*(1-cheer)-.84*block+.32*dive)
      this.box(elbow,0,-.149,0,.196,.314,.224,keeper?shirt:v.skin)
      this.box(elbow,0,-.331,.026,keeper?.254:.205,keeper?.237:.167,keeper?.292:.217,keeper?0xfff7df:v.skin)
      const foot=right?shot+.92*tackle+stretch+.52*trap:0
      const hip=this.joint(4,root,side*.18,0,0,-(step*swing*side*.84+foot+.87*leap+.38*tackle),twist,side*(.072+.43*stretch+.31*tackle))
      this.box(hip,0,-.144,0,.311,.323,.377,trunks,keeper?0:tile+4)
      this.box(hip,0,-.337,0,.251,.19,.275,v.skin)
      const knee=this.joint(5,hip,0,-.402,0,.11+Math.max(0,-swing*side)*1.1*step+.81*leap-.25*foot)
      this.box(knee,0,-.176,0,.212,.36,.238,keeper?shirt:v.sock)
      this.box(knee,0,-.06,0,.232,.081,.264,edge)
      const ankle=this.joint(7,knee,0,-.375,0,-.09*run+.36*leap+.24*foot)
      this.box(ankle,0,-.023,.086,.272,.185,.465,v.boot,tile+5)
      this.box(ankle,0,-.1,.076,.278,.063,.451,0x142338)
    }
  }
}

export type Backend={render:(p:Projection,models:Models)=>void;dispose:()=>void;kind:'webgl'|'software'}

export function graphics(canvas:HTMLCanvasElement):Backend{
  const gl=canvas.getContext('webgl2',{alpha:true,antialias:true,powerPreference:'low-power'})
  return gl?pitchMesh(canvas,gl):software(canvas)
}

// The same joint matrices are projected when a desktop browser disables
// WebGL. Back-face culling and depth order are evaluated on the CPU.
function software(canvas:HTMLCanvasElement):Backend {
  const c=canvas.getContext('2d')
  if(!c)throw new Error('浏览器无法显示球场')
  const x=new Float64Array(8),y=new Float64Array(8)
  // Top left, top right, bottom right, bottom left, in texture coordinates.
  const faces=[[2,6,4,0],[7,3,1,5],[4,5,1,0],[2,3,7,6],[3,2,0,1],[6,7,5,4]]
  const panels=[2,2,3,3,1,0]
  type Face={depth:number,color:string,xy:number[],tile:number,panel:number}
  const tris:Face[]=[]
  const paint=(v:number,r:number)=>Math.min(255,Math.round((v&255)*r))
  return {
    kind:'software',
    render(p,models){
      if(canvas.width!==p.w||canvas.height!==p.h){canvas.width=p.w;canvas.height=p.h}
      c.imageSmoothingEnabled=false
      c.clearRect(0,0,p.w,p.h)
      let n=0
      for(let i=0;i<models.count;i++){
        const box=models.boxes[i],m=box.matrix.elements,col=box.color
        for(let j=0;j<8;j++){
          const a=(j&1)-.5,b=((j>>1)&1)-.5,d=((j>>2)&1)-.5
          x[j]=p.x(m[12]+a*m[0]+b*m[4]+d*m[8])
          y[j]=p.y(m[14]+a*m[2]+b*m[6]+d*m[10],m[13]+a*m[1]+b*m[5]+d*m[9])
        }
        for(let k=0;k<6;k++){
          const axis=(k>>1)*4, sign=k%2?1:-1
          const depth=sign*(m[axis+1]*p.sin+m[axis+2]*p.cos)
          if(depth<=0)continue
          const f=tris[n]??(tris[n]={depth:0,color:'',xy:[],tile:0,panel:0})
          n++
          f.depth=m[13]*p.sin+m[14]*p.cos+depth*.5
          f.tile=box.tile;f.panel=panels[k]
          if(!f.tile){
            const norm=Math.hypot(m[axis],m[axis+1],m[axis+2])||1
            const rate=.72+Math.max(0,sign*(-.45*m[axis]+m[axis+1]+.42*m[axis+2])/norm)*.31
            f.color='rgb('+paint(col>>16,rate)+','+paint(col>>8,rate)+','+paint(col,rate)+')'
          }
          for(let j=0;j<4;j++){const v=faces[k][j];f.xy[j*2]=x[v];f.xy[j*2+1]=y[v]}
        }
      }
      tris.length=n
      tris.sort((a,b)=>a.depth-b.depth)
      c.lineWidth=.65
      for(const face of tris){
        const a=face.xy
        if(face.tile){
          const sx=(face.tile%columns*surfaces+face.panel)*cell,sy=Math.floor(face.tile/columns)*cell
          c.setTransform(a[2]-a[0],a[3]-a[1],a[6]-a[0],a[7]-a[1],a[0],a[1])
          c.drawImage(models.atlas,sx,sy,cell,cell,0,0,1,1)
          c.resetTransform()
          continue
        }
        c.beginPath();c.moveTo(a[0],a[1]);c.lineTo(a[2],a[3]);c.lineTo(a[4],a[5]);c.lineTo(a[6],a[7]);c.closePath()
        c.fillStyle=face.color;c.strokeStyle=face.color;c.fill();c.stroke()
      }
    },
    dispose(){tris.length=0}
  }
}
