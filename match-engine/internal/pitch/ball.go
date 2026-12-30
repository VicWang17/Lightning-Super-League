package pitch

import "math"

func (m *Match) kick(i int, v Vec, vz float64, what string, to int) {
	p, b := &m.Players[i], &m.Ball
	b.Attempt, b.Scramble = nil, nil
	b.Spill = false
	if m.coordinated() {
		b.Plan = nil
		m.flagBeyond(i)
	}
	b.PlantUntil = 0
	b.Check = nil
	if b.Break != nil {
		b.Break.Drive = 0
	}
	b.Owner = -1
	b.Last = i
	b.Intended = to
	b.Spin = 0
	b.V = v
	b.VZ = vz
	b.Launched = m.Tick
	b.ReboundShot = false
	b.Flight = what
	b.Bounces = 0
	b.Offside = false
	p.Busy = m.Tick + 7
	p.Facing = v.Unit()
	p.animate(m.Tick, "pass", 10)
	if what == "shot" {
		p.animate(m.Tick, "shoot", 14)
		m.Teams[p.Side].Stats.Shots++
	}
}
func (m *Match) trap(i int) {
	p := &m.Players[i]
	b := &m.Ball
	b.Attempt, b.Scramble = nil, nil
	b.Spill = false
	b.PlantUntil = 0
	b.P = p.P.Add(p.Facing.Times(.34)).Field(.02)
	b.Z = Radius
	b.Spin = 0
	b.V = p.V
	b.VZ = 0
	if m.coordinated() {
		b.Beyond = 0
		p.RunUntil = 0
		b.Plan = nil
		if b.Last >= 0 && m.Players[b.Last].Side != p.Side {
			for j := range m.Players {
				m.Players[j].Mark, m.Players[j].RunUntil = 0, 0
			}
		}
	}
	if m.readsBreak() && b.Last >= 0 && m.Players[b.Last].Side != p.Side {
		m.startBreak(p.Side)
	}
	if b.Break != nil {
		b.Break.Drive = 0
	}
	b.Owner = i
	b.Last = i
	b.Intended = -1
	b.ReboundShot = false
	b.Flight = "controlled"
	b.Offside = false
	b.Launched = m.Tick
	b.Bounces = 0
	tempo := m.Teams[p.Side].Current[tempo]
	if m.readsPressure() {
		// A player with time may take another touch. Pressure can bring this
		// deadline forward, but no instruction bypasses control of the ball.
		p.Decision = m.Tick + int((2.45+2.3*m.roll()-.22*float64(tempo-2))*Hz)
	} else {
		p.Decision = m.Tick + int((3.4+m.roll()*2.55-.53*float64(tempo))*Hz)
	}
	if m.readsPlay() && !p.keeper() {
		p.Inclination = m.spread(1)
	}
	if p.keeper() {
		p.Decision = m.Tick + int((2.5+m.roll()*2.3)*Hz)
	}
}
func (m *Match) pass(i, j int, loft, wide bool) {
	if m.Version == "pitch/3" {
		m.archivedPass(i, j, loft, wide)
		return
	}
	p, q := &m.Players[i], &m.Players[j]
	b := &m.Ball
	route := m.lead(p, q, b.P)
	if a := b.Plan; a != nil && a.Receiver == j {
		route.point = a.To
		route.ground = min(route.pace, 6+.79*route.point.Sub(b.P).Len())
		if m.readsSpace() {
			route = m.weightPass(p, q, b.P, route)
		}
	}
	speed := route.pace
	delta := route.point.Sub(b.P)
	accuracy := p.accuracy(delta.Len(), wide, loft)
	miss := .023 + (1-accuracy)*.095
	v := delta.Unit()
	delta = delta.Add(Vec{-v.Y, v.X}.Times(m.spread(miss * delta.Len())))
	vz := 0.0
	label, kind := "传向", "pass"
	hang := 0.
	if loft {
		eta := clamp(delta.Len()/speed+.23, .76, 2.15)
		if m.readsStride() {
			hang = m.hangTime(p, q, b.P, route)
			eta = hang
		}
		speed = delta.Len() / eta * (1 + .022*eta)
		vz = 4.905*eta + .54
		if m.coordinated() {
			vz = m.loftRise(eta)
		}
		kind, label = "chip", "挑传找"
		if wide {
			kind, label = "cross", "传中寻找"
		}
	} else {
		speed = route.ground
	}
	off := m.attacking(p.Side, q.P.X) > m.lineAt(p.Side)+.18
	exempt := m.exempt()
	spin := 0.
	dir := delta.Unit()
	if m.readsSpace() {
		dist := route.point.Sub(b.P).Len()
		eta := dist / max(.1, speed)
		if loft {
			eta = clamp(dist/route.pace+.23, .76, 2.15)
			if m.readsStride() {
				eta = hang
			}
		} else {
			eta *= 1 + .085*eta
			// The ball's controlled toe bob is not a separate bounce.
			if b.Owner == i && b.Z <= Radius+.036 {
				b.Z = Radius
			}
		}
		spin = m.passSpin(p, route.point.Sub(b.P), eta, vz, wide)
		if spin != 0 {
			dir = bendAim(dir, speed, b.Z, vz, spin, eta)
			spin *= 1 + m.spread(.16*(1-accuracy))
		}
	}
	m.kick(i, dir.Times(speed), vz, kind, j)
	b.Spin = spin
	b.Offside = off && !exempt
	m.Teams[p.Side].Stats.Passes++
	if m.coordinated() && m.Restart != nil && m.Restart.Why == "throw" {
		label = "将界外球掷给"
	}
	m.emit(kind, p.Side, i, j, p.Name+label+q.Name)
	if m.readsSpace() {
		e := &m.Events[len(m.Events)-1]
		if spin != 0 {
			e.Technique = "bend"
		} else if !loft && m.Restart == nil && route.point.Sub(q.P).X*m.SideSign(p.Side) > 1 && m.attacking(p.Side, route.point.X) > m.lineAt(p.Side) && !off {
			e.Technique = "through"
		}
	}
}
func (m *Match) shoot(i int, penalty bool) {
	if m.liveShots() {
		m.strike(i, penalty, false)
		return
	}
	p, b := &m.Players[i], &m.Ball
	sign := m.SideSign(p.Side)
	x := m.ownEnd(other(p.Side))
	rangeX := max(.55, (x-b.P.X)*sign)
	dist := math.Hypot(rangeX, Width/2-b.P.Y)
	high := m.roll()
	skill := p.finishing(dist, penalty)
	err := .31 + dist*(.078+.155*(1-skill))*(1+.55*(1-rangeX/dist))
	if penalty {
		err *= .49 * (1 - .07*p.Skills["点球专家"])
	}
	// The target is a corner, with error in azimuth and elevation. The goal is
	// awarded only after ball centre and radius clear the actual goal plane.
	offset, side := 1.14+m.roll()*1.30, m.roll()-.5
	if m.attacksBox() && !penalty && m.Restart == nil {
		side = m.aimSide(p, b.P, side)
		if b.Owner < 0 && b.Z <= .39 {
			// Redirecting a moving ball with no settling touch reduces precision.
			err *= 1 + .36*(1-p.Touch)*clamp(b.V.Sub(p.V).Len()/16, 0, 1)
		}
	}
	y := Width/2 + math.Copysign(offset, side) + m.spread(err)
	v := Vec{x - b.P.X, y - b.P.Y}
	pace := 17.2 + 7.8*p.Strike + m.spread(2.1)
	eta := v.Len() / pace
	z := .06 + high*1.75 + m.spread(err*.5)
	vz := (z-b.Z)/max(.08, eta) + 4.905*eta
	if z < .45 {
		vz = 0
	}
	m.kick(i, v.Unit().Times(pace), clamp(vz, 0, 12), "shot", -1)
	m.emit("shot", p.Side, i, -1, p.Name+"起脚射门")
}

