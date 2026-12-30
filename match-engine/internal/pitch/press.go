package pitch

import "math"

// A short-lived observation, not a queued pass. The runner recognises the
// incoming pass independently. Only a player who saw the runner can prepare
// that way, and both the passing lane and the receiving point may disappear.
type ShoulderCheck struct {
	From, Via, Third int
	Started, Seen    int
	Point            Vec
}

func (m *Match) currentCheck(c *ShoulderCheck) bool {
	b := &m.Ball
	if !m.readsPress() || m.Restart != nil || m.Tick-c.Started > 2*Hz || m.Stage == Finished || m.Stage == Interval || m.Stage == Shootout {
		return false
	}
	if b.Owner == c.Via {
		return m.Tick-b.Launched < Hz && b.Plan == nil
	}
	if b.Intended != c.Via {
		return false
	}
	if b.Gather != nil {
		return b.Gather.From == c.From && b.Gather.Flight == "pass"
	}
	return b.Last == c.From && b.Flight == "pass"
}

// The angle can be checked with a glance, without telepathically seeing
// behind both shoulders. Leave time to look back towards the moving ball.
func (m *Match) checkShoulder(s, from, via int) bool {
	b := &m.Ball
	p := &m.Players[via]
	if b.Flight != "pass" || from < 0 || p.keeper() || p.Busy > m.Tick || m.attacking(s, p.Target.X) > Length-18 {
		return false
	}
	eta := p.Target.Sub(b.P).Len() / max(1, b.V.Len())
	if b.Check == nil && eta > .13 && eta < 1.25 {
		// B is not the only trigger. A pass across the first wave often
		// leaves B isolated while that wave is still moving towards A.
		x := m.attacking(s, p.Target.X)
		pressure := m.chaseBall(1-s, p.Target).arrival - eta
		if pressure > 1.1 && (x > Length/2 || m.chaseBall(1-s, m.Players[from].P).arrival > 1) {
			return false
		}
		j, point := -1, Vec{}
		if b.Break != nil {
			j, point = m.slipMarker(from, via, p.Target, eta)
		}
		if j < 0 {
			j, point = m.findThird(from, via, p.Target, eta)
		}
		if j < 0 {
			return false
		}
		b.Check = &ShoulderCheck{From: from, Via: via, Third: j, Point: point, Started: m.Tick}
	}
	c := b.Check
	if c == nil {
		return false
	}
	if m.readsRelay() {
		m.relayChange(c, p.Target, eta)
	}
	r := &m.Players[c.Third]
	if r.Busy > m.Tick || m.attacking(s, r.P.X) > m.lineAt(s)+.18 {
		b.Check = nil
		return false
	}
	r.Target = c.Point
	if b.Break != nil && (c.Point.X-r.P.X)*m.SideSign(s) > 2 && r.arrivalAt(c.Point, .72, m.Tick) > eta {
		r.RunUntil = m.Tick + 5
	}
	if c.Seen == 0 && eta > .1 && p.Facing.Dot(r.P.Sub(p.P).Unit()) > -.15-.48*p.Vision && p.Facing.Dot(b.P.Sub(p.P).Unit()) > -.6 {
		c.Seen = m.Tick
	}
	return true
}

