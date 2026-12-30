// Run from frontend: node tests/match-coverage-replay.mjs live.jsonl archive.jsonl
// Each pair is one full {info,frame,notes} and its scorecard.Build output.
import {createServer} from 'vite'
import assert from 'node:assert/strict'
import {createReadStream} from 'node:fs'
import {createInterface} from 'node:readline'
const [livePath,archivePath]=process.argv.slice(2)
if(!livePath || !archivePath) throw new Error('Expected live and archived JSONL files, in the same match order')
const v=await createServer({configFile:false,server:{middlewareMode:true,hmr:false},optimizeDeps:{noDiscovery:true},logLevel:'error'})
try{
 const read=name=>v.ssrLoadModule('/src/pages/Match/coverage/'+name+'.ts')
 const {artwork}=await read('artwork')
 const {transcript,neutralShots}=await read('commentary')
 const {archivedPlays,livePlay,teamNames}=await read('events')
 const records=file=>createInterface({input:createReadStream(file)})
 const archives=records(archivePath)[Symbol.asyncIterator]()
 const stats={matches:0,events:0,lines:0,goals:0,pictures:0,headers:0,firstTimeShots:0,repeats:0,missing:0,disagree:0}
 const missed=new Map()
 for await(const row of records(livePath)){
   const game=JSON.parse(row)
   const archive=await archives.next()
   assert(!archive.done,'missing match in archive')
   const result=JSON.parse(archive.value)
   const {info,notes,frame}=game
   const names=teamNames(frame)
   const feed=transcript(names,info.pitch,info.match_id)
   const report=transcript(names,undefined,result.match_id)
   assert.equal(info.match_id,result.match_id)
   notes.forEach(note=>feed.append(livePlay(note,info)))
   archivedPlays(result,names).forEach(report.append)
   assert.equal(report.lines.length,feed.lines.length)
   const last=new Map(),bySeq=new Map(report.lines.map(l=>[l.seq,l]))
   let goals=0
   for(const l of feed.lines) {
    const a=bySeq.get(l.seq)
    if(!a){stats.missing++;continue}
    assert.equal(l.stamp,a.stamp)
    const pic=artwork(l)
    if(pic!==artwork(a)){
      stats.disagree++
      if(!missed.has(l.kind))missed.set(l.kind,[l.seq,l.text,pic,a.text,artwork(a)])
    }
    if(l.kind==='goal')goals++
    if(l.cut)assert.ok(pic)
    if(!pic)continue
    stats.pictures++
    if(!neutralShots.has(l.cut.shot)){
      assert.equal(l.side,l.cut.subject.side)
      assert(pic.includes(l.side===0?'-home-':'-away-'))
    }
    const k=pic.replace(/-\d+.webp$/,'')
    if(last.get(k)===pic)stats.repeats++
    last.set(k,pic)
   }
   stats.matches++
   stats.events+=notes.length
   stats.lines+=feed.lines.length
   stats.goals+=goals
   assert.equal(goals,result.score.home+result.score.away)
   stats.headers+=feed.lines.filter(l=>l.kind==='shot'&&l.cut?.shot==='header').length
   stats.firstTimeShots+=feed.lines.filter(l=>l.cut?.title==='迎球打门').length
 }
 assert((await archives.next()).done,'unexpected extra matches in archive')
 assert(stats.matches>0)
 console.log(JSON.stringify(stats,null,2))
 if(missed.size) console.error(missed)
 assert.equal(stats.disagree+stats.repeats+stats.missing,0)
}finally{await v.close()}
