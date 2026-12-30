package pitch

import "math"

// One unit offers short, a different player stretches the last line.
// Plan from the same observation for the whole side. No target written
// here is used as evidence of what an opponent will do.
func (m *Match) support(side int, limit float64) {
	t, b := &m.Teams[side], &m.Ball
	owner := &m.Players[b.Owner]
	t.StepUntil = 0
	sign := m.SideSign(side)
	progress := m.attacking(side, b.P.X)
	open := owner.Facing.X * sign
	run, link, anchor := -1, -1, -1
	best, short, screen := -math.MaxFloat64, -math.MaxFloat64, math.MaxFloat64
	// Select a cover midfielder before considering runs. A lone remaining
	// midfielder may still advance if there are two defenders behind him.
	backs := 0
	for k, j := range t.Slots {
		if k == 0 || j < 0 || j == b.Owner {
			continue
		}
		r, _, _ := role(t.Shape, k)
		p := &m.Players[j]
		if r == 1 && m.attacking(side, p.P.X) < progress+1 {
			backs++
		}
		if r == 2 {
			d := math.Abs(p.P.Y-Width/2) + .5*max(0, m.attacking(side, p.P.X)-progress)
			if d < screen {
				screen, anchor = d, j
			}
		}
	}
	// When the central midfielder carries, do not arbitrarily nominate
	// the left winger to sprint across the full width. With two backs
	// in place the wide midfielders can keep both passing angles.
	if backs >= 2 && (shapes[t.Shape][1] == 1 || screen > Width/4) {
		anchor = -1
	}
	for k, j := range t.Slots {
		if j < 0 {
			continue
		}
		p := &m.Players[j]
		p.Mark = 0
		if k == 0 || j == b.Owner || p.Busy > m.Tick {
			p.RunUntil = 0
			continue
		}
		r, _, _ := role(t.Shape, k)
		if r < 2 || j == anchor {
			p.RunUntil = 0
			continue
		}
		x := m.attacking(side, p.P.X)
		d := p.P.Sub(b.P).Len()
		_, gap := m.nearest(1-side, p.P, -1, false)
		approach := m.runWeight(j, sign, limit)
		// A runner on a defender's shoulder can start across the line. Leave
		// braking room as long as the passer is turned away.
		value := approach + .18*boolf(r == 3) + .26*boolf(p.RunUntil > m.Tick) + .07*float64(t.Current[tempo]-2)
		value += .11*clamp(gap-1, 0, 3) - .08*math.Abs(x-limit+3)
		// An isolated touchline is empty but leaves a runner with half
		// the angles. When the ball is wide, attack the opposite post.
		value -= .055 * max(0, math.Abs(p.P.Y-Width/2)-8)
		if progress > Length-23 && math.Abs(b.P.Y-Width/2) > 8 {
			value += .35 * boolf(r == 3 && math.Abs(p.P.Y-b.P.Y) > 6)
		}
		if x <= limit+.15 && x > progress-2 && d < 30 && progress < Length-8 && open > -.1 && value > best {
			run, best = j, value
		}
	}
	if best < .26 {
		run = -1
	}
	for k, j := range t.Slots {
		if j < 0 || k == 0 || j == b.Owner || j == run {
			continue
		}
		r, _, _ := role(t.Shape, k)
		p := &m.Players[j]
		if r < 2 || p.Busy > m.Tick || j == anchor && backs < 2 {
			continue
		}
		rel := p.P.Sub(b.P)
		val := -math.Abs(rel.Len()-9) - .3*math.Abs(rel.Y) + 2*boolf(r == 3 && run >= 0)
		if val > short {
			link, short = j, val
		}
	}
	var runY float64
	if run >= 0 {
		p := &m.Players[run]
		x := m.attacking(side, p.P.X)
		// Compare both shoulders a few metres beyond the last defender, using
		// actual motion, not the chosen marking assignment.
		y := p.P.Y
		space := -math.MaxFloat64
		for _, dy := range [...]float64{0, -3.8, 3.8} {
			point := m.spot(side, min(x+6, Length-3), p.P.Y+dy).Field(1.2)
			margin := m.chaseBall(1-side, point).arrival - p.arrivalAt(point, .8, m.Tick)
			// Momentum has already been accounted for in arrivalAt. Do
			// not reward continuing toward the touchline every scan.
			width := math.Abs(point.Y - Width/2)
			goalward := clamp((x-28)/23, 0, 1)
			v := clamp(margin, -.85, .85) - (.035+.094*goalward)*width
			v -= .16 * max(0, width-14)
			if math.Abs(b.P.Y-Width/2) > 8 && x > Length-22 {
				post := Width/2 - math.Copysign(2.5, b.P.Y-Width/2)
				v -= .08 * math.Abs(point.Y-post)
			}
			if v > space {
				space, y = v, point.Y
			}
		}
		runY = y
		// Before release, bend the run along the shoulder. Once the ball
		// leaves, pursue() replaces the offside constraint with flight time.
		spare := max(0, p.V.X*sign)
		brake := spare * spare / (2 * p.acceleration())
		room := max(.25, .45+brake*.42)
		xGoal := min(limit-room, Length-2)
		p.Target = m.spot(side, xGoal, y).Field(.5)
		if xGoal-x > 1.25 || math.Abs(y-p.P.Y) > 2 {
			p.RunUntil = m.Tick + 9
		} else if x >= limit {
			p.RunUntil = 0
		}
	}
	for k, j := range t.Slots {
		if k == 0 || j < 0 || j == b.Owner || j == run {
			continue
		}
		r, _, _ := role(t.Shape, k)
		p := &m.Players[j]
		p.RunUntil = 0
		if r < 2 {
			continue
		}
		y := p.Target.Y
		x := m.attacking(side, p.Target.X)
		switch j {
		case anchor:
			// Stay in contact with the carrier, including during buildup.
			x = clamp(progress-8, 9, Length-15)
			// Tuck in from the player's own lane. A wide midfielder
			// filling in for a missing back still has a return route.
			y = Width/2 + .35*(b.P.Y-Width/2) + .36*(p.Target.Y-Width/2)
			if backs < 2 {
				x = max(8, x-3)
			}
			if j != link {
				break
			}
			fallthrough
		case link:
			// Find an angle outside the passing shadow. Two alternatives are
			// evaluated before committing the player to one of them.
			if progress > Length-22 && r == 3 {
				// A forward who has checked short can turn into the near
				// channel when the carrier breaks past the midfield line.
				x = min(Length-5, progress+5)
				y = Width/2 + math.Copysign(3.6, b.P.Y-Width/2)
				if run >= 0 && math.Abs(y-runY) < 4 {
					y = Width - y
				}
				break
			}
			x = clamp(progress+4, 8, Length-6)
			if r == 2 {
				x = clamp(progress-2.5, 7, Length-9)
			}
			if m.attacking(side, p.P.X) > progress+10 {
				x = progress + 7
			}
			value := -math.MaxFloat64
			for _, offset := range [...]float64{-7, 7} {
				point := m.spot(side, min(x, limit-.7), b.P.Y+offset).Field(1)
				if math.Abs(point.Y-b.P.Y) < 3 {
					continue
				}
				lane, _ := m.corridor(side, b.P, point)
				_, gap := m.nearest(1-side, point, -1, false)
				v := min(3, lane) + .6*min(5, gap) - .46*point.Sub(p.P).Len()
				if run >= 0 && math.Abs(runY-point.Y) < 4 {
					v -= 2
				}
				if v > value {
					value, y = v, point.Y
				}
			}
		default:
			if r == 3 && run >= 0 && math.Abs(y-runY) < 5 {
				y += math.Copysign(5, y-runY)
			}
			if r == 2 && progress > Length-15 && math.Abs(p.P.Y-b.P.Y) > 12 {
				x, y = Length-9, Width/2+math.Copysign(5, p.P.Y-Width/2)
			}
		}
		if r == 3 && progress > Length-22 {
			y = clamp(y, Width/2-7, Width/2+7)
			if m.attacking(side, p.P.X) < x-2 {
				p.RunUntil = m.Tick + 5
			}
		}
		p.Target = m.spot(side, min(x, limit-.6), y).Field(1)
		if (j == link || r == 2 && j != anchor) && p.P.Sub(b.P).Size2() < 17*17 && progress < Length-13 {
			m.showForBall(j, limit)
		}
	}
	if m.readsTouch() {
		m.holdFarSide(side, run, anchor, link, limit)
		m.breakPressure(side, run, anchor, link, limit)
		if m.readsPress() {
			if b.Break != nil {
				m.driveLane(b.Owner)
			}
			if b.Break == nil || b.Break.Drive < .25 {
				m.invitePress(b.Owner)
			}
			if m.readsLines() {
				m.secondWave(side, run, anchor, limit)
				if b.Break != nil {
					m.joinAcross(side, run, anchor, link, limit)
				}
			}
			// Keep the outlet through the first controlling stride. Cover
			// assignments and a fresh run behind the line still have priority.
			if c := b.Check; c != nil && c.Third != anchor && c.Third != run && m.Tick-b.Launched < 10 && m.attacking(side, c.Point.X) <= limit-.3 {
				m.Players[c.Third].Target = c.Point
			}
		}
		if m.attacksBox() {
			m.boxRuns(side, b.Owner, anchor, b.P, limit)
			if m.readsDuel() {
				m.outsideBox(side, anchor, limit)
				if m.readsFinal() && progress >= 2*Length/3 {
					m.triangle(side, b.Owner, m.sourceOfTouch(b.Owner), anchor, b.P, 0)
				}
			}
		}
	}
	if m.readsRelay() {
		m.insideAngle(side, b.Owner, m.sourceOfTouch(b.Owner), anchor, b.P, 0)
		if m.readsSpace() {
			m.showAfterPress(side, b.Owner, m.sourceOfTouch(b.Owner), b.P, 0, limit)
			m.trailingRun(side, b.Owner, anchor, b.P, limit)
		}
	}
}

