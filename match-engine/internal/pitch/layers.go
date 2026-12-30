package pitch

import "math"

// Who can arrive facing the play? Project braking across the intended
// lane. The runner is still moved by the normal acceleration controller.
func (p *Player) recoverETA(at Vec, tick int) float64 {
	d := at.Sub(p.P)
	t := p.arrivalAt(at, .52, tick)
	if d.Size2() < .52*.52 {
		return t
	}
	dir := d.Unit()
	turn := max(0, -dir.Dot(p.Facing))
	plant := p.Load * (.10 + .16*turn)
	return max(t+plant, turn*(.26-.11*p.Read))
}

// Ignore the identity of the last toucher. Predict the moving ball up
// to the first reachable height, earliest touch or exit. Both teams
// get the same observation. Actual contact is still swept separately.
func (m *Match) boxRace(s int) {
	b := m.Ball
	goal := m.spot(s, 0, Width/2)
	first, eta, meet, drift := -1, math.Inf(1), b.P, Vec{}
	keeper := m.Teams[s].Slots[0]
	if b.Gather != nil {
		return
	}
	for k := 0; k <= 28; k++ {
		if k != 0 {
			b.fly()
		}
		if b.P != b.P.Field(.01) {
			break
		}
		time := float64(k) * Step
		if time > eta+.05 {
			break
		}
		if k%2 != 0 || b.Z > 1.24 {
			continue
		}
		for slot, i := range m.Teams[s].Slots {
			if i < 0 || slot == 0 {
				continue
			}
			p := &m.Players[i]
			if p.P.Sub(b.P).Size2() > 14*14 {
				continue
			}
			delay := p.recoverETA(b.P, m.Tick)
			if b.Z > .72 {
				delay += .12
			}
			// Track a reachable point beyond a short roll as well as a
			// decelerating ball whose collector arrives after it stops.
			miss := max(0, delay-time)
			cost := max(time, delay) + miss
			if p.Target.Sub(b.P).Size2() < .7 {
				cost -= Step
			}
			if cost < eta {
				first, eta, meet, drift = i, cost, b.P, b.V
			}
		}
	}
	if first < 0 {
		return
	}
	p := &m.Players[first]
	p.Target = meet
	if meet.Sub(p.P).Dot(drift) > 0 {
		p.Target = meet.Add(drift.Times(.20).Limit(1.4)).Field(.16)
		// "move" brakes towards a stationary target at 1.68/s. When
		// running behind a rolling ball, the braking reference moves too.
		// Supply its along-path velocity only if the arrival controller
		// would otherwise settle at the ball's speed outside foot range.
		chase := m.Ball.P.Sub(p.P)
		if m.Ball.Z <= .47 && chase.Size2() > 0 && p.V.Dot(chase) > 0 {
			dir := chase.Unit()
			away := m.Ball.V.Dot(dir)
			approach := p.Target.Sub(p.P).Dot(dir)
			if away > 0 && approach*1.68 < away+p.acceleration()*Step && chase.Len() > .45 {
				lead := min(p.top(), away+min(1.68*(chase.Len()-.45), p.acceleration()*.22)) / 1.68
				p.Target = p.Target.Add(dir.Times(max(0, lead-approach))).Field(.16)
			}
		}
	}
	p.RunUntil = m.Tick + 4
	if keeper >= 0 && goal.Sub(meet).Len() < 13 {
		g := &m.Players[keeper]
		// Do not abandon the goal for a marginal second race. Let a
		// recovering keeper move back onto the new bisector before setting.
		g.Target = m.guardGoal(s, meet)
		if m.Tick-m.Ball.Launched >= g.reactionTicks() && m.inArea(s, meet) && g.Busy <= m.Tick {
			own := g.arrivalAt(meet, .85, m.Tick)
			rival := m.chaseBall(1-s, meet)
			if own+.13 < min(eta, rival.arrival) && m.Ball.Scramble == nil {
				g.Target = meet
			}
		}
		m.shieldLanes(s, first, meet)
	} else {
		m.balanceAround(s, first, meet, true)
	}
}