type touch struct {
	normal              Vec
	vertical            float64
	player              int
	at, rangeTo, height float64
	kind                string
}

func (m *Match) arrival(t touch) bool {
	onTarget := true
	if m.liveShots() && t.kind == "keeper" && m.Ball.isShot() {
		onTarget, _ = goalPath(m.Ball, Step, m.ownEnd(m.Players[t.player].Side))
	}
	return m.resolveTouch(t, onTarget)
}
func (m *Match) resolveTouch(t touch, onTarget bool) bool {
	i, b := t.player, &m.Ball
	p := &m.Players[i]
	s := p.Side
	last := b.Last
	foe := last >= 0 && m.Players[last].Side != s
	shot := b.isShot()
	if b.Offside && i == b.Intended || m.coordinated() && b.Beyond&(1<<i) != 0 {
		m.Teams[s].Stats.Offside++
		m.emit("offside", s, i, last, p.Name+"接球时越位")
		m.stop(other(s), "free", p.P, 4*Hz)
		return true
	}
	if b.Gather != nil {
		// A rival or team-mate took the ball before the foot closed.
		m.emit("miscontrol", m.Players[last].Side, last, b.Gather.From, m.label(last)+"收球时被抢先碰到")
		b.Gather = nil
		b.Flight = "loose"
	}
	if t.kind == "planted" {
		// A planted boot can redirect the live ball, but cannot claim
		// possession or shorten the recovery from the preceding tackle.
		v := b.V.Sub(p.V)
		b.V = p.V.Add(v.Sub(t.normal.Times(1.28 * min(0, v.Dot(t.normal)))).Times(.72))
		m.emit("miscontrol", s, i, last, p.Name+"还没站稳，球碰脚弹开")
		m.Events[len(m.Events)-1].Technique = "planted"
		b.Last, b.Launched, b.Intended = i, m.Tick, -1
		return true
	}
	if t.kind == "boot" && m.reboundFoot(t) {
		return true
	}
	if t.kind == "header" || t.kind == "deflection" {
		b.Scramble = nil
	}
	if t.kind == "deflection" {
		if m.layers() && shot {
			b.Spill = true
		}
		b.Spin = 0
		m.deflect(t)
		return true
	}
	if m.liveShots() && shot && foe && t.kind == "keeper" {
		return m.meetShot(t, onTarget)
	}
	// At high speed a reachable shot can still slip through a challenge.
	if shot && foe && !(m.layers() && t.kind == "stretch" && !p.keeper()) {
		chance := clamp(.72-.017*b.V.Len()+.35*p.Read-.19*t.rangeTo, .14, .87)
		if t.kind == "keeper" {
			chance = clamp(1.051+.31*p.Keeping-.20*t.rangeTo-.005*b.V.Len()-.11*max(0, t.height-1), .27, .97)
		}
		if m.roll() > chance {
			p.Busy = m.Tick + 9
			p.animate(m.Tick, "stretch", 9)
			return false
		}
	}
	b.Spin = 0
	if m.readsDuel() && shot && foe && !p.keeper() && (t.kind == "stretch" || t.kind == "chest") && m.repel(t) {
		return true
	}
	if foe && t.kind == "keeper" && b.Scramble == nil && !b.Spill {
		p.animate(m.Tick, "save", 15)
		if t.rangeTo > .85 {
			p.animate(m.Tick, "dive", 16)
		}
		if shot {
			m.Teams[s].Stats.Saves++
			m.Teams[other(s)].Stats.OnTarget++
		}
		m.emit("save", s, i, last, p.Name+"封住来球")
		if shot && m.roll() < .36 {
			b.Last = i
			b.Intended = -1
			b.Flight = "parry"
			b.Launched = m.Tick
			b.V = Vec{m.SideSign(s) * (1 + m.roll()*5), math.Copysign(6+m.roll()*7, b.P.Y-Width/2)}
			b.VZ = 2
			b.Offside = false
			p.Busy = m.Tick + 10
			return true
		}
		m.trap(i)
		m.Ball.Z = 1.05
		return true
	}
	delivery := b.Flight == "pass" || b.Flight == "chip" || b.Flight == "cross"
	// Preserve the last toucher and offside check. A rebound needs
	// a cushion, but is neither a pass nor another shot by that player.
	if m.layers() && b.rebound() && !p.keeper() && t.kind != "header" {
		b.Flight = "loose"
		b.Intended = -1
		if m.firstContact(t, foe) {
			return true
		}
	}
	if m.readsContest() && b.Flight == "push" && foe && m.contestPush(t) {
		return true
	}
	if m.readsContest() && b.Flight == "push" && i == last && m.fumbleReturn(t) {
		return true
	}
	if m.readsTouch() && (delivery || b.Flight == "clearance") && t.kind != "header" && !p.keeper() {
		if m.firstContact(t, foe) {
			return true
		}
	}
	if m.readsTouch() && (delivery || b.Flight == "loose" || b.Flight == "push" || b.Flight == "clearance") && t.kind != "header" && !p.keeper() && (t.rangeTo > .45 || b.Z > .47) && b.Last >= 0 {
		if !foe {
			m.flagBeyond(i)
		}
		b.Gather = &Gathering{From: last, Flight: b.Flight}
		b.Last, b.Intended, b.Launched, b.Flight = i, i, m.Tick, "gather"
		b.Offside = false
		// A chest cushion takes pace off the horizontal approach.
		// Do not suspend a ball that is already dropping toward the foot.
		b.VZ = min(0, b.VZ)
		p.animate(m.Tick, "receive", 7)
		return true
	}
	return m.secureBall(t)
}

