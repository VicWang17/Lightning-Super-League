package pitch

import "math"

// A spent tackle removes the ability to reach out, not the body. Sweep
// the shins separately so that a ball can still pass between planted feet.
// Test against the same ballistic sub-arc and early boundary as the keeper.
func (m *Match) screenContact(i int, a path, start, end Vec, until float64) (touch, bool) {
	p := &m.Players[i]
	rel, velo := a.start.Sub(start), a.delta.Sub(end.Sub(start))
	best := touch{player: -1, at: 2}
	if math.Abs(rel.X) > math.Abs(velo.X)+.4 || math.Abs(rel.Y) > math.Abs(velo.Y)+.4 {
		return best, false
	}
	body := float64(p.Height) / 100
	test := func(offset Vec, r, low, high float64) {
		origin := rel.Sub(offset)
		l, h, ok := disk(origin, velo, r+Radius)
		h = min(h, until, best.at)
		if !ok || h < l {
			return
		}
		u, ok := a.band(l, h, low, high)
		if !ok || u >= best.at {
			return
		}
		n := origin.Add(velo.Times(u))
		if n.Dot(velo) >= 0 {
			return
		}
		best = touch{player: i, kind: "deflection", normal: n.Unit(), height: a.height(u), at: u, rangeTo: n.Len()}
	}
	lift := p.heightAt(m.Tick)
	face := p.Facing
	if face.Size2() < .1 {
		face = Vec{m.SideSign(p.Side), 0}
	}
	axis := Vec{-face.Y, face.X}
	test(axis.Times(.20), .075, lift, body*.33+lift)
	test(axis.Times(-.20), .075, lift, body*.33+lift)
	test(Vec{}, .18, body*.33+lift, body-.18+lift)
	if a.z+math.Abs(a.rise) > body-.4 {
		if head, ok := m.glance(i, a, start, end, until); ok && head.at < best.at {
			best = head
		}
	}
	return best, best.player >= 0
}

// A player chasing from behind is not cover for the shot. Project only
// movement already visible, and weight how much of the lane he protects.
func (m *Match) laneCover(s int, ball Vec) float64 {
	ray := m.spot(s, 0, Width/2).Sub(ball)
	value := 0.
	for k, i := range m.Teams[s].Slots {
		if k == 0 || i < 0 {
			continue
		}
		p := &m.Players[i]
		d := p.P.Add(p.V.Times(.17)).Sub(ball)
		u := d.Dot(ray) / max(.01, ray.Size2())
		if u <= 0 || u >= 1 {
			continue
		}
		width := .55 + u*GoalSpan/2
		onLine := clamp(1-d.Sub(ray.Times(u)).Len()/width, 0, 1)
		closing := clamp((3.5-d.Len())/2.5, 0, 1)
		if p.Busy > m.Tick {
			closing = 0
		}
		value = max(value, onLine*(.5+.5*closing))
	}
	return value
}

// Close while the ball is being pushed ahead. Brake before an opponent
// who can strike now. Keep lateral movement on the angle bisector.
func (m *Match) setForFinish(g *Player, ball Vec) Vec {
	target := m.guardGoal(g.Side, ball)
	b := &m.Ball
	if b.Owner < 0 || m.attacking(g.Side, ball.X) > 13 {
		return target
	}
	p := &m.Players[b.Owner]
	goalward := m.spot(g.Side, 0, Width/2).Sub(ball).Unit()
	threat := clamp(p.Facing.Dot(goalward), 0, 1) * clamp(float64(m.Tick-b.Launched)*Step/.35, 0, 1)
	remaining := target.Sub(g.P)
	closing := max(0, g.V.X*m.SideSign(g.Side))
	stop := closing * closing / (2 * g.acceleration())
	if remaining.X*m.SideSign(g.Side) > 0 && p.P.Sub(g.P).Len() > 2 {
		target.X -= m.SideSign(g.Side) * min(remaining.X*m.SideSign(g.Side), stop+.35*threat)
	}
	return target
}

