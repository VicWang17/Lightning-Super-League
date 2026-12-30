package pitch

import "math"

// Choose a weight which leaves time for the intended next touch. The
// estimate and actual ground launch use the same speed. A runner going
// away can take a firmer ball than someone checking back towards it.
func (m *Match) weightPass(p, q *Player, from Vec, d delivery) delivery {
	if m.Restart != nil || q.keeper() {
		return d
	}
	path := d.point.Sub(from)
	length := path.Len()
	if length < 3 {
		return d
	}
	if m.readsStride() {
		return m.rollingWeight(p, q, from, d)
	}
	closing := q.V.Dot(path.Unit())
	sight := clamp(length/d.ground/.48, 0, 1)
	// Budget part of the cushioning stroke for reaching and turning.
	capacity := (11 + 9*q.Touch + 3.5*sight) * q.power()
	turn := .5 + .5*q.Facing.Dot(path.Unit())
	// Allow for the extension of the foot (see firstContact) in
	// metres per second. Avoid sapping an easy pass to a set player.
	reach := clamp((.65+.30*q.Touch-.36)/.65, 0, 1)
	take := capacity + 1.5*(1-turn)*q.power() - 2.7*reach - 1.8*(1-q.Touch) - turn
	// First-order ground drag: dv/dx = -0.17.
	speed := max(6, take+clamp(closing, -4, 4)+.17*length)
	d.ground -= (.52 + .48*p.Vision) * max(0, d.ground-speed)
	return d
}

// Reserve a moving first-touch corridor. The runner yields by steering,
// never by moving a position, teleporting the ball or clipping velocity.
func (m *Match) giveRoom(s int, limit float64) {
	b := &m.Ball
	via := b.Owner
	if via < 0 {
		if b.Flight != "pass" && b.Flight != "push" && b.Gather == nil {
			return
		}
		via = b.Intended
	}
	if via < 0 || m.Players[via].keeper() || m.Players[via].Side != s {
		return
	}
	carrier := &m.Players[via]
	dir := carrier.Target.Sub(carrier.P).Unit()
	motion := carrier.V.Add(dir.Times(1.65)).Unit()
	if motion.Size2() < .5 {
		motion = carrier.Facing
	}
	cross := Vec{-motion.Y, motion.X}
	speed := max(1.3, carrier.V.Len())
	origin := carrier.P.Add(motion.Times(.36))
	for k, i := range m.Teams[s].Slots {
		if i < 0 || k == 0 || i == via {
			continue
		}
		q := &m.Players[i]
		rel := q.P.Sub(origin)
		if rel.Size2() > 49 {
			continue
		}
		// A short crossing run is safe when the paths intersect at
		// different times. Test relative motion rather than two targets.
		desire := q.Target.Sub(q.P)
		vel := q.V.Add(desire.Unit().Times(min(q.top(), desire.Len()*1.68)).Sub(q.V).Limit(.34 * q.acceleration()))
		dv := vel.Sub(motion.Times(speed))
		t := clamp(-rel.Dot(dv)/max(.01, dv.Size2()), 0, .82)
		gap := rel.Add(dv.Times(t)).Len()
		if gap >= 2.25 || rel.Dot(dv) > 0 && rel.Len() > 1.6 {
			continue
		}
		side := rel.Dot(cross) + .18*q.V.Dot(cross)
		if math.Abs(side) < .2 {
			side = desire.Dot(cross)
		}
		if math.Abs(side) < .1 {
			side = Width/2 - q.P.Y
		}
		// Outside the carrier's shoulder. Preserve the depth of a
		// forward run, and a separate backward angle for a supporter.
		forward := clamp(q.Target.Sub(origin).Dot(motion), -5, 5)
		if q.RunUntil > m.Tick && rel.Dot(motion) > 0 {
			forward = max(3, forward)
		}
		best := -math.MaxFloat64
		var choice Vec
		for _, v := range []float64{math.Copysign(1, side), -math.Copysign(1, side)} {
			dst := origin.Add(motion.Times(forward)).Add(cross.Times(v * 3.65)).Field(.75)
			if m.attacking(s, dst.X) > limit-.4 {
				dst.X = m.spot(s, limit-.4, 0).X
			}
			clearance := math.Abs(dst.Sub(origin).Dot(cross))
			_, room := m.nearest(s, dst, i, false)
			score := min(3, clearance) + .35*min(room, 3) - .40*dst.Sub(q.P).Len() + .55*boolf(v*side > 0)
			if score > best {
				best, choice = score, dst
			}
		}
		if choice.Sub(origin).Len() > 2 {
			q.Target = choice
		}
	}
}

