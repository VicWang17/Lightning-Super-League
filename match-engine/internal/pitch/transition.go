package pitch

import "math"

// The forward can pin the last line, but the first pass out still needs a
// second, staggered option. Let a midfielder arrive outside the covering
// player's shoulder while there really are opponents stranded upfield.
func (m *Match) secondWave(s, run, anchor int, limit float64) {
	b := &m.Ball
	x := m.attacking(s, b.P.X)
	if x < 11 || x > Length-20 || limit < x+4 || b.Check != nil {
		return
	}
	sign := m.SideSign(s)
	beaten := 0
	for k, i := range m.Teams[1-s].Slots {
		if i < 0 || k == 0 {
			continue
		}
		p := &m.Players[i]
		if sign*(b.P.X-p.P.X) > 1 && p.arrivalAt(b.P, .9, m.Tick) > .5 {
			beaten++
		}
	}
	if beaten < 2 {
		return
	}
	passer := &m.Players[b.Owner]
	best, who, dest := 0., -1, Vec{}
	for k, i := range m.Teams[s].Slots {
		if i < 0 || k == 0 || i == run || i == anchor || i == b.Owner {
			continue
		}
		q := &m.Players[i]
		unit, _, _ := role(m.Teams[s].Shape, k)
		if unit != 2 || q.Busy > m.Tick || q.RunUntil > m.Tick || q.P.Sub(b.P).Size2() > 17*17 {
			continue
		}
		for _, dy := range [...]float64{-7, 7} {
			at := m.spot(s, min(limit-1, x+7), b.P.Y+dy).Field(2)
			if math.Abs(at.Y-b.P.Y) < 4 || at.Sub(q.P).Size2() > 9*9 || (at.X-q.P.X)*sign < 1 {
				continue
			}
			if _, gap := m.nearest(s, at, i, false); gap < 4 {
				continue
			}
			delta := at.Sub(b.P)
			travel := q.arrivalAt(at, .85, m.Tick)
			flight := delta.Len() / min(15.1+5.7*passer.Pass, 6+.79*delta.Len())
			// Closing midfielder and runner race from the same instant. A
			// runner arriving well after the release cannot be the next link.
			slack := m.chaseBall(1-s, at).arrival - max(travel, flight+.2)
			if slack < 0 || travel > flight+.85 {
				continue
			}
			lane, _ := m.corridor(s, b.P, at)
			value := min(slack, 1) + .38*min(2, lane) - .57*travel - .23
			if value > best {
				best, who, dest = value, i, at
			}
		}
	}
	if who >= 0 {
		q := &m.Players[who]
		q.Target = dest
		q.RunUntil = m.Tick + 5
	}
}

// Judge a square or backwards pass against carrying through the open
// shoulder. A wall pass to a running teammate, relief under pressure, and
// recycling against a closed block all remain available. No pass counter.
func (m *Match) keepMoving(p, q *Player, d delivery, w passWindow) float64 {
	b := &m.Ball
	sign := m.SideSign(p.Side)
	x := m.attacking(p.Side, b.P.X)
	if p.keeper() || x < 12 || x > Length-17 || d.point.Sub(b.P).X*sign > 3 {
		return 0
	}
	forward := p.Target.Sub(p.P).Unit()
	if forward.X*sign < .4 || p.Facing.Dot(forward) < .1 {
		return 0
	}
	speed := m.carryingSpeed(p)
	next := p.P.Add(forward.Times(speed * .85)).Field(.6)
	c := m.chaseBall(1-p.Side, next)
	space := min(c.arrival-.85, m.chaseBall(1-p.Side, b.P).arrival-.45)
	if space <= 0 {
		return 0
	}
	travel := w.flight + .25
	gain := d.point.Sub(b.P).X * sign
	// A spare receiver with time to turn can bring the other side into play.
	benefit := clamp(w.receive-space, 0, 1) + max(0, q.V.X*sign)*.33
	waste := clamp((speed*forward.X*sign*travel-gain)/3, 0, 1)
	return -clamp(space/.62, 0, 1) * waste * max(0, 1.3-benefit) * (.6 + p.Dribble)
}
