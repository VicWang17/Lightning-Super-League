package pitch

import "math"

// A stretched leg has to return under the hips. Load is a short-lived
// fraction of the available support, distinct from match fitness or the
// metabolic cost of running. Consecutive efforts can overlap.
func (p *Player) commitLeg(amount float64) {
	p.Load += (1 - p.Load) * clamp(amount, 0, 1)
}
func (p *Player) regainBase() {
	if p.Load == 0 {
		return
	}
	v := clamp(p.V.Len()/p.top(), 0, 1)
	// Low speed and an easy stride allow faster replanting. No velocity
	// debt survives a long rest.
	p.Load = max(0, p.Load-Step*(.85+.38*p.Staying)*(1-.46*v)*(1-.32*p.Strain))
}

func (m *Match) recoverStep() {
	if m.Restart != nil {
		return
	}
	b := &m.Ball
	if m.layers() {
		if b.isShot() {
			m.stepAcross()
			return
		}
		if (b.secondBall() || b.rebound()) && b.Gather == nil &&
			(min(b.P.X, Length-b.P.X) < 14 || b.rebound()) {
			m.boxRace(0)
			m.boxRace(1)
			return
		}
	}
	if b.secondBall() {
		m.raceForLoose(0)
		m.raceForLoose(1)
		return
	}
	if b.Owner < 0 || m.Players[b.Owner].keeper() {
		return
	}
	// First response after control, then re-evaluate with the block.
	if m.Tick%4 == 0 || m.Tick == b.Launched+1 {
		m.repairBlock()
		if m.layers() {
			m.behindPress()
		}
	}
}

// ETA includes the time the foot is unavailable. The closest body can
// be sliding past the ball and therefore not the first possible collector.
func (m *Match) raceForLoose(s int) {
	b := &m.Ball
	runner, eta, meet := -1, math.Inf(1), b.P
	for k, i := range m.Teams[s].Slots {
		if i < 0 || k == 0 {
			continue
		}
		p := &m.Players[i]
		if b.Gather != nil && b.Last == i {
			runner, eta, meet = i, 0, p.P.Add(p.V.Times(.2))
			break
		}
		if p.P.Sub(b.P).Size2() > 16*16 {
			continue
		}
		dest := m.pursuitPoint(i)
		time := p.arrivalAt(dest, .57, m.Tick)
		// Preserve an ongoing run when there is less than one stride
		// of difference. No exclusive claim on physical contact.
		if p.Target.Sub(dest).Size2() < 1 {
			time -= Step
		}
		if time < eta {
			runner, eta, meet = i, time, dest
		}
	}
	if runner < 0 {
		return
	}
	first := &m.Players[runner]
	first.Target = meet.Field(.16)
	if b.Gather == nil && meet.Sub(first.P).Dot(b.V) > 0 {
		first.Target = meet.Add(b.V.Times(.22).Limit(1.4)).Field(.16)
	}
	first.RunUntil = m.Tick + 4
	m.balanceAround(s, runner, meet, true)
}

// The second player's job is depth, not the same intercept. Other nearby
// players keep their mark or open a separate lane at a playable distance.
func (m *Match) balanceAround(s, first int, point Vec, loose bool) {
	goal := m.spot(s, 0, Width/2)
	toGoal := goal.Sub(point)
	axis := toGoal.Unit()
	if toGoal.Len() < 1.2 {
		return
	}
	across := Vec{-axis.Y, axis.X}
	cover := -1
	best := math.Inf(1)
	depth := min(toGoal.Len()*.52, 2.55)
	screen := point.Add(axis.Times(depth))
	for k, i := range m.Teams[s].Slots {
		if i < 0 || k == 0 || i == first {
			continue
		}
		p := &m.Players[i]
		if p.P.Sub(point).Size2() > 10*10 {
			continue
		}
		if p.Mark > 0 {
			q := &m.Players[p.Mark-1]
			if q.active() && q.P.Sub(point).Size2() > 2.2*2.2 && q.P.Sub(goal).Len() < toGoal.Len()+1 {
				// Keep covering an exposed receiver instead of deserting him.
				continue
			}
		}
		cost := p.arrivalAt(screen, .68, m.Tick)
		if cost < best {
			cover, best = i, cost
		}
	}
	if cover >= 0 {
		p := &m.Players[cover]
		if loose {
			// Leave a diagonal for the winner and still defend the goal.
			screen = screen.Add(across.Times(math.Copysign(min(1.45, depth*.58), p.P.Sub(point).Dot(across))))
		}
		p.Target = screen.Field(.25)
		if best > .48 {
			p.RunUntil = m.Tick + 4
		}
	}
	for k, i := range m.Teams[s].Slots {
		if k == 0 || i < 0 || i == first || i == cover {
			continue
		}
		p := &m.Players[i]
		rel := p.P.Sub(point)
		if rel.Size2() > 5.5*5.5 {
			continue
		}
		if p.Mark > 0 {
			q := &m.Players[p.Mark-1]
			if q.active() && p.Mark-1 != m.Ball.Owner && q.P.Sub(point).Size2() > 2.2*2.2 {
				p.Target = m.shadow(s, q, point, .65).Field(.3)
				continue
			}
		}
		if !loose && p.Target.Sub(point).Size2() > 9 {
			continue
		}
		side := rel.Dot(across)
		if math.Abs(side) < .1 {
			side = p.Target.Sub(point).Dot(across)
		}
		at := point.Add(across.Times(math.Copysign(3.65, side))).Add(axis.Times(depth * .6))
		p.Target = at.Field(.3)
	}
}

// Do not restart the offside trap with three people still disentangling.
// Only use events visible to both sides. A single clean pass elsewhere
// or a restart ends the local recovery.
func (m *Match) repairBlock() {
	b := &m.Ball
	s := 1 - m.Players[b.Owner].Side
	x := m.attacking(s, b.P.X)
	if x > 34 {
		return
	}
	recent := false
	for n := len(m.Events) - 1; n >= 0 && m.Tick-m.Events[n].Tick <= Hz*2; n-- {
		e := m.Events[n]
		if e.Restart != "" {
			return
		}
		if e.Kind == "poke" || e.Kind == "tackle" || e.Kind == "miscontrol" {
			recent = true
			break
		}
		switch e.Kind {
		case "pass", "cross", "shot", "chip", "foul", "throw", "goal", "offside", "half", "start":
			return
		}
	}
	if !recent {
		return
	}
	count := 0
	for k, i := range m.Teams[s].Slots {
		if i >= 0 && k > 0 && m.Players[i].P.Sub(b.P).Size2() < 5*5 {
			count++
		}
	}
	if count < 2 {
		return
	}
	dest := b.P.Add(m.Players[b.Owner].V.Times(.24)).Field(.2)
	race := m.chaseBall(s, dest)
	if race.first < 0 || race.arrival > .86 {
		return
	}
	team := &m.Teams[s]
	team.StepUntil = 0
	team.Reorganize = max(team.Reorganize, m.Tick+4)
	p := &m.Players[race.first]
	if p.Busy <= m.Tick && !m.holdTwo(s, race, dest) {
		p.Target = m.pressHip(s, race.first, dest).Field(.2)
	}
	m.balanceAround(s, race.first, dest, false)
}
