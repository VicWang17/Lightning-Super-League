package pitch

import "math"

// A restart clears old assignments. Rebuild them from the position of the
// ball and the actual runners, before the thrower has selected an option.
// No reference to the thrower's intended target, ability or next decision.
func (m *Match) defendThrow() {
	r := m.Restart
	s := 1 - r.Side
	t := &m.Teams[s]
	goal := m.spot(s, 0, Width/2)
	tight := float64(t.Current[marking]) * .5
	var assigned [8]int
	var used uint64
	// Pick a visible threat, then the teammate who can pick him up with the
	// least exposure. Keep a spare inside, including against a short throw.
	for range 5 {
		best := -math.MaxFloat64
		man := -1
		for k, j := range m.Teams[1-s].Slots {
			if k == 0 || j < 0 || j == r.Taker || used&(1<<j) != 0 {
				continue
			}
			q := &m.Players[j]
			d := q.P.Sub(r.Spot).Len()
			toGoal := q.P.Sub(goal).Len()
			if d > 24 && toGoal > 13 {
				continue
			}
			threat := max(0, 20-d)*.53 + max(0, 22-toGoal)*.61 + .18*q.V.Dot(goal.Sub(q.P).Unit())
			if threat > best {
				best, man = threat, j
			}
		}
		if man < 0 {
			break
		}
		used |= 1 << man
		q := &m.Players[man]
		// Stand between the runner and his next action. For a long throw
		// close to goal protect the goal first, for a short one the lane.
		inward := goal.Sub(q.P).Unit()
		diagonal := r.Spot.Sub(q.P).Unit()
		danger := clamp((18-goal.Sub(q.P).Len())/12, 0, 1)
		at := q.P.Add(q.V.Times(.22)).Add(inward.Times(.92 + .48*danger)).Add(diagonal.Times(1.04 - .6*danger - .33*tight)).Field(.6)
		if u := at.Sub(r.Spot); u.Size2() < 4.5*4.5 {
			if u.Size2() < .01 {
				u = inward
			}
			at = r.Spot.Add(u.Unit().Times(4.5)).Field(.4)
			if at.Sub(r.Spot).Size2() < 4.49*4.49 {
				at = r.Spot.Add(goal.Sub(r.Spot).Unit().Times(4.55)).Field(.4)
			}
		}
		cost, chosen := math.Inf(1), -1
		for k, i := range t.Slots {
			if k == 0 || i < 0 || assigned[k] != 0 {
				continue
			}
			p := &m.Players[i]
			unit, _, _ := role(t.Shape, k)
			shift := at.Sub(p.Target).Len()
			if shift > 10+3*tight || unit == 1 && m.attacking(s, at.X) > m.attacking(s, p.Target.X)+5 {
				continue
			}
			value := p.arrivalAt(at, .7, m.Tick) + .09*shift
			if p.Mark == man+1 {
				value -= .45
			}
			if value < cost {
				cost, chosen = value, k
			}
		}
		if chosen >= 0 {
			assigned[chosen] = man + 1
			m.Players[t.Slots[chosen]].Target = at
		}
	}
	for k, i := range t.Slots {
		if k != 0 && i >= 0 {
			m.Players[i].Mark = assigned[k]
		}
	}
}

// Compare the time until a pass could arrive with the time to take over.
// When the receiver can be played before a handover, keep a defender
// who is already goal-side unless he has a more urgent responsibility.
func (m *Match) handover(s, man int, at, ball Vec, weight [8]float64, used uint64, up bool) int {
	q := &m.Players[man]
	d := q.P.Sub(ball).Len()
	eta := d / min(18., 6+.79*d)
	goal := m.spot(s, 0, Width/2)
	var previous = -1
	best := math.Inf(1)
	for k, i := range m.Teams[s].Slots {
		if k == 0 || i < 0 || used&(1<<i) != 0 || weight[k] > .65 {
			continue
		}
		p := &m.Players[i]
		unit, _, _ := role(m.Teams[s].Shape, k)
		if p.Busy > m.Tick || up && unit == 1 || unit == 3 && m.attacking(s, at.X) < m.attacking(s, ball.X)-3 {
			continue
		}
		if p.Mark == man+1 {
			if p.P.Sub(q.P).Size2() < 3.3*3.3 && p.P.Sub(q.P).Dot(goal.Sub(q.P).Unit()) > -.35 && p.Target.Sub(at).Size2() < 13*13 {
				previous = k
			}
		} else if p.P.Sub(at).Size2() < 10*10 {
			best = min(best, p.arrivalAt(at, 1, m.Tick))
		}
	}
	if previous >= 0 && best > eta {
		return previous
	}
	return -1
}

