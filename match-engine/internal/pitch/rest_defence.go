package pitch

import "math"

// Keep a return angle on the ball side and stagger the far cover. The
// defender is chosen by travel to the dangerous channel, not by which
// touchline the coach has told a winger to occupy. One player stays wide.
func (m *Match) guardBuildUp(s int) {
	b := &m.Ball
	if b.Owner < 0 && (b.Flight != "pass" && b.Flight != "chip" && b.Flight != "cross") {
		return
	}
	at := b.P
	via := b.Owner
	if via < 0 {
		via = b.Intended
		if via < 0 {
			return
		}
		at = b.P.Add(b.V.Times(.45)).Field(.4)
	}
	depth := m.attacking(s, at.X)
	if depth < 5 || depth > Length-14 || m.Players[via].keeper() {
		return
	}
	goal := m.spot(s, 0, Width/2)
	// Narrow the second line when an opponent can attack the next
	// touch. A switch in flight needs cover of the middle of its path.
	margin := m.chaseBall(1-s, at).arrival
	side := at.Y - Width/2
	need := max(clamp((1.4-margin)/1.2, 0, 1), clamp((math.Abs(side)-5)/10, 0, 1))
	if via != b.Owner && b.V.Y*side < 0 && math.Abs(b.V.Y) > 5 {
		need = max(need, .7)
	}
	if need <= 0 {
		return
	}
	drop := clamp(depth*.27, 2, 10)
	slot := m.spot(s, depth-drop, Width/2+side*.30)
	// A team-mate already holding the lane can keep it without
	// drawing the far defender off the touchline as well.
	for k, j := range m.Teams[s].Slots {
		if j < 0 || k == 0 || j == via || j == b.Owner {
			continue
		}
		p := &m.Players[j]
		if p.Busy > m.Tick || p.RunUntil > m.Tick {
			continue
		}
		if p.P.Sub(slot).Size2() < 4*4 && p.Target.Sub(slot).Size2() < 5*5 {
			return
		}
	}
	best, who := math.Inf(1), -1
	backs := 0
	for k, i := range m.Teams[s].Slots {
		if k == 0 || i < 0 || i == via || i == b.Owner {
			continue
		}
		q := &m.Players[i]
		unit, _, _ := role(m.Teams[s].Shape, k)
		if unit != 1 || q.RunUntil > m.Tick || q.Busy > m.Tick+5 {
			continue
		}
		if m.attacking(s, q.P.X) > depth+4 {
			continue
		}
		backs++
		// Keep the near-side full-back available for the pass back.
		flank := clamp((q.P.Y-Width/2)*side/42, -1, 1)
		score := q.arrivalAt(slot, .8, m.Tick) + .65*flank
		if score < best {
			best, who = score, i
		}
	}
	if who < 0 {
		return
	}
	q := &m.Players[who]
	if backs < 2 && depth > 18 && math.Abs(side) > 7 && (q.P.Y-Width/2)*side > 0 {
		return
	}
	// In deeper buildup hold the centre between the posts and the
	// dribbler. Further forward keep the existing defensive depth.
	x := m.attacking(s, q.Target.X)
	slot.X = m.spot(s, clamp(x, max(3, depth-17), depth-2), 0).X
	if depth < 16 {
		slot = goal.Add(at.Sub(goal).Times(.55))
	}
	// If one back protects the channel, the other must keep a
	// passing angle. Lean out of the opponent's cover shadow, with
	// a route back to the middle if the switch is intercepted.
	if math.Abs(side) > 5 {
		offset := -math.Copysign(1, side)
		shield := slot
		merit := math.Inf(-1)
		for _, dy := range [...]float64{0, 2.8, 5.6} {
			dst := shield.Add(Vec{0, dy * offset}).Field(.7)
			lane, _ := m.corridor(s, at, dst)
			gap := m.chaseBall(1-s, dst).arrival
			travel := q.arrivalAt(dst, .85, m.Tick)
			t := dst.Sub(at).Len() / (6 + .79*dst.Sub(at).Len())
			safety := clamp(gap-max(t, travel), -.6, 1)
			value := min(2.3, lane) + safety - .18*travel - dy*(.14+.26*clamp((.80-margin), 0, 1))
			if value > merit {
				merit, slot = value, dst
			}
		}
	}
	if _, d := m.nearest(s, slot, who, false); d < 2.5 {
		return
	}
	q.Target = q.Target.Add(slot.Sub(q.Target).Times(need * (.60 + .35*q.Read))).Field(.5)
}

// Recognise a recent change of possession from observations only. Passes
// by the side which regained the ball do not reset the race to recover.
func (m *Match) justLost(s int) bool {
	for n := len(m.Events) - 1; n >= 0 && m.Tick-m.Events[n].Tick <= 3*Hz; n-- {
		e := m.Events[n]
		if e.Restart != "" {
			return false
		}
		switch e.Kind {
		case "intercept", "tackle":
			return e.Side != s
		case "pass", "receive", "chip", "cross", "header", "miscontrol":
			if e.Side == s {
				return false
			}
		case "shot", "save", "block", "foul", "offside", "corner", "goal", "throw", "goal_kick", "end", "half":
			return false
		}
	}
	return false
}

// The player reaching the ball first delays play. A second player can
// still be goal-side of the next touch even if behind the current ball.
func (m *Match) recoverCentre(s, first, screen int, depth float64) {
	if depth > 30 || depth < 3 || first < 0 || screen >= 0 || !m.justLost(s) {
		return
	}
	b := &m.Ball
	p := &m.Players[first]
	goal := m.spot(s, 0, Width/2)
	next := b.P.Add(b.V.Times(.32)).Field(.4)
	axis := goal.Sub(next).Unit()
	at := next.Add(axis.Times(clamp(depth*.24, 1.4, 4.5)))
	if math.Abs(next.Y-Width/2) > 6 {
		// On a wide regain deny the pass across goal, not the touchline.
		at.Y = Width/2 + math.Copysign(3.4, next.Y-Width/2)
	}
	who, best := -1, 1.6
	for k, i := range m.Teams[s].Slots {
		if i < 0 || i == first || k == 0 {
			continue
		}
		q := &m.Players[i]
		if q.Busy > m.Tick+6 {
			continue
		}
		if q.Mark > 0 {
			man := &m.Players[q.Mark-1]
			if man.P.Sub(at).Size2() > 9 && man.P.Sub(goal).Len() < next.Sub(goal).Len()+1.5 && man.P.Sub(q.P).Size2() < 14 {
				continue
			}
		}
		t := q.arrivalAt(at, .7, m.Tick)
		if t < best {
			who, best = i, t
		}
	}
	if who < 0 {
		return
	}
	q := &m.Players[who]
	if p.arrivalAt(next, .89, m.Tick) > .9 && best > .95 {
		return
	}
	q.Target = at.Field(.4)
	if q.P.Sub(at).Size2() > 4 {
		q.RunUntil = m.Tick + 4
	}
}
