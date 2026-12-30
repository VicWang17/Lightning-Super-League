package pitch

import "math"

// The internal angle bisector intersects the goal in the ratio of the two
// distances to the posts. Step out along it, never beyond the attacker.
func (m *Match) guardGoal(side int, ball Vec) Vec {
	x, y := max(.01, m.attacking(side, ball.X)), ball.Y-Width/2
	half := GoalSpan / 2
	near, far := math.Hypot(x, y+half), math.Hypot(x, y-half)
	base := half * (near - far) / (near + far)
	// Outside the posts the priority is to close the near side. In a central
	// one-on-one, narrow both angles, but keep room to react to a square pass.
	central := clamp((half+4-math.Abs(y))/4, 0, 1)
	close := clamp((12-x)/7, 0, 1) * central
	// With cover in the lane, rushing at the ball exposes the cutback.
	if m.readsDuel() && x < 12 {
		// Once the carrier has opened up, a long charge cannot finish
		// before the shot. Protect the near post and set the feet.
		canStrike := 0.
		if m.Ball.Owner >= 0 {
			p := &m.Players[m.Ball.Owner]
			toGoal := m.spot(side, 0, Width/2).Sub(ball).Unit()
			canStrike = clamp(.5+.5*p.Facing.Dot(toGoal), 0, 1) * clamp((x-3.2)/2, 0, 1)
		}
		close *= (1 - m.laneCover(side, ball)) * (1 - canStrike)
	} else if x < 12 {
		_, cover := m.nearest(side, ball, -1, false)
		close *= clamp((cover-.7)/2.4, 0, 1)
	}
	step := 1.25 + clamp((x-9)*.10, 0, 4.5) + 3.45*close
	t := min(.90, step/math.Hypot(x, y-base))
	return m.spot(side, max(.18, t*x), Width/2+base+t*(y-base))
}

func (g *Player) reactionTime() float64 {
	return max(.10, (6.2-3.6*g.Reaction*g.power()-g.Skills["神反应"])*Step)
}

func (g *Player) reactionTicks() int {
	// Count complete observation intervals. No reach toward the shot on
	// the interval in which the ball is first seen.
	return int(math.Ceil(g.reactionTime() / Step))
}

// Read the *current* tangent of the moving ball. No precomputed final
// destination, post rebound or scoring projection is available to the keeper.
func (m *Match) readShot() {
	b := &m.Ball
	if !b.isShot() || b.Last < 0 {
		return
	}
	side := 1 - m.Players[b.Last].Side
	i := m.Teams[side].Slots[0]
	if i < 0 {
		return
	}
	g := &m.Players[i]
	if g.pose(m.Tick) == "dive" {
		// The first two intervals after planting still contribute impulse.
		age := m.Tick - g.Started
		if age == 1 || age == 2 {
			g.V.Y *= 1.52
		}
		return
	}
	if m.Tick-b.Launched <= g.reactionTicks() || g.Busy > m.Tick {
		return
	}
	forward := m.SideSign(side)
	rel := g.P.Sub(b.P)
	eta := rel.Dot(b.V) / max(.01, b.V.Size2())
	if eta < 0 || b.V.X*forward >= 0 {
		return
	}
	tangent := b.V
	if b.Spin != 0 {
		tangent = rotate(tangent, m.bendRead(g, eta))
		eta = max(0, rel.Dot(tangent)/max(.01, b.V.Size2()))
	}
	cross := b.P.Add(tangent.Times(eta))
	y := clamp(cross.Y, Width/2-3.5, Width/2+3.5)
	g.Target = Vec{g.P.X, y}
	if eta > .43 {
		return
	}
	high := max(0, b.Z+b.VZ*eta-.5*gravity*eta*eta-1)
	sideGap := cross.Y - g.P.Y
	// Plant, push off and commit. A high dive spends more of its impulse
	// lifting the body. A keeper already moving the wrong way loses range.
	direction := math.Copysign(1, sideGap)
	speed := (3.5 + 2.9*g.Reaction) * g.power()
	speed *= 1 - .18*clamp(high, 0, 1)
	speed += min(0, g.V.Y*direction) * .55
	miss := cross.Sub(g.P).Len()
	if miss < .67 || miss > 1.75+max(0, speed)*eta || high > 1.55 || math.Abs(sideGap) < .24 {
		return
	}
	g.animate(m.Tick, "dive", 16)
	g.Busy = m.Tick + 19
	g.V = Vec{.28*g.V.X + .35*forward, direction * max(.5, speed) / (1.52 * 1.52)}
}

type reachTest func(kind string, reach, low, high, left, right float64)

