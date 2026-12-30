package pitch

import (
	"fmt"
	"math"
)

// Count blockers by distance to a finite segment. Only a defender between
// passer and target influences the lane choice.
func (m *Match) corridor(s int, from, to Vec) (float64, int) {
	v := to.Sub(from)
	best, marker := math.Inf(1), -1
	d := max(1, v.Size2())
	for _, i := range m.Teams[other(s)].Slots {
		if i < 0 {
			continue
		}
		p := &m.Players[i]
		u := p.P.Sub(from).Dot(v) / d
		if u < .07 || u > .96 {
			continue
		}
		predicted := p.P.Add(p.V.Times(min(.38, v.Len()*u/17)))
		u = clamp(predicted.Sub(from).Dot(v)/d, 0, 1)
		dist := predicted.Sub(from.Add(v.Times(u))).Len()
		if dist < best {
			best, marker = dist, i
		}
	}
	return best, marker
}
func (m *Match) choose(i int, forced bool) (int, bool, bool) {
	if m.coordinated() {
		return m.distribution(i, forced)
	}
	p := &m.Players[i]
	s := p.Side
	t := &m.Teams[s]
	a := t.Current
	winner, best := -1, math.Inf(-1)
	limit := m.lineAt(s)
	lob, wide := false, false
	for k, j := range t.Slots {
		if j < 0 || j == i {
			continue
		}
		q := &m.Players[j]
		d := q.P.Sub(p.P)
		dist := d.Len()
		progress := d.X * m.SideSign(s)
		threat, _ := m.corridor(s, p.P, q.P)
		_, space := m.nearest(other(s), q.P, -1, true)
		forward := m.attacking(s, q.P.X)
		lane := min(4, threat)
		isWide := math.Abs(p.P.Y-Width/2) > 9 && math.Abs(q.P.Y-Width/2) < 8 && forward > Length-18
		if m.readsPlay() && !forced {
			// Translate time margins into the existing range of preference
			// inputs. A high pass can clear a closing lane, not a marked target.
			w := m.passingWindow(p, q, m.Ball.P, m.lead(p, q, m.Ball.P))
			space = clamp(2+5*w.receive, 0, 6)
			lane = clamp(1.55+5*w.lane, 0, 4)
			if dist > 13 && lane < 1.8 {
				lane += .2 * clamp(space-3, 0, 3)
			}
		}
		v := clamp(progress, -16, 16)*(.27-.031*float64(a[passing])) + min(space, 6)*.73 + lane*(.65+p.Vision)
		v -= math.Abs(dist-(16.4-1.55*float64(a[passing]))) * .37
		if isWide {
			v += float64(a[cross]) * 1.7
		}
		if k == 0 {
			v -= 3.4
		}
		if k == 4 {
			v += float64(a[focus]) * 1.35
		}
		if forward > limit+.18 && !forced {
			v -= 8*p.Vision + 4
		}
		if dist < 4 {
			v -= 7
		}
		if dist > 34 {
			v -= 6
		}
		v += m.spread(2.7 + 3.2*(1-p.Vision))
		if v > best {
			winner, best = j, v
			lob = dist > 13 && (lane < 1.8 || dist > 24)
			wide = isWide
		}
	}
	if winner >= 0 && wide && m.roll() < .26+.17*float64(a[cross]) {
		lob = true
	}
	return winner, lob, wide
}

