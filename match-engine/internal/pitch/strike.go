package pitch

import "math"

// The player chooses a balance of placement and pace. scatter describes
// the uncertainty in launch angles (radians), never a probability of scoring.
type shotPlan struct{ pace, scatter float64 }

func (m *Match) shotPlan(p *Player, d, pressure float64, penalty, header bool) shotPlan {
	b := &m.Ball
	aim := m.spot(p.Side, Length, Width/2).Sub(b.P).Unit()
	across := math.Abs(aim.X*p.V.Y - aim.Y*p.V.X)
	turn := .5 * (1 - clamp(aim.Dot(p.Facing), -1, 1))
	rush := clamp((.65-pressure)/.65, 0, 1)
	unset := .65*turn + .05*across + .36*rush
	skill := p.finishing(d, penalty)
	drive := clamp((d-5)/10+.65*(p.Strike-p.Finish)+.26*rush, 0, 1)
	// Drive through a set keeper's reaction window. A player who can
	// beat an advancing keeper with a placed shot can afford less power.
	if j := m.Teams[1-p.Side].Slots[0]; j >= 0 {
		gap := m.Players[j].P.Sub(b.P).Len()
		drive = max(drive, clamp((gap-4)/5+.45*(p.Strike-p.Finish), 0, 1))
	}
	if penalty {
		unset = 0
	}
	if header || (!penalty && b.Owner < 0) {
		// The ball is arriving with its own momentum. Cutting across it
		// or reversing it takes better timing than helping it on.
		v := b.V.Sub(p.V)
		load := math.Hypot(v.Len(), b.VZ) / 16
		change := .5 * (1 - v.Unit().Dot(aim))
		touch := p.Touch
		if header {
			touch = p.Head
			skill = (.75*p.Head + .25*skill) * p.power()
		}
		unset += load * (.26 + .65*change) * (1.18 - .72*touch)
	}
	pace := (17.2 + 7.8*p.Strike*p.power()) * (.74 + .26*drive)
	if header {
		pace = (6.5+6.1*p.Head)*p.power() + .32*math.Abs(b.V.Dot(aim))
	}
	// A hard swing compounds rather than cancels instability.
	scatter := (.028 + .078*(1-skill)) * (1 + .62*drive) * (1 + unset)
	if penalty {
		scatter *= .72 * (1 - .07*p.Skills["点球专家"])
	}
	return shotPlan{pace, scatter}
}

// How much of the opening remains useful after allowing for execution
// error? One exposed post can be attacked, but is not an extra open goal.
func (v viewOfGoal) window(scatter float64) float64 {
	margin := clamp(1-2*scatter/max(.01, v.angle), 0, 1)
	return margin * (v.clear + .5*math.Abs(v.edge)*(1-v.clear))
}

