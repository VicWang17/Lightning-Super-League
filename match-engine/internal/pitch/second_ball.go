package pitch

import "math"

func (m *Match) attackCross(p *Player) bool {
	return m.attacking(p.Side, p.P.X) > Length-10 && math.Abs(p.P.Y-Width/2) < 6 && m.Ball.Flight == "cross"
}

// Let a controllable, dropping ball reach the chest or foot only if
// the intended receiver can actually get there without being beaten.
// A waiting player still presents a physical head to an incoming ball.
func (m *Match) settle(i int) bool {
	p, b := &m.Players[i], &m.Ball
	if b.Last < 0 || b.Last == i || b.VZ > 1 || b.Z < 1.36 || p.pose(m.Tick) == "jump" {
		return false
	}
	// A spare defender may also bring a dropping pass down. Do not
	// wait on a shot, a parry or a cross into the defender's own area.
	if b.Flight != "chip" && b.Flight != "head" && b.Flight != "cross" || m.Players[b.Last].Side != p.Side && m.inArea(p.Side, b.P) {
		return false
	}
	if m.attackCross(p) {
		return false
	}
	dt := (b.VZ + math.Sqrt(b.VZ*b.VZ+2*gravity*(b.Z-1.28))) / gravity
	if dt > .75 {
		return false
	}
	at := b.P.Add(b.V.Times(dt * (1 - .022*dt)))
	// Also consider taking it on the foot after the chest window.
	foot := (b.VZ + math.Sqrt(b.VZ*b.VZ+2*gravity*(b.Z-.75))) / gravity
	toFoot := b.P.Add(b.V.Times(foot * (1 - .022*foot)))
	if p.arrivalAt(at, .53+.16*p.Touch, m.Tick) > dt+.025 {
		if p.arrivalAt(toFoot, .65+.30*p.Touch, m.Tick) > foot {
			return false
		}
		at, dt = toFoot, foot
	}
	if at != at.Field(.1) {
		return false
	}
	if j := m.Teams[1-p.Side].Slots[0]; j >= 0 && m.Players[j].arrivalAt(at, m.challengeReach(j, at), m.Tick) < dt+.3 {
		return false
	}
	if b.V.Sub(p.V).Len() > 12+8*p.Touch*p.power() {
		return false
	}
	return m.chaseBall(1-p.Side, at).arrival > dt+.30+.22*(1-p.Touch)
}

