package pitch

import "math"

// In-step incident, in units of one simulation step. Computed from the
// uncorrected movement, before separation resolves overlapping bodies.
type impactCall struct {
	offender, victim int
	at               float64
	spot             Vec
	reason           string
}

func (m *Match) whistle(c impactCall) {
	s := m.Players[c.offender].Side
	m.awardContact(c.offender, c.victim, float64(m.Teams[s].Current[aggression]), c.spot, c.reason)
}

func (b *Ball) secondBall() bool {
	return b.Owner < 0 && b.Z < .55 && (b.Flight == "loose" || b.Scramble != nil)
}

func (m *Match) contactCall(start *positions) impactCall {
	b := &m.Ball
	best := impactCall{at: 2}
	if b.Owner >= 0 {
		if m.Players[b.Owner].keeper() {
			return best
		}
		for k, i := range m.Teams[1-m.Players[b.Owner].Side].Slots {
			if k > 0 && i >= 0 {
				m.bodyRisk(start, i, b.Owner, false, &best)
			}
		}
	} else if b.secondBall() {
		for k, i := range m.Teams[0].Slots {
			if k == 0 || i < 0 || start[i].Sub(b.P).Size2() > 4 {
				continue
			}
			for l, j := range m.Teams[1].Slots {
				if l == 0 || j < 0 || start[j].Sub(b.P).Size2() > 4 {
					continue
				}
				m.bodyRisk(start, i, j, true, &best)
			}
		}
	}
	return best
}
func (m *Match) bodyRisk(start *positions, i, j int, loose bool, best *impactCall) {
	a, b := &m.Players[i], &m.Players[j]
	d := start[j].Sub(start[i])
	if d.Size2() > 2.56 || d.Size2() < .58*.58 {
		return
	}
	va, vb := a.P.Sub(start[i]), b.P.Sub(start[j])
	approach := va.Sub(vb)
	if approach.Dot(d) <= 0 {
		return
	}
	u, _, hit := disk(d, approach.Times(-1), .59)
	if !hit || u >= best.at {
		return
	}
	axis := d.Sub(approach.Times(u)).Unit()
	pa, pb := start[i].Add(va.Times(u)), start[j].Add(vb.Times(u))
	toward, other := va.Dot(axis)/Step, -vb.Dot(axis)/Step
	reason := "charge"
	if loose {
		// Do not give the last toucher priority in an unowned contest.
		ball := m.Ball.P.Add(m.Ball.V.Times(u * Step))
		if math.Max(pa.Sub(ball).Len(), pb.Sub(ball).Len()) > 1.1 {
			return
		}
		if other > toward {
			i, j = j, i
			a, b = b, a
			pa, pb = pb, pa
			axis = axis.Times(-1)
			toward, other = other, toward
		}
		if toward-other < 1 || pa.Sub(ball).Len()+.12 < pb.Sub(ball).Len() {
			return
		}
		reason = "second"
	}
	// A runner hitting a planted defender or a parallel shoulder duel
	// isn't a charge by the defender. Distinguish running through an
	// opponent from sharing a line to the ball.
	if toward < 2.1 || toward-other < .8 {
		return
	}
	back := axis.Dot(b.Facing)
	closing := toward + other
	if back < .38 && a.Facing.Dot(b.Facing) > .55 {
		return
	}
	plant := b.balance(b.Facing.X*axis.Y - b.Facing.Y*axis.X)
	hitSpeed := closing * supportLoad(a, axis) / (supportLoad(a, axis) + supportLoad(b, axis.Times(-1)))
	// Horizontal impulse must exceed the support available over the
	// next planted step. A blind-side impact leaves less time to brace.
	brace := (.36 + .09*plant) * b.acceleration() * (1 - .34*max(0, back))
	if hitSpeed > brace && (back > .38 || toward > 4.1 || m.contestMotion(a)) {
		*best = impactCall{i, j, u, pb, reason}
	}
}

// Compare the defender's committed toe path against the near support
// foot and the current ball. A turn can take the ball out of that path.
func (m *Match) trip(i int, a *Challenge) bool {
	p, q := &m.Players[a.Defender], &m.Players[i]
	reach := .54 + .22*(p.Steal*p.power()+.06*p.Skills["铲球专家"])
	if a.Slide {
		reach += .48
	}
	line := a.Aim.Sub(p.P).Limit(reach)
	if line.Size2() < .16 {
		return false
	}
	stance := Vec{-q.Facing.Y, q.Facing.X}
	boot := q.P.Add(stance.Times(.14 * (1 - 2*math.Abs(q.FootPhase-1))))
	u, _, caught := disk(p.P.Sub(boot), line, .135)
	if !caught {
		return false
	}
	ball, _, touch := disk(p.P.Sub(m.Ball.P), line, Radius+.095)
	if touch && ball <= u {
		return false
	}
	// A brush of a stationary foot is not a trip. Check the relative
	// motion through the standing leg perpendicular to the swing.
	movement := q.V.Sub(p.V)
	crossing := math.Abs(movement.Dot(Vec{-line.Y, line.X}.Unit()))
	if !a.Slide && (u < .24 || crossing < 1.6+.65*q.Strength || q.V.Len() < 1.35) {
		return false
	}
	m.whistle(impactCall{a.Defender, i, 1, boot.Field(.01), "trip"})
	return true
}
