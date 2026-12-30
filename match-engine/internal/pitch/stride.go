package pitch

import "math"

// FootPhase advances by one per step, two per full gait cycle. At very
// low speed the player can plant either foot. No clock-based synchrony.
// Use realised running speed, not a requested sprint or crowd separation.
func (p *Player) stepFeet(preparing bool) {
	speed := p.V.Len()
	if speed < .05 {
		return
	}
	run := clamp(speed/p.top(), 0, 1)
	hz := (1.65 + 2.5*run) * min(1, speed/1.45)
	if preparing {
		// Shorter adjustment steps, within the same running speed.
		hz += min(1, speed/2) * (4.15 - hz) * (.28 + .28*p.Touch)
	}
	p.FootPhase += Step * hz
	if p.FootPhase >= 2 {
		p.FootPhase -= 2
	}
}

// Triangular swing for alternate feet. Side is the request across the
// running axis. A player jogging in balance can switch feet more easily.
func (p *Player) balance(side float64) float64 {
	stride := 1 - 2*math.Abs(1-p.FootPhase)
	extent := clamp(p.V.Len()/p.top(), 0, 1)
	return 1 - extent*(.55*(1-math.Abs(stride))+.45*max(0, -stride*side))
}

func (p *Player) carryFoot(dir Vec) Vec {
	step := 1 - 2*math.Abs(1-p.FootPhase)
	motion := min(1, p.V.Len()/p.top())
	return dir.Times(.33 + motion*(.04+.07*math.Abs(step))).Add(Vec{-dir.Y, dir.X}.Times(.07 * step * motion))
}

func (b *Ball) delivery() bool {
	return b.Flight == "pass" || b.Flight == "chip" || b.Flight == "cross"
}

// How much of a normal outward reach is available, given the approach,
// the loaded leg and the time available to react to this actual kick?
func (m *Match) footSet(p *Player, normal Vec) float64 {
	view := .5 + .5*p.Facing.Dot(normal)
	side := p.Facing.X*normal.Y - p.Facing.Y*normal.X
	age := float64(m.Tick-m.Ball.Launched) * Step
	ready := clamp((age-.065)/(.34-.12*p.Read), 0, 1)
	// A planted player can turn into a lateral ball. A runner
	// needs more time to unload the far foot.
	stance := clamp(1-p.V.Len()/p.top(), 0, 1)
	return ready * (.48 + .52*view + .52*(1-view)*stance*min(1, 2*view)) * p.balance(side)
}

// Keep the body in the swept search even when there is no time to
// extend a leg. Take a ball passing through the stance closer to the
// instep. A ball travelling wide still needs an actual stretch.
// Uses just the current relative tangent, never a later simulated pose.
func (m *Match) footReach(i int, rel, dv Vec, limit float64, foe bool) float64 {
	p, b := &m.Players[i], &m.Ball
	available := m.footSet(p, rel.Times(-1).Unit())
	const planted = .365
	reach := planted + (limit-planted)*available
	if !foe && i != b.Intended && b.Intended >= 0 && i != b.Last {
		// Let a team-mate's pass run when the line can be seen.
		if p.Facing.Dot(b.V.Unit()) < .2 && m.Tick-b.Launched >= 4 {
			return planted
		}
	}
	if dv.Size2() < 1e-10 || rel.Dot(dv) >= 0 {
		return reach
	}
	miss := rel.Add(dv.Times(-rel.Dot(dv) / dv.Size2())).Len()
	// A deliberate interception prioritises reaching the ball early.
	if foe {
		return min(reach, max(.55, miss+.15))
	}
	// A runner touches farther ahead to keep moving. At rest
	// the foot can absorb the ball within the controlled radius.
	forward := clamp(p.V.Len()/p.top(), 0, 1)
	return min(reach, max(.405+.17*forward, miss+.075))
}

// Use the actual point of first contact. A prepared player can withdraw
// the foot in the direction of the ball. Being on the wrong leg or
// catching it up by the knee leaves very little stroke.
func (m *Match) withdrawFoot(p *Player, normal Vec, v Vec, gap, set float64) float64 {
	vertical := clamp((.89-m.Ball.Z)/.53, 0, 1)
	stroke := clamp((.89-gap)/.46, 0, 1)
	return min(max(0, -v.Dot(normal)), (1.1+1.7*p.Touch)*set*vertical*stroke)
}

// Shorten the last steps only on a course which actually meets the ball.
// Preserve the lateral part of the intercept and the acceleration budget.
// Don't brake on a through ball or while racing an opponent to the spot.
func (m *Match) approachPass() {
	b := &m.Ball
	if b.Intended < 0 || !b.delivery() {
		return
	}
	p := &m.Players[b.Intended]
	if p.keeper() || p.Busy > m.Tick {
		return
	}
	dir := b.V.Unit()
	along := p.P.Sub(b.P).Dot(dir)
	speed := b.V.Len()
	if along <= 0 || speed < 3 || along > speed*1.15 || p.V.Dot(dir) > 1 {
		return
	}
	closingSpeed := max(1, speed-p.V.Dot(dir))
	time := along / closingSpeed
	drag := .085
	if b.Z > Radius || b.VZ > 0 {
		drag = .022
	}
	time += drag * time * time * speed / closingSpeed
	if time > 1 || time < Step || b.Z+(b.VZ-.5*gravity*time)*time > 1.36 {
		return
	}
	next := b.P.Add(b.V.Times(time * (1 - drag*time)))
	if next.Sub(p.P.Add(p.V.Times(time))).Size2() > 2.25 {
		return
	}
	if m.deliveryDeadline(1-p.Side, next) < time+.14 {
		return
	}
	move := p.Target.Sub(p.P)
	closing := -move.Dot(dir)
	if closing <= 0 {
		return
	}
	// A few short steps into the pass instead of a head-on sprint.
	slow := (.45 + .5*time) / 1.68
	if closing > slow {
		p.Target = p.Target.Add(dir.Times(closing - slow)).Field(.18)
	}
}
