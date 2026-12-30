package pitch

import "math"

// Predict a reachable meeting point, including the time to change speed.
// Only use the receiving player's movement and current run, never a future
// simulation state or the defender's assigned task.
func (m *Match) intoSpace(p, q *Player, from Vec, base delivery) delivery {
	if m.Restart != nil || q.Busy > m.Tick || q.keeper() {
		return base
	}
	move := q.Target.Sub(q.P)
	running := q.RunUntil > m.Tick
	sign := m.SideSign(p.Side)
	if !running && (q.V.X*sign < 1.4 || move.X*sign < 1) {
		return base
	}
	if q.P.Sub(from).Size2() < 25 {
		return base
	}
	dir := move.Unit()
	if running {
		// The run may still be curving along the shoulder of a defender.
		dir = dir.Add(Vec{sign * .9, 0}).Unit()
	}
	if dir.X*sign < .2 {
		return base
	}
	pace := base.pace
	ability := clamp(.5*(p.Vision+p.Pass)+.08*p.Skills["手术刀传球"], 0, 1)
	speed := clamp(q.V.Dot(dir), -q.top(), q.top())
	distance := q.P.Sub(from).Len()
	point := base.point
	for range 3 {
		time := min(2.3, distance/min(pace, 6+.79*distance))
		time *= 1 + .085*time
		acc := q.acceleration()
		first := min(time, (q.top()-speed)/acc)
		reach := speed*first + .5*acc*first*first + q.top()*(time-first)
		lead := max(0, reach*(.69+.23*ability))
		next := q.P.Add(dir.Times(lead)).Field(.6)
		if next.Sub(q.P).Dot(dir) < base.point.Sub(q.P).Dot(dir) {
			return base
		}
		point = next
		distance = point.Sub(from).Len()
	}
	return delivery{point, pace, min(pace, 6+.79*distance)}
}

// A loft costs time. Check the height at each plausible interception
// and give the last defender and goalkeeper time to attack the drop.
func (m *Match) loftWindow(p, q *Player, from Vec, d delivery) passWindow {
	delta := d.point.Sub(from)
	length := delta.Len()
	eta := clamp(length/d.pace+.23, .76, 2.15)
	if m.readsStride() {
		eta = m.hangTime(p, q, from, d)
	}
	w := passWindow{math.Inf(1), math.Inf(1), eta}
	start := m.Ball.Z
	speed := length / eta * (1 + .022*eta)
	vz := m.loftRise(eta)
	at := max(eta, q.arrivalAt(d.point, .75, m.Tick))
	for k, j := range m.Teams[1-p.Side].Slots {
		if j < 0 {
			continue
		}
		opp := &m.Players[j]
		canHandle := k == 0 && m.inArea(opp.Side, d.point)
		reach := .72 + .55*boolf(canHandle)
		w.receive = min(w.receive, opp.arrivalAt(d.point, reach, m.Tick)-at)
		// Check both the projected lane and the descent, where an opponent
		// can take a step away from the receiver to attack the flight.
		rel := opp.P.Sub(from)
		path := delta.Sub(opp.V.Times(eta))
		u := clamp(rel.Dot(path)/max(.01, path.Size2()), 0, 1)
		for _, t := range [...]float64{eta * u, max(0, eta-.20)} {
			spot := from.Add(delta.Times(t * speed * (1 - .022*t) / max(.01, length)))
			z := start + t*(vz-.5*gravity*t)
			jump := min(1, t/.34) * (.28 + .4*opp.Head)
			if z > float64(opp.Height)/100+.1+jump {
				continue
			}
			w.lane = min(w.lane, opp.arrivalAt(spot, reach, m.Tick)-t)
		}
	}
	return w
}
func (m *Match) loftRise(eta float64) float64 {
	// A throw or goalkeeper distribution starts above the ground.
	// Keep the original foot-pass arc for ordinary kicks.
	return 4.905*eta + .54 - (m.Ball.Z-Radius)/eta
}