func (m *Match) secureBall(t touch) bool {
	if m.Ball.Scramble != nil {
		m.settlePoke(t.player)
		return true
	}
	i, b := t.player, &m.Ball
	p := &m.Players[i]
	s, last := p.Side, b.Last
	foe := last >= 0 && m.Players[last].Side != s
	shot := b.isShot()
	delivery := b.Flight == "pass" || b.Flight == "chip" || b.Flight == "cross"
	if !foe && last >= 0 && last != i && delivery {
		m.Teams[s].Stats.Completed++
	}
	if foe && !b.Spill {
		m.Teams[s].Stats.Interceptions++
	}
	if t.kind == "header" {
		if b.Spill {
			last = -1
		}
		m.Teams[s].Stats.Headers++
		jumping, started, duration := p.pose(m.Tick) == "jump", p.Started, p.Duration
		if m.coordinated() {
			m.redirect(i, last, t.height)
		} else {
			m.emit("header", s, i, last, p.Name+"抢到头球")
			b.Z = t.height
			if m.attacking(s, p.P.X) > Length-12 && math.Abs(p.P.Y-Width/2) < 10 {
				m.shoot(i, false)
				b.V = b.V.Times(.68 + .17*p.Head)
			} else {
				m.kick(i, Vec{m.SideSign(s) * (6 + 5*p.Head), m.spread(6)}, 2.3, "head", -1)
			}
		}
		// Continue a jump through contact without a second take-off.
		if jumping {
			p.animate(started, "header", duration)
		} else {
			p.animate(m.Tick, "header", 12)
			p.AerialAttempts++
		}
		return true
	}
	if b.Spill {
		m.emit("receive", s, i, -1, p.Name+"抢到第二点")
		m.Events[len(m.Events)-1].Technique = "rebound"
		p.animate(m.Tick, "receive", 7)
	} else if foe {
		kind := "intercept"
		msg := "截下传球"
		if b.Flight == "clearance" {
			msg = "截下解围球"
		}
		if b.Flight == "push" {
			msg = "抢下拨出的球"
		}
		if shot {
			kind = "block"
			msg = "挡下射门"
		}
		m.emit(kind, s, i, last, p.Name+msg)
		p.animate(m.Tick, "stretch", 10)
	} else {
		if b.Flight == "push" {
			m.emit("receive", s, i, last, p.Name+"控住拨出的球")
		} else if m.readsTouch() && b.Flight == "loose" {
			m.emit("receive", s, i, -1, p.Name+"控制住第二点")
		} else {
			m.emit("receive", s, i, last, p.Name+"接球")
		}
		p.animate(m.Tick, "receive", 7)
	}
	at, z := b.P, b.Z
	read := 0.
	if m.readsDuel() && (!m.readsPress() || m.attacking(s, at.X) > Length-18) && delivery && !foe && b.Intended == i && b.Flight == "pass" {
		// A clean, anticipated ground pass leaves time to look up
		// before contact. No such credit on a ricochet or a recovery.
		read = clamp(float64(m.Tick-b.Launched)*Step-.2, 0, .45) * p.Vision
	}
	soft := m.readsTouch() && (delivery || b.Flight == "loose" || b.Flight == "push" || b.Flight == "clearance") && !p.keeper()
	m.trap(i)
	if soft {
		b.P, b.Z = p.P.Add(at.Sub(p.P).Limit(.43)).Field(.02), z
		m.openBody(i)
		if read > 0 && m.attacking(p.Side, at.X) <= Length-13 && p.Decision <= m.Tick+2*Hz {
			// Reserve the actual foot plant and a turn after the scan.
			plant := .40 - .16*p.Touch + .13*(1-p.Facing.Dot(p.Target.Sub(p.P).Unit()))
			p.Decision = max(m.Tick+int(math.Ceil(plant*Hz)), p.Decision-int(read*Hz))
		}
	}
	return true
}

