package pitch

import "math"

// The ordinary chase excludes goalkeepers. Within the penalty area a
// keeper racing to collect the pass can close an otherwise open window.
func (m *Match) deliveryDeadline(side int, at Vec) float64 {
	deadline := m.chaseBall(side, at).arrival
	if id := m.Teams[side].Slots[0]; id >= 0 && m.inArea(side, at) {
		k := &m.Players[id]
		deadline = min(deadline, k.arrivalAt(at, .85+.52*k.Keeping, m.Tick))
	}
	return deadline
}

// Estimate the velocity *at* reception. Separation perpendicular to
// the pass consumes acceleration that cannot also be used to brake.
// Blend corrections by the passer's ability to read a moving receiver.
func (m *Match) rollingWeight(p, q *Player, from Vec, d delivery) delivery {
	path := d.point.Sub(from)
	dist := path.Len()
	dir := path.Unit()
	t := dist / d.ground
	t *= 1 + .085*t
	dv := d.point.Sub(q.P).Times(1 / t).Sub(q.V)
	at := q.V.Add(dv.Limit(.5 * t * q.acceleration()))
	// Leave enough of the stroke to direct the next touch. Relative
	// speed includes the crossing component, even for a square pass.
	across := at.X*dir.Y - at.Y*dir.X
	front := .5 - .5*q.Facing.Dot(dir)
	soft := (8 + 6*q.Touch + 2*front) * q.power()
	safe := math.Sqrt(max(0, soft*soft-across*across)) + at.Dot(dir) + .17*dist
	// Weigh a pass into a run against the receiver's time to the spot.
	arrive := q.arrivalAt(d.point, .6, m.Tick)
	if arrive > t {
		safe = min(safe, dist/arrive+.085*dist)
	}
	if safe >= d.ground {
		return d
	}
	// A marked target needs the ball before his opponent. Do not take
	// the pace off a penetrative ball to force an easy first touch.
	threat := m.deliveryDeadline(1-p.Side, d.point)
	if threat < t+.55 {
		// A defender already at the spot cannot be beaten just by
		// kicking harder. Retain some weight for the first touch.
		urgent := clamp((t+.55-threat)/.55, 0, 1)
		safe += .75 * urgent * (d.ground - safe)
	}
	d.ground -= (.42 + .58*p.Vision) * max(0, d.ground-max(6, safe))
	return d
}

// For a dropping pass the cost of buying horizontal time is a steeper
// arrival. Choose a hang time with both components in the estimate. The
// same time is used for lane checks, launch and spin compensation.
func (m *Match) hangTime(p, q *Player, from Vec, d delivery) float64 {
	path := d.point.Sub(from)
	dist := path.Len()
	base := clamp(dist/d.pace+.23, .76, 2.15)
	if m.Restart != nil || q.keeper() || dist < 6 {
		return base
	}
	dir := path.Unit()
	along := q.V.Dot(dir)
	// At a stationary target near the same height: minimise squared
	// arrival speed (L/t)^2+(g*t/2)^2. Limit the extra air time by
	// separation and allow a runner already matching the ball's pace.
	ideal := math.Sqrt(2 * dist / gravity)
	drop := dist/base*(1-.022*base) - along
	need := clamp((drop-(8+5*q.Touch)*q.power())/4, 0, 1)
	if need <= 0 || ideal <= base {
		return base
	}
	deadline := m.deliveryDeadline(1-p.Side, d.point)
	spare := clamp(deadline-base-.16, 0, min(.32, 2.15-base))
	return base + min(spare, ideal-base)*need*(.45+.55*p.Vision)
}
