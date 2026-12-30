package pitch

import "math"

func rotate(v Vec, angle float64) Vec {
	s, c := math.Sincos(angle)
	return Vec{v.X*c - v.Y*s, v.X*s + v.Y*c}
}

// Angular rate a_perp / speed. Approximate the lift coefficient with
// the spin ratio R*omega/v and saturate it. The force changes direction,
// never speed. Grass contact dissipates the rotation much faster.
func (b *Ball) turnRate(airborne bool) float64 {
	speed := b.V.Len()
	lift := clamp(1.28*Radius*b.Spin/max(speed, 1), -.34, .34)
	rate := .054 * speed * lift
	if !airborne {
		rate *= .45
	}
	return rate
}

// Aim away from the target first. The same quadrature as live flight
// is cheap here because we only run it for a selected curling kick.
func bendAim(dir Vec, speed, z, vz, spin, eta float64) Vec {
	if spin == 0 {
		return dir
	}
	probe := Ball{V: Vec{speed, 0}, Z: z, VZ: vz, Spin: spin}
	for eta > 1e-9 {
		a, dt, ground := probe.arc(min(eta, Step))
		probe.travel(a, 1, dt)
		if ground {
			probe.bounce()
		}
		eta -= dt
	}
	return rotate(dir, -math.Atan2(probe.P.Y, probe.P.X))
}

// Read the bend only after several observations. Project the current
// tangent and observed lateral acceleration, not the kicker's target.
func (m *Match) bendRead(p *Player, t float64) float64 {
	b := &m.Ball
	if b.Spin == 0 {
		return 0
	}
	sight := clamp((float64(m.Tick-b.Launched)*Step-.08)/.28, 0, 1)
	return .5 * b.turnRate(b.Z > Radius || b.VZ > 0) * min(t, 1.5) * sight * (.4 + .55*p.Read + .25*boolf(p.keeper())*p.Reaction)
}

func (b *Ball) endTechnique() {
	b.Spill = false
	b.Attempt, b.Scramble = nil, nil
	b.Spin = 0
	if b.Flight == "push" {
		b.Flight = "loose"
		b.Intended = -1
	}
}

// A bent delivery should clear a marker better than a straight one.
// Compare both shoulders in the plane of the pass. A high ball already
// clearing the marker needs no further adjustment.
func (m *Match) passSpin(p *Player, delta Vec, eta, vz float64, wide bool) float64 {
	d := delta.Len()
	if d < 9 || p.keeper() || m.Restart != nil || m.Ball.Owner < 0 || p.Facing.Dot(delta.Unit()) < -.05 {
		return 0
	}
	skill := p.accuracy(d, wide, vz > 0)
	spin := (28 + 48*skill) * (.72 + .28*p.Touch)
	probe := Ball{Spin: spin, V: delta.Times(1 / eta)}
	bow := .125 * d * probe.turnRate(vz > 0) * eta
	if vz == 0 {
		bow /= 1 + .75*eta
	}
	if bow < .10 {
		return 0
	}
	dir := delta.Unit()
	orth := Vec{-dir.Y, dir.X}
	clearance := [3]float64{3, 3, 3}
	for _, j := range m.Teams[1-p.Side].Slots {
		if j < 0 {
			continue
		}
		q := &m.Players[j]
		rel := q.P.Sub(m.Ball.P)
		u := rel.Dot(dir) / d
		if u < .07 || u > .94 {
			continue
		}
		t := u * eta
		if m.Ball.Z+vz*t-4.905*t*t > float64(q.Height)/100+.38 {
			continue
		}
		y := rel.Add(q.V.Times(min(.44, t))).Dot(orth)
		for k := range clearance {
			// Positive spin starts on the negative shoulder.
			clearance[k] = min(clearance[k], math.Abs(y+float64(k-1)*4*u*(1-u)*bow))
		}
	}
	best := 1
	cost := .05 + .17*(1-skill) + .1*(1-p.Vision)
	for _, k := range []int{0, 2} {
		if min(1.8, clearance[k]) > clearance[best]+cost {
			best = k
		}
	}
	return float64(best-1) * spin
}
