package pitch

import "math"

// Occupy different windows for a square ball, a pull-back and a pass
// across the keeper. Reassign by travel time and momentum, leaving a screen
// and the back line in place. The ball may still be travelling to the wing.
func (m *Match) boxRuns(s, carrier, screen int, wing Vec, limit float64) {
	depth := Length - m.attacking(s, wing.X)
	offset := wing.Y - Width/2
	if depth > 17 || math.Abs(offset) < 5 {
		return
	}
	flank := math.Copysign(1, offset)
	slots := [3]Vec{
		{Length - 3.9, Width/2 + 2.2*flank},
		{Length - 8.6, Width/2 - .35*flank},
		{Length - 5, Width/2 - 3.9*flank},
	}
	// A deep cross needs someone at the far post before a late runner.
	if depth > 7 {
		slots[1], slots[2] = slots[2], slots[1]
	}
	t := &m.Teams[s]
	var used uint64
	for _, zone := range slots {
		zone.X = min(zone.X, limit-.65)
		point := m.spot(s, zone.X, zone.Y)
		best, who := 3.65, -1
		for k, i := range t.Slots {
			if i < 0 || i == carrier || i == screen || used&(1<<i) != 0 {
				continue
			}
			unit, _, _ := role(t.Shape, k)
			p := &m.Players[i]
			if unit < 2 || p.Busy > m.Tick || m.attacking(s, p.P.X) < Length-25 {
				continue
			}
			time := p.arrivalAt(point, .7, m.Tick)
			// Avoid asking two runners to cross, or a midfielder to sprint
			// across the whole box while a forward is already in the lane.
			cost := time + .055*math.Abs(p.P.Y-zone.Y) + .12*boolf(unit == 2 && zone.X > Length-7)
			if cost < best {
				who, best = i, cost
			}
		}
		if who < 0 {
			continue
		}
		used |= 1 << who
		p := &m.Players[who]
		// Check either shoulder of a marker while staying in this lane.
		score := math.Inf(-1)
		for _, dy := range [...]float64{0, -.95, .95} {
			target := point.Add(Vec{0, dy})
			lane, _ := m.corridor(s, wing, target)
			_, gap := m.nearest(1-s, target, -1, true)
			value := min(2, lane) + .46*min(3, gap) - .42*math.Abs(dy)
			if value > score {
				score, p.Target = value, target
			}
		}
		p.RunUntil = 0
		if p.P.Sub(p.Target).Size2() > 4 {
			p.RunUntil = m.Tick + 8
		}
	}
}

// Lead a run only as far as the player means to go. Near goal a decelerating
// receiver often wants the ball behind the defence but short of the keeper.
func (m *Match) boxLead(p, q *Player, from Vec, base delivery) (delivery, bool) {
	if m.Restart != nil || m.Ball.Owner < 0 || m.attacking(p.Side, from.X) < Length-17 ||
		math.Abs(from.Y-Width/2) < 5 || m.attacking(p.Side, q.P.X) < Length-15 ||
		math.Abs(q.P.Y-Width/2) > 7 || m.attacking(p.Side, q.Target.X) < Length-16 {
		return base, false
	}
	move := q.Target.Sub(q.P)
	eta := q.P.Sub(from).Len() / base.ground
	dir := move.Unit()
	initial := q.V.Dot(dir)
	speed := min(q.top(), initial+eta*q.acceleration())
	distance := min(move.Len(), max(0, eta*(initial+speed)*.5))
	point := q.P.Add(dir.Times(distance))
	// Momentum across the path survives at least the start of the turn.
	drift := q.V.Sub(dir.Times(initial))
	point = point.Add(drift.Times(min(eta, .5*drift.Len()/q.acceleration()))).Field(.45)
	return delivery{point, base.pace, min(base.pace, 6+.79*point.Sub(from).Len())}, true
}

func (m *Match) cutbackValue(p, q *Player, from Vec, route delivery, w passWindow) float64 {
	delta := route.point.Sub(from)
	if m.attacking(p.Side, from.X) < Length-13 || math.Abs(from.Y-Width/2) < 5 ||
		math.Abs(route.point.Y-Width/2) > 5.6 || m.attacking(p.Side, route.point.X) < Length-13 ||
		delta.X*m.SideSign(p.Side) > .5 {
		return 0
	}
	// A free runner facing the goal can use a much shorter window than a
	// player receiving with his back to goal. A blocked lane is still blocked.
	aim := m.spot(p.Side, Length, Width/2).Sub(route.point).Unit()
	ready := clamp(.46*q.Touch+.34*q.Finish+.20*aim.Dot(q.Facing), 0, 1)
	free := clamp((w.lane+.04)/.19, 0, 1) * clamp((w.receive+.03)/.28, 0, 1)
	return free*(.11+.18*ready)*(.62+.38*p.Vision) - .18*m.closeBlock(p.Side, from, delta)
}
