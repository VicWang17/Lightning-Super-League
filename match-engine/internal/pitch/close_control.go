package pitch

import "math"

// Resolve the stride in the runner's frame. At high speed the outside
// foot has to take the braking load before it can push across the old line.
// At walking pace either leg can be planted underneath the body.
func (p *Player) cutStep(desired Vec, budget float64) Vec {
	if p.Load > 0 {
		budget *= 1 - .48*p.Load
	}
	dv := desired.Sub(p.V)
	speed := p.V.Len()
	if speed < .55 || dv.Size2() < 1e-10 {
		return dv.Limit(budget)
	}
	axis := p.V.Times(1 / speed)
	side := Vec{-axis.Y, axis.X}
	across := dv.Dot(side)
	brake := max(0, -dv.Dot(axis))
	running := clamp((speed-.55)/(p.top()-.55), 0, 1)
	load := running * (1 - p.balance(math.Copysign(1, across)))
	// Braking and lateral impulse share a single acceleration budget.
	// On a sharp cut, arrest momentum first, then drive off the plant.
	grip := 1 - (.36*load + .42*running*min(1, brake/speed))
	dv = dv.Sub(side.Times(across * (1 - grip)))
	return dv.Limit(budget * (1 - .24*load*min(1, brake/speed)))
}

// A defender can backpedal watching the ball at low speed. When running
// through a challenge the hips must come around before the next stretch.
func (m *Match) duelStep(p *Player, i int) bool {
	b := &m.Ball
	if p.keeper() || m.Restart != nil || b.Last < 0 {
		return false
	}
	if i == b.Owner || b.Flight == "push" && i == b.Last {
		return true
	}
	if m.regroups() && (p.Load > 0 || b.secondBall() && b.P.Sub(p.P).Size2() < 25) {
		return true
	}
	return (b.Owner >= 0 || b.Flight == "push" || b.Gather != nil) && p.Side != m.Players[b.Last].Side && b.P.Sub(p.P).Size2() < 36
}

func (p *Player) trackStep(toBall Vec) Vec {
	run := clamp(p.V.Len()/p.top(), 0, 1)
	look := toBall.Unit().Times(1 - run).Add(p.V.Unit().Times(run))
	return turnToward(p.Facing, look, (.28+.12*p.Read)*(1-.55*run))
}

// Pressure in front limits the length of a controlled stride. A beaten
// marker behind the player cannot force a stop just by being close.
func (m *Match) runningRoom(p *Player, dir Vec) float64 {
	room := 1.
	for _, j := range m.Teams[1-p.Side].Slots {
		if j < 0 {
			continue
		}
		q := &m.Players[j]
		d := q.P.Sub(p.P)
		if d.Size2() > 49 {
			continue
		}
		at := d.Add(q.V.Times(.27))
		forward := at.Dot(dir)
		if forward < -.3 {
			continue
		}
		width := math.Abs(at.X*dir.Y - at.Y*dir.X)
		room = min(room, max(clamp((width-.7)/1.35, 0, 1), clamp((forward-1.1)/4, 0, 1)))
	}
	return room
}

func (m *Match) controlPace(p *Player, dir Vec, base float64) float64 {
	if dir.Size2() < .1 {
		return base
	}
	// A knock-on has already bought a running start. Carry that speed
	// through the return touch while the following steps remain open.
	// A stationary dribble has to create its own space before accelerating.
	b := &m.Ball
	if b.Owner < 0 || b.Plan != nil || b.PlantUntil > m.Tick || m.Tick-b.Launched > Hz {
		return base
	}
	recovered := false
	for k := len(m.Events) - 1; k >= 0 && m.Events[k].Tick >= b.Launched; k-- {
		e := m.Events[k]
		if e.Tick == b.Launched && e.Kind == "receive" && e.Flight == "push" && e.Actor == b.Owner && e.Other == b.Owner {
			recovered = true
			break
		}
	}
	if !recovered {
		return base
	}
	speed := p.V.Dot(dir)
	if speed <= 0 {
		return base
	}
	room := m.runningRoom(p, dir)
	hips := clamp((p.Facing.Dot(dir)-.35)/.65, 0, 1)
	// Beyond the first free strides the player must shorten the touch
	// again, or make another knock-on that anyone can intercept.
	time := float64(m.Tick-b.Launched) * Step
	step := 1 / (1.65 + 2.5*min(1, p.V.Len()/p.top()))
	opening := clamp((3*step-time)/step, 0, 1) * room * hips
	limit := min(p.top(), speed+step*p.acceleration()*(.5+.5*p.Dribble))
	return base + max(0, limit-base)*opening
}

