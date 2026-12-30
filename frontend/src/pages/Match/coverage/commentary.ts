import { important, type Pair } from '../live/types'
import type { Play } from './events'

export type Shot = 'stadium'|'coach'|'supporters'|'crowd'|'whistle'|'yellow'|'red'|'post'|'net'|
  'strike'|'header'|'goal'|'save'|'long'|'cross'|'dribble'|'wing'|'inside'|'duel'|'tackle'
export interface Cut {
  shot:Shot
  title:string
  subject?:Play['player']
  take:number
  /** Higher values interrupt routine coverage. */
  rank:number
}
export const neutralShots=new Set<Shot>(['stadium','coach','whistle','yellow','red','net','post','supporters','crowd'])
export type Line = Play & { text:string, key:boolean, cut?:Cut }

const same = (a:Play['player'], b:Play['player']) =>
  !!a && !!b && (a.id && b.id ? a.id===b.id : a.name===b.name && a.number===b.number)
const short = (name:string) => name.split(/\s+/).pop() || name
const passing = new Set(['pass','chip','cross'])
const keyShots = new Set(['shot','save','long_shot','close_shot','one_on_one','keeper_save','block','goal_celebration'])
const delivery = (a:Play,b:Play) => a.spot && b.spot
  ? Math.hypot(a.spot[0]-b.spot[0],a.spot[1]-b.spot[1]) : 0