// The defender on the ball and the screen behind him should not
// converge on the same point. Choose a screen on the open side of the
// shooting cone and keep a third player with the cutback runner.
func (m *Match) shieldLanes(s, first int, at Vec) {
	goal := m.spot(s, 0, Width/2)
	axis := goal.Sub(at)
	dist := axis.Len()
	if dist < 1.05 {
		return
	}
	axis = axis.Unit()
	across := Vec{-axis.Y, axis.X}
	edge := 0.
	if k := m.Teams[s].Slots[0]; k >= 0 {
		g := &m.Players[k]
		edge = g.P.Add(g.V.Times(.13)).Sub(at).Dot(across)
	}
	depth := min(2.9, dist*.44)
	side := -clamp(edge*depth/dist, -.7, .7)
	screen := at.Add(axis.Times(depth)).Add(across.Times(side)).Field(.2)
	cover, best := -1, math.Inf(1)
	for k, i := range m.Teams[s].Slots {
		if i < 0 || k == 0 || i == first {
			continue
		}
		p := &m.Players[i]
		if p.P.Sub(at).Size2() > 11*11 {
			continue
		}
		cost := p.recoverETA(screen, m.Tick)
		// Don't swap with a player already covering an isolated runner.
		if p.Mark > 0 {
			q := &m.Players[p.Mark-1]
			if q.active() && q.P.Sub(at).Len() > 2.2 && q.P.Sub(goal).Len() < dist+1 {
				cost += .55
			}
		}
		if cost < best {
			cover, best = i, cost
		}
	}
	if cover < 0 {
		return
	}
	m.hustle(cover, screen)
	danger, runner := 0., -1
	for k, j := range m.Teams[1-s].Slots {
		if k == 0 || j < 0 || j == m.Ball.Owner {
			continue
		}
		q := &m.Players[j]
		dest := q.P.Add(q.V.Times(.28))
		if dest.Sub(at).Len() < 2.1 || dest.Sub(goal).Len() > 12 {
			continue
		}
		// A square receiver outside the screen is the next threat.
		lateral := math.Abs(dest.Sub(at).Dot(across))
		score := min(3, lateral) + max(0, 11-dest.Sub(goal).Len()) - .22*dest.Sub(at).Len()
		if score > danger {
			danger, runner = score, j
		}
	}
	if runner < 0 {
		return
	}
	q := &m.Players[runner]
	dest := q.P.Add(q.V.Times(.28))
	guard := dest.Add(goal.Sub(dest).Unit().Times(.82)).Add(at.Sub(dest).Unit().Times(.52)).Field(.2)
	if guard.Sub(screen).Size2() < 1.25*1.25 {
		return
	}
	third, eta := -1, math.Inf(1)
	for k, i := range m.Teams[s].Slots {
		if k == 0 || i < 0 || i == cover || i == first {
			continue
		}
		p := &m.Players[i]
		if p.Mark > 0 && p.Mark-1 != runner && p.Mark-1 != m.Ball.Owner {
			mark := &m.Players[p.Mark-1]
			if mark.active() && mark.P.Sub(goal).Len() < dest.Sub(goal).Len() {
				continue
			}
		}
		cost := p.recoverETA(guard, m.Tick)
		if p.Mark == runner+1 {
			cost -= .19
		}
		if cost < eta {
			third, eta = i, cost
		}
	}
	if third >= 0 && eta < 1.65 {
		m.hustle(third, guard)
	}
}
func (m *Match) hustle(i int, at Vec) {
	p := &m.Players[i]
	p.Target = at
	if p.P.Sub(at).Size2() > 1.5*1.5 {
		p.RunUntil = m.Tick + 4
	}
}