// Reconstruct where the incoming line meets the keeper's chest plane.
// The distance to the front of the hands at an arbitrary tick boundary
// is not the required sideways stretch. A square catch absorbs energy
// by yielding at the elbows, a reaching hand has less stroke available.
func (m *Match) cushion(g *Player, t touch, relative Vec) bool {
	b := &m.Ball
	if m.Tick-b.Launched <= g.reactionTicks() {
		return false
	}
	offset := b.P.Sub(g.P)
	dt := clamp(-offset.Dot(relative)/max(.01, relative.Size2()), 0, .12)
	lateral := offset.Add(relative.Times(dt)).Len()
	z := max(Radius, t.height+dt*(b.VZ-.5*gravity*dt))
	h := float64(g.Height) / 100
	chest := .59 * h
	if g.pose(m.Tick) == "dive" {
		chest -= .53 * clamp(float64(m.Tick-g.Started)*Step/.3, 0, 1)
	}
	// A low catch can be scooped with a step or crouch if time remains.
	bend := clamp((float64(m.Tick-b.Launched)*Step-g.reactionTime())/.22, 0, 1)
	if g.pose(m.Tick) != "dive" && z < chest {
		chest -= min(chest-z, .45*bend)
	}
	reach := math.Hypot(lateral, max(0, math.Abs(chest-z)-.26)*.7)
	span := .5 * float64(g.Height) / 100 * (.70 + .30*g.Keeping)
	if reach >= span {
		return false
	}
	// Extra vertical or sideways reach consumes available braking stroke.
	strain := clamp((reach-.25)/(span-.25), 0, 1)
	stroke := 1 - strain*strain
	balance := clamp(1-.38*g.V.Len()/g.top(), 0, 1)
	capacity := 13 + 15*g.Keeping
	return relative.Size2()+b.VZ*b.VZ <= capacity*capacity*g.power()*stroke*balance
}

// A spot kick gives the keeper time to plan. Estimate the width left
// uncovered by waiting, using only the spot and the keeper's own body.
// If he commits, the side is chosen before the strike, independently of
// the taker's draw. A central shot or the wrong side can beat this action.
func (m *Match) preparePenalty(s int) {
	i := m.Teams[s].Slots[0]
	if i < 0 {
		return
	}
	g := &m.Players[i]
	if g.Busy > m.Tick || !m.inArea(s, g.P) {
		return
	}
	time := m.Ball.P.Sub(g.P).Len() / 21
	left := max(0, time-g.reactionTime())
	reach := .49*float64(g.Height)/100 + Radius + .60*min(1, left/.30)
	reach += max(0, left-.08) * (3.5 + 2.9*g.Reaction) * g.power()
	outer := GoalSpan/2 - frameRadius
	// Compare the expected open edge with the spread of an aimed kick.
	if reach >= outer || outer-reach < m.roll()*(time*21*.07) {
		return
	}
	side := math.Copysign(1, m.roll()-.5)
	g.animate(m.Tick, "dive", 16)
	g.Busy = m.Tick + 19
	g.V = Vec{0, side * (3.5 + 2.9*g.Reaction) * g.power() / (1.52 * 1.52)}
}

// Approach on the goal side. A recovering chaser cannot protect the
// shooting lane himself. Find a separate player who can get between the
// ball and the goal without leaving a free runner on the six-yard line.
func (m *Match) protectShot(s, first int, look Vec, depth float64) (press, shield Vec, cover int) {
	cover = -1
	goal := m.spot(s, 0, Width/2)
	b := m.Ball.P
	axis := goal.Sub(b).Unit()
	// Follow a lateral cut without running past a carrier who slows down.
	near := b.Add(look.Sub(b).Limit(.95))
	press = near.Add(goal.Sub(near).Unit().Times(.57)).Field(.2)
	if first < 0 || math.Abs(b.Y-Width/2) > 9 || depth < 2 {
		return
	}
	lead := &m.Players[first]
	d := lead.P.Add(lead.V.Times(.18)).Sub(b)
	inside := d.Dot(axis)
	if inside > .2 && d.Sub(axis.Times(inside)).Size2() < 1.1 && lead.Busy <= m.Tick {
		return
	}
	shield = near.Add(goal.Sub(near).Unit().Times(min(2.4, .34*depth))).Field(.2)
	best := 1.18
	for slot, i := range m.Teams[s].Slots {
		if slot == 0 || i < 0 || i == first {
			continue
		}
		p := &m.Players[i]
		if p.P.Sub(b).Dot(axis) < .15 || p.Busy > m.Tick {
			continue
		}
		eta := p.arrivalAt(shield, .48, m.Tick)
		if eta >= best {
			continue
		}
		if p.Mark > 0 && p.Mark-1 != m.Ball.Owner {
			q := &m.Players[p.Mark-1]
			if q.active() && q.P.Sub(p.P).Size2() < 9 && q.P.Sub(shield).Size2() > 9 && goal.Sub(q.P).Len() < depth+2 {
				_, backup := m.nearest(s, q.P, i, false)
				if backup > 3 {
					continue
				}
			}
		}
		best, cover = eta, i
	}
	return
}

// A defender cannot poke the ball straight through a shielding carrier.
// If the opponent is about to run into reach, hold a square stance for
// the next stride. A cut across the defender or a bad touch exposes it.
func (m *Match) jockey(i, j int, dist float64) bool {
	p, q := &m.Players[i], &m.Players[j]
	b := m.Ball.P
	if p.keeper() || dist < .55 || m.attacking(p.Side, b.X) > 16 {
		return false
	}
	d := p.P.Sub(b)
	u := q.P.Sub(b).Dot(d) / max(.01, d.Size2())
	if u > 0 && u < 1 && q.P.Sub(b).Sub(d.Times(u)).Size2() < .19*.19 {
		return true
	}
	axis := m.spot(p.Side, 0, Width/2).Sub(b).Unit()
	return d.Dot(axis) > .75*dist && d.Add(p.V.Sub(q.V).Times(.15)).Size2() < .55*.55
}