func (m *Match) carry(previous Vec) {
	b := &m.Ball
	i := b.Owner
	p := &m.Players[i]
	s := p.Side
	t := &m.Teams[s]
	focus := p.Facing
	if focus.Size2() < .1 {
		focus = Vec{m.SideSign(s), 0}
	}
	foot := p.P.Add(focus.Times(.43)).Field(.03)
	if m.readsStride() && !p.keeper() {
		foot = p.P.Add(p.carryFoot(focus)).Field(.03)
	}
	if m.readsCarry() && !p.keeper() {
		b.P, b.V = m.carryTouch(i, focus, previous)
	} else if m.readsTouch() && !p.keeper() {
		// Cushion at the point of contact. Never jump from the outside
		// of the receiving foot to the far side of the player's body.
		shift := p.P.Sub(previous)
		b.P = b.P.Add(shift).Add(foot.Sub(b.P.Add(shift)).Limit((2.5 + 2*p.Touch) * Step)).Field(.02)
	} else {
		b.P = foot
	}
	if !m.readsCarry() || p.keeper() {
		b.V = p.V
	}
	if p.keeper() && b.Z > .5 {
		b.Z = 1.1
	} else {
		z := Radius + .035*math.Abs(math.Sin(float64(m.Tick)*.61))
		if m.readsCarry() && !p.keeper() {
			z = Radius
		}
		if m.readsTouch() && !p.keeper() {
			z = max(z, b.Z-5*Step)
		}
		b.Z = z
	}
	// The foot can be exposed for less than three ticks. A challenge
	// already commits the defender through Busy, including on a miss.
	if m.readsContest() && !p.keeper() {
		if m.intervene(i) {
			return
		}
	} else if m.readsCarry() && !p.keeper() && m.Tick-b.Launched >= 5 {
		if j, d := m.openTackle(i); j >= 0 && m.challenge(j, i, d) {
			return
		}
	} else if !m.readsCarry() && m.Tick%3 == 0 && !p.keeper() {
		j, d := m.nearest(other(s), b.P, -1, true)
		if m.readsRelay() {
			j, d = m.freeFoot(i, j, d)
		}
		if j >= 0 && d < m.challengeReach(j, b.P) && m.Players[j].Busy <= m.Tick && m.Tick-b.Launched >= 5 {
			if (!m.readsDuel() || !m.jockey(j, i, d)) && m.challenge(j, i, d) {
				return
			}
		}
	}
	// Re-establish support after abandoning a turn. A challenge can
	// already reach the ball while the next kick is being prepared.
	if b.PlantUntil > m.Tick {
		return
	}
	b.PlantUntil = 0
	if a := b.Plan; a != nil {
		if m.Tick >= a.StrikeAt {
			if a.Turning {
				m.finishTurn(i, a)
			} else {
				m.pass(i, a.Receiver, a.Loft, a.Wide)
			}
		}
		return
	}
	if m.attacksBox() && p.keeper() && b.Z <= .5 {
		m.readBackPass(i)
	} else if m.readsPressure() && !p.keeper() {
		m.scanPressure(i)
		if b.Break != nil {
			m.readOutlet(i)
		}
	} else if m.Tick+Hz < p.Decision && m.Tick-b.Launched > Hz*2 && m.Tick%5 == 0 {
		if _, d := m.nearest(other(s), p.P, -1, true); d < 2.7 && !p.keeper() {
			p.Decision = m.Tick + int(11-6*p.Vision)
		}
	}
	// A pass checked before receiving must still survive the
	// live geometry. Give it a chance before the emergency out ball.
	early := m.regroups() && b.Check != nil && m.attacking(p.Side, b.P.X) < Length/3
	if early && m.quickRelay(i) {
		return
	}
	if m.layers() && m.breakFirstLine(i) {
		return
	}
	if m.readsContest() && m.backLineExit(i) {
		return
	}
	if m.readsPlay() && m.opportunity(i) {
		return
	}
	if !early && b.Check != nil && m.quickRelay(i) {
		return
	}
	if m.coordinated() && m.releaseRun(i) {
		return
	}
	if m.readsSpace() && !p.keeper() && (m.releaseAfterPress(i) || m.tryPush(i)) {
		return
	}
	if m.Tick < p.Decision {
		return
	}
	goal := m.spot(s, Length, Width/2)
	dist := goal.Sub(p.P).Len()
	x := m.attacking(s, p.P.X)
	angle := (Length - x) / max(.1, dist)
	appetite := float64(t.Current[shooting])
	_, near := m.nearest(other(s), b.P, -1, false)
	chance := clamp((11+1.3*appetite-dist)*.048+.095*appetite-.16, .01, .96)
	if !m.liveShots() && !p.keeper() && (!m.readsPlay() || dist > 17) && dist < 14+1.7*appetite && angle > .23 && m.roll() < chance*(.46+.6*angle) {
		m.shoot(i, false)
		return
	}
	if !p.keeper() && near > 3 && x < Length-9 && m.roll() < .10+.15*p.Dribble {
		p.Decision = m.Tick + int((1.4+m.roll()*1.7)*Hz)
		m.emit("dribble", s, i, -1, p.Name+"带球推进")
		return
	}
	if m.coordinated() && b.Z > .5 && p.keeper() {
		b.Z = 1.72
	}
	target, lob, wide := m.choose(i, false)
	if target < 0 {
		if m.readsRelay() && !p.keeper() {
			// No viable release. Continue shielding and look again on
			// the normal scan cadence. Shooting was evaluated above.
			p.Decision = m.Tick + max(2, int((.35-.2*p.Vision)*Hz))
			return
		}
		m.shoot(i, false)
		return
	}
	if b.Z > .5 && p.keeper() {
		b.Z = 1.72
		lob = true
	}
	if m.readsLines() && !lob && near > 3 && !p.keeper() {
		q := &m.Players[target]
		d := m.lead(p, q, b.P)
		if m.keepMoving(p, q, d, m.passingWindow(p, q, b.P, d)) < -.65 {
			// Reassess after one stride. A new challenge, shot or timed
			// run still interrupts this decision on the next update.
			p.Decision = m.Tick + 3*Hz/4
			m.emit("dribble", s, i, -1, p.Name+"带球推进")
			return
		}
	}
	if m.readsFinal() && m.shapePass(i, target, lob, wide) {
		return
	}
	if m.coordinated() && !p.keeper() && m.prepareThrough(i, target, lob, wide) {
		return
	}
	m.pass(i, target, lob, wide)
}