// A support player can show outside the pressing shadow before B has
// finished turning. Only redirect a teammate if he beats the second pass
// to an open lane and is not the remaining protection against a turnover.
func (m *Match) showAfterPress(s int, via, from int, at Vec, eta, limit float64) {
	if via < 0 || from < 0 || via == from || eta > 1.2 || m.Players[via].keeper() || m.Ball.Check != nil {
		return
	}
	depth := m.attacking(s, at.X)
	if depth > Length-13 || depth < 6 {
		return
	}
	threat := m.chaseBall(1-s, at)
	if threat.first < 0 || threat.arrival > eta+.93 {
		return
	}
	q := &m.Players[via]
	axis := m.Players[threat.first].P.Sub(at).Unit()
	cross := Vec{-axis.Y, axis.X}
	who, best := -1, 0.
	var target Vec
	for k, j := range m.Teams[s].Slots {
		if k == 0 || j < 0 || j == via || j == from {
			continue
		}
		p := &m.Players[j]
		if p.Busy > m.Tick || p.RunUntil > m.Tick || p.P.Sub(at).Size2() > 12*12 || !m.screenedBehind(s, j, via, at) {
			continue
		}
		sign := math.Copysign(1, p.P.Sub(at).Dot(cross))
		for _, dx := range [...]float64{-2, 2} {
			dest := at.Add(cross.Times(5.7 * sign)).Add(Vec{m.SideSign(s) * dx, 0})
			if dest != dest.Field(.85) || m.attacking(s, dest.X) > limit-.45 || dest.Sub(at).Len() < 4 {
				continue
			}
			if _, d := m.nearest(s, dest, j, false); d < 2.5 {
				continue
			}
			t := p.arrivalAt(dest, .8, m.Tick)
			if t > eta+.9 {
				continue
			}
			w := m.passingWindow(q, p, at, delivery{dest, 16, 6 + .79*dest.Sub(at).Len()})
			margin := min(w.receive, w.lane) - eta - .24
			if margin < 0 {
				continue
			}
			// An already clear angle is a reason to stay available.
			angle := 1 - math.Abs(m.Players[from].P.Sub(at).Unit().Dot(dest.Sub(at).Unit()))
			v := min(.85, margin) + angle + .1*dx - .57*t
			if v > best {
				who, target, best = j, dest, v
			}
		}
	}
	if who >= 0 {
		m.Players[who].Target = target
	}
}

// Availability of a real continuation can bring the second pass
// forward. A turning receiver must still plant a foot and see the outlet.
func (m *Match) releaseAfterPress(i int) bool {
	p, b := &m.Players[i], &m.Ball
	age := m.Tick - b.Launched
	if age < 4 || age > 20 || age%3 != 1 || p.Busy > m.Tick || m.attacking(p.Side, b.P.X) > Length-13 {
		return false
	}
	from := m.sourceOfTouch(i)
	if from < 0 {
		return false
	}
	close := m.chaseBall(1-p.Side, b.P.Add(p.V.Times(.24)))
	// Even when the first press has missed, the player it pulled out
	// can recover while the receiver waits. Use only present position
	// and movement of a defender still closing the previous passer.
	pulled := false
	if close.arrival > .85 {
		a := &m.Players[from]
		if a.P.Sub(b.P).Size2() > 18*18 {
			return false
		}
		for k, j := range m.Teams[1-p.Side].Slots {
			if j < 0 || k == 0 {
				continue
			}
			q := &m.Players[j]
			rel := a.P.Sub(q.P)
			if rel.Size2() < 16 && q.V.Dot(rel.Unit()) > .8 && q.V.Dot(b.P.Sub(q.P).Unit()) < .25 {
				pulled = true
				break
			}
		}
		if !pulled {
			return false
		}
	}
	// Compare the safety of the next touch with breaking out on foot.
	best, next := .27+.14*(p.Dribble-p.Pass)+.21*min(.95, close.arrival), -1
	incoming := m.Players[from].P.Sub(b.P).Unit()
	for k, j := range m.Teams[p.Side].Slots {
		if k == 0 || j < 0 || j == i || j == from {
			continue
		}
		q := &m.Players[j]
		rel := q.P.Sub(b.P)
		if q.Busy > m.Tick || rel.Size2() > 17*17 || rel.Size2() < 3*3 || m.attacking(p.Side, q.P.X) > m.lineAt(p.Side)+.18 {
			continue
		}
		face := p.Facing.Dot(rel.Unit())
		if face < -.1 || float64(age)*Step < .44-.13*p.Touch-.11*p.Vision+.18*(1-face) {
			continue
		}
		d := m.lead(p, q, b.P)
		w := m.passingWindow(p, q, b.P, d)
		if w.lane <= .02 || w.receive < .18 || m.closeBlock(p.Side, b.P, d.point.Sub(b.P)) > .55 || m.sameShirt(p, q, b.P, d) > .4 {
			continue
		}
		// A quick square pass can buy time. Passing into the same
		// challenge, or to a teammate who cannot reach it, cannot.
		// The window already includes the receiving player's arrival.
		spare := w.receive
		if spare < .14 || p.Facing.Dot(d.point.Sub(b.P).Unit()) < .09 {
			continue
		}
		gain := d.point.Sub(b.P).X * m.SideSign(p.Side)
		if pulled && gain < 2+m.carryingSpeed(p)*w.flight {
			continue
		}
		angle := 1 - math.Abs(rel.Unit().Dot(incoming))
		value := .4*min(1, spare) + .28*min(.7, w.lane) + .14*angle + .12*face + .023*clamp(gain, -7, 8) - .09*w.flight
		if value > best {
			next, best = j, value
		}
	}
	if next < 0 {
		return false
	}
	if !m.prepareThrough(i, next, false, false) {
		m.pass(i, next, false, false)
	}
	return true
}

