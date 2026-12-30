package pitch

import "math"

// Snapshot the other attackers at an actual play of the ball. A defender
// who can only deflect it does not release an already offside attacker.
func (m *Match) flagBeyond(i int) {
	p, b := &m.Players[i], &m.Ball
	b.Beyond = 0
	if m.exempt() {
		return
	}
	line := m.lineAt(p.Side)
	for _, j := range m.Teams[p.Side].Slots {
		if j >= 0 && j != i && m.attacking(p.Side, m.Players[j].P.X) > line+.18 {
			b.Beyond |= 1 << j
		}
	}
}

// Compare the incoming speed in the player's moving frame with what the
// receiving foot can cushion. A reach across the body, a bouncing ball and
// very little sight of the pass all leave less time to absorb its momentum.
func (m *Match) firstContact(t touch, foe bool) bool {
	i, b := t.player, &m.Ball
	p := &m.Players[i]
	v := b.V.Sub(p.V)
	speed := v.Len()
	normal := b.P.Sub(p.P).Unit()
	sight := clamp(float64(m.Tick-b.Launched)*Step/.48, 0, 1)
	presented := clamp(.5-.5*p.Facing.Dot(v.Unit()), 0, 1)
	reach := clamp((t.rangeTo-.36)/.65, 0, 1)
	ability := p.Touch
	if foe {
		ability = .58*ability + .42*p.Steal
	}
	// A pass directly into the body can be deadened over a longer
	// inward stroke than one barely reached at full extension.
	stroke := clamp((.53-t.rangeTo)/.35, 0, 1)
	capacity := (11 + 9*ability + 3.5*sight + 1.5*presented + 5*stroke) * p.power()
	demand := speed + math.Abs(b.VZ)*.36 + reach*2.7 + max(0, b.Z-.36)*1.8
	// Keep the original multiply/subtract for archived deflections.
	excess := demand - capacity
	direct := demand
	if m.readsStride() {
		if t.normal.Size2() > .5 {
			normal = t.normal
		}
		// A short inward stroke helps only if the player actually had
		// time to set up. A fast drop and a hard drive are perpendicular.
		set := m.footSet(p, normal)
		capacity -= 5 * stroke * (1 - set) * p.power()
		demand = math.Hypot(speed, b.VZ) + reach*2.7 + max(0, b.Z-.36)*1.8
		// Withdrawing the foot and redirecting the ball immediately
		// are different actions. Do not credit both on a one-touch play.
		direct = demand
		demand -= m.withdrawFoot(p, normal, v, t.rangeTo, set)
		excess = demand - capacity
	}
	if demand > capacity {
		// Deaden a glancing ball along the foot. A square impact rebounds,
		// a ball already moving away keeps moving away. No synthetic target.
		loss := clamp(excess/max(1, demand), 0, 1)
		inward := min(0, v.Dot(normal))
		residual := v.Sub(normal.Times(1.54 * inward)).Times(.24 + .51*loss)
		m.emit("miscontrol", p.Side, i, b.Last, p.Name+"没能停稳，球弹开了")
		if !foe {
			m.flagBeyond(i)
		}
		b.V, b.VZ = p.V.Add(residual), b.VZ*.36
		b.Last, b.Launched, b.Flight = i, m.Tick, "loose"
		b.Owner, b.Intended, b.Plan, b.Offside = -1, -1, nil, false
		b.Bounces = 0
		p.Busy = m.Tick + int(math.Ceil((.12+.17*loss+.1*(1-ability))*Hz))
		p.RunUntil = 0
		p.animate(m.Tick, "stretch", p.Busy-m.Tick)
		return true
	}
	if direct <= capacity && m.attacksBox() && !foe && i == b.Intended && m.firstShot(t, v.Unit(), sight, direct/capacity) {
		return true
	}
	// Playing first time requires sight of the incoming ball, a planted
	// foot and a new lane already open. A clean receipt remains the default.
	if foe || i != b.Intended || b.Flight != "pass" || b.Z > .36 || t.rangeTo > .68 ||
		sight < .88-.24*p.Vision || direct > capacity*(.68+.22*p.Touch) ||
		m.attacking(p.Side, b.P.X) > Length-17 {
		return false
	}
	j := m.layoff(i, b.Last, v.Unit(), direct/capacity)
	if j < 0 {
		return false
	}
	m.Teams[p.Side].Stats.Completed++
	m.emit("receive", p.Side, i, b.Last, p.Name+"顺势做球")
	m.Events[len(m.Events)-1].OneTouch = true
	p.RunUntil = 0
	m.pass(i, j, false, false)
	return true
}

