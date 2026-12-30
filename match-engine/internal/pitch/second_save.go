package pitch

import "math"

func (b *Ball) rebound() bool { return b.Flight == "parry" || b.Flight == "deflection" }

// A second strike does not restart the keeper's first dive. Retain the
// actual moving body, constrained on the ground and with the leading
// arm on the committed side. Only a fresh plant allows another launch.
func (m *Match) resetting(g *Player) bool {
	return g.Busy > m.Tick && (g.Activity == "save" || g.Activity == "dive" && m.Ball.Launched > g.Started)
}

func (m *Match) followReach(i int, a path, start, end Vec, until float64) (touch, bool) {
	g := &m.Players[i]
	sign := m.SideSign(g.Side)
	lo, hi, ok := clipAxis(m.attacking(g.Side, a.start.X), sign*a.delta.X, -Radius, areaDepth, 0, until)
	if !ok {
		return touch{}, false
	}
	lo, hi, ok = clipAxis(a.start.Y-Width/2, a.delta.Y, -areaHalfWidth, areaHalfWidth, lo, hi)
	if !ok {
		return touch{}, false
	}
	rel, dv := a.start.Sub(start), a.delta.Sub(end.Sub(start))
	h := float64(g.Height) / 100
	up := clamp(1-float64(g.Busy-m.Tick)*Step/.38, 0, 1)
	if g.Activity == "save" {
		up = .72 + .28*up
	}
	height := h * (.36 + .64*up)
	best := touch{player: -1, at: 2}
	test := func(offset Vec, r, top float64) {
		d := rel.Sub(offset)
		l, u, hit := disk(d, dv, r)
		if !hit || max(l, lo) > min(hi, u, best.at) {
			return
		}
		t, ok := a.band(max(l, lo), min(hi, u, best.at), 0, top)
		if ok && t < best.at {
			best = touch{player: i, at: t, height: a.height(t), rangeTo: rel.Add(dv.Times(t)).Len(), kind: "keeper"}
		}
	}
	test(Vec{}, .39, height)
	// Arms in front of a crouching keeper can still block. The opposite
	// arm is folded under a keeper who has just landed on his side.
	if g.Activity == "dive" && math.Abs(g.V.Y) > .05 {
		side := math.Copysign(1, g.V.Y)
		test(Vec{0, side * .43}, .30, .44*h)
		test(Vec{0, side * .78}, .23, .33*h)
	} else {
		for _, y := range []float64{-.31, .31} {
			test(Vec{.12 * sign, y}, .23, .78*height)
		}
	}
	return best, best.player >= 0
}

// A deliberate block needs a visible incoming line and a planted leg.
// The body search always remains eligible. A lunge cannot start behind
// the defender or at the end of an interval and hit its beginning.
func (m *Match) legBlock(i int, a path, start, end Vec, until float64) (touch, bool) {
	hit, found := m.screenContact(i, a, start, end, until)
	p, b := &m.Players[i], &m.Ball
	if p.Busy > m.Tick || p.heightAt(m.Tick) > .08 || a.z > 1.15+math.Abs(a.rise)+math.Abs(a.curve) {
		return hit, found
	}
	rel, dv := a.start.Sub(start), a.delta.Sub(end.Sub(start))
	if rel.Dot(dv) >= 0 || rel.Size2() > 9 {
		return hit, found
	}
	toward := rel.Unit()
	view := clamp(.5+.5*p.Facing.Dot(toward), 0, 1)
	delay := .11 + .09*(1-p.Read) + .16*(1-view)
	startTime := float64(m.Tick-b.Launched-1) * Step
	if startTime+Step <= delay {
		return hit, found
	}
	side := p.Facing.X*toward.Y - p.Facing.Y*toward.X
	brace := p.balance(side) * (1 - .55*p.Load)
	limit := .65 + .30*p.Touch + .17 + .23*p.Steal + .085*p.Skills["拦截专家"]
	reach := (limit - .35) * brace * (.25 + .75*view)
	// Sweep an expanding radius against the relative flight. The lower
	// and upper bounds are times in this arc, including partial bounces.
	span := Step
	if b.V.Size2() > .01 {
		span = min(Step, a.delta.Len()/b.V.Len())
	}
	if span <= 0 {
		return hit, found
	}
	if found {
		until = min(until, hit.at)
	}
	lo := max(0, (delay-startTime)/span)
	if lo >= until {
		return hit, found
	}
	low, ok := a.band(lo, until, 0, .72)
	if !ok {
		return hit, found
	}
	// Split at full extension. The first root is entry. A short final
	// piece still tests a stationary maximum radius for a late ball.
	extend := .22 - .07*p.Steal
	full := (delay + extend - startTime) / span
	for low < until {
		high := until
		rate := 0.
		if low < full {
			high = min(high, full)
			rate = reach * span / extend
		}
		origin := rel.Add(dv.Times(low))
		radius := .35 + reach*clamp((startTime+span*low-delay)/extend, 0, 1)
		if dt, ok := expandingEntry(origin, dv, radius, rate); ok && dt <= high-low {
			u := low + dt
			gap := rel.Add(dv.Times(u))
			if a.height(u) <= .72 && gap.Dot(dv) < 0 && gap.Unit().Dot(p.Facing) > -.36 {
				return touch{player: i, at: u, kind: "stretch", height: a.height(u), rangeTo: gap.Len(), normal: gap.Unit()}, true
			}
		}
		low = high
	}
	return hit, found
}

func expandingEntry(d, v Vec, r, growth float64) (float64, bool) {
	c := d.Size2() - r*r
	if c <= 0 {
		return 0, true
	}
	// Stable form of the smaller nonnegative root, also valid when
	// the relative velocity and extension speed have equal magnitude.
	b := d.Dot(v) - r*growth
	disc := b*b - (v.Size2()-growth*growth)*c
	if disc < 0 || b >= 0 {
		return 0, false
	}
	return c / (math.Sqrt(disc) - b), true
}

// ReboundSource verifies a continuous free ball. A frame can be hit
// either before or after an intervention. A post alone earns no credit.
func ReboundSource(events []Event) bool {
	blockedAfterPost := false
	for k := len(events) - 1; k >= 0; k-- {
		e := events[k]
		switch e.Kind {
		case "miscontrol", "bounce", "added":
			continue
		case "post":
			if e.Flight == "shot" {
				return blockedAfterPost
			}
		case "save":
			return e.Flight == "shot" || e.Flight == "claim"
		case "block":
			return e.Flight == "shot" || e.Flight == "post"
		case "deflection":
			if e.Flight == "shot" {
				return true
			}
			if e.Flight == "post" {
				blockedAfterPost = true
			}
		default:
			return false
		}
	}
	return false
}
