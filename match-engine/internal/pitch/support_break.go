package pitch

import "math"

// A runner who is not the current receiver has to stay eligible for
// the NEXT pass. Leave one observation interval plus braking distance.
func (m *Match) runLimit(p *Player, line float64) float64 {
	speed := max(0, p.V.X*m.SideSign(p.Side))
	return line - .35 - speed*(4*Step+.5*speed/p.acceleration())
}

// Preserve an actual forward run through A to B. As the offside line
// approaches, bend the run into an adjacent channel or check back. Do
// not keep sprinting to a point that a teammate has already occupied.
func (m *Match) followRun(s int) {
	b := &m.Ball
	if b.Intended < 0 || b.Last < 0 || b.Gather != nil || b.Break.Side != s {
		return
	}
	via := &m.Players[b.Intended]
	at := via.Target
	sign, limit := m.SideSign(s), m.lineAt(s)
	x := m.attacking(s, at.X)
	if x > Length-17 {
		return
	}
	for k, j := range m.Teams[s].Slots {
		if k == 0 || j < 0 || j == b.Intended || j == b.Last || b.Check != nil && b.Check.Third == j {
			continue
		}
		p := &m.Players[j]
		unit, _, _ := role(m.Teams[s].Shape, k)
		vx := p.V.X * sign
		if unit < 2 || p.Busy > m.Tick || p.RunUntil <= b.Launched || vx < 1 || m.attacking(s, p.P.X) < x-9 {
			continue
		}
		if unit == 2 && !m.screenedBehind(s, j, b.Intended, at) {
			continue
		}
		depth := m.attacking(s, p.P.X)
		end := min(m.runLimit(p, limit), depth+max(3.6, vx*.95), x+15)
		y := p.P.Y + clamp(p.V.Y*.75, -2.5, 2.5)
		if end < depth+1 || math.Abs(y-at.Y) < 3 {
			y += math.Copysign(2.8, p.P.Y-at.Y)
		}
		goal := m.spot(s, end, y).Field(1)
		if _, gap := m.nearest(s, goal, j, false); gap < 3 || goal.Sub(at).Size2() < 16 {
			continue
		}
		if end > depth+1 {
			// Keep the run if B has a diagonal or C can pull his marker
			// towards an open shoulder. A straight run into traffic stalls.
			if _, d := m.nearest(1-s, goal, -1, true); d < 1.5 {
				continue
			}
			p.RunUntil = m.Tick + 5
		}
		p.Target = goal
	}
}

// Keep two covering players, neither the receiver nor our nominated
// runner. A high centre back is not protection merely by job title.
func (m *Match) screenedBehind(s, runner, via int, at Vec) bool {
	count := 0
	for k, j := range m.Teams[s].Slots {
		if k == 0 || j < 0 || j == runner || j == via {
			continue
		}
		p := &m.Players[j]
		if (at.X-p.P.X)*m.SideSign(s) > 1 && p.Busy <= m.Tick+6 {
			count++
			if count >= 2 {
				return true
			}
		}
	}
	return false
}

