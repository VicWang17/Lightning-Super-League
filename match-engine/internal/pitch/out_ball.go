package pitch

import "math"

// How much of a passing window remains after opening the hips? Margin
// at the receiver also pays for setting the next action. No future
// interception result is consulted by the decision.
func releaseMargins(p, q *Player, delta Vec, w passWindow) (float64, float64) {
	angle := math.Acos(clamp(delta.Unit().Dot(p.Facing), -1, 1))
	turn := max(0, angle-(1.17+.38*p.Pass)) / (.20 + .12*p.Touch) * Step
	return w.lane - turn, w.receive - turn - (.30 - .17*q.Touch)
}

// Compare a teammate's shooting lane and room for a controlled next
// step with the carrier's own alternatives. Receiving sideways under
// pressure and a clear run towards goal are different outcomes.
func (m *Match) nextAttack(i int, c *choice, view viewOfGoal, pressure float64) {
	p, b := &m.Players[i], &m.Ball
	goal := m.spot(p.Side, Length, Width/2)
	limit := m.lineAt(p.Side)
	source := m.sourceOfTouch(i)
	for slot, j := range m.Teams[p.Side].Slots {
		if j < 0 || slot == 0 || j == i {
			continue
		}
		q := &m.Players[j]
		d := q.P.Sub(b.P).Len()
		if d < 2 || d > 19 || q.Busy > m.Tick || m.attacking(p.Side, q.P.X) > limit+.18 {
			continue
		}
		r := m.lead(p, q, b.P)
		target := goal.Sub(r.point)
		if target.Len() > view.distance+4 {
			continue
		}
		delta := r.point.Sub(b.P)
		w := m.passingWindow(p, q, b.P, r)
		lane, room := releaseMargins(p, q, delta, w)
		if lane < -.055 || room < -.10 {
			continue
		}
		face := target.Unit()
		forward := clamp(q.V.Dot(face)/q.top(), 0, 1)
		opening := clamp((room+.10)/.75, 0, 1)
		progress := clamp((view.distance-target.Len())/6, -1, 1)
		future, _ := m.readMouth(p.Side, r.point, w.flight, 19)
		attack := future.quality() + .2*(q.finishing(target.Len(), false)-.5)
		attack -= .10 * max(0, -q.Facing.Dot(face)) * (1 - opening)
		attack += m.cutbackValue(p, q, b.P, r, w)
		advance := .46 + .14*opening + .09*forward + .14*progress + .11*(q.Dribble-.5)
		value := max(attack, advance)
		// Conservative when the flight is long or a marker can step across.
		value -= .053*w.flight + .14*(1-p.Pass) + .22*clamp((.16-lane)/.21, 0, 1) + .16*(1-opening)
		value += .08*(p.Vision-.5) + .12*(p.Pass-p.Dribble) + .05*clamp((.55-pressure)/.55, 0, 1)
		value -= .15 * m.pivotRisk(p, q, r, w)
		if j == source {
			value -= .12 * clamp(1-progress, 0, 1) * (1 - forward)
		}
		if value > c.release {
			c.to, c.release = j, value
		}
	}
}

// Seek a controlled exit first. If there is time to keep moving, no
// emergency clearance is needed even when every teammate is covered.
func (m *Match) backLineExit(i int) bool {
	p, b := &m.Players[i], &m.Ball
	age := m.Tick - b.Launched
	if age < 4 || age%3 != 1 && m.Tick < p.Decision || p.Busy > m.Tick || b.Z > .42 || m.attacking(p.Side, b.P.X) > Length/3 {
		return false
	}
	chase := m.chaseBall(1-p.Side, b.P.Add(p.V.Times(.24)))
	if chase.arrival > .68 {
		return false
	}
	best, who := -1., -1
	for slot, j := range m.Teams[p.Side].Slots {
		if j < 0 || i == j {
			continue
		}
		q := &m.Players[j]
		d := q.P.Sub(b.P)
		if d.Size2() < 2.25*2.25 || d.Size2() > 21*21 || q.Busy > m.Tick {
			continue
		}
		r := m.lead(p, q, b.P)
		delta := r.point.Sub(b.P)
		if delta.Unit().Dot(p.Facing) < -.19 {
			continue
		}
		w := m.passingWindow(p, q, b.P, r)
		lane, room := releaseMargins(p, q, delta, w)
		back := delta.X*m.SideSign(p.Side) < 0
		if lane < .02+.09*boolf(back) || room < .18*boolf(back) {
			continue
		}
		// Never aim a pressured return down the centre of our own goal.
		if back && math.Abs(r.point.Y-Width/2) < GoalSpan/2 && m.attacking(p.Side, r.point.X) < 2 {
			continue
		}
		score := min(.72, room) + min(.38, lane) - .21*w.flight + .024*delta.X*m.SideSign(p.Side)
		if m.regroups() {
			score = m.buildExit(i, j, r, w, lane, room)
		} else if slot == 0 {
			score -= .10
		}
		if score > best {
			who, best = j, score
		}
	}
	if who >= 0 {
		m.pass(i, who, false, false)
		return true
	}
	toward := m.Players[chase.first].P.Sub(b.P)
	// A single chaser on the protected side is not a reason to
	// surrender the ball. Reserve a blind exit for imminent danger.
	if (chase.backup > .70 && m.attacking(p.Side, b.P.X) > areaDepth) || (screened(b.P, b.P.Add(toward), p.P) && chase.backup > .36) {
		return false
	}
	if chase.arrival > .32 || m.runningRoom(p, p.Facing) > .55 && p.Facing.X*m.SideSign(p.Side) > .52 && chase.arrival > .12 {
		return false
	}
	// Use the clearer channel. Under pressure from the front a clearance
	// across the body towards the touchline may be the only available kick.
	best = -math.MaxFloat64
	var dir Vec
	for _, y := range [...]float64{-1.6, -.7, .7, 1.6} {
		v := Vec{m.SideSign(p.Side), y}.Unit()
		line, _ := m.corridor(p.Side, b.P, b.P.Add(v.Times(9)))
		score := min(3, line) + p.Facing.Dot(v) + .45*boolf((b.P.Y-Width/2)*y > 0)
		if score > best {
			dir, best = v, score
		}
	}
	turn := clamp(dir.Dot(p.Facing), -1, 1)
	if turn < -.35 {
		return false
	}
	pace := (14 + 8*p.Strength) * p.power() * (.8 + .2*turn)
	dir = rotate(dir, m.spread(.19-.11*p.Pass))
	m.Teams[p.Side].Stats.Clearances++
	m.emit("clearance", p.Side, i, -1, p.Name+"大脚解围")
	m.kick(i, dir.Times(pace), pace*(.38+.10*p.Touch), "clearance", -1)
	b.Break = nil
	return true
}