type option struct {
	player     int
	loft, wide bool
	value      float64
}

func (m *Match) distribution(i int, forced bool) (int, bool, bool) {
	p := &m.Players[i]
	t := m.Teams[p.Side].Current
	from := m.Ball.P
	sign := m.SideSign(p.Side)
	limit := m.lineAt(p.Side)
	direct := float64(2-t[passing]) * .5
	restart := ""
	if forced && m.Restart != nil {
		restart = m.Restart.Why
	}
	mustLift := restart == "throw" || restart == "corner" || p.keeper() && m.Ball.Z > .5
	best := option{player: -1, value: math.Inf(-1)}
	for k, j := range m.Teams[p.Side].Slots {
		if j < 0 || i == j {
			continue
		}
		q := &m.Players[j]
		// A teammate standing on the controlled ball offers no passing
		// angle. Give him a stride to clear or look for another outlet.
		if m.readsSpace() && !forced && q.P.Sub(from).Len() <= .65+.3*q.Touch {
			continue
		}
		route := m.lead(p, q, from)
		delta := route.point.Sub(from)
		dist := delta.Len()
		x := m.attacking(p.Side, route.point.X)
		wide := math.Abs(from.Y-Width/2) > 9 && math.Abs(route.point.Y-Width/2) < 8 && x > Length-18
		active := q.RunUntil > m.Tick
		ground := m.passingWindow(p, q, from, route)
		// Situational error belongs to the observation of a player, not an
		// extra lottery ticket for every possible trajectory.
		feel := m.spread(.46 + .98*(1-p.Vision))
		progress := delta.X * sign
		desire := clamp(progress, -17, 17) * (.14 + .065*direct)
		desire -= math.Abs(dist-(11+4*direct)) * .145
		desire += .46*p.Facing.Dot(delta.Unit()) + .6*boolf(active)
		desire += .32*(q.Touch-.5) + feel
		// Rate where the next action can go, not just how empty the
		// receiving point is. Passing into the corner costs both angles
		// and the room needed to absorb execution error.
		goal := m.spot(p.Side, Length, Width/2)
		gain := goal.Sub(from).Len() - goal.Sub(route.point).Len()
		desire += .13 * clamp(gain-progress*.65, -12, 12)
		lateral := math.Abs(route.point.Y - Width/2)
		room := Width/2 - lateral
		desire -= max(0, dist*(.12-.08*p.accuracy(dist, wide, false))+1.4-room)
		if x > Length-19 {
			view := m.shootingView(p.Side, route.point)
			desire += 2.4 * view.quality() * clamp((x-Length+19)/9, 0, 1)
			desire -= .13 * max(0, lateral-10)
		}
		if wide {
			desire += float64(t[cross]-2) * .64
		}
		if k == 0 {
			desire -= 1.7
		}
		if k == 4 {
			desire += float64(t[focus]) * .45
		}
		// An opponent already on the kicking line is a distinct hazard.
		// Arrival time alone gives near-zero margins both for a blocked
		// strike and for a safe pass away from a defender at the shoulder.
		desire -= m.closeBlock(p.Side, from, delta)
		if dist < 3.5 {
			desire -= 3.5 - dist
		}
		if active && x > limit && limit >= Length/2 && limit < Length-6 {
			desire += p.Vision
		}
		if !m.exempt() && m.attacking(p.Side, q.P.X) > limit+.18 {
			desire -= 4 + 5*p.Vision
		}
		// A ground pass through an open lane usually reaches a team-mate
		// sooner. A screened receiver cannot be freed just by chipping.
		for mode := 0; mode <= 1; mode++ {
			lob := mode == 1
			w := ground
			if lob {
				if restart == "kickoff" || !mustLift && (dist < 6 || !wide && dist < 19 && ground.lane > .1) {
					continue
				}
				w = m.loftWindow(p, q, from, route)
			} else if mustLift {
				continue
			}
			clearance := clamp(w.lane/.33, -1.5, 1)
			settle := clamp(w.receive/.55, -1.5, 1)
			value := desire + 1.45*clearance + 1.85*settle
			if m.readsPress() && !forced && !lob {
				value += m.beyondPress(p, q, from, route, w)
				if m.regroups() && m.attacking(p.Side, from.X) < Length/3 && w.lane > 0 && w.receive > 0 {
					value += m.exitTime(i, j, route, w)
				}
				if m.readsLines() {
					value += m.keepMoving(p, q, route, w)
					if m.readsFinal() {
						value += m.nextLane(i, j, route, w)
					}
				}
			}
			if m.readsTouch() && !forced && !q.keeper() {
				value += m.continuation(p, q, route, w, lob)
				if m.attacksBox() && !lob {
					value += 6 * m.cutbackValue(p, q, from, route, w)
				}
			}
			// The receiver must not arrive after the pass has already gone.
			value -= 2.6 * max(0, q.arrivalAt(route.point, .8, m.Tick)-w.flight)
			if lob {
				if !wide && !forced {
					// If nobody can win the second ball a high delivery
					// buys little, even when it clears the first defender.
					_, help := m.nearest(p.Side, route.point, j, false)
					value -= clamp((help-9)*.13, 0, 1.35)
				}
				if m.attacksBox() {
					value -= m.dropRisk(p, q, route, w, ground, mustLift)
				}
				value -= .85 + .45*w.flight
				value += .6 * (q.Head - q.Touch)
				if wide {
					value += .36 * float64(t[cross])
				}
			}
			if m.readsRelay() && !forced {
				value -= 2.3 * m.pivotRisk(p, q, route, w)
				value += m.switchValue(p, q, route, w, lob)
			}
			if value > best.value {
				best = option{j, lob, wide, value}
			}
		}
	}
	return best.player, best.loft, best.wide
}
func (m *Match) exempt() bool {
	r := m.Restart
	return r != nil && (r.Why == "goal_kick" || r.Why == "throw" || r.Why == "corner")
}