// C can move as soon as the pass to B is visible. Look for a diagonal
// reachable by the second ball, allowing for current momentum in both
// directions. Predict the opponent's arrival from NOW, not from B's touch.
func (m *Match) findThird(from, via int, at Vec, eta float64) (int, Vec) {
	return m.otherOutlet(from, via, at, eta, -1)
}
func (m *Match) otherOutlet(from, via int, at Vec, eta float64, skip int) (int, Vec) {
	b, p := &m.Ball, &m.Players[via]
	s := p.Side
	sign, limit := m.SideSign(s), m.lineAt(s)
	axis := b.V.Unit()
	best, j, dest := 0., -1, Vec{}
	for k, i := range m.Teams[s].Slots {
		if i < 0 || k == 0 || i == from || i == via || i == skip {
			continue
		}
		q := &m.Players[i]
		unit, _, _ := role(m.Teams[s].Shape, k)
		// A fullback can be the third man when another defender
		// still screens the centre. Keep his movement behind the ball.
		back := m.regroups() && unit == 1 && m.attacking(s, at.X) < Length/3 && m.hasCover(i, via, at)
		if unit < 2 && !back || q.Busy > m.Tick || q.RunUntil > m.Tick || q.P.Sub(at).Size2() > 19*19 || m.attacking(s, q.P.X) > limit+.18 {
			continue
		}
		// Keep a lone screen behind the ball if the backs are both up.
		if unit == 2 && (q.P.X-at.X)*sign < 0 && !m.hasCover(i, via, at) {
			continue
		}
		drift := q.P.Add(q.V.Times(min(.6, eta)))
		for _, step := range [...]Vec{{3 * sign, 0}, {1.5 * sign, 3}, {1.5 * sign, -3}, {0, 0}} {
			point := drift.Add(step).Field(1.4)
			if m.attacking(s, point.X) > limit-.6 {
				point.X = m.spot(s, limit-.6, 0).X
			}
			delta := point.Sub(at)
			rangeTo := delta.Len()
			forward := delta.X * sign
			if back && forward > 1 {
				continue
			}
			if rangeTo < 4 || rangeTo > 17 || forward < -3 || math.Abs(delta.Dot(axis)) > .94*rangeTo {
				continue
			}
			if _, gap := m.nearest(s, point, i, false); gap < 3 {
				continue
			}
			flight := rangeTo / min(15.1+5.7*p.Pass, 6+.79*rangeTo)
			meet := eta + .23 + flight*(1+.085*flight)
			arrival := q.arrivalAt(point, .72, m.Tick)
			if arrival > meet {
				continue
			}
			spare := m.chaseBall(1-s, point).arrival - meet
			if spare < -.22 {
				continue
			}
			// Opponents can recover during both legs. The first wave may
			// also be moving away from the diagonal faster than it can brake.
			lane, _ := m.corridor(s, at, point)
			triangle := 1 - math.Abs(axis.Dot(delta.Unit()))
			value := min(spare, .9) + min(lane, 3)*.37 + .67*triangle + .10*forward - .39*arrival - .06*rangeTo - .45
			if skip >= 0 {
				margin := m.supportMargin(via, i, at, point, eta)
				if margin < -.04 || !m.screenedBehind(s, i, via, at) {
					continue
				}
				value += min(.6, margin)
			}
			if value > best {
				best, j, dest = value, i, point
			}
		}
	}
	return j, dest
}

func (m *Match) hasCover(i, via int, at Vec) bool {
	s := m.Players[i].Side
	for k, j := range m.Teams[s].Slots {
		if k > 0 && j >= 0 && j != via && j != i && (at.X-m.Players[j].P.X)*m.SideSign(s) > 1 {
			return true
		}
	}
	return false
}

func (m *Match) readTurn(i int) bool {
	c := m.Ball.Check
	if c == nil || c.Via != i || c.Seen == 0 || m.Tick-c.Seen < int(math.Ceil((.24-.14*m.Players[i].Vision)*Hz)) {
		return false
	}
	p := &m.Players[i]
	exit := c.Point.Sub(p.P).Unit()
	if m.Ball.Owner != i {
		ball := m.Ball.P.Sub(p.P).Unit()
		// Do not turn the back on the ball. Open a hip towards the
		// passing shoulder while keeping sight of the first pass.
		exit = ball.Add(exit.Times(.84)).Unit()
	}
	p.Facing = turnToward(p.Facing, exit, .21+.12*p.Vision)
	return true
}

// A memory only shortens preparation for a pass that is still possible.
// A late shift, a bad touch or a poor stance can close the window again.
func (m *Match) quickRelay(i int) bool {
	b, p := &m.Ball, &m.Players[i]
	c := b.Check
	if c == nil || c.Seen == 0 || c.Via != i || c.Seen >= b.Launched || b.Z > .4 || p.Busy > m.Tick || (m.Tick-b.Launched)%2 != 0 {
		return false
	}
	q := &m.Players[c.Third]
	if q.Busy > m.Tick || m.attacking(p.Side, q.P.X) > m.lineAt(p.Side)+.18 || q.P.Sub(c.Point).Size2() > 25 {
		b.Check = nil
		return false
	}
	route := m.lead(p, q, b.P)
	delta := route.point.Sub(b.P)
	alignment := p.Facing.Dot(delta.Unit())
	plant := .43 - .17*p.Touch + .15*(1-alignment)
	if float64(m.Tick-b.Launched)*Step < plant || float64(m.Tick-c.Seen)*Step < .58-.26*p.Vision || alignment < .15 {
		return false
	}
	margin := m.passingWindow(p, q, b.P, route)
	if m.sameShirt(p, q, b.P, route) > .4 || margin.lane < .035 || margin.receive < .08 || q.arrivalAt(route.point, .8, m.Tick) > margin.flight+.06 || m.closeBlock(p.Side, b.P, delta) > .35 {
		b.Check = nil
		return false
	}
	risk := m.chaseBall(1-p.Side, b.P.Add(p.V.Times(.3))).arrival
	gain := delta.X * m.SideSign(p.Side)
	// Compare the distance a carry would earn before the next challenge.
	// A backward layoff needs a clear gain in time when B is trapped.
	carry := min(risk, margin.flight+.3) * p.top() * (.302 + .11*p.Dribble)
	if b.Break != nil {
		carry = min(risk, margin.flight+.3) * m.carryingSpeed(p)
	}
	if gain < carry && (risk > .52 || margin.receive < risk+.24) || delta.Len() < 3.5 {
		b.Check = nil
		return false
	}
	if !m.prepareThrough(i, c.Third, false, false) {
		m.pass(i, c.Third, false, false)
	}
	return true
}

