package pitch

import "math"

func (m *Match) finalStance(i int) bool {
	b, p := &m.Ball, &m.Players[i]
	if b.Plan != nil && b.Plan.Turning {
		return true
	}
	return m.attacking(p.Side, b.P.X) >= 2*Length/3 && (b.Owner == i || b.P.Sub(p.P).Size2() < 64)
}

// Keep the ball in view and open the free shoulder. Once the pass is
// controlled, the torso can turn independently of the momentum of the run.
func (m *Match) faceNext(p *Player, incoming bool) Vec {
	b := &m.Ball
	goal := m.spot(p.Side, Length, Width/2)
	aim := goal.Sub(p.P).Unit()
	moving := p.V.Times(1 / max(2, p.V.Len()))
	if !incoming && b.Plan != nil {
		return b.Plan.To.Sub(p.P).Unit()
	}
	if incoming {
		ball := b.P.Sub(p.P).Unit()
		// When checking back to the ball, show a shoulder rather than
		// trying to face two opposite directions at once.
		side := Vec{-ball.Y, ball.X}
		open := aim.Add(moving.Times(.42))
		if j, d := m.nearest(1-p.Side, p.P, -1, false); j >= 0 && d < 4 {
			open = open.Add(p.P.Sub(m.Players[j].P).Unit().Times((4 - d) * .27))
		}
		turn := open.Dot(side)
		if math.Abs(turn) < .08 && aim.Dot(ball) < -.6 {
			turn = math.Copysign(.15, (Width/2-p.P.Y)*side.Y)
		}
		return ball.Times(.74).Add(side.Times(clamp(turn*2.6, -1, 1))).Add(aim.Times(.17)).Unit()
	}
	path := p.Target.Sub(p.P).Unit()
	return aim.Add(path.Times(.62)).Add(moving.Times(.25)).Unit()
}

// Project the same next contact for the angle, goalkeeper and tackle.
// The player's inertia still matters when trying to step across a marker.
func (m *Match) nextStride(p *Player, horizon float64) Vec {
	desired := p.Target.Sub(p.P).Unit().Times(m.carryingSpeed(p))
	if m.readsCarry() {
		dir := p.Target.Sub(p.P).Unit()
		desired = dir.Times(m.controlPace(p, dir, m.carryingSpeed(p)))
		v := p.V.Add(p.cutStep(desired, p.acceleration()*horizon))
		return m.Ball.P.Add(p.V.Add(v).Times(horizon * .5)).Field(.2)
	}
	v := p.V.Add(desired.Sub(p.V).Limit(p.acceleration() * horizon))
	return m.Ball.P.Add(p.V.Add(v).Times(horizon * .5)).Field(.2)
}

// A player can lay the ball off sideways, but a pass behind his back
// needs a plant and rotation. Retain a target only until the next check.
func (m *Match) shapePass(i, j int, lob, wide bool) bool {
	b, p := &m.Ball, &m.Players[i]
	if p.keeper() || m.attacking(p.Side, b.P.X) < 2*Length/3 || m.Restart != nil || b.Owner != i {
		return false
	}
	q := &m.Players[j]
	d := m.lead(p, q, b.P)
	angle := math.Acos(clamp(d.point.Sub(b.P).Unit().Dot(p.Facing), -1, 1))
	rotate := angle - (1.17 + .38*p.Pass)
	if rotate <= 0 {
		return false
	}
	dt := int(math.Ceil(rotate / (.20 + .12*p.Touch)))
	b.Plan = &Release{Receiver: j, StrikeAt: m.Tick + dt, To: d.point, Loft: lob, Wide: wide, Turning: true}
	return true
}

func (m *Match) finishTurn(i int, a *Release) {
	b, p := &m.Ball, &m.Players[i]
	q := &m.Players[a.Receiver]
	b.Plan = nil
	d := m.lead(p, q, b.P)
	delta := d.point.Sub(b.P)
	w := m.passingWindow(p, q, b.P, d)
	if a.Loft {
		w = m.loftWindow(p, q, b.P, d)
	}
	// A defender may have stepped in while the passer was rotating.
	if !q.active() || q.Busy > m.Tick || p.Facing.Dot(delta.Unit()) < -.12 || m.attacking(p.Side, q.P.X) > m.lineAt(p.Side)+.18 ||
		m.closedTurn(p, delta, w) {
		p.Decision = m.Tick + max(2, int((.35-.2*p.Vision)*Hz))
		if m.readsRelay() {
			m.replant(p)
		}
		return
	}
	m.pass(i, a.Receiver, a.Loft, a.Wide)
}