// A pass is no longer tied to its target after launch. A receiver moving
// away from the ball must not be sent to a point behind him simply because
// it would take less time for two players running toward one another.
func (m *Match) pursuitPoint(i int) Vec {
	p, b := &m.Players[i], &m.Ball
	speed := b.V.Len()
	if speed < .3 {
		return b.P.Field(.18)
	}
	unit := b.V.Times(1 / speed)
	rel := p.P.Sub(b.P)
	along := rel.Dot(unit)
	across := math.Abs(rel.X*unit.Y - rel.Y*unit.X)
	height := float64(p.Height)/100 + .1
	// With enough separation, meet the descending ball at waist height
	// rather than sprinting into its rising path.
	if b.Intended == i && (b.Flight == "chip" || b.Flight == "head" || b.Flight == "cross") {
		if _, space := m.nearest(1-p.Side, p.P, -1, true); space > 2.5 && !m.attackCross(p) {
			height = .7
		}
	}
	if p.keeper() {
		height += .39
	}
	time := clamp((along-1)/(speed+p.top()), Step, 1.9)
	// For an overhead ball, the next descending reachable height is the
	// earliest useful intercept. Account for the first bounce on long passes.
	flight := (b.VZ + math.Sqrt(max(0, b.VZ*b.VZ+2*gravity*(b.Z-Radius)))) / gravity
	if b.VZ > 0 && b.Z+b.VZ*b.VZ/(2*gravity) > height || b.Z > height {
		landing := (b.VZ + math.Sqrt(max(0, b.VZ*b.VZ+2*gravity*(b.Z-height)))) / gravity
		if b.Z > height || along > speed*(landing-.14) || across > 2 || time*2 > landing {
			time = max(time, landing)
		}
	}
	best, miss := b.P, math.MaxFloat64
	for step := 0; step < 12; step++ {
		air := min(time, flight)
		ground := time - air
		travel := speed * air * (1 - .022*air)
		remaining := speed * (1 - .044*air)
		if air > 0 {
			remaining *= .83
		}
		travel += remaining * ground * (1 - .085*ground)
		tangent := unit
		if b.Spin != 0 {
			tangent = rotate(unit, m.bendRead(p, time))
		}
		point := b.P.Add(tangent.Times(travel))
		gap := p.arrivalAt(point, .74, m.Tick) - time
		z := b.Z + b.VZ*time - .5*gravity*time*time
		if z > height+.4 {
			gap += z - height
		}
		if gap < miss {
			best, miss = point, gap
		}
		if gap <= 0 || travel > along+max(4, speed*.4) {
			break
		}
		time += clamp(gap*.42, .075, .28)
	}
	return best.Field(.18)
}