func (m *Match) challenge(i, j int, dist float64) bool {
	p, q := &m.Players[i], &m.Players[j]
	s := p.Side
	t := &m.Teams[s]
	hard := float64(t.Current[aggression])
	p.Challenges++
	p.Busy = m.Tick + int(29+18*m.roll())
	p.animate(m.Tick, "tackle", 10)
	if m.challengeFoul(i, j, hard) {
		return true
	}
	edge := (p.Steal*.56+p.Strength*.22+p.Read*.22)*p.power() - (q.Dribble*.58+q.Strength*.22+q.Touch*.2)*q.power()
	edge += .044*p.Skills["铲球专家"] - .044*q.Skills["盘带大师"]
	if m.roll() < clamp(.32+.022*hard+.93*edge+.18*(.65-dist)+.64*boolf(p.keeper() && m.inArea(s, m.Ball.P)), .12, .94) {
		t.Stats.Tackles++
		m.emit("tackle", s, i, j, p.Name+"从"+q.Name+"脚下断球")
		gloves := p.keeper() && m.inArea(s, m.Ball.P)
		m.trap(i)
		if gloves {
			m.Ball.Z = 1.05
			p.animate(m.Tick, "save", 15)
		}
		q.Busy = m.Tick + 38
		return true
	}
	return false
}

func (m *Match) startPeriod(phase Stage) {
	m.Stage = phase
	m.PeriodTick = 0
	m.Added = 0
	m.Stoppage = 0
	side := m.Kickoff
	if phase == Second || phase == ExtraB {
		side = other(side)
	}
	for s := range m.Teams {
		t := &m.Teams[s]
		if phase == Second {
			t.Base = t.Current
			t.BlockedUntil = 0
		}
		for j, i := range t.Slots {
			if i < 0 {
				continue
			}
			p := &m.Players[i]
			r, k, n := role(t.Shape, j)
			p.P = m.spot(s, []float64{2, 11, 21, 29}[r], Width*(float64(k)+.5)/float64(n))
			p.V = Vec{}
			p.Facing = Vec{m.SideSign(s), 0}
			p.Target = p.P
			p.Busy = 0
			p.Decision = 0
			p.Duration = 0
		}
	}
	m.stop(side, "kickoff", Vec{Length / 2, Width / 2}, 2*Hz)
	i := m.Restart.Taker
	if i >= 0 {
		p := &m.Players[i]
		p.P = m.spot(side, Length/2-.25, Width/2)
		p.Target = p.P
	}
	label := map[Stage]string{First: "上半场", Second: "下半场", ExtraA: "加时赛上半场", ExtraB: "加时赛下半场"}[phase]
	m.emit("start", side, i, -1, label+"开始，"+m.Teams[side].Name+"开球")
}
func (m *Match) stop(s int, why string, spot Vec, wait int) {
	if m.coordinated() {
		for i := range m.Players {
			m.Players[i].Mark, m.Players[i].RunUntil = 0, 0
		}
		for i := range m.Teams {
			m.Teams[i].StepUntil, m.Teams[i].Reorganize = 0, 0
		}
	}
	// A save while the keeper remains in possession is a live ball.
	m.Ball = Ball{P: spot, Z: Radius, Owner: -1, Last: -1, Intended: -1, Flight: "dead"}
	m.Restart = &Restart{Why: why, Side: s, Spot: spot, TakeAt: m.Tick + wait, Taker: -1}
	for side := range m.Teams {
		m.apply(side)
	}
	t := &m.Teams[s]
	i, _ := m.nearest(s, spot, -1, false)
	if why == "goal_kick" || i < 0 {
		i = t.Slots[0]
	}
	m.Restart.Taker = i
	m.targets()
}

