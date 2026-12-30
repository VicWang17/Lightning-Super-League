package pitch

import "math"

// Strain is a short-term locomotor state. Fitness and Work remain the
// separate whole-match accounts. A full acceleration costs the change in
// kinetic energy per unit mass. Braking and cutting also demand effort.
// Long, easy jogs incur the normal fitness cost but allow recovery.
func (p *Player) exert(before Vec) {
	v := p.V
	pace := (5.25 + 3.65*p.Pace) * p.power()
	speed := v.Len()
	fraction := speed / pace
	dv := v.Sub(before)
	change := v.Size2() - before.Size2()
	// Removing the radial change leaves the part of the impulse spent
	// redirecting the run. Don't charge collision separation or animation.
	previous := before.Len()
	radial := speed - previous
	turn := math.Sqrt(max(0, dv.Size2()-radial*radial))
	work := (max(0, change) + .62*max(0, -change) + turn*min(speed, previous)) / (pace * pace)
	fast := clamp((fraction-.66)/.34, 0, 1)
	recovery := clamp(1-fraction/.82, 0, 1) * p.recoveryRate()
	// Changing direction at walking pace is much less taxing than
	// planting the foot at speed. The charge uses realised velocity.
	demand := clamp((max(speed, previous)/pace-.28)/.46, 0, 1)
	load := (.14*work*(.15+.85*demand) + .105*fast*fast*Step) * (1.16 - .31*p.Staying)
	p.Strain = clamp(p.Strain+(1-p.Strain)*load-p.Strain*recovery*Step, 0, 1)
}

func (p *Player) recoveryRate() float64 { return .046 + .026*p.Staying }

// Keep effort accounting synchronous. Nobody reads a teammate's partially
// updated workload. A restart still involves real runs and periods of rest.
func (m *Match) stride() {
	if !m.readsLines() {
		m.move()
		return
	}
	var before [36]Vec
	for i := range m.Players {
		before[i] = m.Players[i].V
	}
	if m.readsStride() && m.Tick%4 != 0 && m.Tick == m.Ball.Launched+1 {
		m.approachPass()
		m.guardLoss()
	}
	if m.regroups() {
		for i := range m.Players {
			m.Players[i].regainBase()
		}
		if m.Tick%4 != 0 && m.Ball.Launched == m.Tick-1 {
			m.recoverStep()
		}
	}
	m.move()
	for s := range m.Teams {
		for k, i := range m.Teams[s].Slots {
			if k > 0 && i >= 0 {
				p := &m.Players[i]
				p.exert(before[i])
				if m.readsStride() {
					p.stepFeet(m.Ball.Intended == i && m.Ball.delivery() && p.P.Sub(m.Ball.P).Size2() < 36)
				}
			}
		}
	}
}

// A ball in flight should not send both entire midfields into a sprint.
// Preserve the committed runner, receivers, duels, recovery runs and
// existing restart deadlines. Off the play, move with the block.
func (m *Match) shiftSpeed(p *Player, i int, d, speed float64) float64 {
	b := &m.Ball
	if r := m.Restart; r != nil {
		if r.Taker == i || r.Celebration != nil || r.Why == "penalty" {
			return speed
		}
		remaining := max(.25, float64(r.TakeAt-m.Tick)*Step-.45)
		return min(speed, max(.47*p.top(), d/remaining))
	}
	if i == b.Intended || b.Owner >= 0 || p.RunUntil > m.Tick || b.isShot() || b.Last < 0 || b.Gather != nil || b.Intended < 0 {
		return speed
	}
	// Do not use the opposition's receiving order to decide who can
	// challenge. A player near the visible path still reacts at full pace.
	rel := p.P.Sub(b.P)
	dt := clamp(rel.Dot(b.V)/max(.01, b.V.Size2()), 0, .6)
	distance := rel.Sub(b.V.Times(dt)).Size2()
	if p.Mark > 0 && b.Last >= 0 && m.Players[b.Last].Side != p.Side {
		q := &m.Players[p.Mark-1]
		// Match a runner attacking the blind side while the pass is
		// in flight. A stationary decoy does not call for a sprint.
		if q.active() && m.SideSign(p.Side)*q.V.X < -1 && q.P.Sub(p.P).Size2() < 10*10 {
			return speed
		}
	}
	if distance < 5*5 {
		return speed
	}
	return min(speed, p.top()*(.527+.12*boolf(d > 13)))
}