// Receive side-on. Keep the direction of a run when taking a through ball,
// otherwise start to turn into the less crowded shoulder. Movement still
// obeys the same acceleration and foot-speed limits.
func (m *Match) openBody(i int) {
	p, b := &m.Players[i], &m.Ball
	sign := m.SideSign(p.Side)
	if m.attacking(p.Side, b.P.X) > Length-13 {
		return
	}
	j, gap := m.nearest(1-p.Side, b.P, -1, true)
	if j < 0 {
		return
	}
	offset := p.P.Sub(m.Players[j].P).Unit()
	forward := Vec{sign, 0}
	turn := forward.Add(offset.Times(clamp((4-gap)*.48, 0, 1.4)))
	if p.V.X*sign > 1 {
		turn = turn.Add(p.V.Unit())
	}
	p.Target = p.P.Add(turn.Unit().Times(3.4)).Field(.6)
	// A short scan after control. Being tightly marked buys no free pass.
	if gap < 3.6 {
		delay := .96 - .27*p.Touch - .21*p.Vision + .17*(1-p.Facing.Dot(turn.Unit()))
		p.Decision = min(p.Decision, m.Tick+int(math.Ceil(delay*Hz)))
	}
}

func (m *Match) layoff(i, from int, incoming Vec, load float64) int {
	p, b := &m.Players[i], &m.Ball
	s := p.Side
	danger := m.chaseBall(1-s, b.P).arrival
	if danger > .68 {
		return -1
	}
	line := m.lineAt(s)
	best, chosen := 0., -1
	for k, j := range m.Teams[s].Slots {
		if k == 0 || j < 0 || j == from || j == i {
			continue
		}
		q := &m.Players[j]
		if q.Busy > m.Tick || m.attacking(s, q.P.X) > line+.18 {
			continue
		}
		route := m.lead(p, q, b.P)
		delta := route.point.Sub(b.P)
		length := delta.Len()
		if length < 3.5 || length > 9+9*p.Pass {
			continue
		}
		dir := delta.Unit()
		rotation := .5 - .5*dir.Dot(incoming)
		alignment := dir.Dot(p.Facing)
		if alignment < -.2 || rotation*load > .43+.21*p.Touch {
			continue
		}
		window := m.passingWindow(p, q, b.P, route)
		if window.lane < 0 || window.receive < .12 || q.arrivalAt(route.point, .8, m.Tick) > window.flight+.04 {
			continue
		}
		// Compare the time bought for the next player with the risk of
		// redirecting the ball instead of taking it under control.
		gain := delta.X * m.SideSign(s)
		value := min(.8, window.receive) - danger + .035*gain + .18*alignment
		value += .15*(p.Vision+p.Pass-1) + .055*float64(m.Teams[s].Current[tempo]-2)
		value -= .18 + rotation*load*.54 + m.closeBlock(s, b.P, delta)
		if value > best {
			best, chosen = value, j
		}
	}
	return chosen
}

func (m *Match) finishGather() {
	b := &m.Ball
	g := b.Gather
	if g == nil {
		return
	}
	i := b.Last
	p := &m.Players[i]
	gap := b.P.Sub(p.P).Len()
	if gap <= .45 && b.Z <= .47 {
		b.Last, b.Flight, b.Gather = g.From, g.Flight, nil
		m.secureBall(touch{player: i, kind: "control", height: b.Z, rangeTo: gap})
		return
	}
	if gap > 1.5 || m.Tick-b.Launched >= 12 {
		b.Intended, b.Flight, b.Gather = -1, "loose", nil
		m.emit("miscontrol", p.Side, i, g.From, p.Name+"没能控制下来")
	}
}