// A quick press needs a runner, and a teammate protecting the space
// vacated by the runner. An isolated last man delays rather than diving in.
func (m *Match) pressRun(s, first, second int, at Vec, depth float64, weight *[8]float64) {
	if depth < 16 || first < 0 {
		return
	}
	p := &m.Players[first]
	d := at.Sub(p.P)
	if weight[p.Slot] < .4 || p.Busy > m.Tick {
		return
	}
	goal := m.spot(s, 0, Width/2)
	axis := goal.Sub(at).Unit()
	cover := 0
	for k, i := range m.Teams[s].Slots {
		if k == 0 || i < 0 || i == first {
			continue
		}
		q := &m.Players[i]
		offset := q.P.Sub(at)
		// A teammate on the correct side but two lines away cannot
		// intervene if the carrier sidesteps the first challenge.
		along := offset.Dot(axis)
		if along < 1 || along > 17 || math.Abs(offset.Y) > 13 {
			continue
		}
		lane := at.Add(axis.Times(clamp(along, 2.5, 6)))
		if q.arrivalAt(lane, 1.2, m.Tick) <= 1.45 {
			cover++
		}
	}
	if second >= 0 && cover < 2 {
		j := m.Players[second].Slot
		weight[j] = min(weight[j], .23)
	}
	if cover == 0 && d.Dot(axis) < 0 && d.Size2() > 2.1*2.1 {
		weight[p.Slot] *= clamp(1-d.Len()/10, 0, 1)
		return
	}
	// Sprint only when arriving first is plausible, with an angle to
	// challenge. A trailing runner instead recovers on the inside.
	if weight[p.Slot] > .7 && d.Size2() > 2.1*2.1 && d.Size2() < 15*15 && cover > 0 {
		p.RunUntil = m.Tick + 4
	}
}

// Once the ball is past his shoulder a midfielder must get back inside.
// A covering teammate with a live assignment must continue to track it.
func (m *Match) recoverInside(s, i int, look Vec, depth float64) {
	p := &m.Players[i]
	r, _, _ := role(m.Teams[s].Shape, p.Slot)
	if r == 3 || p.Mark != 0 || depth > 39 || depth < 12 {
		return
	}
	trailing := m.attacking(s, p.P.X) - depth
	if trailing < 1 || trailing > 18 {
		return
	}
	inside := m.spot(s, depth-3.2, Width/2+.58*(look.Y-Width/2))
	if inside.Sub(p.P).Size2() < 18*18 {
		p.Target = p.Target.Add(inside.Sub(p.Target).Times(.5 + .3*p.Read)).Field(.6)
		p.RunUntil = m.Tick + 4
	}
}

// When a pass is already past the front man, chasing the ball to the
// touchline can leave a free run down the middle. Read the actual velocity,
// not the intended receiver, to decide whether contact is still possible.
func (m *Match) recoverFlight(s, i int) {
	p, b := &m.Players[i], &m.Ball
	if b.Flight != "pass" || b.V.X*m.SideSign(s) >= 0 || m.attacking(s, b.P.X) < 12 {
		return
	}
	at := p.Target
	dt := at.Sub(b.P).Len() / max(1, b.V.Len())
	if p.arrivalAt(at, .9, m.Tick) < dt*(1+.085*dt)+.14 {
		return
	}
	if p.Mark > 0 {
		q := &m.Players[p.Mark-1]
		if q.active() && q.P.Sub(p.P).Size2() < 9*9 {
			p.Target = m.shadow(s, q, b.P, float64(m.Teams[s].Current[marking])*.5).Field(.4)
			return
		}
	}
	look := b.P.Add(b.V.Times(.4)).Field(.4)
	depth := m.attacking(s, look.X)
	if m.attacking(s, p.P.X) > depth+1 {
		p.Target = m.spot(s, max(2, depth-2.6), Width/2+.65*(look.Y-Width/2)).Field(.5)
		p.RunUntil = m.Tick + 4
	}
}
