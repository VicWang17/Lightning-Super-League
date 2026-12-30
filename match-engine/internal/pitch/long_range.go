package pitch

import "math"

// Project potential blocks onto the goal line, keeping the keeper's body
// and the outer reach of a dive separate. This is what the carrier can
// see before the strike, not the outcome of the shot or a save roll.
type shootingLane struct {
	aim, opening float64
}

func (m *Match) shootingLane(p *Player, from Vec, delay float64, plan shotPlan) shootingLane {
	goal := m.spot(p.Side, Length, Width/2)
	ray := goal.Sub(from)
	depth := math.Abs(ray.X)
	if depth < 1 {
		return shootingLane{}
	}
	distance := ray.Len()
	flight := distance / plan.pace
	flight *= 1 + .022*flight
	// Nine strips between the posts, with room for the whole ball.
	const half = GoalSpan/2 - Radius - frameRadius
	const cell = 2 * half / 9
	var free [9]float64
	for k := range free {
		free[k] = 1
	}
	for s := range m.Teams {
		for slot, j := range m.Teams[s].Slots {
			if j < 0 {
				continue
			}
			q := &m.Players[j]
			if p == q {
				continue
			}
			rel := q.P.Sub(from)
			u := rel.X / ray.X
			if u < -.12 || u > 1.2 || math.Abs(rel.Y-u*ray.Y) > 6.5 {
				continue
			}
			dt := clamp(u*flight, 0, flight)
			at := rel.Add(q.V.Times(min(.38, delay+dt)))
			u = at.X / ray.X
			if u <= 0 || u > 1.02 {
				continue
			}
			central := at.Y - u*ray.Y
			time := u * flight
			body := .19 + Radius
			reach := body
			keeper := slot == 0 && m.inArea(q.Side, q.P)
			if keeper {
				body = .55 + .12*q.Keeping + .30*clamp(1-q.V.Len()/6, 0, 1)
				left := max(0, time-max(q.reactionTime(), float64(q.Busy-m.Tick)*Step-delay))
				reach = body + .24*clamp(left/.19, 0, 1) + min(.42, max(0, left-.08))*(3.5+2.9*q.Reaction)*q.power()
			} else if q.Side != p.Side && float64(q.Busy-m.Tick)*Step < time+delay {
				// A driven shot above knee height can clear a stretched boot.
				height := Radius + (1.08-Radius)*u + 4.905*time*(flight-time)
				leg := clamp((1.1-height)/.44, 0, 1)
				reach += clamp((time-.075)/.20, 0, 1) * (.16 + leg*(.40+.26*q.Steal))
			}
			for k := range free {
				if free[k] == 0 {
					continue
				}
				y := float64(k-4) * cell
				gap := math.Abs(central-u*y) * depth / distance
				// A fully extended save needs a correct read and a timely plant.
				// Only the body rules out a corridor altogether.
				clear := clamp((gap-body)/.40, 0, 1)
				ready := clamp((gap-reach+.18)/.56, 0, 1)
				free[k] = min(free[k], clear*(.38+.62*ready))
			}
		}
	}
	// At range an isolated crack between defenders may be narrower than
	// the player's launch error. Average over neighbouring strips, counting
	// the part beyond the posts as unavailable.
	sigma := plan.scatter * distance * distance / depth
	shoulder := clamp(sigma/cell, .15, 2)
	var best shootingLane
	for k, f := range free {
		if f <= 0 {
			continue
		}
		total := f
		if k > 0 {
			total += shoulder * free[k-1]
		}
		if k < 8 {
			total += shoulder * free[k+1]
		}
		open := total / (1 + 2*shoulder)
		y := float64(k-4) * cell
		if open > best.opening || open == best.opening && (math.Abs(y) < math.Abs(best.aim) || y == -best.aim && p.Inclination > 0) {
			best = shootingLane{y, open}
		}
	}
	return best
}

// At distance compare a lane now with a lane after the next touch.
// Bringing the ball closer only has value if that touch is available.
// A better pass still competes on its original terms.
func (m *Match) weighRange(p *Player, c *choice, plan shotPlan, v viewOfGoal, next Vec, horizon, pressure, facing float64) {
	if v.distance <= 9 || facing < .15 || m.Ball.Z > .47 {
		return
	}
	weight := clamp((v.distance-9)/3, 0, 1)
	lane := m.shootingLane(p, m.Ball.P, 0, plan)
	if lane.opening < .04 {
		c.finish -= weight * max(0, c.finish)
		return
	}
	then := m.shootingLane(p, next, horizon, plan)
	goal := m.spot(p.Side, Length, Width/2)
	aim := goal.Sub(m.Ball.P).Unit()
	set := clamp((facing-.15)/.8, 0, 1) * clamp(1-math.Abs(aim.X*p.V.Y-aim.Y*p.V.X)/p.top(), 0, 1)
	skill := p.finishing(v.distance, false)
	// The vertical aperture also contracts with range. Use the same
	// angular error as the kick; this is not an extra random test.
	vertical := math.Erf((Bar/2 - Radius) / (math.Sqrt2 * .84 * plan.scatter * v.distance))
	precision := math.Erf(v.angle / (2 * math.Sqrt2 * plan.scatter))
	usable := lane.opening * math.Sqrt(vertical*precision)
	approach := m.chaseBall(1-p.Side, next).arrival
	close := clamp((horizon+.2-min(pressure, approach))/.45, 0, 1)
	closing := clamp(lane.opening-then.opening, 0, 1)
	risk := max(closing, close*lane.opening)
	appetite := float64(m.Teams[p.Side].Current[shooting] - 2)
	style := skill - .25*(p.Vision+p.Pass+2*p.Dribble)
	shot := (.32 + .60*usable + .18*(skill-.5)) * (.62 + .38*set)
	shot += .26*style + .044*appetite + .05*p.Inclination
	// A fresh, square striker seeing the keeper out of position can
	// hit early. A dribbler with an improving lane can keep advancing.
	keep := c.carry - .28*risk*(.55+.45*p.Vision)
	keep += .18 * max(0, then.opening-lane.opening)
	c.finish += weight * (shot - c.finish)
	c.carry += weight * (keep - c.carry)
}