// One commentator per match, consuming only the published prefix of the feed.
// A reconnect can rebuild exactly the same calls from sequence 1. No simulation RNG.
export function commentator(teams:Pair<string>,pitch?:number[],matchId?:string) {
  let previous:Line|undefined
  let lastTouch:Line|undefined
  let supplier:Play|undefined
  let trailing = -1
  const variations = new Map<string,number>()
  // Rotate by action, rather than by event ID (a repeated pass/receive
  // sequence can otherwise land on the same frame dozens of times).
  const takes = new Map<string,number>()
  const seed = Array.from(matchId || teams.join('/')).reduce((n,c)=>(31*n+c.charCodeAt(0))>>>0,0)
  const goals = new Map<string,number>()
  const [length,width] = pitch || []
  return (e:Play) => {
    const {kind,side,raw,player,other,score,legacy}=e
    const p=player?.name || '', q=other?.name || ''
    const who=player?.number ? player.number+'号'+short(p) : p
    const team=teams[side] || ''
    const before=previous, touch=lastTouch
    const sameTouch=kind==='shot' && e.tick!=null && before?.tick===e.tick &&
      side===before.side && same(before.player,player)
    const header=sameTouch && before?.kind==='header'
    const firstShot=sameTouch && before?.kind==='receive' && before.firstTime
    const line:Line={...e,text:raw,key:important.has(kind)||keyShots.has(kind)}
    function camera(shot:Shot,title:string,rank=1,subject=line.player) {
      if (!e.stamp) return
      if (!neutralShots.has(shot) && (line.side<0 || line.side>1 || !subject?.name ||
        (subject.position==='GK' && shot!=='save') ||
        (subject.side!=null && subject.side!==line.side))) return
      line.cut={shot,title,rank,subject,take:0}
    }
    function say(...options:string[]) {
      const last=variations.get(kind)
      let choice=(e.seq*17+(player?.number||0)+options.length)%options.length
      if (choice===last) choice=(choice+1)%options.length
      variations.set(kind,choice)
      line.text=options[choice]
    }
    function describe() {
      switch (kind) {
        case 'start': case 'second_half_start': case 'extra_time_start': case 'extra_time_second_half_start':
          camera('stadium',e.stage==='second'||kind==='second_half_start'?'易边再战':'中圈开球',4)
          if(!legacy && raw) line.text=raw+'。'
          return
        case 'half': case 'mid_break':
          camera('coach','中场休息',4)
          if (!legacy && score) line.text='半场结束，'+teams[0]+' '+score.join(' 比 ')+' '+teams[1]+'。双方有五分钟调整时间。'
          return
        case 'end':
          camera('stadium','全场结束',4)
          return
        case 'shootout':
          camera('whistle','点球决胜',4)
          return
        case 'penalty_result':
          // In a shootout the event's side is always the taker, even on a save.
          if (q && raw.startsWith(q+'扑出点球') && side>=0) {
            line.side=1-side
            line.player=other
            camera('save','扑出点球',4)
          } else if (p && raw.startsWith(p+'命中点球')) camera('net','点球命中',4)
          else camera('whistle','点球决胜',4)
          return
        case 'goal': {
          if (!score || !p || !team) {
            if (p && !e.own) camera('goal','进球',5)
            return
          }
          const lead=score[side]-score[1-side]
          const title=lead===0?'扳平比分':lead<0?'扳回一球':lead>1?'扩大领先':
            trailing===side?'反超比分':score[1-side]===0?'首开纪录':'取得领先'
          if (lead!==0) trailing=lead>0?1-side:side
          if(e.own) {
            camera('net','乌龙球',5)
            line.text=p+'把球碰进自家球门，'+team+'得分！'
            return
          }
          const id=player?.id
          const count=id?(goals.get(id)??0)+1:0
          if(id) goals.set(id,count)
          const direct=touch?.kind==='shot' && same(player,touch.player)
          const finish=direct && touch.cut?.shot==='header'?'头球破门':direct && touch.restart==='penalty'?'点球命中':'破门'
          camera('goal',count===3?'帽子戏法':count===2?'梅开二度':title,5)
          line.text='球进了！'+who+finish+'，'+team+title+'！'
          if(lead===0) line.text=who+finish+'！'+team+'把比分追平了！'
          else if(lead<0) line.text=who+'为'+team+'扳回一球，双方还差'+Math.abs(lead)+'球。'
          else if(lead>1) line.text=who+'再下一城！'+team+'已领先'+lead+'球。'
          else if(title==='反超比分') line.text='从落后到领先！'+who+'为'+team+'反超比分！'
          if (count===3) line.text+='帽子戏法！'
          else if(count===2) line.text+='他今天的第二球！'
          else if(lead===0) line.text+='看台上的欢呼声一下子盖过了哨声。'
          return
        }
        case 'goal_celebration':
          camera('supporters','看台欢呼',3)
          if(p) say('看台沸腾了，球迷在为'+short(p)+'欢呼！','队友们围向'+short(p)+'，这一刻属于他们！','庆祝的声浪从场边传到了看台最高处！')
          return
        case 'red': case 'yellow': {
          const red=kind==='red'
          camera(kind,red?'红牌罚下':'黄牌警告',4)
          if (p) line.text=red? (before?.kind==='yellow' && same(before.player,player)?'两黄变一红！':'红牌！')+who+'被罚下场。'
            :'裁判亮出黄牌，警告'+who+'。'
          return
        }
        case 'sub': case 'substitution': case 'tactics': case 'formation':
          camera('coach',kind==='tactics'||kind==='formation'?'场边调整':'换人',3)
          if (!legacy && kind==='sub' && p && q) line.text=team+'换人，'+who+'登场，换下'+q+'。'
          if (kind==='tactics' && team) line.text=team+'调整了战术，场边的教练正在打手势。'
          return
        case 'penalty':
          camera('whistle','判罚点球',4)
          if (!legacy && team) line.text='哨响！裁判指向点球点，'+team+'获得点球！'
          return
        case 'penalty_setup':
          camera('whistle','判罚点球',4)
          line.key=true
          return
        case 'post':
          camera('post','击中门框',4)
          if (!legacy) line.text='门框！球弹回场内，还没结束！'
          return
        case 'offside': case 'foul':
          if (legacy?.result==='no_call') {
            line.text='裁判没有判点球，比赛继续。'
            return
          }
          // The old engine records contact BEFORE deciding if it will award
          // the penalty. A later no_call can follow even after a card.
          if (kind==='foul' && legacy?.zone==='[0,1]') {
            line.text=p && q ? '禁区里，'+p+'和'+q+'发生了接触。' : '禁区里有身体接触！'
            return
          }
          camera('whistle',kind==='foul'?'犯规':'越位',2)
          if (p && q && kind==='foul') say(p+'对'+q+'犯规，哨响。','裁判吹停比赛，'+p+'对'+q+'犯规。')
          return
        case 'corner': camera('crowd','角球机会',2);return
        case 'injury': camera('coach','伤病情况',3);return
      }

      if(!p) return
      if (legacy) {
        const won=legacy.result==='success'
        const opponent=legacy.opponent_name
        switch(kind) {
          case 'dribble_past': case 'cut_inside': case 'wing_break':
            if(won) {
              const inside=kind==='cut_inside', wing=kind==='wing_break'
              camera(inside?'inside':wing?'wing':'duel',inside?'内切突破':wing?'边路突破':'带球过人',2)
              if(opponent) line.text=inside?p+'往里一扣，摆脱了'+opponent+'！':wing?p+'沿边路加速，'+opponent+'没能拦住他！':p+'带球过掉了'+opponent+'！'
            }
            return
          case 'long_pass':case 'switch_play':case 'pass_over_top':case 'lob_pass':
            camera('long',kind==='switch_play'?'转移进攻':kind==='long_pass'?'长传调度':'过顶传球')
            return
          case 'close_shot':case 'long_shot':case 'one_on_one': {
            const action=kind==='long_shot'?'远射':kind==='one_on_one'?'单刀打门':'近距离攻门'
            camera('strike',action,2)
            if (legacy.result==='woodwork') {line.text=who+action+'，击中门框！';camera('post','击中门框',3)}
            else if(legacy.result==='missed') line.text=who+action+'，没能打在门框范围内。'
            else if(legacy.result==='blocked') line.text=who+action+'，球被挡了下来！'
            else if(legacy.result==='goal'||legacy.result==='saved') line.text=who+'，'+action+'！'
            return
          }
          case 'save':
            camera('save','门将扑救',3)
            line.text=p+'挡住了'+(opponent?short(opponent)+'的':'这次')+'射门！'
            return
          case 'block':
            if(won) line.text='是'+who+'完成了封堵。'
            return
          case 'header': if(won) camera('header','争顶成功');return
          case 'cross':camera('cross','边路传中');return
          case 'tackle':if(won)camera('tackle','抢断');return
          case 'free_kick': {
            if(e.restart!=='shot' && e.restart!=='penalty') return
            const action=e.restart==='shot'?'任意球直接攻门':'主罚点球'
            line.key=true
            camera('strike',action,3)
            if (legacy.result==='goal') line.text=who+action+'！'
            if (legacy.result==='saved') line.text=who+action+'，被'+(opponent||'门将')+'挡了下来！'
            if (legacy.result==='fail') line.text=who+action+'，没能命中。'
            return
          }
        }
        return
      }

      switch(kind) {
        case 'pass': case 'cross': case 'chip':
          if (!q) break
          if (e.restart==='throw') line.text=p+'把界外球掷向'+q+'。'
          else if (e.restart==='corner') {line.text=p+'开出角球，找'+q+'！'; camera('cross','角球开出',2)}
          else if (e.restart==='free') line.text=p+'主罚任意球，传向'+q+'。'
          else if (e.restart==='goal_kick') line.text=p+'开门球，找'+q+'。'
          else if (e.restart==='kickoff') line.text=p+'从中圈把球拨给'+q+'。'
          else if (kind==='cross') {
            camera('cross','传中',2)
            say(p+'把球送向门前，找'+q+'！',p+'传中，目标是'+q+'！','传中来了！'+p+'找的是'+q+'。')
          } else if (kind==='chip') say(p+'把球挑向'+q+'。',p+'挑传，找'+q+'。',p+'起高球，目标是'+q+'。')
          else if (before?.firstTime && same(before.player,player)) line.text='一脚出球，找'+q+'。'
          else if (before?.kind==='receive' && same(before.player,player) && same(before.other,other)) line.text=p+'又把球交还给'+q+'。'
          else if (before?.kind==='intercept' && same(before.player,player)) line.text='断球后，'+p+'把球送向'+q+'。'
          else say(p+'传向'+q+'。',p+'给到'+q+'。',p+'出球，找'+q+'。',p+'把球送往'+q+'那边。',p+'选择了'+q+'。')
          break
        case 'receive': {
          if(e.firstTime) {
            line.text=raw.endsWith('顺势做球')?p+'迎着来球，顺势一做。':who+'迎上来球。'
            break
          }
          if(touch?.kind==='miscontrol') {
            line.text=same(touch.player,player)?p+'又把球追了回来。':p+'拿到了第二点。'
            break
          }
          const linked=touch && passing.has(touch.kind) && touch.side===side && same(touch.player,other)
          if(linked && touch.kind==='cross' && touch.restart!=='throw') {
            line.text=p+'把这脚传中接了下来。'
            break
          }
          if(linked && !touch.restart && delivery(touch,e)>=17) {
            const lateral=Math.abs(touch.spot![1]-e.spot![1])
            const change=width && lateral>width*.42 && touch.kind!=='cross'
            line.text=change?'球转到了另一侧，'+p+'接稳了。':p+'接下了'+short(q)+'这脚长传。'
            camera('long',change?'大范围转移':'长传到位',2,touch.player)
            break
          }
          if(linked && supplier && same(supplier.player,player) && same(supplier.other,touch.player)) {
            line.text='球又回到了'+p+'脚下。'
          } else if(linked && touch.other && !same(touch.other,player)) {
            line.text='接到球的是'+p+'。'
          } else if(e.flight==='loose'||!q) line.text=p+'控住了第二点。'
          else say(p+'接球。',p+'拿住了。','球到了'+p+'脚下。',p+'把球停下。',p+'接应到位。')
          break
        }
        case 'shot': {
          const sign=(side===0)!==(e.stage==='second'||e.stage==='extra_second')
          const range=length && e.spot ? Math.hypot(e.spot[0]-(sign?length:0),e.spot[1]-width/2) : undefined
          if(header) {
            camera('header','头球攻门',3)
            const lead=supplier?.side===side && supplier.restart==='corner'?'角球开到，':
              supplier?.side===side && supplier.restart==='throw'?'界外球直接掷到门前，':''
            line.text=lead+who+'抢到落点，头球攻门！'
          }
          else if(firstShot) {
            camera('strike','迎球打门',3)
            say(who+'迎球直接打门！',who+'没有停球，直接射门！',who+'迎着来球就打！')
          }
          else if (e.restart==='penalty') {camera('strike','主罚点球',3);line.text=who+'主罚点球，打门！'}
          else if (e.restart==='free') {camera('strike','任意球攻门',3);line.text=p+'任意球直接打门！'}
          else if (range && range>=14) {camera('strike','远射',3);line.text=p+'在距球门约'+Math.round(range)+'米处起脚！'}
          else {camera('strike','起脚射门',3);say(who+'，打门！',p+'起脚，直奔球门！',p+'选择自己打！',who+'起脚射门！')}
          break
        }
        case 'header':
          camera('header',raw.endsWith('头球攻门')?'头球攻门':'空中争顶',2)
          break
        case 'save':
          if (e.flight==='shot') {
            if(touch?.kind==='shot' && touch.restart==='penalty' && touch.side!==side) {
              camera('save','扑出点球',4)
              line.text='点球没进！'+p+'挡住了'+(q?short(q)+'的':'这次')+'射门！'
              return
            }
            camera('save','门将扑救',4)
            say('扑救！'+p+'挡住了这次射门！',p+'把球挡住了！看台上一片惊呼。','过不了'+p+'这一关！',p+'及时封住了这次攻门！')
          } else {
            line.key=false
            line.text=p+'出手，拦下了来球。'
          }
          break
        case 'dribble':
          camera('dribble','带球推进',2)
          say(p+'继续往前带。',p+'自己带球推进。',p+'没有传，带球向前。')
          break
        case 'tackle':
          camera('tackle','抢断',1)
          if(q) say(p+'从'+q+'脚下断走了球。',q+'丢球了，抢断的是'+p+'。',p+'上抢，断下'+q+'的球！')
          break
        case 'intercept':
          if (touch?.kind==='miscontrol'||e.flight==='loose') line.text=p+'抢下了第二点！'
          else if (touch?.kind==='shot'||touch?.kind==='save'||touch?.kind==='post') line.text=p+'控制住了球。'
          else say(p+'拦住了来球。',p+'抢先一步，把球截下。','这球被'+p+'断下了。',p+'切断了传球路线。')
          break
        case 'miscontrol': if(raw.endsWith('球弹开了'))say(p+'第一下没停稳，球弹开了。',p+'没能把球停住，谁能先拿到？');break
        case 'block': line.text=p+'挡下了'+(q?short(q)+'的':'这次')+'射门！';break
      }
    }
    describe()
    if(line.cut) {
      const {shot}=line.cut
      const group=neutralShots.has(shot)?shot:shot+line.side
      if(header && before?.cut?.shot===shot) line.cut.take=before.cut.take
      else {
        line.cut.take=takes.get(group)??seed
        takes.set(group,line.cut.take+1)
      }
    }
    if(kind==='goal' && score && line.text!==raw) line.text+=' '+score.join('∶')
    if(legacy) {
      if(line.text!==raw) {
        const tags=legacy.milestones ?? []
        if(tags.includes('first_goal')) line.text+=' 这是'+short(p)+'的职业生涯首球！'
        if(tags.includes('first_assist') && legacy.player2_name) line.text+=' '+short(legacy.player2_name)+'送出了职业生涯第一次助攻！'
        line.text+=raw.match(/【[^】]+】/g)?.join('') ?? ''
      } else {
        line.text=raw.replace(/\b(home|away)\b/g,word=>teams[word==='home'?0:1] || (word==='home'?'主队':'客队'))
          .replace(/ intercept\b/g,'截下')
      }
    }
    if (kind!=='bounce' && kind!=='added') {
      if (kind==='receive' || kind==='header') supplier=touch && passing.has(touch.kind) ? touch : undefined
      else if (!passing.has(kind)) supplier=undefined
      lastTouch=line
    }
    previous=line
    return {line,merge:!!(header || firstShot)}
  }
}

export function transcript(teams:Pair<string>,pitch?:number[],matchId?:string) {
  const call=commentator(teams,pitch,matchId)
  const lines:Line[]=[]
  function append(e:Play) {
    const {line,merge}=call(e)
    if(merge && lines[lines.length-1]?.tick===e.tick) lines.pop()
    if(line.text.trim()) lines.push(line)
  }
  return {lines,append}
}
