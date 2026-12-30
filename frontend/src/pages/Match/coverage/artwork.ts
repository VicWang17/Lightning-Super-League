import { keeperKit, kit } from '../live/kit'
import { neutralShots, type Line } from './commentary'

// Build the catalogue without requesting the images. Only the selected
// camera loads an image, even for a 3,000-event archived match.
const files=import.meta.glob<string>('./stills/*.webp',{query:'?url',import:'default',eager:true})
const gallery=new Map<string,string[]>()
for (const [path,url] of Object.entries(files)) {
  const group=path.split('/').pop()!.replace(/-\d+\.webp$/,'')
  const variants=gallery.get(group)??[]
  variants.push(url)
  gallery.set(group,variants)
}

// The illustrations include the opponent. Do not mix in a generic shirt
// or approximate a future kit if the pitch palette changes.
const field=[0xe83444,0x176df1]
const gloves=[0xffbd2a,0x33eab2]
export function artwork(line:Line) {
  if(!line.cut) return
  const {shot,take}=line.cut
  let group:string=shot
  if(!neutralShots.has(shot)) {
    const side=line.side
    if(side!==0 && side!==1) return
    if(shot==='save' ? keeperKit[side]!==gloves[side] :
      kit[side]!==field[side] || kit[1-side]!==field[1-side]) return
    group+=side===0?'-home':'-away'
  }
  const pool=gallery.get(group)
  if(pool?.length) return pool[take%pool.length]
}