func (m *Match) strike(i int, penalty, header bool) {
	p, b := &m.Players[i], &m.Ball
	goal := m.spot(p.Side, Length, Width/2)
	view := m.shootingView(p.Side, b.P)
	plan := m.shotPlan(p, view.distance, m.chaseBall(1-p.Side, b.P).arrival, penalty, header)
	var free [5]float64
	if m.readsDuel() && !penalty {
		view, free = m.readMouth(p.Side, b.P, 0, plan.pace)
	}
	side := m.roll() - .5
	if !penalty {
		side += view.edge * (.32 + .36*p.Vision + .21*p.Finish)
	}
	// Place the ball in the gap between the post and the keeper's
	// projected shoulder. A player cannot compensate in advance for
	// the actual error of the kick, especially against a closing keeper.
	half := GoalSpan/2 - frameRadius
	dirY := math.Copysign(1, side)
	target := 0.
	if k := m.Teams[1-p.Side].Slots[0]; k >= 0 {
		g := &m.Players[k]
		t := math.Abs(goal.X - b.P.X)
		frac := 1 - math.Abs(goal.X-g.P.X)/max(.1, t)
		if frac > 0 {
			centre := b.P.Y + (Width/2-b.P.Y)*frac
			future := g.P.Y + g.V.Y*min(.24, frac*view.distance/plan.pace)
			// Account for a lateral step if the keeper has time to move.
			time := frac * view.distance / plan.pace
			reach := .85 + min(1.45, 4*max(0, time-.2))
			edge := (dirY*(future-centre) + reach) / frac
			target = clamp((half+edge)*.5, 0, half-.20)
		}
	}
	if m.readsDuel() && !penalty {
		// An inside gap can be better than aiming around the keeper
		// directly into the covering defender. Preserve placement if
		// the two lanes are similarly open.
		outside, inside := 0, 1
		if dirY > 0 {
			outside, inside = 4, 3
		}
		want := .4 * (GoalSpan/2 - Radius)
		if target > want {
			target -= (target - want) * max(0, free[inside]-free[outside])
		}
		if gap := free[2] - max(free[outside], free[inside]); gap > 0 {
			target *= 1 - gap
		}
	}
	if m.readsSpace() && !penalty && !header && m.chipTime(p, goal.Sub(b.P), m.chaseBall(1-p.Side, b.P).arrival) > 0 {
		// The vertical gap is above the keeper. Aiming outside his
		// shoulder as well would discard the safer central landing.
		target = 0
	}
	goal.Y += dirY * target
	if m.readsCarry() && !penalty && !header && b.Owner == i && view.distance > 9 && m.chipTime(p, m.spot(p.Side, Length, Width/2).Sub(b.P), m.chaseBall(1-p.Side, b.P).arrival) <= 0 {
		lane := m.shootingLane(p, b.P, 0, plan)
		if lane.opening > 0 {
			goal.Y += clamp((view.distance-9)/3, 0, 1) * (Width/2 + lane.aim - goal.Y)
		}
	}
	v := goal.Sub(b.P)
	// High strikes trade accuracy for height. Do not clip the target to
	// the frame or guarantee arrival. Ground impacts use the live solver.
	high := m.roll()
	z := .26 + 1.47*high*high
	spin, method, hang := 0., "", 0.
	if header {
		z *= .64
	} else if m.readsSpace() && !penalty {
		action := m.chooseFinish(p, v, plan, m.chaseBall(1-p.Side, b.P).arrival)
		plan, spin, method, hang = action.plan, action.spin, action.kind, action.flight
		z = action.height + (high-.5)*.18
		high = clamp(z/1.73, 0, 1)
	}
	// Independent normal deviations in azimuth and elevation.
	r := math.Sqrt(-2 * math.Log(max(1e-12, m.roll())))
	pitch, yaw := math.Sincos(2 * math.Pi * m.roll())
	yaw *= r * plan.scatter
	pitch *= r * plan.scatter * (.66 + .34*high)
	pace := plan.pace * (1 + m.spread(.06))
	eta := max(.07, math.Hypot(v.Len(), z-b.Z)/pace)
	eta *= 1 + .022*eta
	if method == "lob" {
		// A short chip can fly above 45 degrees. Preserve the chosen hang time.
		eta = hang
	}
	vz := (z-b.Z)/eta + .5*gravity*eta
	elevation := clamp(math.Atan2(vz, pace)+pitch, -.88, .88)
	if method == "lob" {
		elevation = clamp(math.Atan2(vz, v.Len()*(1+.022*eta)/eta)+pitch, .05, 1.29)
	}
	// The grass is a collision surface even on a mishit.
	sin, cos := math.Sincos(elevation)
	lateral, forward := math.Sincos(yaw)
	dir := v.Unit()
	if spin != 0 {
		// Do not correct the bend for the yet-unknown launch error.
		time := max(.07, math.Hypot(v.Len(), z-b.Z)/plan.pace)
		time *= 1 + .022*time
		rise := (z-b.Z)/time + .5*gravity*time
		up, along := math.Sincos(math.Atan2(rise, plan.pace))
		dir = bendAim(dir, plan.pace*along, b.Z, plan.pace*up, spin, time)
		spin *= 1 + m.spread(.18*(1-p.Finish))
	}
	horizontal := dir.Times(forward).Add(Vec{-dir.Y, dir.X}.Times(lateral))
	// Both decisions precede the kick. A keeper who commits cannot see the
	// chosen velocity, and the taker cannot retarget after that commitment.
	if penalty && m.readsDuel() {
		m.preparePenalty(1 - p.Side)
	}
	m.kick(i, horizontal.Times(pace*cos), pace*sin, "shot", -1)
	b.Spin = spin
	m.emit("shot", p.Side, i, -1, p.Name+"起脚射门")
	m.Events[len(m.Events)-1].Technique = method
}