// Estimate the space left on five lines across the goal. Use observable
// momentum, preparation and time of flight. Never query the chosen future
// movement, the ball's random error or the scoring projection.
func (m *Match) readMouth(s int, from Vec, delay, speed float64) (viewOfGoal, [5]float64) {
	to := m.spot(s, Length, Width/2).Sub(from)
	half := GoalSpan*.5 - Radius
	f := viewOfGoal{distance: to.Len(), angle: math.Atan2(2*half*math.Abs(to.X), to.Size2()-half*half)}
	free := [5]float64{1, 1, 1, 1, 1}
	for k, j := range m.Teams[1-s].Slots {
		if j < 0 {
			continue
		}
		p := &m.Players[j]
		rel := p.P.Sub(from)
		if rel.Size2() > to.Size2()+64 {
			continue
		}
		// Estimate the instant at which the shot passes the defender.
		t := clamp(rel.Dot(to)/max(.01, f.distance*speed), 0, f.distance/speed)
		at := rel.Add(p.V.Times(min(.45, delay+t)))
		if at.Dot(to) <= 0 {
			continue
		}
		ready := float64(p.Busy-m.Tick)*Step <= delay+t
		span := .18 + Radius
		extension := 0.
		if k == 0 && m.inArea(p.Side, p.P) {
			span = .55 + .12*p.Keeping + .30*clamp(1-p.V.Len()/6, 0, 1)
			if ready {
				left := max(0, t-p.reactionTime())
				// The keeper can dive to only one side. Separate the
				// set stance from the outer reach of a full dive.
				span += .24 * clamp(left/.19, 0, 1)
				extension = .36*clamp(left/.30, 0, 1) + max(0, left-.08)*(3.5+2.9*p.Reaction)*p.power()
			}
		} else if ready {
			// Include both feet of a defender who can brace.
			// A deliberate reach to either side needs time to develop.
			span = .20 + .075 + Radius
			extension = (.65 + .30*p.Touch + .17 + p.Steal*.23 - span) * clamp((t-.08)/.18, 0, 1)
		}
		for idx := range free {
			ray := Vec{to.X, to.Y + half*.4*float64(idx-2)}
			u := at.Dot(ray) / max(.01, ray.Size2())
			if u <= 0 || u > 1.05 {
				continue
			}
			gap := at.Sub(ray.Times(min(1, u))).Len() - span
			// A shoulder at the edge of a line is uncertain. This is
			// clearance as perceived, never a collision probability.
			open := clamp(gap/.46, 0, 1)
			if extension > 0 {
				open = .5 * (open + clamp((gap-extension)/.46, 0, 1))
			}
			free[idx] = min(free[idx], open)
		}
	}
	f.clear = (free[0] + free[1] + free[2] + free[3] + free[4]) / 5
	f.edge = max(free[4], free[3]) - max(free[0], free[1])
	return f, free
}

// The block has succeeded, but an outstretched leg cannot cushion a
// driven shot like a prepared receiving foot. Only the normal component
// reverses. Leave the ball live, with no synthetic target or second roll.
func (m *Match) repel(t touch) bool {
	b, p := &m.Ball, &m.Players[t.player]
	v := b.V.Sub(p.V)
	sight := clamp(float64(m.Tick-b.Launched)*Step/.48, 0, 1)
	stroke := clamp((.85-t.rangeTo)/.55, 0, 1)
	square := clamp(-p.Facing.Dot(v.Unit()), 0, 1)
	// Use the existing first-touch capacity, scaled by how much of the
	// stopping stroke the player could actually prepare before impact.
	capacity := (11 + 9*(.58*p.Touch+.42*p.Steal) + 3.5*sight + 1.5*square) * p.power()
	if v.Size2()+b.VZ*b.VZ <= capacity*capacity*stroke*sight {
		return false
	}
	m.Teams[p.Side].Stats.Interceptions++
	m.emit("block", p.Side, t.player, b.Last, p.Name+"挡出射门")
	if m.layers() {
		b.Spill = true
	}
	n := t.normal
	if n.Size2() < .1 {
		n = v.Unit().Times(-1)
	}
	// A glancing touch retains the tangent, a square one rebounds.
	v = v.Sub(n.Times(1.42 * min(0, v.Dot(n))))
	b.V = p.V.Add(v.Times(1 - .45*stroke*sight))
	b.VZ *= 1 - .45*stroke*sight
	b.Flight, b.Last, b.Launched = "deflection", t.player, m.Tick
	b.Intended, b.ReboundShot, b.Bounces = -1, false, 0
	p.Busy = m.Tick + 9
	p.animate(m.Tick, "stretch", 9)
	return true
}