// Only respond to a change of possession or unsettled defensive play.
// Players beaten by the first touch recover diagonally instead of
// turning directly back through the carrier. A separate layer engages.
func (m *Match) behindPress() {
	b := &m.Ball
	if b.Owner < 0 || m.Players[b.Owner].keeper() {
		return
	}
	q := &m.Players[b.Owner]
	s := 1 - q.Side
	depth := m.attacking(s, b.P.X)
	if depth > 42 {
		return
	}
	broken := false
	for n := len(m.Events) - 1; n >= 0 && m.Tick-m.Events[n].Tick <= 2*Hz; n-- {
		e := m.Events[n]
		if e.Restart != "" || e.Kind == "foul" || e.Kind == "goal" || e.Kind == "offside" {
			return
		}
		switch e.Kind {
		case "poke", "miscontrol", "deflection", "block", "save":
			broken = true
		case "tackle", "intercept":
			broken = e.Side != s
		default:
			continue
		}
		break
	}
	if !broken {
		return
	}
	goal := m.spot(s, 0, Width/2)
	at := b.P.Add(q.V.Times(.21)).Field(.18)
	dir := goal.Sub(at).Unit()
	lead, best := -1, math.Inf(1)
	for k, i := range m.Teams[s].Slots {
		if k == 0 || i < 0 {
			continue
		}
		p := &m.Players[i]
		rel := p.P.Sub(at)
		if rel.Size2() > 10*10 {
			continue
		}
		ahead := rel.Dot(dir)
		cost := p.recoverETA(at, m.Tick)
		// A pressing player can still reach back from the shoulder, but
		// cannot be counted as a barrier once the carrier has run past him.
		if ahead < -.45 && cost > .29 {
			if rel.Size2() < 5.5*5.5 {
				lateral := Vec{-dir.Y, dir.X}
				exit := at.Add(dir.Times(min(3.8, depth*.5))).Add(lateral.Times(math.Copysign(1.45, lateral.Dot(rel))))
				m.hustle(i, exit.Field(.25))
			}
			continue
		}
		if cost < best {
			best, lead = cost, i
		}
	}
	if lead < 0 || best > 1.45 {
		return
	}
	m.Teams[s].StepUntil = 0
	p := &m.Players[lead]
	if p.Busy <= m.Tick {
		goalSide := clamp(.42+best*.76, .42, 1.5)
		// The last player delays until another player can get goal-side.
		if m.chaseBall(s, at).backup > best+.65 {
			goalSide += .55
		}
		m.hustle(lead, at.Add(dir.Times(min(goalSide, depth*.48))).Field(.2))
	}
	if depth < 15 {
		m.shieldLanes(s, lead, at)
	} else {
		m.balanceAround(s, lead, at, false)
	}
}

// Once the kick is visible a nearby defender may move into its line.
// This uses the current tangent and time to plant, not the shot target.
func (m *Match) stepAcross() {
	b := &m.Ball
	if b.Last < 0 || b.V.Size2() < 4 {
		return
	}
	s := 1 - m.Players[b.Last].Side
	if b.V.X*m.SideSign(s) >= 0 {
		return
	}
	for k, i := range m.Teams[s].Slots {
		if i < 0 || k == 0 {
			continue
		}
		p := &m.Players[i]
		if p.Busy > m.Tick || float64(m.Tick-b.Launched)*Step < .11+.09*(1-p.Read) {
			continue
		}
		rel := p.P.Sub(b.P)
		dt := rel.Dot(b.V) / b.V.Size2()
		if dt < Step || dt > .62 || rel.Unit().Dot(p.Facing) > .62 {
			continue
		}
		point := b.P.Add(b.V.Times(dt))
		if point != point.Field(.01) || p.arrivalAt(point, .65, m.Tick) > dt+.08 {
			continue
		}
		m.hustle(i, point)
	}
}

// Continue through the first touch if both the first stride and the
// following stride beat the closing opponent. At the next action the
// passer still has to choose again against the live geometry.
func (m *Match) turnOut(i int, base float64) float64 {
	b, p := &m.Ball, &m.Players[i]
	if b.Plan != nil || b.Attempt != nil || p.Busy > m.Tick || b.PlantUntil > m.Tick || m.Tick-b.Launched > Hz || b.Z > .39 || p.keeper() {
		return base
	}
	if m.attacking(p.Side, b.P.X) > Length-15 || b.Break != nil && b.Break.Drive > 0 {
		return base
	}
	source := m.sourceOfTouch(i)
	if source < 0 {
		return base
	}
	sign := m.SideSign(p.Side)
	best := 0.
	target := Vec{}
	preferred := p.Target.Sub(p.P).Unit()
	for _, dir := range [...]Vec{{sign, 0}, {.8 * sign, .6}, {.8 * sign, -.6}} {
		face := dir.Dot(p.Facing)
		if face < .1 {
			continue
		}
		point := p.P.Add(dir.Times(3.35))
		if point != point.Field(.65) {
			continue
		}
		speed := max(0, p.V.Dot(dir))
		turn := math.Acos(clamp(face, -1, 1)) * Step / (.21 + .13*p.Dribble)
		one := p.arrivalAt(p.P.Add(dir.Times(1.2)), 0, m.Tick)
		two := p.arrivalAt(point, 0, m.Tick)
		// Pay for opening the hip. A marker already beaten cannot reach
		// through the runner to the foot on the far side.
		first := m.chaseBall(1-p.Side, p.P.Add(dir.Times(1.2)))
		next := m.chaseBall(1-p.Side, point)
		spare := min(first.arrival-one, next.arrival-two) - max(0, turn-.1)
		if spare <= 0 {
			continue
		}
		free := true
		for _, j := range m.Teams[p.Side].Slots {
			if j < 0 || j == i {
				continue
			}
			q := &m.Players[j]
			if q.P.Add(q.V.Times(min(two, .55))).Sub(point).Size2() < 1.8*1.8 {
				free = false
				break
			}
		}
		if !free {
			continue
		}
		gain := min(spare, .48) * dir.X * sign * (.5 + .5*face) * (.65 + .35*max(0, preferred.Dot(dir))) * (1 + .08*speed)
		if gain > best {
			best, target = gain, point
		}
	}
	if best == 0 {
		return base
	}
	p.Target = target
	// Budget the next controlled stride. At low speed use the normal
	// carrying pace. At speed the outside foot can continue to push,
	// subject to the same acceleration and running-room constraints.
	stride := 1 / (1.65 + 2.5*min(1, p.V.Len()/p.top()))
	ready := clamp(best/stride, 0, 1) * p.balance(0)
	dir := target.Sub(p.P).Unit()
	speed := max(0, p.V.Dot(dir))
	limit := min(p.top(), speed+stride*p.acceleration()*p.Dribble*m.runningRoom(p, dir))
	return base + max(0, limit-base)*ready
}

