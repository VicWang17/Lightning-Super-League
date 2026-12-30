package pitch

import "math"

// On a broken attack, react to the ball changing feet. The player who
// can delay the carrier and the player covering a cut-back are distinct.
// During the next pass use its visible direction, not the intended man.
func (m *Match) guardLoss() {
	b := &m.Ball
	if m.Restart != nil || b.Last < 0 || b.isShot() {
		return
	}
	s := 1 - m.Players[b.Last].Side
	depth := m.attacking(s, b.P.X)
	if depth > 30 {
		return
	}
	stolen := b.Gather != nil && b.Gather.From >= 0 && m.Players[b.Gather.From].Side == s
	if !stolen && !m.justLost(s) {
		return
	}
	goal := m.spot(s, 0, Width/2)
	// The ball is decelerating under the intercepting player's foot.
	// Do not extrapolate the velocity of a fast inward stroke.
	vel := b.V
	if b.Gather != nil {
		vel = m.Players[b.Last].V
	}
	next := b.P.Add(vel.Times(.26)).Field(.25)
	axis := goal.Sub(next).Unit()
	hold := next.Add(axis.Times(min(1.25, depth*.35)))
	race := m.chaseBall(s, next)
	if race.first < 0 {
		return
	}
	chaser := &m.Players[race.first]
	if b.Owner >= 0 || stolen {
		// A reachable ball can be challenged. From the wrong side
		// recover on the inside shoulder and stay between man and goal.
		if race.arrival < .38 {
			hold = next.Add(axis.Times(.38))
		}
		chaser.Target = hold.Field(.2)
		if race.arrival > .38 {
			chaser.RunUntil = m.Tick + 4
		}
	}
	// Once the pass has left the foot, trackDelivery and recoverFlight
	// own the next contest. Pulling their interceptor off it opens the lane.
	if !stolen && b.Owner < 0 {
		return
	}
	// Reserve the second run for an open lane. As soon as there is
	// goal-side cover, leave the normal screen and assignments in place.
	for k, i := range m.Teams[s].Slots {
		if k == 0 || i < 0 || i == race.first {
			continue
		}
		q := &m.Players[i]
		ahead := q.P.Sub(next)
		if ahead.Dot(axis) > 0 && ahead.Dot(axis) < goal.Sub(next).Len() &&
			math.Abs(ahead.X*axis.Y-ahead.Y*axis.X) < 2 {
			return
		}
	}
	// Guard the near shooting lane or the return across a wide break.
	at := next.Add(axis.Times(min(3, depth*.43)))
	if math.Abs(next.Y-Width/2) > 5 {
		at = m.spot(s, clamp(.7*depth, 2, 8), Width/2+math.Copysign(3.1, next.Y-Width/2))
	}
	// Choose a goal-side shoulder for the most exposed central runner.
	threat := math.Inf(1)
	for k, j := range m.Teams[1-s].Slots {
		if k == 0 || j < 0 || j == b.Last {
			continue
		}
		q := &m.Players[j]
		spot := q.P.Add(q.V.Times(.38))
		if math.Abs(spot.Y-Width/2) > 6.5 || m.attacking(s, spot.X) > min(12, depth+4) {
			continue
		}
		time := spot.Sub(next).Len() / 14
		danger := time + .08*spot.Sub(goal).Len()
		if danger >= threat {
			continue
		}
		threat = danger
		at = spot.Add(goal.Sub(spot).Unit().Times(.92)).Add(next.Sub(spot).Unit().Times(.55))
	}
	who, best := -1, math.Inf(1)
	for k, i := range m.Teams[s].Slots {
		if k == 0 || i < 0 || i == race.first {
			continue
		}
		p := &m.Players[i]
		if p.Busy > m.Tick || p.Mark > 0 && p.Mark-1 != b.Last && m.Players[p.Mark-1].active() {
			continue
		}
		cost := p.arrivalAt(at, .64, m.Tick)
		if cost < best {
			who, best = i, cost
		}
	}
	if who < 0 {
		return
	}
	p := &m.Players[who]
	p.Target = at.Field(.4)
	if best > .3 {
		p.RunUntil = m.Tick + 4
	}
}