// Select the outside of the body under pressure. The ball travels around
// the hip over successive ticks, not across the player's centre. The step
// impulse is followed by a shorter ball-to-foot gap as the body catches up.
func (m *Match) carryTouch(i int, face, previous Vec) (Vec, Vec) {
	p, b := &m.Players[i], &m.Ball
	speed := clamp(p.V.Len()/p.top(), 0, 1)
	dir := face.Add(p.V.Unit().Times(speed)).Unit()
	if dir.Size2() < .1 {
		dir = face
	}
	side := Vec{-dir.Y, dir.X}
	phase := p.FootPhase - math.Floor(p.FootPhase)
	foot := 1.
	if p.FootPhase >= 1 {
		foot = -1
	}
	// Contact occurs early in each step, then the player closes the gap.
	swing := min(phase/.26, (1-phase)/.74)
	length := .32 + .12*speed*swing
	aim := dir.Add(side.Times(foot * (.10 + .12*speed) * swing)).Unit()
	if j, gap := m.nearest(1-p.Side, p.P, -1, false); j >= 0 && gap < 2.6 {
		q := &m.Players[j]
		to := q.P.Add(q.V.Times(.12)).Sub(p.P).Unit()
		away := -to.Dot(side)
		pressure := clamp((2.6-gap)/1.7, 0, 1)
		// Leave room to escape round a square marker; protect the far
		// foot against a shoulder challenge. A turn to pass takes priority.
		if b.Plan == nil {
			leverage := pressure * (.65 + .45*p.Strength + .30*p.Dribble) * (1 - speed*speed)
			aim = aim.Add(side.Times(away * leverage)).Sub(dir.Times(.30 * pressure * to.Dot(dir))).Unit()
			length -= pressure * .046 * (1 - speed)
		}
	}
	offset := b.P.Sub(previous)
	step := (2.5 + 2*p.Touch) * Step
	if offset.Size2() > .04 {
		aim = turnToward(offset.Unit(), aim, step/max(.25, offset.Len()))
	}
	// Between contacts let the ball roll in world space. Take another
	// touch when the foot swings through or the runner would overtake it.
	// A correction is bounded by foot speed even at a change of direction.
	flight := b.P.Add(b.V.Times(Step))
	drift := flight.Sub(p.P)
	desired := aim.Times(length)
	if phase > .26 && drift.Size2() > .24*.24 && drift.Size2() < .445*.445 &&
		drift.Dot(aim) > .23 && drift.Sub(desired).Size2() < .12*.12 && b.Z <= Radius+.036 {
		return flight.Field(.02), b.V.Times(1 - .17*Step)
	}
	next := offset.Add(desired.Sub(offset).Limit(step)).Limit(.446)
	point := p.P.Add(next).Field(.02)
	// Body separation is a constraint correction, not an extra kick.
	velocity := p.V.Add(point.Sub(p.P).Sub(offset).Times(1 / Step))
	return point, velocity
}

// Outside a pivot as well, an attempted tackle needs a path to the ball.
// The effective leg extension depends on loading and on which shoulder
// is exposed. Keep the torso out of the segment from challenger to ball.
func (m *Match) openTackle(i int) (int, float64) {
	p, b := &m.Players[i], &m.Ball
	who, best := -1, math.Inf(1)
	for _, j := range m.Teams[1-p.Side].Slots {
		if j < 0 {
			continue
		}
		q := &m.Players[j]
		d := q.P.Sub(b.P)
		if d.Size2() >= 2.8 || q.Busy > m.Tick {
			continue
		}
		gap := d.Len()
		if gap >= best || gap >= m.challengeReach(j, b.P) {
			continue
		}
		if !q.keeper() {
			rel := p.P.Sub(b.P)
			u := rel.Dot(d) / max(.01, d.Size2())
			if u > 0 && u < 1 && rel.Sub(d.Times(u)).Size2() < .19*.19 {
				continue
			}
			toward := d.Unit().Times(-1)
			load := q.balance(q.Facing.X*toward.Y - q.Facing.Y*toward.X)
			if gap > .45+.44*load*(.75+.25*q.Facing.Dot(toward)) {
				continue
			}
		}
		if !m.jockey(j, i, gap) {
			who, best = j, gap
		}
	}
	return who, best
}

