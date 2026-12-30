package pitch

import "math"

// A cancelled swing leaves the support foot across the running line.
// The next release needs weight back over the ball. At rest with the ball
// in front, a short adjustment is enough. No immunity from a tackle.
func (m *Match) replant(p *Player) {
	b := &m.Ball
	side := Vec{-p.Facing.Y, p.Facing.X}
	lateral := math.Abs(p.V.Dot(side))
	wrong := max(0, -p.V.Dot(p.Facing))
	reach := max(0, .33-b.P.Sub(p.P).Dot(p.Facing))
	settle := (.16 + .035*lateral + .025*wrong - .075*p.Touch) / p.power()
	b.PlantUntil = m.Tick + int(math.Ceil((settle+reach/(2.5+2*p.Touch))*Hz))
}

// Both selecting and executing a turn use the same physical vetoes.
// Orientation and availability are checked at the time of the strike.
func (m *Match) closedTurn(p *Player, delta Vec, w passWindow) bool {
	return w.lane < -.16 || w.receive < -.25 || m.closeBlock(p.Side, m.Ball.P, delta) > 1
}

// The static window can be gone by the time the hips have turned.
// Evaluate the risk before starting the turn. A ball to an already
// visible shoulder has no extra penalty.
func (m *Match) pivotRisk(p, q *Player, d delivery, w passWindow) float64 {
	b := &m.Ball
	if m.attacking(p.Side, b.P.X) < 2*Length/3 || p.keeper() {
		return 0
	}
	delta := d.point.Sub(b.P)
	angle := math.Acos(clamp(p.Facing.Dot(delta.Unit()), -1, 1)) - (1.17 + .38*p.Pass)
	if angle <= 0 {
		return 0
	}
	dt := math.Ceil(angle/(.20+.12*p.Touch)) * Step
	gate := min(w.lane+.16, w.receive+.25)
	// An option that would already be aborted has no valid release
	// to rank. A tight but still playable lane keeps its graded risk.
	if m.closedTurn(p, delta, w) || q.Busy > m.Tick+int(math.Round(dt*Hz)) || m.attacking(p.Side, q.P.X) > m.lineAt(p.Side)+.18 {
		return math.Inf(1)
	}
	pressure := m.chaseBall(1-p.Side, b.P.Add(p.V.Times(dt))).arrival
	return clamp((dt-min(pressure, gate))/.24, 0, 1) * (.5 + .5*p.Vision)
}

// Read the carrier's exposed foot, not his pending pass. When screened,
// close around the nearer hip, keeping the inside route to goal covered.
// A defender arriving from in front shouldn't dive past a protected ball.
func (m *Match) pressHip(s, first int, point Vec) Vec {
	if first < 0 {
		return point
	}
	b := &m.Ball
	p, q := &m.Players[first], &m.Players[b.Owner]
	if p.Busy > m.Tick || q.keeper() {
		return point
	}
	gap := p.P.Sub(b.P)
	if gap.Size2() > 5*5 {
		return point
	}
	axis := m.spot(s, 0, Width/2).Sub(b.P).Unit()
	cross := Vec{-axis.Y, axis.X}
	across := q.Facing.Dot(cross)
	turn := clamp((.9-q.Facing.Dot(axis))/.7, 0, 1)
	if turn == 0 {
		return point
	}
	dt := clamp(p.arrivalAt(b.P, .89, m.Tick), .06, .26)
	foot := b.P.Add(q.V.Times(dt))
	ahead := gap.Unit().Dot(q.Facing)
	step := .32
	if ahead < -.35 {
		// Approach from the visible side, don't aim through the torso.
		step = .55
		offset := gap.Dot(cross)
		if math.Abs(offset) < .12 {
			offset = across
		}
		foot = foot.Add(cross.Times(math.Copysign(.43, offset)))
	}
	aim := foot.Add(axis.Times(step))
	return point.Add(aim.Sub(point).Times(turn)).Field(.2)
}

// During a pivot a busy or screened first marker may have no access
// while the other shoulder is exposed. Only players in actual reach can
// challenge. Keep the existing challenge cadence and duel resolution.
func (m *Match) freeFoot(i, nearest int, dist float64) (int, float64) {
	b := &m.Ball
	if b.PlantUntil == 0 && (b.Plan == nil || !b.Plan.Turning) {
		return nearest, dist
	}
	p := &m.Players[i]
	best := -1
	margin := math.Inf(1)
	for _, j := range m.Teams[1-p.Side].Slots {
		if j < 0 || m.Players[j].Busy > m.Tick {
			continue
		}
		q := &m.Players[j]
		delta := q.P.Sub(b.P)
		d := delta.Len()
		if d >= m.challengeReach(j, b.P) || m.jockey(j, i, d) {
			continue
		}
		if !q.keeper() {
			t := clamp(p.P.Sub(b.P).Dot(delta)/max(.01, d*d), 0, 1)
			if t > 0 && t < 1 && p.P.Sub(b.P).Sub(delta.Times(t)).Len() < .19 {
				continue
			}
		}
		if d < margin {
			best, margin = j, d
		}
	}
	return best, margin
}
