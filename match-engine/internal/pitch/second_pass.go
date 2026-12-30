package pitch

import "math"

// Price the next pass in seconds of usable space. The first ball
// is still travelling. Forecast the receiver's body orientation and
// the defender's run, then test BOTH sides of the second flight.
// The planned receiver never learns which candidate won this scan.
func (m *Match) exitTime(from, via int, r delivery, w passWindow) float64 {
	p, q := &m.Players[from], &m.Players[via]
	s := q.Side
	back := m.Ball.P.Sub(r.point).Unit()
	look := turnToward(q.Facing, back.Add(Vec{.66 * m.SideSign(s), 0}).Add(q.V.Unit().Times(.42)).Unit(), (.27+.12*q.Vision)*w.flight*Hz)
	best := -.36
	for k, j := range m.Teams[s].Slots {
		if k == 0 || j < 0 || j == from || j == via {
			continue
		}
		v := &m.Players[j]
		if v.Busy > m.Tick+int(w.flight*Hz) || m.attacking(s, v.P.X) > m.lineAt(s)+.18 {
			continue
		}
		point := v.P.Add(v.V.Times(min(.55, w.flight+.18))).Field(.4)
		d := point.Sub(r.point)
		if d.Size2() < 3.5*3.5 || d.Size2() > 18*18 || d.X*m.SideSign(s) < -3 {
			continue
		}
		// A blind-side runner requires a turn. A checked shoulder
		// permits a quicker pass but does not widen a blocked lane.
		angle := math.Acos(clamp(look.Dot(d.Unit()), -1, 1))
		plant := .30 - .14*q.Touch + .17*q.Load + max(0, angle-.8)*Step/(.20+.12*q.Touch)
		if w.receive < plant || q.arrivalAt(r.point, .8, m.Tick) > w.flight+.07 {
			continue
		}
		pace := 15.1 + 5.7*q.Pass
		next := m.passingWindow(q, v, r.point, delivery{point, pace, min(pace, 6+.79*d.Len())})
		slack := min(w.receive-plant, next.lane-w.flight-plant, next.receive-w.flight-plant)
		if slack < -.36 {
			continue
		}
		best = max(best, min(.48, slack)+.08*clamp(d.X*m.SideSign(s)/5, 0, 1))
	}
	// The ball can also be taken into space. Check the forward stride,
	// not merely the distance to the nearest defender at reception.
	if !q.keeper() {
		stride := r.point.Add(Vec{1.8 * m.SideSign(s), clamp(q.V.Y*.35, -1, 1)}).Field(.5)
		turn := .15 * (1 - look.X*m.SideSign(s))
		time := max(q.arrivalAt(stride, .45, m.Tick), w.flight+turn+.37)
		best = max(best, min(.38, w.receive-turn-.15, m.chaseBall(1-s, stride).arrival-time))
	}
	return best * (.45 + .55*p.Vision)
}

// A hurried pass to a well-screened player still has value if he can
// take a step or play away. Once the first touch is secure the extra
// seconds gained by simply retreating have diminishing returns.
func (m *Match) buildExit(i, j int, r delivery, w passWindow, lane, room float64) float64 {
	p := &m.Players[i]
	d := r.point.Sub(m.Ball.P)
	turn := math.Acos(clamp(p.Facing.Dot(d.Unit()), -1, 1))
	next := m.exitTime(i, j, r, w)
	delay := max(0, turn-.8) * Step / (.2 + .12*p.Touch)
	return min(.46, room) + min(.36, lane) - .21*w.flight + .024*d.X*m.SideSign(p.Side) + next - delay
}