// A touch goes far enough to round the opponent, but the next foot must
// be able to reach it. Project the next two steps using the same braking
// budget as live movement, including the cost of the lateral cut.
func (m *Match) knockLine(p, marker *Player, dy, skill float64) (Vec, float64, float64) {
	origin := m.Ball.P
	sign := m.SideSign(p.Side)
	shoulder := marker.P.Sub(origin).Add(marker.V.Times(.18))
	width := clamp(1.28+dy*shoulder.Y, .55, 2.5)
	aim := Vec{sign, dy * clamp(width/max(.8, sign*shoulder.X), .20, 1.28)}.Unit()
	ahead := aim.Dot(p.V)
	cadence := 1.65 + 2.5*clamp(p.V.Len()/p.top(), 0, 1)
	// Do not kick past the covering player. A more open lane allows a
	// longer second step, and a poor plant shortens the reachable line.
	room := m.runningRoom(p, aim)
	balance := p.balance(sign * dy)
	// Cadence rises during a run-up. Integrate to the intended step
	// count instead of giving a slow start two full walking strides
	// at sprint acceleration. Only the estimate advances the feet here.
	steps := 1.55 + .55*room + .32*skill
	travel, t := Vec{}, 0.
	runner := *p
	for steps > 0 && t < .88 {
		dt := min(Step, steps/cadence, .88-t)
		dv := runner.cutStep(aim.Times(p.top()), dt*runner.acceleration())
		travel = travel.Add(runner.V.Add(dv.Times(.5)).Times(dt))
		runner.V = runner.V.Add(dv)
		t += dt
		steps -= dt * cadence
		if dt < Step {
			break
		}
		runner.stepFeet(false)
		cadence = 1.65 + 2.5*min(1, runner.V.Len()/runner.top())
	}
	length := travel.Dot(aim) + .36 - origin.Sub(p.P).Dot(aim)
	length = clamp(length*(.84+.16*balance), 1.25, 5.5)
	end := origin.Add(aim.Times(length))
	dt := p.arrivalAt(end, .44, m.Tick)
	if ahead < .5 || dt > 1 || dt < .28 || end != end.Field(.8) {
		return Vec{}, 0, 0
	}
	return aim, length, dt
}

// Estimate the segment available to stop an escaped ball. A marker
// already moving across the runner cannot plant and stretch instantly.
func (m *Match) pokingDistance(p *Player, rel Vec, age float64) float64 {
	to := rel.Unit()
	load := p.balance(p.Facing.X*to.Y-p.Facing.Y*to.X) * (1 - .55*p.Load)
	facing := clamp(.5+.5*p.Facing.Dot(to), 0, 1)
	ready := clamp((age-.05)/(.30-.12*p.Read), 0, 1)
	return .45 + (.28+.30*p.Steal+.08*p.Skills["拦截专家"])*ready*load*facing
}

// Approach the visible hip, not through the shielding player's centre.
// The engaged defender can keep moving across the ball on the goal side
// rather than planting beyond it and having to reverse at full speed.
func (m *Match) containCarrier(p *Player) {
	b := &m.Ball
	j, gap := m.nearest(1-p.Side, b.P, -1, false)
	if j < 0 || gap > 3.8 {
		return
	}
	q := &m.Players[j]
	if q.Busy > m.Tick || q.Target.Sub(b.P).Size2() > 9 {
		return
	}
	toward := b.P.Sub(q.P).Unit()
	along := q.V.Sub(p.V).Dot(toward)
	body := p.P.Sub(q.P)
	// Aim at the unprotected side only if the carrier screens our foot.
	// Project the runner over our approach, never through the defender.
	lead := clamp(q.arrivalAt(b.P, .70, m.Tick), Step, .27)
	cross := Vec{-toward.Y, toward.X}
	projection := body.Dot(toward)
	path := b.P.Add(p.V.Times(lead))
	if projection > 0 && projection < gap && math.Abs(body.Dot(cross)) < .37 {
		outside := -body.Dot(cross)
		if math.Abs(outside) < .08 {
			outside = p.V.Dot(cross)
		}
		path = path.Add(cross.Times(math.Copysign(.53, outside)))
	} else if along > 0 && gap < .75+along*along/(2*q.acceleration()) {
		// The attacker supplies some of the closing speed. Only brake
		// our own momentum. Do not back away from a reachable touch.
		brake := max(0, q.V.Dot(toward))
		room := gap + min(0, p.V.Dot(toward))*lead
		if brake < .1 || room <= .55 {
			return
		}
		path = path.Sub(toward.Times(min(room-.55, brake*brake/(2*q.acceleration()))))
	} else {
		return
	}
	q.Target = path.Field(.2)
}
