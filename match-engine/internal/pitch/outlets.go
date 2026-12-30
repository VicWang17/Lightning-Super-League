package pitch

import "math"

func turnToward(facing, desired Vec, step float64) Vec {
	if desired.Size2() < .1 {
		return facing
	}
	if facing.Size2() < .1 {
		return desired
	}
	angle := math.Atan2(facing.X*desired.Y-facing.Y*desired.X, facing.Dot(desired))
	sin, cos := math.Sincos(clamp(angle, -step, step))
	return Vec{facing.X*cos - facing.Y*sin, facing.X*sin + facing.Y*cos}
}

// Stretch the side away from the ball when a marker tucks inside.
// Keep the screen, near outlet and runner, and give up the touchline
// when the attack reaches crossing distance.
func (m *Match) holdFarSide(s, run, anchor, link int, limit float64) {
	t, b := &m.Teams[s], &m.Ball
	y := b.P.Y - Width/2
	x := m.attacking(s, b.P.X)
	if math.Abs(y) < 4 || x > Length-17 {
		return
	}
	away := -math.Copysign(1, y)
	best, wing := 0., -1
	var target Vec
	for k, j := range t.Slots {
		if k == 0 || j < 0 || j == run || j == anchor || j == link || j == b.Owner {
			continue
		}
		p := &m.Players[j]
		r, _, _ := role(t.Shape, k)
		if r != 2 || (p.P.Y-Width/2)*away < 3 || p.Busy > m.Tick {
			continue
		}
		width := 10 + .95*float64(t.Current[width])
		at := m.spot(s, min(limit-.9, x+3.5), Width/2+away*width).Field(1.5)
		_, space := m.nearest(1-s, at, -1, true)
		_, inside := m.nearest(1-s, m.spot(s, x+3.5, Width/2+away*6), -1, true)
		value := min(space-2, space-inside) - .1*at.Sub(p.P).Len()
		if value > best {
			wing, best, target = j, value, at
		}
	}
	if wing >= 0 {
		p := &m.Players[wing]
		p.Target = p.Target.Add(target.Sub(p.Target).Times(clamp(best*.36, 0, 1)))
	}
}

// While A's delivery travels to B, C can leave a marking shadow before
// B has to turn. Look for a triangle beyond the first pressing opponent,
// not another run onto the ball. No private defender targets are read.
func (m *Match) offerThird(s, from, via int) {
	b := &m.Ball
	p := &m.Players[via]
	if from < 0 || p.keeper() || !p.active() || m.attacking(s, p.P.X) > Length-14 {
		return
	}
	at := p.Target
	side := m.SideSign(s)
	axis := at.Sub(b.P).Unit()
	limit := m.lineAt(s)
	best, third := 0., -1
	var selected Vec
	for k, j := range m.Teams[s].Slots {
		if j < 0 || k == 0 || j == via || j == from {
			continue
		}
		q := &m.Players[j]
		r, _, _ := role(m.Teams[s].Shape, k)
		if r < 2 || q.RunUntil > m.Tick || q.Busy > m.Tick || q.P.Sub(at).Size2() > 18*18 {
			continue
		}
		// Offer on either shoulder. Do not pull two players toward one point.
		for _, dy := range [...]float64{-6, 6} {
			point := m.spot(s, min(limit-.85, m.attacking(s, at.X)+5), at.Y+dy).Field(2)
			step := point.Sub(q.P).Len()
			if step > 9 || math.Abs(point.Y-at.Y) < 3 || math.Abs(point.Sub(at).Unit().Dot(axis)) > .93 {
				continue
			}
			if _, near := m.nearest(s, point, j, false); near < 3 {
				continue
			}
			_, room := m.nearest(1-s, point, -1, true)
			lane, _ := m.corridor(s, at, point)
			into := point.Sub(at).X * side
			score := min(3, lane) + .55*min(5, room) + .18*into - .28*step - .075*math.Abs(point.Y-Width/2) - 2.4
			if score > best {
				best, third, selected = score, j, point
			}
		}
	}
	if third >= 0 {
		q := &m.Players[third]
		q.Target = q.P.Add(selected.Sub(q.P).Limit(5)).Field(.6)
	}
}

