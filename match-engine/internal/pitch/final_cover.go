package pitch

import "math"

// Read the visible delivery, never the opposing team's intended receiver.
// Look only as far as the first playable contact or boundary. A goalkeeper
// needs enough of a lead to plant and handle inside the area. If a team-mate
// is already first, stay behind the ball and protect against a deflection.
func (m *Match) defendSpace(g *Player) {
	b := m.Ball
	s := g.Side
	if b.Owner >= 0 || b.Gather != nil || b.Last < 0 || m.Players[b.Last].Side == s ||
		g.Busy > m.Tick || b.isShot() || m.Tick-b.Launched < g.reactionTicks() ||
		m.attacking(s, b.P.X) > 22 || b.V.X*m.SideSign(s) > .5 {
		return
	}
	reach := .85 + .52*g.Keeping
	// Sample the same deceleration and bounces as the live ball. Nobody
	// else's motion or subsequent touch is available to this prediction.
	for step := 1; step <= 36; step++ {
		b.fly()
		if b.P != b.P.Field(0) {
			return
		}
		if step%3 != 0 || b.Z > 2.2 {
			continue
		}
		dt := float64(step) * Step
		rival := m.chaseBall(1-s, b.P)
		if rival.arrival <= dt && b.Z < 1.95 {
			return
		}
		if !m.inArea(s, b.P) || b.Z > 1.7+.44*g.Keeping {
			continue
		}
		// At a cutback avoid leaving an open goal to chase a marginal race.
		turn := clamp((g.P.Sub(b.P).Unit().Dot(g.V))/g.top(), 0, 1)
		margin := .08 + .13*(1-g.Reaction) + .15*turn
		if rival.arrival < dt+margin {
			return
		}
		if g.arrivalAt(b.P, reach-.16, m.Tick) > dt {
			continue
		}
		if m.chaseBall(s, b.P).arrival+.08 < dt {
			return
		}
		// Aim through the catch by a fraction of a stride. The live touch
		// solver alone determines whether the ball was actually reached.
		g.Target = b.P.Add(b.P.Sub(g.P).Unit().Times(.45)).Field(.18)
		return
	}
}

// The quickest player to the current ball is not always the quickest
// to its next location. Leave one player challenging and recover on the
// goal side with another, before the ball has reached the striker.
func (m *Match) trackDelivery(s int) {
	b := &m.Ball
	if b.Gather != nil || (b.Flight != "pass" && b.Flight != "cross" && b.Flight != "chip") || m.attacking(s, b.P.X) > 24 || m.Tick-b.Launched < 3 {
		return
	}
	next := *b
	var at Vec
	first, runner := -1, -1
	var eta float64
	for step := 1; step <= 24; step++ {
		next.fly()
		if next.P != next.P.Field(0) {
			return
		}
		if step%4 != 0 || next.Z > 1.9 {
			continue
		}
		at = next.P
		eta = float64(step) * Step
		a := m.chaseBall(s, at)
		c := m.chaseBall(1-s, at)
		first, runner = a.first, c.first
		if a.arrival <= eta || c.arrival <= eta {
			break
		}
	}
	depth := m.attacking(s, at.X)
	if first < 0 || runner < 0 || depth > 17 || depth < 1 || math.Abs(at.Y-Width/2) > 12 {
		return
	}
	p := &m.Players[first]
	// Close the receiver only if the arrival is contestable. Otherwise
	// recover inside instead of following a pass that has gone by.
	goal := m.spot(s, 0, Width/2)
	axis := goal.Sub(at).Unit()
	if p.arrivalAt(at, .92, m.Tick) < eta+.36 {
		p.Target = at.Add(axis.Times(.35)).Field(.25)
		if p.P.Sub(at).Size2() > 4 {
			p.RunUntil = m.Tick + 4
		}
	}
	cut := at.Add(axis.Times(min(2.1, .37*depth)))
	// On the wing the dangerous next pass is across the area. Do not
	// bring a second centre back all the way out to the winger.
	if math.Abs(at.Y-Width/2) > 5 {
		cut = m.spot(s, clamp(depth*.8, 3, 8), Width/2+math.Copysign(2.6, at.Y-Width/2))
	}
	best, who := eta+1.15, -1
	for k, i := range m.Teams[s].Slots {
		if k == 0 || i < 0 || i == first {
			continue
		}
		q := &m.Players[i]
		if q.Busy > m.Tick+3 {
			continue
		}
		if q.Mark > 0 && q.Mark != runner+1 {
			man := &m.Players[q.Mark-1]
			if man.active() && man.P.Sub(cut).Size2() > 9 && man.P.Sub(goal).Len() < depth+3 && q.P.Sub(man.P).Size2() < 16 {
				continue
			}
		}
		t := q.arrivalAt(cut, .65, m.Tick)
		if t < best {
			best, who = t, i
		}
	}
	if who >= 0 {
		q := &m.Players[who]
		q.Target = cut.Field(.4)
		if q.Target.Sub(q.P).Size2() > 5 {
			q.RunUntil = m.Tick + 4
		}
	}
}
