package pitch

import "math"

// Difference in effective support matters only when bodies close.
// Resolve the normal impulse once and preserve both tangential speeds.
func supportLoad(p *Player, n Vec) float64 {
	plant := p.balance(p.Facing.X*n.Y - p.Facing.Y*n.X)
	return 1 + p.Strength*p.power()*(.5+.5*plant) + .35*plant
}
func shoulder(a, b *Player, n Vec) float64 {
	ma, mb := supportLoad(a, n.Times(-1)), supportLoad(b, n)
	share := mb / (ma + mb)
	if closing := b.V.Sub(a.V).Dot(n); closing > 0 {
		a.V = a.V.Add(n.Times(closing * share))
		b.V = b.V.Sub(n.Times(closing * (1 - share)))
	}
	return share
}

// Find a second attacker available before a recovering defender can
// arrive. The isolated defender himself cannot also be counted as cover.
func (m *Match) overload(s, first int, at Vec) int {
	threat, best := -1, 0.
	goal := m.spot(s, 0, Width/2)
	limit := m.lineAt(1 - s)
	for slot, j := range m.Teams[1-s].Slots {
		if slot == 0 || j < 0 || j == m.Ball.Last {
			continue
		}
		q := &m.Players[j]
		d := q.P.Sub(at)
		if d.Size2() < 6.25 || d.Size2() > 15*15 || d.X*m.SideSign(s) > 2 || m.attacking(q.Side, q.P.X) > limit+.18 {
			continue
		}
		eta := .18 + d.Len()/15
		dest := q.P.Add(q.V.Times(.65 * eta)).Field(.2)
		if goal.Sub(dest).Len() > goal.Sub(at).Len()+1 {
			continue
		}
		cover := 2.5
		for k, i := range m.Teams[s].Slots {
			if k == 0 || i < 0 || i == first {
				continue
			}
			p := &m.Players[i]
			cover = min(cover, p.arrivalAt(dest, .9, m.Tick))
		}
		if score := cover - eta; score > best {
			best, threat = score, j
		}
	}
	return threat
}

// Keep the out ball in the cover shadow until either the ball is
// exposed or back pressure arrives. Close the shot as the goal nears.
func (m *Match) holdTwo(s int, r chase, at Vec) bool {
	if r.first < 0 || r.arrival < .09 || r.backup < .68 || m.attacking(s, at.X) > 26 {
		return false
	}
	p := &m.Players[r.first]
	goal := m.spot(s, 0, Width/2)
	axis := goal.Sub(at).Unit()
	if p.P.Sub(at).Dot(axis) < .48 {
		return false
	}
	j := m.overload(s, r.first, at)
	if j < 0 {
		return false
	}
	out := m.Players[j].P.Sub(at).Unit()
	depth := clamp((goal.Sub(at).Len()-5)/11, 0, 1)
	split := axis.Add(out.Times(.22 + .48*depth)).Unit()
	p.Target = at.Add(split.Times(.7 + 1.45*depth)).Field(.2)
	p.RunUntil = m.Tick + 4
	return true
}

// A push is already in flight. Sample the visible roll for a crossing
// intercept and let a second defender protect the inside of the next step.
func (m *Match) coverRun() {
	if m.regroups() {
		defer m.recoverStep()
	}
	b := &m.Ball
	if b.Last < 0 || b.Owner < 0 && b.Flight != "push" {
		return
	}
	s := 1 - m.Players[b.Last].Side
	if b.Owner >= 0 && (m.Players[b.Owner].keeper() || m.attacking(s, b.P.X) > 27) {
		return
	}
	at := b.P.Add(m.Players[b.Last].V.Times(.28)).Field(.25)
	push := b.Flight == "push"
	var r chase
	if push {
		for n := 1; n <= 10; n++ {
			dt := .1 * float64(n)
			at = b.P.Add(b.V.Times(dt * (1 - .085*dt))).Field(.2)
			r = m.chaseBall(s, at)
			if r.arrival <= dt {
				break
			}
		}
		if r.first < 0 {
			return
		}
		p := &m.Players[r.first]
		p.Target = at
		// Run through the crossing, without braking to a halt just short.
		if d := at.Sub(p.P); d.Size2() > 0 && d.Dot(b.V) > 0 {
			p.Target = at.Add(d.Unit().Times(min(1.6, b.V.Len()*.32))).Field(.2)
		}
		p.RunUntil = m.Tick + 4
	} else {
		r = m.chaseBall(s, at)
		if m.holdTwo(s, r, at) || r.arrival > .64 {
			return
		}
	}
	if r.cover < 0 || r.backup > 1.65 {
		return
	}
	q := &m.Players[r.cover]
	goal := m.spot(s, 0, Width/2)
	axis := goal.Sub(at).Unit()
	if q.Mark > 0 && q.Mark-1 != b.Last {
		mark := &m.Players[q.Mark-1]
		if mark.active() && goal.Sub(mark.P).Len() < goal.Sub(at).Len()+1.5 && mark.P.Sub(at).Size2() > 6.25 {
			return
		}
	}
	if !push && (goal.Sub(at).Len() < 7 || m.Teams[s].StepUntil > m.Tick) {
		return
	}
	// Don't send two players to the same point. The farther a defender
	// starts from the ball, the deeper the insurance run has to be.
	depth := min(goal.Sub(at).Len()*.46, 1.4+r.backup)
	inside := at.Add(axis.Times(depth))
	if !push {
		if q.P.Sub(inside).Size2() > 36 {
			return
		}
		inside = q.Target.Add(inside.Sub(q.Target).Limit(2.8))
	}
	q.Target = inside.Field(.25)
	if q.P.Sub(inside).Size2() > 4 {
		q.RunUntil = m.Tick + 4
	}
}

func (m *Match) contestMotion(p *Player) bool {
	return m.readsContest() && !p.keeper() && p.pose(m.Tick) == "tackle" && p.Busy > m.Tick
}

// A sliding player cannot turn and accelerate back into the same run.
func slideMotion(v Vec) Vec {
	return v.Unit().Times(math.Max(0, v.Len()-7.5*Step))
}
