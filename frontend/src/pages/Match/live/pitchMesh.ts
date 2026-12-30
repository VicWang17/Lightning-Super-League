import {BufferGeometry, CanvasTexture, DynamicDrawUsage, Float32BufferAttribute, InstancedBufferAttribute,
  InstancedMesh, NearestFilter, OrthographicCamera, Scene, ShaderMaterial, WebGLRenderer} from 'three'
import type { Models, Backend } from './players'
import {cell, columns, surfaces} from './kit'

// A chamfered eight-sided prism. The cap and bevels share the same atlas,
// one geometry and one instanced draw for the whole squad and the ball.
function prism(){
 const g=new BufferGeometry()
 const xyz:number[]=[],uv:number[]=[],idx:number[]=[]
 const ring=[[-.36,.5],[.36,.5],[.5,.36],[.5,-.36],[.36,-.5],[-.36,-.5],[-.5,-.36],[-.5,.36]]
 for(let i=0;i<8;i++){
  const a=ring[i],b=ring[(i+1)%8],base=xyz.length/3
  const side=i===0?0:i===4?1:2
  for(const [x,z] of [a,b])for(const y of [-.5,.5]){
   xyz.push(x,y,z);uv.push((x===a[0]&&z===a[1])?0:1,.5-y,side)
  }
  idx.push(base,base+2,base+1,base+2,base+3,base+1)
 }
 for(const sign of [-1,1]){
  const base=xyz.length/3
  for(const [x,z] of ring){xyz.push(x,sign*.5,z);uv.push(.5+x,.5+z,3)}
  for(let i=1;i<7;i++)idx.push(base,base+i+(sign<0?1:0),base+i+(sign<0?0:1))
 }
 g.setAttribute('position',new Float32BufferAttribute(xyz,3))
 g.setAttribute('panel',new Float32BufferAttribute(uv,3))
 g.setIndex(idx)
 g.computeVertexNormals()
 return g
}

export function pitchMesh(canvas:HTMLCanvasElement,gl:WebGL2RenderingContext):Backend{
 const renderer=new WebGLRenderer({canvas,context:gl,alpha:true,antialias:true})
 renderer.setClearColor(0,0)
 const camera=new OrthographicCamera(-1,1,1,-1,.1,220)
 const scene=new Scene()
 const geometry=prism()
 const maxParts=768
 const paint=new InstancedBufferAttribute(new Float32Array(maxParts*4),4).setUsage(DynamicDrawUsage)
 geometry.setAttribute('paint',paint)
 const material=new ShaderMaterial({
  uniforms:{atlas:{value:null},rows:{value:1}},
  // Artwork and instance colors are authored in display RGB. The simple
  // directional ramp avoids per-fragment lighting and extra texture passes.
  vertexShader:`
   attribute vec3 panel;
   attribute vec4 paint;
   uniform float rows;
   varying vec3 pigment;
   varying vec2 coords;
   varying float light;
   void main(){
    vec3 dir=normalize(mat3(instanceMatrix)*normal);
    light=0.72+0.34*max(dot(dir,vec3(-.41,.84,.36)),0.);
    float t=paint.w;
    vec2 cell=vec2(mod(t,${columns}.0)*${surfaces}.0+panel.z,floor(t/${columns}.0));
    vec2 inside=(panel.xy*${cell-1}.0+.5)/${cell}.0;
    coords=(cell+inside)/vec2(${columns*surfaces}.0,rows);
    pigment=t>0.?vec3(-1.):paint.rgb;
    gl_Position=projectionMatrix*modelViewMatrix*instanceMatrix*vec4(position,1.);
   }`,
  fragmentShader:`
   varying vec3 pigment;
   varying vec2 coords;
   varying float light;
   uniform sampler2D atlas;
   void main(){
    vec3 base=pigment.r<0.?texture2D(atlas,coords).rgb:pigment;
    gl_FragColor=vec4(base*light,1.);
   }`,
 })
 const mesh=new InstancedMesh(geometry,material,maxParts)
 mesh.instanceMatrix.setUsage(DynamicDrawUsage)
 mesh.frustumCulled=false
 scene.add(mesh)
 let projection:Parameters<Backend['render']>[0]|undefined
 let palette:CanvasTexture|undefined
 let last:Models|undefined
 return {
  kind:'webgl',
  render(p,models){
   if(models!==last){
    palette?.dispose()
    palette=new CanvasTexture(models.atlas)
    palette.flipY=false
    palette.generateMipmaps=false
    palette.minFilter=palette.magFilter=NearestFilter
    material.uniforms.atlas.value=palette
    material.uniforms.rows.value=models.atlas.height/cell
    last=models
   }
   if(p!==projection){
    renderer.setSize(p.w,p.h,false)
    projection=p
    camera.left=-p.span/2;camera.right=p.span/2
    camera.top=p.depth*.5;camera.bottom=-p.depth*.5
    camera.position.set(p.pitch[0]*.5,80*p.sin,p.pitch[1]*.5+80*p.cos)
    camera.lookAt(p.pitch[0]*.5,0,p.pitch[1]*.5)
    camera.updateProjectionMatrix()
   }
   if(models.count>maxParts)throw new RangeError('运动部件超过球场容量')
   mesh.count=models.count
   for(let i=0;i<models.count;i++){
    const b=models.boxes[i],rgb=b.color
    mesh.setMatrixAt(i,b.matrix)
    paint.setXYZW(i,(rgb>>16)/255,((rgb>>8)&255)/255,(rgb&255)/255,b.tile)
   }
   mesh.instanceMatrix.needsUpdate=paint.needsUpdate=true
   renderer.render(scene,camera)
  },
  dispose(){palette?.dispose();mesh.dispose();material.dispose();geometry.dispose();renderer.dispose()}
 }
}
