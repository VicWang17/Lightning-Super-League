package pitch

import "math"

// A player can line up a deliberate header only after reading the flight.
// Looking over a shoulder costs time. Already leaving the contact envelope
// cannot grant a fresh reach in the opposite direction.
func (m *Match) prepared(i int, relative, velocity Vec) bool {
	p := &m.Players[i]
	toward := relative.Unit().Times(-1)
	turn := 1 - clamp(toward.Dot(p.Facing), -1, 1)
	need := .32 - .14*p.Head + .12*turn
	if p.pose(m.Tick) == "jump" {
		need -= .055
	}
	age := Step * float64(m.Tick-m.Ball.Launched)
	return age >= need && (relative.Dot(velocity) <= 0 || m.Ball.VZ < -.8)
}

// Approximate the moving head by a sphere at the player's real jump height.
// Its centre moves linearly during one substep. Ball height still follows the
// arc; refine the first root on the approaching side to avoid phantom touches.
func (m *Match) glance(i int, a path, start, end Vec, until float64) (touch, bool) {
	p := &m.Players[i]
	const reach = Radius + .125
	z := float64(p.Height)/100 - .12 + p.heightAt(m.Tick)
	v, delta := a.start.Sub(start), a.delta.Sub(end.Sub(start))
	lo, hi, ok := disk(v, delta, reach)
	if !ok {
		return touch{}, false
	}
	hi = min(hi, until)
	if hi < lo {
		return touch{}, false
	}
	gap := func(u float64) float64 {
		dz := a.height(u) - z
		return v.Add(delta.Times(u)).Size2() + dz*dz - reach*reach
	}
	slope := func(u float64) float64 {
		return v.Add(delta.Times(u)).Dot(delta) + (a.height(u)-z)*(a.rise+2*u*a.curve)
	}
	if slope(lo) >= 0 {
		return touch{}, false
	}
	if gap(lo) > 0 {
		if slope(hi) > 0 {
			l, r := lo, hi
			for range 18 {
				mid := (l + r) * .5
				if slope(mid) > 0 {
					r = mid
				} else {
					l = mid
				}
			}
			hi = (l + r) * .5
		}
		if gap(hi) > 0 {
			return touch{}, false
		}
		for range 18 {
			mid := (lo + hi) * .5
			if gap(mid) > 0 {
				lo = mid
			} else {
				hi = mid
			}
		}
		lo = hi
	}
	n, dz := v.Add(delta.Times(lo)), a.height(lo)-z
	length := math.Sqrt(n.Size2() + dz*dz)
	if length < 1e-8 {
		return touch{}, false
	}
	return touch{player: i, at: lo, kind: "deflection", normal: n.Times(1 / length), vertical: dz / length, height: a.height(lo), rangeTo: n.Len()}, true
}

func (m *Match) deflect(t touch) {
	p, b := &m.Players[t.player], &m.Ball
	normal := b.V.Sub(p.V).Dot(t.normal) + b.VZ*t.vertical
	if normal < 0 {
		// Only normal velocity reverses and dissipates. A grazing ball keeps
		// travelling, unlike a new kick aimed at the opposite end of the field.
		b.V = b.V.Sub(t.normal.Times(1.42 * normal))
		b.VZ -= 1.42 * normal * t.vertical
	}
	m.emit("deflection", p.Side, t.player, b.Last, p.Name+"碰到来球，皮球变向")
	b.ReboundShot = false
	b.Flight, b.Last, b.Launched = "deflection", t.player, m.Tick
	if !b.Offside {
		b.Intended = -1
	}
}