func (m *Match) pursue(side, first, second int) {
	b := &m.Ball
	for k, i := range m.Teams[side].Slots {
		if k == 0 || i < 0 {
			continue
		}
		p := &m.Players[i]
		// Once a team-mate is running onto a pass, keep an outlet
		// behind him. In particular the passer should not chase his kick.
		loose := b.Intended < 0 || b.Last < 0 || m.Players[b.Last].Side != side
		if b.Gather != nil && i == b.Last {
			p.Target = p.P.Add(p.V.Times(.24)).Field(.15)
			continue
		}
		if i == b.Intended || loose && (i == first || i == second && b.Intended < 0 && p.P.Sub(b.P).Size2() < 64) {
			p.Target = m.pursuitPoint(i)
			// The arrival controller brakes at 1.68 times the distance
			// to a stationary target. Add the ball velocity in its moving
			// frame for any player chasing a knock-on from behind.
			if b.Flight == "push" {
				delta := b.P.Sub(p.P)
				if delta.Size2() < 16 && delta.Dot(b.V) > 0 {
					p.Target = b.P.Add(b.V.Times(1 / 1.68)).Field(.15)
				}
			}
			if m.readsLines() && b.Last >= 0 && m.Players[b.Last].Side != side {
				m.recoverFlight(side, i)
			}
		} else if p.Mark > 0 && b.Last >= 0 && m.Players[b.Last].Side != side {
			// Continue tracking during flight. A cross should not send the
			// far-side marker back to his formation slot.
			q := &m.Players[p.Mark-1]
			if q.active() {
				mark := m.shadow(side, q, b.P, float64(m.Teams[side].Current[marking])*.5)
				p.Target = p.Target.Add(mark.Sub(p.Target).Times(.85)).Field(.4)
			}
		} else if b.Last >= 0 && m.Players[b.Last].Side == side && p.RunUntil > m.Tick && i != b.Last {
			p.Target = p.P.Add(p.V.Times(.6)).Field(.5)
		}
	}
	if m.readsFinal() && b.Last >= 0 && m.Players[b.Last].Side != side {
		m.trackDelivery(side)
	}
	if m.readsTouch() && b.Intended >= 0 && m.Players[b.Intended].Side == side && b.Gather == nil && (b.Flight == "pass" || b.Flight == "chip") {
		if !m.readsPress() || !m.checkShoulder(side, b.Last, b.Intended) {
			m.offerThird(side, b.Last, b.Intended)
		}
		if b.Break != nil {
			m.followRun(side)
		}
		if m.attacksBox() && b.Last >= 0 {
			m.boxRuns(side, b.Intended, b.Last, m.Players[b.Intended].P, m.lineAt(side))
			if m.readsFinal() {
				at := m.Players[b.Intended].Target
				eta := at.Sub(b.P).Len() / max(1, b.V.Len())
				if eta < 1 {
					m.triangle(side, b.Intended, b.Last, -1, at, eta)
					if m.readsRelay() {
						m.insideAngle(side, b.Intended, b.Last, -1, at, eta)
						if m.readsSpace() {
							m.showAfterPress(side, b.Intended, b.Last, at, eta, m.lineAt(side))
						}
					}
				}
			}
		}
	}

}