// Read a timed run before the usual decision deadline. A defender who
// takes away the lane can still stop the pass even after a run starts.
func (m *Match) releaseRun(i int) bool {
	p, b := &m.Players[i], &m.Ball
	if p.keeper() || p.Busy > m.Tick || (m.Tick-b.Launched)%4 != 0 || m.Tick-b.Launched < int((.94-.28*p.Vision-.2*p.Touch)*Hz) || m.attacking(p.Side, b.P.X) > Length-16 {
		return false
	}
	for _, j := range m.Teams[p.Side].Slots {
		if j < 0 || j == i {
			continue
		}
		q := &m.Players[j]
		if q.RunUntil <= m.Tick || q.Busy > m.Tick {
			continue
		}
		line := m.lineAt(p.Side)
		if m.attacking(p.Side, q.P.X) > line+.18 || line < Length/2 || line > Length-5 {
			continue
		}
		d := m.lead(p, q, b.P)
		if m.attacking(p.Side, d.point.X) < line+.55 || d.point.Sub(b.P).Unit().Dot(p.Facing) < .32 || d.point.Sub(b.P).Len() > 17+15*p.Vision {
			continue
		}
		w := m.passingWindow(p, q, b.P, d)
		if w.lane > -.055 && w.receive > .15 && q.arrivalAt(d.point, .7, m.Tick) < w.flight+.08 {
			return m.prepareThrough(i, j, false, false)
		}
	}
	return false
}

