package pitch

import "math"

// A planted foot and time to read the pass are prerequisites. Compare the
// redirect against the cost of cushioning first, including body rotation,
// incoming momentum and an opponent about to close the lane.
func (m *Match) firstShot(t touch, incoming Vec, sight, load float64) bool {
	b, i := &m.Ball, t.player
	p := &m.Players[i]
	if b.Last < 0 || b.Last == i || p.Busy > m.Tick || b.Z > .39 || math.Abs(b.VZ) > 3.8 ||
		t.rangeTo > .72 || sight < .94-.32*p.Vision || m.attacking(p.Side, b.P.X) < Length-13 {
		return false
	}
	goal := m.spot(p.Side, Length, Width/2).Sub(b.P)
	aim := goal.Unit()
	forward := aim.Dot(p.Facing)
	reach := aim.Dot(b.P.Sub(p.P))
	if forward < -.24 || reach < -.25 || aim.X*m.SideSign(p.Side) < .37 {
		return false
	}
	turn := .5 - .5*aim.Dot(incoming)
	skill := .5 * (p.Touch + p.finishing(goal.Len(), false))
	difficulty := load*(.46+.53*turn) + .22*(1-forward) + .21*max(0, t.rangeTo-.46)
	if difficulty > .42+.53*skill {
		return false
	}
	view := m.shootingView(p.Side, b.P)
	if view.angle < .32 || view.distance > 13 {
		return false
	}
	pressure := m.chaseBall(1-p.Side, b.P).arrival
	if g := m.Teams[1-p.Side].Slots[0]; g >= 0 {
		pressure = min(pressure, m.Players[g].arrivalAt(b.P, m.challengeReach(g, b.P), m.Tick))
	}
	urgency := clamp((.85-pressure)/.7, 0, 1)
	style := skill - .5*(p.Dribble+(p.Pass+p.Vision)*.5)
	now := view.quality() + .18*math.Abs(view.edge) + .34*style + .18*urgency + .035*float64(m.Teams[p.Side].Current[shooting]-2)
	if m.liveShots() {
		plan := m.shotPlan(p, view.distance, pressure, false, false)
		now += .41*(view.window(plan.scatter)-view.clear) - .18*math.Abs(view.edge)
	}
	// If there is time to set the ball, the gain in accuracy matters
	// more at range. Compare the alternative pass from this same observation.
	set := clamp((view.distance-6)/6, 0, 1) * (.24 + .11*(1-skill))
	cost := .52 + .29*difficulty + .045*(1-sight) + set*(1-.43*urgency)
	if now < cost || view.clear < .05 && math.Abs(view.edge) < .1 {
		return false
	}
	next := m.weigh(i)
	if now < next.release+.12*difficulty || now < next.carry+.14*difficulty-.18*urgency {
		return false
	}
	m.Teams[p.Side].Stats.Completed++
	m.emit("receive", p.Side, i, b.Last, p.Name+"迎球直接打门")
	m.Events[len(m.Events)-1].OneTouch = true
	p.RunUntil = 0
	m.shoot(i, false)
	return true
}

// Use the same projected goal face for choice and execution. The aim can
// change sides only before applying the original azimuth and height errors.
func (m *Match) aimSide(p *Player, from Vec, draw float64) float64 {
	view := m.shootingView(p.Side, from)
	return draw + view.edge*(.32+.36*p.Vision+.21*p.Finish)
}