// Time a third-man movement from the incoming pass. Compare two sides
// of a marker with continuing an existing run. Use his visible momentum,
// not his assignment. B must still turn, see C and recheck the pass.
func (m *Match) slipMarker(from, via int, at Vec, eta float64) (int, Vec) {
	p := &m.Players[via]
	s := p.Side
	sign, limit := m.SideSign(s), m.lineAt(s)
	axis := m.Ball.V.Unit()
	best, who, dest := 0., -1, Vec{}
	for k, j := range m.Teams[s].Slots {
		if k == 0 || j < 0 || j == via || j == from {
			continue
		}
		q := &m.Players[j]
		unit, _, _ := role(m.Teams[s].Shape, k)
		rel := q.P.Sub(at)
		if unit < 2 || q.Busy > m.Tick || rel.Size2() > 19*19 || rel.Size2() < 9 || m.attacking(s, q.P.X) > limit+.18 {
			continue
		}
		if unit == 2 && !m.screenedBehind(s, j, via, at) {
			continue
		}
		mark, gap := m.nearest(1-s, q.P, -1, false)
		if mark < 0 || gap > 5 && q.RunUntil <= m.Tick {
			continue
		}
		defender := &m.Players[mark]
		across := Vec{-rel.Y, rel.X}.Unit()
		drift := q.P.Add(q.V.Times(min(.55, eta)))
		for _, move := range [...]Vec{across.Times(3.2), across.Times(-3.2), {sign * 3.7, 0}} {
			point := drift.Add(move).Field(1.2)
			point.X = m.spot(s, min(m.attacking(s, point.X), m.runLimit(q, limit)), 0).X
			delta := point.Sub(at)
			length := delta.Len()
			gain := delta.X * sign
			if gain < 1 || length < 4 || length > 18 || math.Abs(delta.Dot(axis)) > .95*length {
				continue
			}
			if _, d := m.nearest(s, point, j, false); d < 3.2 {
				continue
			}
			kick := eta + .4 - .14*p.Touch
			flight := length / min(15.1+5.7*p.Pass, 6+.79*length)
			meet := kick + flight*(1+.085*flight)
			arrive := q.arrivalAt(point, .72, m.Tick)
			if arrive > meet || arrive < kick-.18 {
				continue
			}
			// Moving the marker's feet costs time. If he can cut across
			// immediately, even a distant endpoint is no escape.
			lane, _ := m.corridor(s, at, point)
			if lane < 1.25 {
				continue
			}
			spare := m.chaseBall(1-s, point).arrival - meet
			if spare < -.18 {
				continue
			}
			peel := defender.arrivalAt(point, .88, m.Tick) - arrive
			if peel <= .1 {
				continue
			}
			score := min(.8, peel) + min(.6, spare) + .2*min(3, lane) + .09*gain - .07*length - .24*math.Abs(arrive-kick)
			if score > best {
				best, who, dest = score, j, point
			}
		}
	}
	return who, dest
}

// An open far touchline alone is not a reason to go. Look for an
// accessible switch, direct or via a central teammate, and match the
// far runner's arrival to that route. Preserve cover behind the ball.
func (m *Match) joinAcross(s, run, anchor, link int, limit float64) {
	b := &m.Ball
	lateral := b.P.Y - Width/2
	x := m.attacking(s, b.P.X)
	if math.Abs(lateral) < 5 || x < 14 || x > Length-17 || limit < x+3 || b.Check != nil {
		return
	}
	away := -math.Copysign(1, lateral)
	best, who, goal := 0., -1, Vec{}
	for k, j := range m.Teams[s].Slots {
		if k == 0 || j < 0 || j == run || j == anchor || j == link || j == b.Owner {
			continue
		}
		p := &m.Players[j]
		unit, _, _ := role(m.Teams[s].Shape, k)
		if unit < 2 || p.Busy > m.Tick || p.RunUntil > m.Tick || (p.P.Y-Width/2)*away < 3 || !m.screenedBehind(s, j, b.Owner, b.P) {
			continue
		}
		depth := m.attacking(s, p.P.X)
		if depth < x-8 || depth > limit {
			continue
		}
		end := min(m.runLimit(p, limit), x+9, depth+9)
		if end < depth+2 || end < x+2 {
			continue
		}
		for _, width := range [...]float64{6, 10} {
			at := m.spot(s, end, Width/2+away*width)
			if _, gap := m.nearest(s, at, j, false); gap < 4 {
				continue
			}
			dist := at.Sub(b.P).Len()
			travel := .32 + dist/15
			if lane, _ := m.corridor(s, b.P, at); lane < 1.5 || dist > 22 {
				if link < 0 || link == anchor {
					continue
				}
				q := &m.Players[link]
				mid := q.P.Add(q.V.Times(.45))
				a, _ := m.corridor(s, b.P, mid)
				c, _ := m.corridor(s, mid, at)
				if a < 1.25 || c < 1.35 || q.Busy > m.Tick || math.Abs(mid.Y-Width/2) > math.Abs(lateral) {
					continue
				}
				travel = .58 + (mid.Sub(b.P).Len()+at.Sub(mid).Len())/14
			}
			arrive := p.arrivalAt(at, .75, m.Tick)
			if arrive > travel+.35 {
				continue
			}
			spare := m.chaseBall(1-s, at).arrival - max(arrive, travel)
			if spare < -.15 {
				continue
			}
			score := min(1, spare) + .13*(end-x) - .35*math.Abs(arrive-travel) - .2*p.Strain
			if score > best {
				best, who, goal = score, j, at
			}
		}
	}
	if who >= 0 {
		q := &m.Players[who]
		q.Target, q.RunUntil = goal, m.Tick+5
	}
}