// Find a third outlet, keeping a different angle from the return ball.
// A runner is only asked for a short check to a place he can reach and
// the next player can see. Do not dislodge the anchor or the box runners.
func (m *Match) triangle(s, via, from, anchor int, at Vec, eta float64) {
	if via < 0 || from < 0 || m.Players[via].keeper() || m.attacking(s, at.X) < 2*Length/3 || m.Ball.Check != nil {
		return
	}
	prev := m.Players[from].P.Sub(at).Unit()
	sign, line := m.SideSign(s), m.lineAt(s)
	best, who, goal := 0., -1, Vec{}
	for k, j := range m.Teams[s].Slots {
		if k == 0 || j < 0 || j == anchor || j == via || j == from {
			continue
		}
		p := &m.Players[j]
		unit, _, _ := role(m.Teams[s].Shape, k)
		if unit < 2 || p.Busy > m.Tick || p.RunUntil > m.Tick || p.P.Sub(at).Size2() > 15*15 || m.attacking(s, p.P.X) > Length-7 {
			continue
		}
		if unit == 2 && !m.screenedBehind(s, j, via, at) {
			continue
		}
		normal := p.P.Sub(at).Unit()
		cross := Vec{-normal.Y, normal.X}
		for _, offset := range [...]float64{0, -2.8, 2.8} {
			dest := p.P.Add(p.V.Times(.28)).Add(cross.Times(offset)).Add(Vec{sign * .75, 0}).Field(.85)
			v := dest.Sub(at)
			length := v.Len()
			if length < 4 || length > 13 || m.attacking(s, dest.X) > line-.4 || math.Abs(v.Unit().Dot(prev)) > .86 {
				continue
			}
			if _, d := m.nearest(s, dest, j, false); d < 3.4 {
				continue
			}
			flight := length / (6 + .79*length)
			ready := eta + .38 + flight
			if p.arrivalAt(dest, .75, m.Tick) > ready {
				continue
			}
			lane, _ := m.corridor(s, at, dest)
			if lane < 1.2 {
				continue
			}
			margin := m.chaseBall(1-s, dest).arrival - ready
			if margin < -.08 {
				continue
			}
			value := min(1, margin) + .30*min(3, lane) + .06*v.X*sign - .14*math.Abs(offset) - .055*length
			if value > best {
				best, who, goal = value, j, dest
			}
		}
	}
	if who >= 0 {
		q := &m.Players[who]
		q.Target = goal
		if q.P.Sub(goal).Len() > 2 {
			q.RunUntil = m.Tick + 4
		}
	}
}

// Look only at the current touch. A progressive wall pass and an outlet
// that relieves a press remain useful, even if the same pair combined before.
func (m *Match) sourceOfTouch(i int) int {
	for n := len(m.Events) - 1; n >= 0 && m.Events[n].Tick >= m.Ball.Launched; n-- {
		e := &m.Events[n]
		if e.Kind == "receive" && e.Tick == m.Ball.Launched && e.Actor == i && e.Other >= 0 && e.Other < len(m.Players) && e.Other != i && m.Players[e.Other].Side == e.Side {
			return e.Other
		}
	}
	return -1
}

// Judge the next receiving stance and the space beyond, including the
// defender who can turn with the ball. Don't reward width with no way out.
func (m *Match) nextLane(i, j int, d delivery, w passWindow) float64 {
	p, q := &m.Players[i], &m.Players[j]
	b := &m.Ball
	s := p.Side
	if m.attacking(s, b.P.X) < 2*Length/3 || q.keeper() {
		return 0
	}
	goal := m.spot(s, Length, Width/2)
	gain := goal.Sub(b.P).Len() - goal.Sub(d.point).Len()
	axis := d.point.Sub(b.P).Unit()
	turn := 1 - clamp(axis.Dot(p.Facing), -1, 1)
	arrival := q.arrivalAt(d.point, .75, m.Tick)
	spare := w.receive - max(0, arrival-w.flight)
	prepared := clamp((spare+.06)/.4, 0, 1) * clamp((w.lane+.06)/.19, 0, 1)
	room := clamp((m.chaseBall(1-s, b.P).arrival-.05)/.7, 0, 1)
	v := -turn * clamp((turn-.65)*.85, 0, 1) * (.4 + .65*(1-room))
	v -= m.sameShirt(p, q, b.P, d) * (1 + p.Vision)
	v -= m.firstContactCost(p, q, d)
	if m.sourceOfTouch(i) == j {
		// A return gains time if it releases a player under pressure.
		escape := max(1-room, clamp(gain/3, 0, 1))
		v -= clamp(1-gain/3, 0, 1) * (1 - escape) * (.5 + .9*p.Vision)
	}
	if prepared <= 0 {
		return v
	}
	exit := d.point.Add(goal.Sub(d.point).Unit().Times(2)).Field(.4)
	open := m.chaseBall(1-s, exit).arrival - max(arrival, w.flight)
	return v + prepared*clamp(open-.35, -.6, 1)*(.55+p.Vision)
}

// Space to swing the leg and play through the receiver's feet. A runner
// checking towards the ball may meet it much earlier than his nominal lead.
func (m *Match) firstContactCost(p, q *Player, d delivery) float64 {
	gap := q.P.Sub(m.Ball.P)
	if gap.Size2() > 16 {
		return 0
	}
	axis := d.point.Sub(m.Ball.P).Unit()
	closing := max(0, d.ground-q.V.Dot(axis))
	spare := gap.Len() - (.65 + .30*q.Touch)
	room := max(.2, closing*(.20-.07*q.Touch))
	return (1 + p.Vision) * clamp((room-spare)/room, 0, 1.8)
}