// A forward pass is an escape only if it crosses the pressure and
// arrives with time for the receiver to play. A player already through
// the line keeps the run unless the pass opens more space than carrying.
func (m *Match) breakFirstLine(i int) bool {
	b, p := &m.Ball, &m.Players[i]
	age := m.Tick - b.Launched
	if age < 5 || age > Hz || (age-5)%3 != 0 || p.Busy > m.Tick || b.Z > .38 || p.keeper() || b.Plan != nil || b.Attempt != nil {
		return false
	}
	s := p.Side
	if m.attacking(s, b.P.X) > Length-16 || m.sourceOfTouch(i) < 0 {
		return false
	}
	at := b.P.Add(p.V.Times(.22))
	pressure := m.chaseBall(1-s, at)
	if pressure.first < 0 || pressure.arrival > 1.05 {
		return false
	}
	defender := &m.Players[pressure.first]
	sign := m.SideSign(s)
	forward := Vec{sign, 0}
	free := m.runningRoom(p, forward)
	carry := max(p.V.Dot(forward), m.carryingSpeed(p)*free)
	// Retain a safe dribble if the defender's momentum is already behind.
	closing := defender.V.Dot(at.Sub(defender.P).Unit())
	line := max(b.P.X*sign, defender.P.X*sign)
	score, choice := 0., -1
	for slot, j := range m.Teams[s].Slots {
		if slot == 0 || j < 0 || j == i {
			continue
		}
		q := &m.Players[j]
		if q.Busy > m.Tick || (q.P.X-b.P.X)*sign < 1.5 || q.P.Sub(b.P).Size2() > 19*19 || m.attacking(s, q.P.X) > m.lineAt(s)+.18 {
			continue
		}
		r := m.lead(p, q, b.P)
		d := r.point.Sub(b.P)
		margin := r.point.X*sign - line
		if margin < 1.2 || d.Size2() < 3.5*3.5 {
			continue
		}
		view := p.Facing.Dot(d.Unit())
		timing := .45 - .17*p.Touch + .18*(1-view) + .11*(1-p.Vision)
		if view < .26 || float64(age)*Step < timing {
			continue
		}
		w := m.passingWindow(p, q, b.P, r)
		if w.lane < .07 || w.receive < .16 || q.arrivalAt(r.point, .75, m.Tick) > w.flight+.06 || m.sameShirt(p, q, b.P, r) > .4 || m.closeBlock(s, b.P, d) > .35 {
			continue
		}
		// If the receiver must turn back into traffic, charge that time.
		face := q.Facing.Dot(forward)
		spare := min(w.receive-(.18+.12*(1-face)-.10*q.Touch), w.lane)
		if spare <= 0 {
			continue
		}
		passGain := d.X*sign - carry*(w.flight+.32)
		if passGain <= 0 {
			continue
		}
		value := min(spare, .48) * min(1, margin/4) * min(1, passGain/4)
		risk := .09 + .11*(1-p.Pass) + .08*(1-p.Vision) + .08*free*p.Dribble - .06*clamp(closing/4, 0, 1)
		if value-risk > score {
			score, choice = value-risk, j
		}
	}
	if choice < 0 {
		return false
	}
	if !m.prepareThrough(i, choice, false, false) {
		m.pass(i, choice, false, false)
	}
	return true
}