// Compare the open goal face with a cushion toward a nearby team-mate.
// The ball remains live after the header. No control or completed pass is
// awarded to the team-mate before contact.
func (m *Match) redirect(i, last int, height float64) {
	p, b := &m.Players[i], &m.Ball
	s := p.Side
	sign := m.SideSign(s)
	b.Z = height
	view := m.shootingView(s, b.P)
	centre := m.spot(s, Length, Width/2)
	ahead := centre.Sub(b.P).Unit()
	shot := view.quality() - .14*max(0, 1-ahead.Dot(p.Facing)) - .035*max(0, view.distance-7)
	if view.distance > 14 || ahead.X*sign < .26 {
		shot = -1
	}
	choice := -1
	option := .21
	line := m.lineAt(s)
	var toward Vec
	for k, j := range m.Teams[s].Slots {
		if k == 0 || j < 0 || i == j {
			continue
		}
		q := &m.Players[j]
		if q.Busy > m.Tick || m.attacking(s, q.P.X) > line+.18 {
			continue
		}
		dist := q.P.Sub(b.P).Len()
		reach := 10.
		if m.attacksBox() {
			reach = (7 + 4*p.Head) * 1.26
		}
		if dist < 2 || dist > reach {
			continue
		}
		point := q.P.Add(q.V.Times(min(.52, dist/13))).Field(.3)
		if m.attacking(s, point.X) < 8 {
			continue
		}
		lane, _ := m.corridor(s, b.P, point)
		safe := m.chaseBall(1-s, point).arrival
		dir := point.Sub(b.P)
		if m.attacksBox() {
			flight := clamp(dir.Len()/(7+4*p.Head), .42, 1.26)
			// A backward cushion can be played with the pace of the
			// delivery. Do not expect a player to drive a blind header
			// against the flight, through a marker or back into danger.
			angle := dir.Unit().Dot(p.Facing)
			glance := dir.Unit().Dot(b.V.Unit())
			if max(angle, glance) < -.36 || dir.Len() > reach || lane < 1.05 ||
				safe < flight+.11 || q.arrivalAt(point, .7, m.Tick) > flight+.1 ||
				m.attacking(s, point.X) < Length/3 && dir.X*sign < 0 && safe < flight+.58 {
				continue
			}
			if g := m.Teams[1-s].Slots[0]; g >= 0 && m.Players[g].arrivalAt(point, m.challengeReach(g, point), m.Tick) <= flight+.1 {
				continue
			}
		} else if lane < 1.05 || safe < max(.45, dir.Len()/10) {
			continue
		}
		quality := m.shootingView(s, point).quality()
		score := .27 + .12*dir.Unit().Dot(p.Facing) + .12*clamp(safe-dist/9, 0, 1) - .018*dist
		if m.attacksBox() {
			// A secure short layoff beats clearing to an unopposed opponent.
			score += .19 * clamp((safe-dir.Len()/(7+4*p.Head))/.85, 0, 1)
			score += .08 * max(0, dir.Unit().Dot(b.V.Unit()))
		}
		if m.attacking(s, point.X) > Length-14 {
			score += .6 * quality
		}
		if score > option {
			choice, toward, option = j, dir, score
		}
	}
	if shot > option {
		m.emit("header", s, i, last, p.Name+"抢点头球攻门")
		if m.liveShots() {
			m.strike(i, false, true)
			return
		}
		m.shoot(i, false)
		// The same intended aim must be reached from head height. Reducing
		// horizontal speed alone would turn a rising shot into a looping ball.
		scale := .68 + .17*p.Head
		// Preserve the archived order of rounding. On arm64 either
		// square could otherwise be fused with the addition after a
		// change to the surrounding decision code (pitch/6, game 24).
		speed := math.Sqrt(float64(b.V.X*b.V.X) + b.V.Y*b.V.Y)
		time := min(1.4, view.distance/max(1, speed))
		targetHeight := clamp(height+b.VZ*time-.5*gravity*time*time, .16, Bar+.65)
		actual := max(.06, time/scale)
		b.V = b.V.Times(scale)
		b.VZ = clamp((targetHeight-height)/actual+.5*gravity*actual, -8, 8)
		return
	}
	if choice >= 0 {
		q := &m.Players[choice]
		m.emit("header", s, i, last, p.Name+"头球摆渡给"+q.Name)
		dir := toward.Unit()
		miss := m.spread(.14*(1-p.Head) + .025)
		duration := clamp(toward.Len()/(7+4*p.Head), .42, 1.26)
		v := dir.Add(Vec{-dir.Y, dir.X}.Times(miss)).Times(toward.Len() / duration * (1 + .022*duration))
		m.kick(i, v, (.55-height)/duration+.5*gravity*duration, "head", choice)
		return
	}
	m.emit("header", s, i, last, p.Name+"将球顶向前场")
	direction := Vec{sign * (6 + 5*p.Head), m.spread(6)}
	if m.attacksBox() {
		direction = m.secondBallDirection(i, direction)
	}
	if !m.attacksBox() && (m.attacking(s, b.P.X) > Length-10 || math.Abs(b.P.Y-Width/2) > Width/2-5 && m.attacking(s, b.P.X) > Length/2) {
		// A wide attacker has a useful central second ball. Heading
		// straight forward here would simply concede a goal kick.
		inside := m.spot(s, Length-6, Width/2).Sub(b.P).Unit()
		direction = inside.Times(6 + 5*p.Head).Add(Vec{m.spread(1.6), m.spread(1.6)})
	}
	m.kick(i, direction, 2.3, "head", -1)
}

// No clean layoff. Compete for the next touch rather than always heading
// straight upfield. Near our goal the priority is clearing wide and away.
func (m *Match) secondBallDirection(i int, original Vec) Vec {
	p, b := &m.Players[i], &m.Ball
	s := p.Side
	x := m.attacking(s, b.P.X)
	sign := m.SideSign(s)
	speed := 6 + 5*p.Head
	dt := (2.3 + math.Sqrt(2.3*2.3+2*gravity*(b.Z-.82))) / gravity
	best := math.Inf(-1)
	direction := original
	for _, candidate := range [...]Vec{{sign, 0}, {sign, .82}, {sign, -.82}, {.18 * sign, 1}, {.18 * sign, -1}, m.spot(s, Length-7, Width/2).Sub(b.P)} {
		ray := candidate.Unit()
		if ray.X*sign < .4 && x < Length/3 || ray.X*sign < 0 && x < Length-10 {
			continue
		}
		at := b.P.Add(ray.Times(speed * dt * (1 - .022*dt)))
		// A clearance into touch is preferable to a free shot, but
		// heading out of play in an attacking position wastes the cross.
		value := .23*ray.X*sign + .17*ray.Dot(p.Facing)
		if at != at.Field(.2) {
			value -= 1.5
			if x < Length/3 && at.X > 0 && at.X < Length {
				value = -.22
			}
		} else {
			help := m.chaseBall(s, at)
			ours := help.arrival
			if help.first == i {
				ours = help.backup
			}
			theirs := m.chaseBall(1-s, at).arrival
			if g := m.Teams[1-s].Slots[0]; g >= 0 {
				theirs = min(theirs, m.Players[g].arrivalAt(at, m.challengeReach(g, at), m.Tick))
			}
			value += clamp(max(dt, theirs)-max(dt, ours), -1, 1)
			if x < Length/3 {
				value += .055 * (math.Abs(at.Y-Width/2) - math.Abs(b.P.Y-Width/2))
			}
		}
		if value > best {
			best = value
			direction = ray.Times(speed)
		}
	}
	across := direction.Unit()
	return direction.Add(Vec{-across.Y, across.X}.Times(original.Y * (.22 + .51*(1-p.Head))))
}