// Keep the operation order of ongoing pitch/3 broadcasts, including lead,
// perturbation and ground speed. Even the last bit of velocity affects replay.
func (m *Match) archivedPass(i, j int, loft, wide bool) {
	p, q := &m.Players[i], &m.Players[j]
	b := &m.Ball
	delta := q.P.Sub(b.P)
	speed := 13.5 + 5.7*p.Pass + float64(m.Teams[p.Side].Current[tempo])*.8
	eta := clamp(delta.Len()/speed, .2, 2)
	point := q.P.Add(q.V.Times(eta * .68)).Field(.35)
	delta = point.Sub(b.P)
	accuracy := p.accuracy(delta.Len(), wide, loft)
	miss := .023 + (1-accuracy)*.095
	v := delta.Unit()
	delta = delta.Add(Vec{-v.Y, v.X}.Times(m.spread(miss * delta.Len())))
	vz := 0.0
	label, kind := "传向", "pass"
	if loft {
		eta = clamp(delta.Len()/speed+.23, .76, 2.15)
		speed = delta.Len() / eta * (1 + .022*eta)
		vz = 4.905*eta + .54
		kind, label = "chip", "挑传找"
		if wide {
			kind, label = "cross", "传中寻找"
		}
	} else {
		speed = min(speed, 6+.79*delta.Len())
	}
	off := m.attacking(p.Side, q.P.X) > m.lineAt(p.Side)+.18
	exempt := m.Restart != nil && (m.Restart.Why == "throw" || m.Restart.Why == "goal_kick" || m.Restart.Why == "corner")
	m.kick(i, delta.Unit().Times(speed), vz, kind, j)
	b.Offside = off && !exempt
	m.Teams[p.Side].Stats.Passes++
	m.emit(kind, p.Side, i, j, p.Name+label+q.Name)
}