// A defender turned toward his own goal cannot cover the byline and
// the arriving midfielder simultaneously. Keep the deepest runner and
// offer a delayed square pass at a different depth.
func (m *Match) trailingRun(s, via, anchor int, at Vec, limit float64) {
	x := m.attacking(s, at.X)
	if x < Length-19 || via < 0 || m.bypassed(s) < 2 || m.Players[via].keeper() {
		return
	}
	forward, runner := -1, -1
	deepest := x - 1
	for k, i := range m.Teams[s].Slots {
		if k == 0 || i < 0 || i == via || i == anchor {
			continue
		}
		p := &m.Players[i]
		depth := m.attacking(s, p.Target.X)
		if depth > deepest && math.Abs(p.Target.Y-Width/2) < 7 {
			deepest, forward = depth, i
		}
	}
	if forward < 0 {
		return
	}
	foot := m.Players[forward].Target
	best := 0.
	var target Vec
	for k, i := range m.Teams[s].Slots {
		if k == 0 || i < 0 || i == via || i == anchor || i == forward {
			continue
		}
		p := &m.Players[i]
		r, _, _ := role(m.Teams[s].Shape, k)
		if r < 2 || p.Busy > m.Tick || m.attacking(s, p.P.X) > x+1.5 || !m.screenedBehind(s, i, via, at) {
			continue
		}
		for _, dy := range [...]float64{-4.8, -1.8, 1.8, 4.8} {
			depth := min(limit-.6, deepest-3.4, clamp(x-1.8, Length-13, Length-8))
			dst := m.spot(s, depth, Width/2+dy)
			if dst.Sub(at).Size2() < 18 || dst.Sub(foot).Size2() < 18 || dst.Sub(p.P).Size2() > 85 {
				continue
			}
			arrival := p.arrivalAt(dst, .8, m.Tick)
			lane, _ := m.corridor(s, at, dst)
			if lane < .9 || arrival > 1.9 {
				continue
			}
			spare := m.chaseBall(1-s, dst).arrival - arrival
			if spare < -.08 {
				continue
			}
			if _, gap := m.nearest(s, dst, i, false); gap < 2.7 {
				continue
			}
			value := min(.8, spare) + .32*min(lane, 3) - .52*arrival - .05*math.Abs(dy)
			if value > best {
				runner, best, target = i, value, dst
			}
		}
	}
	if runner >= 0 {
		p := &m.Players[runner]
		p.Target = target
		if p.P.Sub(target).Len() > 3 {
			p.RunUntil = m.Tick + 5
		}
	}
}

// At range the keeper and closing defenders can erase a shooting lane
// before the next step. Compare the best *executable* current line with
// that same line after taking another touch.
func (m *Match) closingWindow(p *Player, next Vec, dt float64, c *choice, plan shotPlan) {
	s := p.Side
	b := &m.Ball
	ray := m.spot(s, Length, Width/2).Sub(b.P)
	d := ray.Len()
	if d < 6 || d > 18 || ray.Unit().Dot(p.Facing) < .58 || m.bypassed(s) < 2 {
		return
	}
	now, lanes := m.readMouth(s, b.P, 0, plan.pace)
	_, later := m.readMouth(s, next, dt, plan.pace)
	// A single open sample between two blockers is not an opening
	// wider than this shooter's angular error.
	exposure, after := 0., 0.
	for k := 0; k < 4; k++ {
		exposure = max(exposure, min(lanes[k], lanes[k+1]))
		after = max(after, min(later[k], later[k+1]))
	}
	if exposure <= .2 {
		return
	}
	reach := m.chaseBall(1-s, next).arrival
	closing := max(exposure-after, exposure*clamp((dt+.20-reach)/.45, 0, 1))
	// Fraction of the horizontal launch spread that fits in the goal.
	precision := math.Erf(now.angle / (2 * math.Sqrt2 * max(.01, plan.scatter)))
	if precision <= 0 {
		return
	}
	// Range is already reflected in the angular room for error. Compare
	// an open shoulder to the average obstruction of all five samples.
	c.finish += .39 * max(0, exposure-now.clear) * precision * p.Vision
	// With time for just one action, discount the value of a carry
	// that lets the closing defender remove the shooting lane.
	risk := clamp(closing/(exposure+.25), 0, 1)
	c.carry *= 1 - risk*precision*(.55+.4*p.Vision)
	c.finish += .41 * (precision - clamp(1-2*plan.scatter/max(.01, now.angle), 0, 1)) * now.clear
}