// A defender approaching in a straight line is not by itself a cue to
// release. Has his commitment opened a diagonal on his blind side? Let him
// come closer while he can still brake and screen it. Under immediate
// pressure the ordinary emergency scan still applies, even with no outlet.
func (m *Match) drawPress(i int, at Vec, c chase) {
	p, b := &m.Players[i], &m.Ball
	if c.first < 0 || c.arrival > 1.25 || p.Busy > m.Tick || m.attacking(p.Side, at.X) > Length-18 {
		return
	}
	marker := &m.Players[c.first]
	closing := marker.V.Dot(at.Sub(marker.P).Unit())
	if closing < .55 || marker.Busy > m.Tick {
		return
	}
	age := float64(m.Tick-b.Launched) * Step
	plant := .55 - .2*p.Touch
	notice := .38 - .16*p.Vision
	remaining := max(plant-age, notice)
	brake := closing / marker.acceleration()
	buffer := .12 + .07*float64(m.Teams[p.Side].Current[tempo]-2)
	if c.arrival > remaining+buffer+min(brake, .45) {
		return
	}
	sign, line := m.SideSign(p.Side), m.lineAt(p.Side)
	drift := marker.P.Add(marker.V.Times(min(brake, .45) * .5))
	for slot, j := range m.Teams[p.Side].Slots {
		if slot == 0 || j < 0 || j == i {
			continue
		}
		q := &m.Players[j]
		if q.Busy > m.Tick || m.attacking(p.Side, q.P.X) > line+.18 || (q.P.X-drift.X)*sign < 1 || q.P.Sub(b.P).Size2() > 22*22 {
			continue
		}
		d := m.lead(p, q, b.P)
		delta := d.point.Sub(b.P)
		align := p.Facing.Dot(delta.Unit())
		if align < .12 || delta.X*sign < 3 || m.closeBlock(p.Side, b.P, delta) > .35 {
			continue
		}
		w := m.passingWindow(p, q, b.P, d)
		if m.sameShirt(p, q, b.P, d) > .4 || w.receive <= .1 || w.lane <= .03 || q.arrivalAt(d.point, .8, m.Tick) > w.flight+.06 {
			continue
		}
		turn := .14 * (1 - align)
		p.Decision = min(p.Decision, m.Tick+int(math.Ceil((remaining+turn)*Hz)))
		return
	}
}

// Time to turn and move up the flank after the pass. Evaluate the reachable
// pocket beyond the receiver, including the lateral recovery of a covering
// player who can already be moving across before the ball is kicked.
func (m *Match) beyondPress(p, q *Player, from Vec, d delivery, w passWindow) float64 {
	s := p.Side
	if m.attacking(s, from.X) > Length-18 {
		return 0
	}
	traffic := m.sameShirt(p, q, from, d) * (1.4 + 1.6*p.Vision)
	if w.lane < -.1 || w.receive < -.12 {
		return -traffic
	}
	sign := m.SideSign(s)
	delta := d.point.Sub(from)
	heading := delta.Unit()
	turn := .17 * (1 - q.Facing.X*sign)
	take := max(q.arrivalAt(d.point, .8, m.Tick), w.flight)
	room := clamp((w.receive+.08-turn)/.52, 0, 1) * clamp((w.lane+.07)/.24, 0, 1)
	// Read the far shoulder rather than the number of striped lanes crossed.
	exit := d.point.Add(Vec{sign * 2.6, clamp(heading.Y*2, -1.6, 1.6)}).Field(.7)
	cover := m.chaseBall(1-s, exit)
	carrySpeed := q.top() * (.302 + .11*q.Dribble)
	stride := exit.Sub(d.point)
	// Account for how much of the next stride can be reached at the
	// receiver's actual carrying pace, including a turn from a checking run.
	run := max(0, stride.Len()-.43) / carrySpeed
	into := min(carrySpeed, q.V.Dot(stride.Unit()))
	adjust := max(0, (carrySpeed-into)/q.acceleration()-take)
	spare := cover.arrival - take - turn - run - adjust
	if q.keeper() {
		// A return can buy time but the keeper cannot exploit a forward runway.
		return -traffic - clamp(.5-w.receive, 0, 1)
	}
	trapped := clamp((.22+turn-w.receive)/.55, 0, 1)
	blind := clamp(-heading.Dot(p.Facing), 0, 1)
	return -traffic + room*clamp(spare*1.45, -1, 1.6)*(.65+p.Vision) - trapped*(.42+turn) - blind*(1-p.Vision)
}

