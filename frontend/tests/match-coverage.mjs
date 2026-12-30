// From frontend: node tests/match-coverage.mjs
// Offline presentation tests. No HTTP server, DB, scheduler or match writes.
import assert from 'node:assert/strict'
import {readdirSync} from 'node:fs'
import {createServer} from 'vite'

const vite=await createServer({configFile:false,server:{middlewareMode:true,hmr:false},optimizeDeps:{noDiscovery:true},logLevel:'error'})
try {
  const {transcript}=await vite.ssrLoadModule('/src/pages/Match/coverage/commentary.ts')
  const {archivedPlays,livePlay}=await vite.ssrLoadModule('/src/pages/Match/coverage/events.ts')
  const {artwork}=await vite.ssrLoadModule('/src/pages/Match/coverage/artwork.ts')
  const {candidate,delayFor,show}=await vite.ssrLoadModule('/src/pages/Match/coverage/director.ts')
  const {makeLook}=await vite.ssrLoadModule('/src/pages/Match/live/kit.ts')
  const teams=['主队','客队']
  const info={hz:20,pitch:[64,42],players:[
    {id:'a',name:'陆明',side:0,number:8,position:'MF'},
    {id:'b',name:'陈峰',side:0,number:11,position:'FW'},
    {id:'c',name:'许良',side:1,number:1,position:'GK'},
    {id:'d',name:'秦海',side:1,number:7,position:'FW'},
  ]}
  const play=(seq,kind,extra={})=>livePlay({seq,kind,stage:'first',time:seq*20,tick:seq*20,added:0,
    actor:0,side:0,other:1,text:'原文',spot:[1,10,0],score:[0,0],...extra},info)
  const keeper={actor:2,side:1,other:1}
  const goal={actor:1,other:-1,score:[1,0]}
  const log=[
    play(1,'cross',{restart:'throw'}),
    play(2,'header',{actor:1,other:0}),
    play(3,'shot',{actor:1,other:-1,tick:40,time:40}),
    play(4,'goal',{...goal,time:45,tick:45}),
    play(5,'dribble',{other:-1}),
    play(6,'save',{...keeper,flight:'cross'}),
    play(7,'save',{...keeper,flight:'shot'}),
    play(8,'goal',{side:1,actor:0,other:-1,score:[1,1]}),
    play(9,'goal',{side:1,actor:3,other:-1,score:[1,2]}),
    play(10,'yellow',{added:40,time:30000}),
    play(11,'red'),
    play(12,'penalty_result',{stage:'shootout',other:2,text:'许良扑出点球，点球 2 比 3'}),
  ]
  const live=transcript(teams,info.pitch)
  log.slice(0,3).forEach(live.append)
  const {lines}=live
  assert.equal(lines.length,2)
  assert.match(lines[0].text,/界外球/)
  assert(!lines[0].cut)
  assert.equal(lines[1].cut.shot,'header')
  assert.doesNotMatch(lines[1].text,/起脚|破门|进了/)
  log.slice(3).forEach(live.append)
  assert.match(lines[2].text,/头球破门.*主队.*1∶0/)
  assert.doesNotMatch(lines[3].text,/过掉|晃过/)
  assert(!lines[4].cut)
  assert.equal(lines[5].cut.shot,'save')
  assert.equal(lines[6].cut.shot,'net')
  assert.match(lines[6].text,/自家球门，客队得分/)
  assert.match(lines[7].text,/反超/)
  assert.equal(lines[8].stamp,'25:00 +00:02')
  assert.match(lines[9].text,/两黄变一红/)
  assert.equal(lines[10].side,1)
  assert.equal(lines[10].cut.subject.name,'许良')
  assert.equal(log[11].side,0)
  const replay=transcript(teams,info.pitch)
  log.forEach(replay.append)
  assert.deepEqual(lines,replay.lines)
  assert.equal(artwork(lines[1]),artwork(replay.lines[1]))
  assert.match(artwork(lines[1]),/header-home-/)
  assert.match(artwork(lines[2]),/goal-home-/)
  assert.match(artwork(lines[5]),/save-away-/)
  assert.match(artwork(lines[6]),/net-/)
  assert.match(artwork(lines[7]),/goal-away-/)
  assert.match(artwork(lines[10]),/save-away-/)
  assert.equal(candidate(lines.slice(0,3),20),lines[2])
  assert.equal(delayFor(lines[1],undefined,20,0),480)
  assert.equal(delayFor(lines[2],show(lines[1],undefined,0),20,250),0)
  const recent=show(lines[1],undefined,100)
  assert.equal(delayFor({...lines[1],seq:100,tick:10000},recent,20,50000),undefined)
  assert.equal(delayFor({...lines[1],seq:101,tick:20000},recent,20,50000),480)
  assert.equal(delayFor({...lines[1],seq:101,tick:20000},recent,20,50000,30),undefined)
  const spotKick=transcript(teams,info.pitch)
  spotKick.append(play(1,'penalty'))
  spotKick.append(play(2,'shot',{restart:'penalty',actor:1,tick:160}))
  spotKick.append(play(3,'save',{...keeper,flight:'shot',tick:166}))
  spotKick.append(play(4,'dribble',{tick:850}))
  const [decision,,stop]=spotKick.lines
  assert.equal(delayFor(decision,undefined,20,0,30),480)
  assert.equal(candidate(spotKick.lines,20,30),stop)
  assert.match(stop.text,/点球没进.*许良.*陈峰/)
  assert.match(artwork(stop),/save-away-/)
  const firstTime=transcript(teams,info.pitch)
  firstTime.append(play(1,'receive',{one_touch:true,text:'陆明迎球直接打门'}))
  firstTime.append(play(2,'shot',{tick:20}))
  assert.equal(firstTime.lines.length,1)
  assert.equal(firstTime.lines[0].cut.title,'迎球打门')
  assert.doesNotMatch(firstTime.lines[0].text,/顺势一做|进球/)
  firstTime.append(play(3,'receive',{one_touch:true,text:'陆明顺势做球'}))
  firstTime.append(play(4,'pass',{tick:60}))
  assert.match(firstTime.lines[2].text,/一脚出球/)

  // The pitch changes ends after half time. The shirts and keepers don't.
  const [home,away]=[info.players[0],info.players[2]].map(makeLook)
  assert.deepEqual([home.shirt,away.shirt,home.keeper,away.keeper],[0xe83444,0x176df1,0xffbd2a,0x33eab2])
  const stills=readdirSync('src/pages/Match/coverage/stills').filter(f=>f.endsWith('.webp'))
  const used=new Set()
  for(const shot of ['goal','header','strike','save','long','cross','dribble','duel','wing','inside','tackle',
    'stadium','net','whistle','coach','crowd','supporters','post','yellow','red']){
    for(const side of [0,1]){
      const pool=new Set()
      for(let take=0;take<16;take++){
        const path=artwork({cut:{shot,take},side})
        assert.ok(path,shot)
        const name=path.split('/').pop()
        assert.ok(name.startsWith(shot+'-'))
        if(/-(home|away)-/.test(name))assert.ok(name.includes(side===0?'-home-':'-away-'))
        pool.add(name)
        used.add(name)
      }
      assert.ok(pool.size>=2,shot)
    }
  }
  assert.deepEqual([...used].sort(),stills.sort())
  const rotation=transcript(teams,info.pitch,'test-game')
  const size=stills.filter(f=>f.startsWith('header-home-')).length
  for(let i=0;i<=size;i++){
    const t={tick:20*i,stage:i<2?'first':'second'}
    rotation.append(play(6*i+1,'header',t))
    rotation.append(play(6*i+2,'shot',t))
    rotation.append(play(6*i+3,'header',{...t,side:1,actor:3}))
  }
  const pictures=rotation.lines.filter(l=>l.kind==='shot').map(artwork)
  assert.equal(new Set(pictures.slice(0,size)).size,size)
  assert.equal(pictures[size],pictures[0])
  rotation.append(play(1000,'shot',{side:1,actor:0}))
  assert.equal(artwork(rotation.lines.at(-1)),undefined)

  const passes=transcript(teams,info.pitch)
  passes.append(play(1,'pass'))
  assert(!passes.lines[0].cut)
  passes.append(play(2,'receive',{actor:1,other:0,spot:[2,30,0]}))
  assert.equal(passes.lines[1].cut.shot,'long')
  assert.equal(passes.lines[1].cut.subject.name,'陆明')
  passes.append(play(3,'pass'))
  passes.append(play(4,'intercept',{side:1,actor:3,other:0,spot:[2,30,0]}))
  assert(!passes.lines[3].cut)
  passes.append(play(5,'shot',{stage:'second',spot:[4,21,0]}))
  assert.doesNotMatch(passes.lines[4].text,/米处/)
  const old={minute:4,team:'away',player_id:'a',player_name:'陆明',opponent_name:'秦海',narrative:'保留原文。'}
  const archive=transcript(teams)
  archivedPlays({player_stats:[{player_id:'a',team:'home'}],events:[
    {...old,type:'dribble_past',result:'fail'},
    {...old,type:'dribble_past',result:'success'},
    {...old,type:'cut_inside',result:'success'},
    {...old,type:'wing_break',result:'success'},
    {...old,type:'foul',zone:'[0,1]',narrative:'判罚点球！'},
    {...old,type:'foul',result:'no_call'},
    {...old,type:'long_shot',result:'goal',milestones:['first_goal']},
    {...old,type:'goal',score:{home:1,away:0},narrative:'进球！【铁人触发】'},
    {...old,type:'other',narrative:'home进攻。'},
    {type:'goal',minute:12,narrative:'进球！'},
    {type:'goal',narrative:'进球！',player_name:'旧将',team:'home'},
  ]},teams).forEach(archive.append)
  const a=archive.lines
  assert.equal(a[0].side,0)
  assert(!a[0].cut)
  assert.deepEqual(a.slice(1,4).map(e=>e.cut.shot),['duel','inside','wing'])
  assert.doesNotMatch(a[4].text,/点球/)
  assert(!a[5].cut)
  assert.doesNotMatch(a[6].text,/首球/)
  assert.match(a[7].text,/首球.*铁人触发/)
  assert.equal(a[8].text,'主队进攻。')
  assert(!a[9].cut && !a[10].cut)
  const bare=archivedPlays({narratives:['开场','结束']},teams)
  assert.deepEqual(bare.map(e=>[e.raw,e.stamp]),[['开场',''],['结束','']])
  assert.deepEqual(archivedPlays({},teams),[])
  console.log('Match commentary, timing, cutaways, replay and archive checks passed.')
} finally {await vite.close()}
