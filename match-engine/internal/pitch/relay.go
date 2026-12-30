package pitch

import "math"

// Compare the arrival at a prospective third touch to the time needed for
// BOTH passes. The first receiver still has to see the new runner.
func (m *Match) supportMargin(via, j int, at, point Vec, eta float64) float64 {
	p, q := &m.Players[via], &m.Players[j]
	if !q.active() || q.Busy > m.Tick || m.attacking(p.Side, q.P.X) > m.lineAt(p.Side)+.18 {
		return -10
	}
	d := point.Sub(at).Len()
	pace := 15.1 + 5.7*p.Pass
	w := m.passingWindow(p, q, at, delivery{point, pace, min(pace, 6+.79*d)})
	plant := .32 - .14*p.Touch
	meet := eta + plant + w.flight
	window := min(w.lane, w.receive) - eta - plant
	return min(window, meet-q.arrivalAt(point, .74, m.Tick))
}

func (m *Match) relayChange(c *ShoulderCheck, at Vec, eta float64) {
	if eta < .18 || m.Tick-c.Started < 4 {
		return
	}
	old := m.supportMargin(c.Via, c.Third, at, c.Point, eta)
	if old >= -.1 {
		return
	}
	j, point := m.otherOutlet(c.From, c.Via, at, eta, c.Third)
	if j < 0 {
		return
	}
	margin := m.supportMargin(c.Via, j, at, point, eta)
	if margin < -.04 || margin < old+.19 {
		return
	}
	// No transfer of recognition across players. The receiving player
	// must make his own fresh observation before a first-time release.
	c.Third, c.Point, c.Started, c.Seen = j, point, m.Tick, 0
}

// Offer a diagonal on the inside of a wide receiver. On a slow switch
// there is time to move before the ball arrives. Do not abandon the last
// screen or cut across an existing shoulder check.
func (m *Match) insideAngle(s, via, from, anchor int, at Vec, eta float64) {
	if via < 0 || m.Players[via].keeper() || math.Abs(at.Y-Width/2) < 8 || m.attacking(s, at.X) > Length-13 || m.Ball.Check != nil || m.Ball.Plan != nil {
		return
	}
	aim := math.Copysign(1, Width/2-at.Y)
	p := &m.Players[via]
	if m.chaseBall(1-s, at).arrival > eta+1.55 && math.Abs(at.Y-Width/2) < 12 {
		return
	}
	best, j, point := 0., -1, Vec{}
	line, sign := m.lineAt(s), m.SideSign(s)
	for k, i := range m.Teams[s].Slots {
		if k == 0 || i < 0 || i == via || i == from || i == anchor {
			continue
		}
		q := &m.Players[i]
		r, _, _ := role(m.Teams[s].Shape, k)
		if r == 1 || q.RunUntil > m.Tick || q.Busy > m.Tick || q.P.Sub(at).Size2() > 16*16 {
			continue
		}
		covered := m.screenedBehind(s, i, via, at)
		for _, x := range [...]float64{4, 1, -3} {
			// Checking back from ahead of the ball adds a screen. A
			// runner already protecting the centre must have relief.
			if !covered && (x > 0 || (q.P.X-at.X)*sign < 0) {
				continue
			}
			dest := at.Add(Vec{sign * x, aim * 6.5}).Field(.9)
			if m.attacking(s, dest.X) > line-.45 || q.P.Sub(dest).Len() > 6+eta*3 {
				continue
			}
			if _, near := m.nearest(s, dest, i, false); near < 3 {
				continue
			}
			lane, _ := m.corridor(s, at, dest)
			if lane < 1.3 {
				continue
			}
			dist := dest.Sub(at).Len()
			meet := eta + .32 + dist/min(15.1+5.7*p.Pass, 6+.79*dist)
			arrival := q.arrivalAt(dest, .76, m.Tick)
			if arrival > meet {
				continue
			}
			spare := m.chaseBall(1-s, dest).arrival - meet
			if spare < -.1 {
				continue
			}
			score := min(1, spare) + .3*min(3, lane) + .09*x - .52*arrival
			if score > best {
				j, point, best = i, dest, score
			}
		}
	}
	if j >= 0 {
		m.Players[j].Target = point
	}
}

// A wide pass only gains time if the receiver can get there before
// the block slides across. A viable inside return or the option to run
// beyond the pressing line makes the reception useful.
func (m *Match) switchValue(p, q *Player, d delivery, w passWindow, lob bool) float64 {
	b := &m.Ball
	a, c := b.P.Y-Width/2, d.point.Y-Width/2
	if a*c >= 0 || math.Abs(a-c) < 13 || math.Abs(c) < 5 || q.keeper() || m.attacking(p.Side, b.P.X) > Length-16 {
		return 0
	}
	room := m.chaseBall(1-p.Side, b.P).arrival
	turn := 1 - p.Facing.Dot(d.point.Sub(b.P).Unit())
	prep := .11 + .14*turn + .11*boolf(lob)
	// Interception on the first leg is already priced by distribution.
	// A narrow lane discounts a possible benefit, it is not billed twice.
	clear := clamp((w.lane+.07)/.32, 0, 1)
	spare := w.receive - (.3 - .15*q.Touch)
	release := room - prep
	gain := d.point.Add(Vec{m.SideSign(p.Side) * 3, math.Copysign(1, -c)}).Field(.7)
	run := m.chaseBall(1-p.Side, gain).arrival - w.flight - .32
	outlet := -1.
	for k, i := range m.Teams[p.Side].Slots {
		if k == 0 || i < 0 {
			continue
		}
		r := &m.Players[i]
		if r == p || r == q || r.Busy > m.Tick {
			continue
		}
		at := r.P.Add(r.V.Times(min(.54, w.flight)))
		delta := at.Sub(d.point)
		if delta.Size2() < 12 || delta.Size2() > 13*13 || delta.Y*c >= 0 || math.Abs(at.Y-Width/2) > math.Abs(c)-1 {
			continue
		}
		lane, _ := m.corridor(p.Side, d.point, at)
		outlet = max(outlet, min(lane-1.3, m.chaseBall(1-p.Side, at).arrival-w.flight-.55))
	}
	time := min(release, spare, max(run, outlet))
	if time > 0 {
		time *= clear
	} else if max(run, outlet) >= 0 {
		// A square release may be necessary when trapped. Price the
		// extra preparation only when the strike is actually across him.
		time = max(time, min(0, release)*turn*.5)
	}
	return clamp(time/.4, -1, 1) * (.5 + .75*p.Vision)
}
