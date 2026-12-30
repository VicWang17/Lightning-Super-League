package pitch

import "math"

type finishOption struct {
	kind                 string
	height, spin, flight float64
	plan                 shotPlan
}

// A chip has to clear the keeper AND drop below the bar. Find the
// shortest usable flight, leaving enough time to put a foot under it.
func (m *Match) chipTime(p *Player, ray Vec, pressure float64) float64 {
	b := &m.Ball
	j := m.Teams[1-p.Side].Slots[0]
	if j < 0 || b.Owner < 0 || b.Z > .3 || pressure < .24 || ray.Len() < 5 || ray.Len() > 17 || p.Facing.Dot(ray.Unit()) < .65 {
		return 0
	}
	g := &m.Players[j]
	step := m.attacking(g.Side, g.P.X)
	if step < 2.6 || .48*p.Touch+.32*p.Finish+.2*p.Vision+.08*p.Inclination <= .47 {
		return 0
	}
	for _, eta := range [...]float64{1.12, 1.32, 1.52, 1.72} {
		u := g.P.Sub(b.P).Dot(ray) / ray.Size2()
		pos := g.P.Add(g.V.Times(clamp(eta*u, 0, .34)))
		u = pos.Sub(b.P).Dot(ray) / ray.Size2()
		if u <= .12 || u >= .78 || pos.Sub(b.P.Add(ray.Times(u))).Len() > 1.52 {
			continue
		}
		height := b.Z + (.82-b.Z)*u + 4.905*eta*eta*u*(1-u)
		if height < float64(g.Height)/100+.45+.18*g.Reaction {
			continue
		}
		if g.reactionTime()+g.arrivalAt(b.P.Add(ray.Times(.98)), .42, m.Tick) < eta-.12 {
			continue
		}
		// A centre back can cover the drop even if the keeper cannot.
		if m.chaseBall(g.Side, b.P.Add(ray.Times(.97))).arrival < eta*.82 {
			continue
		}
		return eta
	}
	return 0
}

// Technique is chosen before execution error. Placement calls for less
// power; a cut across the ball costs pace; a loft gives cover time to run.
func (m *Match) chooseFinish(p *Player, ray Vec, plan shotPlan, pressure float64) finishOption {
	d := ray.Len()
	if t := m.chipTime(p, ray, pressure); t > 0 {
		vz := (.82-m.Ball.Z)/t + 4.905*t
		plan.pace = math.Hypot(d*(1+.022*t)/t, vz)
		plan.scatter *= 1.26 - .22*p.Touch
		return finishOption{"lob", .82, 0, t, plan}
	}
	aim := ray.Unit()
	ready := p.Facing.Dot(aim)
	if d > 7 && d < 22 && pressure > .20 && ready > .28 && m.Ball.Owner >= 0 {
		// Bend around the shoulder nearest the line of the proposed
		// shot. A blocker squarely at the toe cannot be curled around.
		nearest := 1.16
		spin := 0.
		normal := Vec{-aim.Y, aim.X}
		for _, j := range m.Teams[1-p.Side].Slots {
			if j < 0 {
				continue
			}
			q := &m.Players[j]
			delta := q.P.Sub(m.Ball.P)
			u := delta.Dot(aim) / d
			if u < .17 || u > .89 {
				continue
			}
			cross := delta.Add(q.V.Times(min(.34, d*u/plan.pace))).Dot(normal)
			if math.Abs(cross) >= nearest {
				continue
			}
			nearest = math.Abs(cross)
			spin = math.Copysign(38+38*p.Finish, cross)
		}
		if spin != 0 && p.Touch+p.Finish+.16*p.Inclination > p.Strike+.36 {
			plan.pace *= .92
			plan.scatter *= 1.15 - .15*p.Touch
			return finishOption{"curl", 1.13, spin, 0, plan}
		}
	}
	if d > 10+4*(p.Finish-p.Strike) || pressure < .22 && d > 6 || ready < .15 {
		return finishOption{"drive", .74 + .34*clamp((d-8)/8, 0, 1), 0, 0, plan}
	}
	plan.pace *= .91
	plan.scatter *= .94
	return finishOption{"place", .24 + .18*(1-p.Touch), 0, 0, plan}
}