func (m *Match) restartPlay() {
	r := m.Restart
	if r.Taker < 0 || !m.Players[r.Taker].active() {
		r.Taker, _ = m.nearest(r.Side, r.Spot, -1, true)
		if r.Taker < 0 {
			m.finish("abandoned", other(r.Side))
			return
		}
	}
	p := &m.Players[r.Taker]
	m.Stoppage++
	if m.Ball.Flight == "net" {
		m.Ball.Z = max(Radius, m.Ball.Z-.09)
		if c := r.Celebration; c == nil && r.TakeAt-m.Tick <= 7*Hz || c != nil && m.Tick >= c.Until {
			m.Ball.P = r.Spot
			m.Ball.Flight = "dead"
		}
	}
	if c := r.Celebration; c != nil && m.Tick == c.Until {
		m.targets()
	}
	var facing [3]Vec
	c := r.Celebration
	if c != nil && m.Tick < c.Until {
		for k, j := range c.group() {
			if j >= 0 {
				facing[k] = m.Players[j].Facing
			}
		}
	}
	m.stride()
	if c != nil && m.Tick < c.Until {
		m.faceGroup(c, facing)
	}
	if r.TakeAt > m.Tick || r.Celebration != nil && !m.backOnside() {
		return
	}
	if p.P.Sub(r.Spot).Len() > .9 {
		return
	}
	p.Facing = r.Spot.Sub(p.P).Unit()
	m.Ball.P = r.Spot
	if r.Why == "penalty" {
		m.shoot(r.Taker, true)
	} else {
		if m.coordinated() && r.Why == "throw" {
			m.Ball.Z = 1.9
		}
		j, lob, wide := m.choose(r.Taker, true)
		if j < 0 {
			m.trap(r.Taker)
		} else {
			if r.Why == "throw" {
				m.Ball.Z = 1.9
			}
			if r.Why == "corner" {
				lob = true
				wide = true
			}
			if r.Why == "kickoff" {
				lob = false
				wide = false
			}
			m.pass(r.Taker, j, lob, wide)
		}
	}
	m.Restart = nil
}
func (m *Match) finish(how string, winner int) {
	m.Ball.endTechnique()
	m.Ball.Check = nil
	m.Ball.PlantUntil = 0
	m.Ball.Plan = nil
	m.PriorPhase = m.Stage
	m.Stage = Finished
	m.Result = how
	m.Winner = winner
	for j := range m.Teams {
		t := &m.Teams[j]
		if t.Pending != nil {
			t.record(t.Pending.Key, "expired", "终场前没有执行机会")
			t.Pending = nil
			t.Revision++
		}
	}
	m.emit("end", winner, -1, -1, fmt.Sprintf("比赛结束，%s %d 比 %d %s", m.Teams[0].Name, m.Score[0], m.Score[1], m.Teams[1].Name))
}

func (m *Match) endPeriod() {
	m.Ball.endTechnique()
	m.Ball.Break = nil
	m.Ball.Check = nil
	if m.Restart != nil && m.Restart.Celebration != nil {
		m.Restart = nil
		for i := range m.Players {
			p := &m.Players[i]
			if p.Activity == "celebrate" || p.Activity == "join" {
				p.Duration = 0
			}
		}
	}
	if m.Ball.Gather != nil {
		m.Ball.Gather = nil
		m.Ball.Flight = "loose"
		m.Ball.Intended = -1
	}
	m.Ball.PlantUntil = 0
	m.Ball.Plan = nil
	if m.Stage == First {
		for s := range m.Teams {
			m.apply(s)
			t := &m.Teams[s]
			t.BlockedUntil = 0
			t.Revision++
		}
		m.emit("half", -1, -1, -1, "上半场结束，进入五分钟中场休息")
		m.Stage = Interval
		m.PeriodTick = 0
		m.Restart = nil
		return
	}
	if m.Stage == ExtraA {
		m.startPeriod(ExtraB)
		return
	}
	winner := -1
	if m.Score[0] > m.Score[1] {
		winner = 0
	} else if m.Score[1] > m.Score[0] {
		winner = 1
	}
	if winner >= 0 || !m.Knockout {
		reason := "regular"
		if m.Stage == ExtraB {
			reason = "extra_time"
		}
		m.finish(reason, winner)
		return
	}
	if m.Stage == Second {
		m.startPeriod(ExtraA)
		return
	}
	m.Stage = Shootout
	m.PeriodTick = 0
	m.Restart = nil
	for j := range m.Teams {
		t := &m.Teams[j]
		if t.Pending != nil {
			t.record(t.Pending.Key, "expired", "进入点球决胜")
			t.Pending = nil
			t.Revision++
		}
	}
	m.emit("shootout", -1, -1, -1, "加时仍为平局，进入点球决胜")
	m.setupPenalty()
}