// Commit only when leading a runner upfield. A pass to feet, emergency
// clearance, restart or square ball in the box has its own preparation time.
// The chosen line can close during the last stride. Freeze eligibility at
// contact with the ball, not when the runner was first spotted.
func (m *Match) prepareThrough(i, j int, loft, wide bool) bool {
	p, q := &m.Players[i], &m.Players[j]
	b := &m.Ball
	if m.Restart != nil || q.keeper() || q.Busy > m.Tick {
		return false
	}
	route := m.lead(p, q, b.P)
	dx := (route.point.X - q.P.X) * m.SideSign(p.Side)
	if dx < 1 || m.attacking(p.Side, route.point.X) < m.lineAt(p.Side)-1 {
		return false
	}
	turn := 1 - clamp(route.point.Sub(b.P).Unit().Dot(p.Facing), -1, 1)
	steps := int(math.Ceil((.31 - .14*p.Pass + .07*turn) * Hz))
	// The receiver already has momentum during the planting step.
	// Aim where the run continues, without assuming he will keep
	// accelerating or reading his next change of direction.
	path := route.point.Sub(q.P).Unit()
	// A runner bending to stay onside may brake before the pass.
	// Count only the distance he cannot shed before the kick, leaving
	// one scan to recognise the direction of the outgoing ball.
	v := max(0, q.V.Dot(path))
	time := min(v/q.acceleration(), max(0, float64(steps-4)*Step))
	ahead := time * (v - .5*q.acceleration()*time)
	point := route.point.Add(path.Times(ahead)).Field(.35)
	b.Plan = &Release{j, m.Tick + steps, point, loft, wide, false}
	return true
}

func (m *Match) closeBlock(s int, from, delta Vec) float64 {
	dir := delta.Unit()
	risk := 0.
	for _, j := range m.Teams[1-s].Slots {
		if j < 0 {
			continue
		}
		opp := &m.Players[j]
		rel := opp.P.Sub(from)
		if rel.Size2() > 16 || opp.Busy > m.Tick+3 {
			continue
		}
		along := rel.Dot(dir)
		if along <= 0 || along > delta.Len() {
			continue
		}
		at := rel.Add(opp.V.Times(along / 16))
		gap := math.Abs(dir.X*at.Y - dir.Y*at.X)
		risk = max(risk, clamp((1.15-gap)/.65, 0, 1)*clamp(along/.52, 0, 1))
	}
	return 3.5 * risk
}

// Predict the vulnerable part of a loft, from first playable head height
// down to the feet. A free end point is little use if the ball meets a
// defender on its way down or sails through the runner's stopping distance.
func (m *Match) dropRisk(p, q *Player, d delivery, high, low passWindow, forced bool) float64 {
	eta := high.flight
	b := &m.Ball
	delta := d.point.Sub(b.P)
	vz := m.loftRise(eta)
	height := min(1.84, b.Z+vz*vz/(2*gravity))
	t := (vz + math.Sqrt(max(0, vz*vz+2*gravity*(b.Z-height)))) / gravity
	t = min(t, eta)
	point := b.P.Add(delta.Times(t * (1 - .022*t) * (1 + .022*eta) / eta))
	own := q.arrivalAt(point, .55+.27*q.Head, m.Tick)
	danger := m.chaseBall(1-p.Side, point).arrival
	if g := m.Teams[1-p.Side].Slots[0]; g >= 0 {
		danger = min(danger, m.Players[g].arrivalAt(point, m.challengeReach(g, point), m.Tick))
	}
	risk := clamp((t+.12-danger)/.3, 0, 1) * clamp((own-danger+.16)/.4, 0, 1)
	// The terminal arc can also hit a different team-mate in stride.
	for _, i := range m.Teams[p.Side].Slots {
		if i < 0 || &m.Players[i] == q || &m.Players[i] == p {
			continue
		}
		mate := &m.Players[i]
		if mate.P.Add(mate.V.Times(min(.5, t))).Sub(point).Size2() < 1.6 {
			risk += .45
			break
		}
	}
	if !forced {
		clear := clamp((low.lane+.02)/.15, 0, 1) * clamp((low.receive+.02)/.2, 0, 1)
		risk += clear * (.55 + max(0, eta-low.flight))
	}
	return 1.85 * risk
}