// A receiver with nobody near him can still be trapped at the line.
// Estimate the space for his first forward touch and how many opponents
// are left behind. Only the time actually available at arrival counts.
func (m *Match) continuation(p, q *Player, d delivery, w passWindow, loft bool) float64 {
	s := p.Side
	from := m.Ball.P
	x := m.attacking(s, d.point.X)
	sign := m.SideSign(s)
	delta := d.point.Sub(from)
	forward := delta.X * sign
	time := clamp((w.receive+.08)/.61, 0, 1) * clamp((w.lane+.09)/.25, 0, 1)
	// Penalise a closing shoulder further if the first touch is difficult.
	closing := max(0, -q.V.Dot(delta.Unit()))
	risk := clamp((closing+2*boolf(loft))*.19, 0, 1.5) * (1.32 - q.Touch)
	value := -risk * (1 - time)
	// Losing a square ball in front of our own goal is especially
	// dangerous. A clear switch or a return to a free defender is fine.
	central := clamp((14-math.Abs(d.point.Y-Width/2))/10, 0, 1)
	exposure := clamp((30-x)/19, 0, 1) * central
	value -= exposure * (1 - time) * (1.4 + 1.9*clamp((5-forward)/9, 0, 1))
	// After a press is beaten the space is in front of this receiver.
	// A nearby touchline is only useful if he can turn down it.
	if forward > 0 {
		width := math.Abs(d.point.Y - Width/2)
		value += clamp((width-5)/7, 0, 1) * clamp((32-x)/15, 0, 1) * time
	}
	if m.readsDuel() && !loft && x <= Length-9 {
		value += m.relayRoom(p, q, d.point, w)
	}
	if time == 0 || x > Length-9 {
		return value
	}
	at := d.point.Add(Vec{sign * 3, clamp((Width/2-d.point.Y)*.21, -2, 2)}).Field(.8)
	left, room := 0, math.Inf(1)
	for k, j := range m.Teams[1-s].Slots {
		if k == 0 || j < 0 {
			continue
		}
		defender := &m.Players[j]
		pos := defender.P.Add(defender.V.Times(min(.45, w.flight)))
		r := pos.Sub(from).X * sign
		if r > 0 && r < forward {
			left++
		}
		room = min(room, pos.Sub(at).Size2())
	}
	runway := clamp((math.Sqrt(room)-1.6)/4, 0, 1)
	value += time * (.38*float64(left) + .84*runway)
	if (from.Y-Width/2)*(d.point.Y-Width/2) < 0 && math.Abs(delta.Y) > 13 {
		// Recover some of the distance cost only when the far side actually
		// opens up. The extra flight time and execution risk still apply.
		value += time * runway * clamp((math.Abs(delta.Y)-11)*.18, 0, 2.5) * (.5 + p.Vision)
	}
	return value
}

// Let a wide player keep advancing down an open channel. The usual
// goalward path remains attractive when it actually has a free shoulder.
func (m *Match) carryLane(i int) {
	p := &m.Players[i]
	sign := m.SideSign(p.Side)
	j, dist := m.nearest(1-p.Side, p.P, -1, true)
	if j < 0 || dist > 6 && math.Abs(p.P.Y-Width/2) < 7 {
		return
	}
	preferred := p.Target.Sub(p.P).Unit()
	best := math.Inf(-1)
	for _, direction := range [...]Vec{preferred, {sign, 0}, {.72 * sign, .69}, {.72 * sign, -.69}} {
		at := p.P.Add(direction.Times(3.8)).Field(.8)
		delta := at.Sub(p.P)
		if delta.Len() < 3 {
			continue
		}
		_, gap := m.nearest(1-p.Side, at, -1, true)
		lane, _ := m.corridor(p.Side, p.P, at)
		score := min(lane, 2) + min(gap, 4)*.5 + .47*direction.Dot(preferred) + .36*direction.Dot(p.V.Unit())
		score += .26*delta.X*sign - .35*max(0, 2-min(at.Y, Width-at.Y))
		if score > best {
			best, p.Target = score, at
		}
	}
}

// A checking midfielder can offer beyond a player that has already
// committed to the ball. A second midfielder still protects the centre.
// Test an inside and an outside diagonal against *current* pressure.
func (m *Match) breakPressure(s, run, anchor, link int, limit float64) {
	b := &m.Ball
	x := m.attacking(s, b.P.X)
	if x > Length-16 || limit < x+3 {
		return
	}
	first := m.chaseBall(1-s, b.P)
	if first.first < 0 || first.arrival > 1.25 {
		return
	}
	sign := m.SideSign(s)
	marker := &m.Players[first.first]
	best, third := 0., -1
	var dest Vec
	for k, j := range m.Teams[s].Slots {
		if k == 0 || j < 0 || j == run || j == anchor || j == b.Owner {
			continue
		}
		p := &m.Players[j]
		r, _, _ := role(m.Teams[s].Shape, k)
		if r != 2 || p.Busy > m.Tick || p.P.Sub(b.P).Size2() > 16*16 {
			continue
		}
		for _, dy := range [...]float64{-6.5, 6.5} {
			at := m.spot(s, min(x+6, limit-.8), b.P.Y+dy).Field(1.5)
			if (at.X-marker.P.X)*sign < 1 || math.Abs(at.Y-b.P.Y) < 3 {
				continue
			}
			travel := p.P.Sub(at).Len()
			if travel > 9 {
				continue
			}
			lane, _ := m.corridor(s, b.P, at)
			_, gap := m.nearest(1-s, at, -1, true)
			if _, near := m.nearest(s, at, j, false); near < 3 {
				continue
			}
			score := min(2.8, lane) + .64*min(5, gap) - .23*travel + .45*boolf(j == link) - 2.65
			if score > best {
				best, third, dest = score, j, at
			}
		}
	}
	if third >= 0 {
		p := &m.Players[third]
		p.Target = dest
		if best > 1 && (dest.X-p.P.X)*sign > 1.5 {
			p.RunUntil = m.Tick + 5
		}
	}
}