// TickOnce never reads real time. The host alone sets the wall-clock deadline.
func (m *Match) TickOnce() { m.tickOnce(nil) }

// An offline audit can copy a shot launched and met within one tick.
// The observer never enters the saved state or the decision process.
func (m *Match) tickOnce(observe func(int, Ball, float64)) {
	if m.Stage == Finished {
		return
	}
	m.Tick++
	m.PeriodTick++
	if m.Stage == Interval {
		if m.readsLines() && m.PeriodTick%Hz == 0 {
			for j := range m.Players {
				p := &m.Players[j]
				p.Strain *= math.Pow(1-p.recoveryRate()*Step, Hz)
				p.Load = 0
			}
		}
		if m.PeriodTick >= Break {
			for j := range m.Players {
				p := &m.Players[j]
				if p.active() {
					p.Fitness = min(100, p.Fitness+13+3*p.Skills["快速恢复"])
				}
			}
			m.startPeriod(Second)
		}
		return
	}
	if m.Stage == Shootout {
		m.penaltyTick()
		return
	}
	if m.Tick%Hz == 0 {
		m.runPlans()
	}
	if m.Restart != nil {
		m.restartPlay()
	} else {
		side := m.Ball.Last
		if side >= 0 && (!m.readsTouch() || m.Ball.Flight != "loose" && m.Ball.Flight != "push" && m.Ball.Flight != "clearance" && m.Ball.Scramble == nil && m.Ball.Gather == nil) {
			m.Teams[m.Players[side].Side].Stats.Possession++
		}
		if m.Ball.Owner >= 0 {
			before := m.Players[m.Ball.Owner].P
			m.moveWithCheck()
			call := m.collision
			m.collision = impactCall{}
			if call.reason != "" {
				m.whistle(call)
			} else {
				m.carry(before)
			}
		} else {
			var prev positions
			for i := range m.Players {
				prev[i] = m.Players[i].P
			}
			if m.liveShots() {
				m.readShot()
			}
			m.moveWithCheck()
			m.follow(&prev, observe)
		}
	}
	if m.Stage == Finished {
		return
	}
	if m.Ball.Break != nil && !m.liveBreak() {
		m.Ball.Break = nil
	}
	if c := m.Ball.Check; c != nil && !m.currentCheck(c) {
		m.Ball.Check = nil
	}
	dur := Half
	if m.Stage == ExtraA || m.Stage == ExtraB {
		dur = Extra
	}
	if m.PeriodTick == dur {
		m.Added = min(dur/20, m.Stoppage/3)
		if m.Added > 0 {
			m.emit("added", -1, -1, -1, fmt.Sprintf("本节补时 %d 秒", (m.Added+Hz-1)/Hz))
		}
	}
	if m.PeriodTick >= dur+m.Added {
		m.endPeriod()
	}
}
func (m *Match) Advance(to int) {
	for m.Tick < to && m.Stage != Finished {
		m.TickOnce()
	}
}

func (m *Match) challengeFoul(i, j int, hard float64) bool {
	if !m.Players[i].keeper() && m.roll() < .012+.009*hard {
		m.awardContact(i, j, hard, m.Players[j].P, "")
		return true
	}
	return false
}

// Keep discipline, injury and the restart identical for all foul sources.
func (m *Match) awardContact(i, j int, hard float64, at Vec, why string) {
	p, q := &m.Players[i], &m.Players[j]
	s := p.Side
	t := &m.Teams[s]
	t.Stats.Fouls++
	m.emit("foul", s, i, j, p.Name+"放倒了"+q.Name)
	if why != "" {
		e := &m.Events[len(m.Events)-1]
		e.Technique = why
		e.Spot[0], e.Spot[1] = at.X, at.Y
	}
	card := m.roll()
	if card < .0006+.0008*hard {
		m.dismiss(i)
	} else if card < .16+.049*hard && (p.Cards == 0 || m.roll() < .22) {
		t.Stats.Yellow++
		p.Cards++
		m.emit("yellow", s, i, -1, p.Name+"领到黄牌")
		if p.Cards == 2 {
			m.dismiss(i)
		}
	}
	if m.roll() < .024*(1-.23*q.Skills["铁人"]) {
		m.injury(j)
	}
	if m.inArea(s, at) {
		m.emit("penalty", q.Side, j, -1, "禁区犯规，裁判判罚点球")
		m.stop(q.Side, "penalty", m.spot(q.Side, Length-9, Width/2), 7*Hz)
	} else {
		m.stop(q.Side, "free", at, 4*Hz)
	}
}