// The torso can keep turning while the feet follow their ordinary
// acceleration-limited path. A scan begun during move starts next tick.
func (m *Match) moveWithCheck() {
	// Apply the new receiving stance after the shared stride. Keep move's
	// floating-point operations intact for bit-identical archived replays.
	if m.readsFinal() && m.Restart == nil {
		i := m.Ball.Owner
		if i < 0 {
			i = m.Ball.Intended
		}
		if i >= 0 && !m.Players[i].keeper() && m.finalStance(i) {
			p := &m.Players[i]
			prior := p.Facing
			m.stride()
			p.Facing = turnToward(prior, m.faceNext(p, m.Ball.Owner != i), .20+.12*p.Touch)
			if c := m.Ball.Check; c != nil && c.Via == i && c.Seen > 0 && c.Seen < m.Tick && (!m.readsRelay() || m.Ball.Plan == nil) {
				face := p.Facing
				p.Facing = prior
				if !m.readTurn(i) {
					p.Facing = face
				}
			}
			return
		}
	}
	c := m.Ball.Check
	if c == nil || c.Seen == 0 {
		m.stride()
		return
	}
	p := &m.Players[c.Via]
	face := p.Facing
	m.stride()
	if c == m.Ball.Check {
		normal := p.Facing
		p.Facing = face
		if !m.readTurn(c.Via) {
			p.Facing = normal
		}
	}
}

// When going straight would run into the first man, invite him on to one
// shoulder with a shorter touch. Only do so with an escape on the other
// side. Staying off, or sending a second man, denies that invitation.
func (m *Match) invitePress(i int) {
	p, b := &m.Players[i], &m.Ball
	s := p.Side
	if p.keeper() || p.Busy > m.Tick || b.Plan != nil || m.attacking(s, b.P.X) > Length/2 || p.Decision <= m.Tick+4 {
		return
	}
	c := m.chaseBall(1-s, b.P)
	if c.first < 0 || c.arrival < .6 || c.arrival > 1.6 || c.backup-c.arrival < .45 {
		return
	}
	d := &m.Players[c.first]
	to := d.P.Sub(p.P).Unit()
	if to.X*m.SideSign(s) < .65 || d.V.Dot(to) > -.8 || d.Busy > m.Tick {
		return
	}
	best, shoulder := 0., Vec{}
	for slot, j := range m.Teams[s].Slots {
		if slot == 0 || j < 0 || j == i {
			continue
		}
		q := &m.Players[j]
		line := q.P.Sub(p.P)
		if q.Busy > m.Tick || line.Size2() > 14*14 || math.Abs(line.Y) < 4 || line.X*m.SideSign(s) < -2 || line.Unit().Dot(p.Facing) < -.2 {
			continue
		}
		w := m.passingWindow(p, q, b.P, m.lead(p, q, b.P))
		room := min(w.lane, w.receive)
		if room > best {
			best, shoulder = room, line.Unit()
		}
	}
	if best > .08 {
		forward := p.Target.Sub(p.P).Unit()
		across := shoulder.Sub(to.Times(shoulder.Dot(to)))
		// Make the marker turn away from the outlet. No change to the
		// decision deadline, the speed cap or the acceleration budget.
		p.Target = p.P.Add(forward.Times(.85)).Sub(across.Times(.5)).Field(.7)
	}
}

// A checking midfielder can cross the line of a pass to somebody else.
// Use relative motion during the first strides, when there is no time to
// get out of the way. This is a perception cost, never a collision override.
func (m *Match) sameShirt(p, q *Player, from Vec, d delivery) float64 {
	v := d.point.Sub(from).Unit().Times(d.ground)
	horizon := min(.55, d.point.Sub(from).Len()/d.ground)
	risk := 0.
	for _, i := range m.Teams[p.Side].Slots {
		if i < 0 {
			continue
		}
		r := &m.Players[i]
		if r == p || r == q {
			continue
		}
		rel := r.P.Sub(from)
		if rel.Dot(v) < 0 {
			continue
		}
		speed := v.Sub(r.V)
		time := clamp(rel.Dot(speed)/max(.01, speed.Size2()), 0, horizon)
		if float64(r.Busy-m.Tick)*Step > time+Step {
			continue
		}
		radius := .65 + .3*r.Touch
		gap := rel.Sub(speed.Times(time)).Len()
		risk = max(risk, clamp((radius+.09-gap)/.38, 0, 1)*(1-time))
	}
	return risk
}