// A narrow block can cover the two posts at the cost of the space outside.
// Keep a midfielder available for a return pass on the other flank when
// the box already has runners. Never vacate the last screen or pull the
// only far-post runner out of the box.
func (m *Match) outsideBox(s, anchor int, limit float64) {
	b, t := &m.Ball, &m.Teams[s]
	y, x := b.P.Y-Width/2, m.attacking(s, b.P.X)
	if x < Length-17 || math.Abs(y) < 5 {
		return
	}
	away := -math.Copysign(1, y)
	count, far := 0, 0
	for k, j := range t.Slots {
		if k == 0 || j < 0 || j == b.Owner {
			continue
		}
		p := &m.Players[j]
		if m.attacking(s, p.Target.X) > Length-11 && math.Abs(p.Target.Y-Width/2) < 7 {
			count++
			if (p.Target.Y-Width/2)*away > 2 {
				far++
			}
		}
	}
	if count < 2 {
		return
	}
	at := m.spot(s, min(limit-.85, Length-12), Width/2+away*(8+float64(t.Current[width])))
	_, room := m.nearest(1-s, at, -1, false)
	_, inside := m.nearest(1-s, m.spot(s, Length-9, Width/2+away*4), -1, false)
	best, who := 0., -1
	for k, j := range t.Slots {
		if k == 0 || j < 0 || j == anchor || j == b.Owner {
			continue
		}
		r, _, _ := role(t.Shape, k)
		p := &m.Players[j]
		if r != 2 || p.Busy > m.Tick || (p.P.Y-Width/2)*away < 2 {
			continue
		}
		if m.attacking(s, p.Target.X) > Length-11 && math.Abs(p.Target.Y-Width/2) < 7 {
			if count <= 2 || (p.Target.Y-Width/2)*away > 2 && far <= 1 {
				continue
			}
		}
		score := min(room-3, room-inside) - .22*at.Sub(p.P).Len()
		if score > best {
			best, who = score, j
		}
	}
	if who >= 0 {
		p := &m.Players[who]
		p.Target = p.Target.Add(at.Sub(p.Target).Times(clamp(best/2, 0, 1)))
	}
}

// Would a short outlet have time to open his body and find the other
// flank? A crowded receiver cannot play an imaginary second pass. Value
// comes from extra room to advance, not from crossing the pitch midpoint.
func (m *Match) relayRoom(p, q *Player, via Vec, w passWindow) float64 {
	from := m.Ball.P
	y := from.Y - Width/2
	if math.Abs(y) < 4 || math.Abs(via.Y-Width/2) > 5 || w.lane <= 0 || w.receive <= 0 {
		return 0
	}
	s := p.Side
	_, near := m.nearest(1-s, from, -1, false)
	if near > 6 {
		return 0
	}
	best := 0.
	for k, j := range m.Teams[s].Slots {
		if k == 0 || j < 0 {
			continue
		}
		r := &m.Players[j]
		if r == p || r == q || r.Busy > m.Tick || (r.P.Y-Width/2)*math.Copysign(1, y) > -5 {
			continue
		}
		point := r.P.Add(r.V.Times(min(.55, w.flight)))
		if math.Abs(point.Y-from.Y) < 13 || m.attacking(s, point.X) < m.attacking(s, from.X)-4 {
			continue
		}
		d := point.Sub(via)
		if d.Size2() > 21*21 {
			continue
		}
		// Include the time needed to face the next pass and the time
		// the defence can use to slide across during the first one.
		turn := (1 - q.Facing.Dot(d.Unit())) * .15
		balance := clamp((w.receive-turn)/.45, 0, 1) * clamp(w.lane/.25, 0, 1)
		if balance == 0 {
			continue
		}
		pace := 15.1 + 5.7*q.Pass
		next := m.passingWindow(q, r, via, delivery{point, pace, min(pace, 6+.79*d.Len())})
		spare := min(next.lane, next.receive) - w.flight - turn
		if spare <= 0 {
			continue
		}
		_, room := m.nearest(1-s, point.Add(Vec{3 * m.SideSign(s), 0}), -1, false)
		best = max(best, min(5, max(0, room-near))*balance*clamp(spare/.5, 0, 1))
	}
	return best * p.Vision * q.Vision
}