// Sweep separate body and hand volumes against the same interval as the
// ball. The hands do not become a full-radius wall on the first dive frame.
func (m *Match) shotReach(g *Player, rel, dv Vec, lo, hi, closest float64, check reachTest) {
	h := float64(g.Height) / 100
	// Use the time of closest approach, not the end of a future frame.
	u := clamp(closest, lo, hi)
	elapsed := (float64(m.Tick-m.Ball.Launched-1)+u)*Step - g.reactionTime()
	set := clamp(elapsed/.19, 0, 1)
	diving := g.pose(m.Tick) == "dive"
	if diving {
		age := (float64(m.Tick-g.Started) + u) * Step
		set = clamp(age/.30, 0, 1)
		h -= set * .6
	}
	check("keeper", .39, 0, h, lo, hi)
	if diving && math.Abs(g.V.Y) > .01 {
		sign := math.Copysign(1, g.V.Y)
		var ok bool
		lo, hi, ok = clipAxis(-sign*rel.Y, -sign*dv.Y, 0, 2, lo, hi)
		if !ok {
			return
		}
	}
	// Arms open across the body, not a metre ahead or behind it.
	// Bound forward reach by forearm/stride length and ball radius.
	// The animation turns with lateral velocity in a dive. The blocking
	// plane stays across the goal, even as the model rotates.
	facing := Vec{m.SideSign(g.Side), 0}
	lo, hi, ok := clipAxis(-rel.Dot(facing), -dv.Dot(facing), -.28, .32*float64(g.Height)/100+Radius, lo, hi)
	if !ok {
		return
	}
	// A set stance can block with the shins and open arms even if there
	// is no time for a deliberate save. Extra reach develops after reading.
	// A balanced keeper can start with arms open. Committing to a
	// dive must not cause the leading arm to retract on the first step.
	span := .55 + .12*g.Keeping + .30*clamp(1-g.V.Len()/6, 0, 1)
	if diving {
		span = (.46+.05*g.Keeping)*float64(g.Height)/100 + Radius
		span += .60 * set
	} else {
		span += .24 * set
	}
	if m.attacking(g.Side, g.P.X) <= 2 {
		span += .085 * g.Skills["门线技术"] * set
	}
	shoulder := h * .82
	if diving {
		shoulder += .32 * set
	}
	check("keeper", span, .48, shoulder, lo, hi)
	check("keeper", span-.08*(1-set), 0, .48, lo, hi)
	check("keeper", .39+.78*(span-.39), shoulder, h+.44*set, lo, hi)
}

func (m *Match) meetShot(t touch, onTarget bool) bool {
	b, g := &m.Ball, &m.Players[t.player]
	b.Spin = 0
	s := g.Side
	rel := b.V.Sub(g.V)
	speed := math.Hypot(rel.Len(), b.VZ)
	ready := m.Tick-b.Launched > g.reactionTicks()
	stretch := max(0, t.rangeTo-.28) + .48*math.Abs(t.height-1)
	// Absorb a ball in line with the chest. At full stretch or against a
	// driven ball the same contact only redirects the remaining momentum.
	hold := ready && speed*(1+.66*stretch) <= (13+15*g.Keeping)*math.Sqrt(g.power()) && stretch < .55+.38*g.Keeping
	if m.readsDuel() {
		hold = m.cushion(g, t, rel)
	}
	recovering := m.layers() && m.resetting(g)
	if recovering {
		hold = false
		ready = false
	}
	action := "挡开来球"
	if hold {
		action = "抱住来球"
	}
	if onTarget {
		m.Teams[s].Stats.Saves++
		m.Teams[1-s].Stats.OnTarget++
	}
	m.emit("save", s, t.player, b.Last, g.Name+action)
	e := &m.Events[len(m.Events)-1]
	if onTarget {
		e.Flight = "shot"
	} else {
		e.Flight = "claim"
	}
	if g.pose(m.Tick) != "dive" && !(m.layers() && m.resetting(g)) {
		g.animate(m.Tick, "save", 15)
	}
	if !recovering {
		g.Busy = max(g.Busy, m.Tick+10)
	}
	if hold {
		m.trap(t.player)
		b.Z = 1.05
		return true
	}
	// A reflex block rebounds into play. A prepared hand can steer the
	// ball out to the side. Never add energy to a slow incoming shot.
	gap := b.P.Y - g.P.Y
	flank := math.Copysign(1, gap+.08*b.V.Y)
	push := .38 * clamp(math.Abs(gap), 0, 1)
	if ready {
		push += .46 + .47*g.Keeping
	}
	out := Vec{m.SideSign(s), .52*b.V.Unit().Y + flank*push}
	rebound := math.Hypot(b.V.Len(), b.VZ) * (.36 + .14*clamp(stretch, 0, 1))
	b.V = out.Unit().Times(.94 * rebound)
	b.VZ = min(2.8, .3*rebound)
	b.Last, b.Intended, b.Launched = t.player, -1, m.Tick
	b.Offside, b.ReboundShot, b.Flight, b.Bounces = false, false, "parry", 0
	if m.layers() {
		b.Spill = true
	}
	return true
}