// Take one or two steps out of a marker's shadow. Longer movement belongs
// to the support pattern. Check that the ball could also get past the
// presser, and that the outlet won't stand on a team-mate's toes.
func (m *Match) showForBall(i int, limit float64) {
	p, b := &m.Players[i], &m.Ball
	s := p.Side
	rel := p.P.Sub(b.P)
	if rel.Size2() < 16 {
		return
	}
	axis := rel.Unit()
	lane, _ := m.corridor(s, b.P, p.P)
	_, gap := m.nearest(1-s, p.P, -1, true)
	if gap > 3 && lane > 1.6 {
		return
	}
	across := Vec{-axis.Y, axis.X}
	best := -math.MaxFloat64
	chosen := p.Target
	for _, delta := range [...]Vec{{0, 0}, {-1.6, -2.6}, {-1.6, 2.6}, {0, -3}, {0, 3}} {
		point := p.P.Add(axis.Times(delta.X)).Add(across.Times(delta.Y))
		if point != point.Field(1) || m.attacking(s, point.X) > limit-.35 || point.Sub(b.P).Size2() < 14 {
			continue
		}
		if _, other := m.nearest(s, point, i, false); other < 3 {
			continue
		}
		path, _ := m.corridor(s, b.P, point)
		_, space := m.nearest(1-s, point, -1, true)
		score := min(2, path) + .55*min(4, space) - .16*point.Sub(p.Target).Len() - .55*p.arrivalAt(point, .78, m.Tick)
		if score > best {
			chosen, best = point, score
		}
	}
	p.Target = chosen
}
