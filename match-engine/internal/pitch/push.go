package pitch

import "math"

// Knock the ball through a shoulder which is opening. Estimate when the
// runner can meet it again, including his current velocity and braking.
// Every outfielder and the keeper are free to meet it before then.
func (m *Match) tryPush(i int) bool {
	b, p := &m.Ball, &m.Players[i]
	age := m.Tick - b.Launched
	if age < 6 || age%4 != 2 || p.Busy > m.Tick || p.keeper() || b.Z > .22 || b.Plan != nil || m.Restart != nil {
		return false
	}
	sign := m.SideSign(p.Side)
	x := m.attacking(p.Side, b.P.X)
	if x < 15 || x > Length-7 || p.Facing.X*sign < .40 || p.V.X*sign < 1.15 {
		return false
	}
	j, d := m.nearest(1-p.Side, b.P, -1, true)
	if j < 0 || d < 1.05 || d > 3.8 {
		return false
	}
	marker := &m.Players[j]
	ahead := marker.P.Sub(b.P)
	if ahead.X*sign < .68 || ahead.Unit().Dot(p.Target.Sub(p.P).Unit()) < .45 {
		return false
	}
	skill := clamp((p.Dribble+.055*p.Skills["盘带大师"])*p.power(), 0, 1)
	route := .5 * (p.Pass + p.Vision)
	merit := .12 + .28*(route-skill) + .1*p.Inclination
	dir, pace, distance := Vec{}, 0., 4.
	for _, dy := range [...]float64{-1, 1} {
		// Prefer continuing through a flank to a steep turn from rest.
		aim := Vec{sign, dy * clamp((1.62-dy*ahead.Y)/max(.8, ahead.X*sign), .35, 1.22)}.Unit()
		length, arrive := 0., 0.
		if m.readsCarry() {
			aim, length, arrive = m.knockLine(p, marker, dy, skill)
		}
		if aim.Dot(p.Facing) < .36 {
			continue
		}
		// Leave the archived endpoint calculation intact, including
		// the rounding of the dot product on arm64.
		at := b.P.Add(aim.Times(clamp(2.4+.38*p.V.Dot(aim), 2.3, 4.1)))
		if m.readsCarry() {
			at = b.P.Add(aim.Times(length))
		}
		if at != at.Field(.8) {
			continue
		}
		meet := p.arrivalAt(at, .57, m.Tick)
		if m.readsCarry() {
			meet = arrive
		}
		if meet > .98 || meet < .32 {
			continue
		}
		speed := at.Sub(b.P).Len() / meet * (1 + .085*meet)
		lane := math.Inf(1)
		for _, k := range m.Teams[1-p.Side].Slots {
			if k < 0 {
				continue
			}
			q := &m.Players[k]
			relative := aim.Times(speed).Sub(q.V)
			t := clamp(q.P.Sub(b.P).Dot(relative)/max(1, relative.Size2()), .08, meet)
			cut := b.P.Add(aim.Times(speed * t * (1 - .085*t)))
			reach := m.challengeReach(k, cut)
			extension := reach
			if m.readsCarry() && !q.keeper() {
				reach = m.pokingDistance(q, cut.Sub(q.P), t)
				extension = m.pokingDistance(q, at.Sub(q.P), meet)
			}
			lane = min(lane, q.arrivalAt(cut, reach, m.Tick)-t, q.arrivalAt(at, extension, m.Tick)-meet)
		}
		if lane < -.12 {
			continue
		}
		if _, gap := m.nearest(p.Side, at, i, false); gap < 1.8 {
			continue
		}
		value := min(.6, lane) + .16*aim.Dot(p.Facing) + .08*aim.Dot(p.V.Unit()) - .12*meet
		if value > merit {
			merit, dir, pace = value, aim, speed
			if m.readsCarry() {
				distance = length
			}
		}
	}
	// A free forward runner beyond this marker can be a better way
	// through, especially for a passer facing him.
	if pace != 0 {
		for k, a := range m.Teams[p.Side].Slots {
			if k == 0 || a < 0 || a == i {
				continue
			}
			q := &m.Players[a]
			v := q.P.Sub(b.P)
			if v.X*sign < ahead.X*sign+1 || v.Size2() > 225 || p.Facing.Dot(v.Unit()) < .25 || q.Busy > m.Tick || m.attacking(p.Side, q.P.X) > m.lineAt(p.Side)+.18 {
				continue
			}
			d := m.lead(p, q, b.P)
			w := m.passingWindow(p, q, b.P, d)
			if w.lane > .10 && w.receive > .35 && min(w.receive, .8)+.34*(route-skill) > merit && m.sameShirt(p, q, b.P, d) < .3 {
				if !m.prepareThrough(i, a, false, false) {
					m.pass(i, a, false, false)
				}
				return true
			}
		}
	}
	if pace == 0 {
		return false
	}
	// The rhythm of the next stride governs when the kicker can touch it
	// again. There is no corresponding protection from an opponent.
	m.flagBeyond(i)
	b.Owner, b.Last, b.Intended, b.Launched, b.Flight = -1, i, i, m.Tick, "push"
	b.Attempt = nil
	b.Plan, b.Check = nil, nil
	if b.Break != nil {
		b.Break.Drive = 0
	}
	b.Spin, b.VZ, b.Z, b.Bounces = 0, 0, Radius, 0
	b.Offside, b.ReboundShot = false, false
	b.V = rotate(dir, m.spread(.045+.16*(1-skill))).Times(pace * (1 + m.spread(.07+.13*(1-skill))))
	p.Busy = m.Tick + int(math.Ceil((.30-.10*skill)*Hz))
	p.RunUntil = m.Tick + Hz
	if m.readsCarry() {
		across := p.Facing.X*dir.Y - p.Facing.Y*dir.X
		p.Busy += int(math.Ceil(3 * (1 - p.balance(across))))
	}
	p.Target = b.P.Add(dir.Times(distance)).Field(.3)
	m.emit("dribble", p.Side, i, -1, p.Name+"拨球突破")
	return true
}
