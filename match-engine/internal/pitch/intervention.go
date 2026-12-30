package pitch

import "math"

// A foot is committed to the observed line, not attached to the ball.
// Releasing the ball cancels the appointment but not the recovery.
type Challenge struct {
	Defender, At int
	Aim          Vec
	Slide        bool
}

// Last may change several times in a scramble before there is control.
type Dispute struct{ Defender, Victim int }

func screened(from, ball, hip Vec) bool {
	axis := ball.Sub(from)
	u := hip.Sub(from).Dot(axis) / max(.001, axis.Size2())
	return u > 0 && u < 1 && hip.Sub(from.Add(axis.Times(u))).Size2() < .20*.20
}

func (m *Match) intervene(i int) bool {
	b, q := &m.Ball, &m.Players[i]
	if a := b.Attempt; a != nil {
		if m.Tick < a.At {
			return false
		}
		b.Attempt = nil
		return m.contactFoot(i, a)
	}
	if b.Z > .36 {
		return false
	}
	// A grounded keeper still uses the established smother and foul rules.
	if k := m.Teams[1-q.Side].Slots[0]; k >= 0 && m.Tick-b.Launched >= 5 {
		g := &m.Players[k]
		if d := g.P.Sub(b.P).Len(); g.Busy <= m.Tick && d < m.challengeReach(k, b.P) && !screened(g.P, b.P, q.P) {
			return m.challenge(k, i, d)
		}
	}
	best := -1.
	var move Challenge
	for slot, j := range m.Teams[1-q.Side].Slots {
		if j < 0 || slot == 0 {
			continue
		}
		p := &m.Players[j]
		d := b.P.Sub(p.P)
		if d.Size2() > 4 || p.Busy > m.Tick || screened(p.P, b.P, q.P) {
			continue
		}
		dir := d.Unit()
		facing := p.Facing.Dot(dir)
		if facing < -.25 && d.Size2() > .42*.42 {
			continue
		}
		load := p.balance(p.Facing.X*dir.Y-p.Facing.Y*dir.X) * (1 - .55*p.Load)
		skill := p.Steal*p.power() + .06*p.Skills["铲球专家"]
		reach := .45 + (.29+.18*skill)*load*(.75+.25*facing)
		// Reserve the slide for a ball escaping the standing foot. Getting
		// down requires forward momentum and a clear route around the carrier.
		slide := d.Len() > reach
		delay := 1 + int(1.8-.8*p.Read-.55*load)
		merit := reach - d.Len()
		if slide {
			speed := p.V.Dot(dir)
			if speed < 1.55 || facing < .48 || d.Len() > 1.05+.19*speed || q.P.Sub(p.P).Dot(dir) < .28 {
				continue
			}
			if p.Load > .48 {
				continue
			}
			delay = 3
			rel := q.V.Sub(p.V)
			if rel.Dot(dir) < -.55 && d.Add(rel.Times(.18)).Len() < reach {
				continue
			}
			// A defender still in position can retreat. Slide across the path
			// only when beaten or about to lose the shooting lane.
			goal := m.spot(p.Side, 0, Width/2).Sub(b.P)
			// Don't go to ground if still square, if the ball is coming
			// into standing reach, or if there is time for a covering run.
			urgent := goal.Len() < 10 && q.Facing.Dot(goal.Unit()) > .45
			escaping := q.V.Dot(goal.Unit()) > 1.6 && goal.Unit().Dot(dir) > -.2
			if (!urgent && !escaping) || goal.Len() > 22 || math.Abs(dir.Dot(q.Facing)) > .90 || d.Add(rel.Times(.25)).Len() < reach {
				continue
			}
			merit = 1.02 + .15*skill - d.Add(rel.Times(.15)).Len() - .25
			// Aggression changes the willingness to risk being beaten,
			// never the reach, the foul rule or the result at contact.
			if merit < -.18-.04*float64(m.Teams[p.Side].Current[aggression]) {
				continue
			}
		} else if m.jockey(j, i, d.Len()) {
			continue
		}
		dt := float64(delay) * Step
		aim := b.P.Add(q.V.Times(dt)).Add(b.V.Sub(q.V).Times(Step * p.Read))
		if screened(p.P.Add(p.V.Times(dt)), aim, q.P.Add(q.V.Times(dt))) {
			continue
		}
		if merit > best {
			move = Challenge{j, m.Tick + delay, aim.Field(.02), slide}
			best = merit
		}
	}
	if best <= -1 {
		return false
	}
	p := &m.Players[move.Defender]
	if m.regroups() {
		// A missed reach also uses a step. More momentum and an
		// extended leg leave less support for another attempt.
		stretch := clamp((move.Aim.Sub(p.P).Len()-.35)/.65, 0, 1)
		p.commitLeg(.13 + .26*stretch + .15*p.V.Len()/p.top() + .38*boolf(move.Slide))
	}
	p.Challenges++
	// Only a committed challenge has to outlive this frame. Keep
	// the candidate on the stack during the much more frequent scans.
	committed := move
	b.Attempt = &committed
	if move.Slide {
		p.Busy = move.At + int(Hz*(1.35-.35*p.Strength+.25*p.Strain))
		p.animate(m.Tick, "tackle", 14)
	} else {
		p.Busy = move.At + int(Hz*(.54-.22*p.Steal+.14*p.Strain))
		p.animate(m.Tick, "stretch", 6)
	}
	return false
}

func (m *Match) contactFoot(i int, a *Challenge) bool {
	j, b := a.Defender, &m.Ball
	p, q := &m.Players[j], &m.Players[i]
	d := b.P.Sub(p.P)
	if m.regroups() && p.active() && b.Z <= .36 && m.trip(i, a) {
		return true
	}
	if !p.active() || b.Z > .36 || screened(p.P, b.P, q.P) {
		return false
	}
	aim := a.Aim.Sub(p.P)
	skill := p.Steal*p.power() + .06*p.Skills["铲球专家"]
	reach := .54 + .22*skill
	if a.Slide {
		reach = 1.08 + .14*skill
	}
	// A well timed cut can beat the toe, even within leg length.
	error := d.Sub(aim.Limit(reach)).Len()
	if error > .24+.12*skill || d.Len() > reach+.10 {
		return false
	}
	if !m.regroups() && m.challengeFoul(j, i, float64(m.Teams[p.Side].Current[aggression])) {
		return true
	}
	relative := b.V.Sub(p.V)
	axis := d.Unit()
	// Trapping requires the foot to absorb the approach while bringing
	// the ball under the hip. A slide never claims possession.
	budget := (.09 + .075*p.Touch) * (.6 + .4*p.Strength) * p.power()
	gap := max(0, d.Len()-.42)
	control := !a.Slide && gap+.55*error+relative.Len()*Step < budget*2
	// A dislodged ball can be played again once the next foot is
	// available. Shorten the step at low speed when already balanced.
	step := 1 / (1.65 + 2.5*min(1, q.V.Len()/q.top()))
	q.Busy = max(q.Busy, m.Tick+int(math.Ceil(Hz*step*(.62+.34*(1-q.Touch)))))
	if m.regroups() {
		q.commitLeg(.16 + .24*clamp(relative.Len()/q.top(), 0, 1))
	}
	if control {
		m.Teams[p.Side].Stats.Tackles++
		m.emit("tackle", p.Side, j, i, p.Name+"伸脚断下"+q.Name+"的球")
		m.Events[len(m.Events)-1].Technique = "stand"
		m.trap(j)
		b.P = p.P.Add(d.Limit(.43)).Field(.02)
		p.Busy = m.Tick + 3
		if m.regroups() {
			b.PlantUntil = m.Tick + int(math.Ceil((.06+.17*p.Load)*Hz))
		}
		return true
	}
	return m.dislodge(j, i, axis, skill, gap, a.Slide)
}

// When racing a knock-on, there may be no time to draw the ball back
// to the hip. The ball was played first in the swept contact search.
func (m *Match) contestPush(t touch) bool {
	b, p := &m.Ball, &m.Players[t.player]
	if p.keeper() || t.rangeTo <= .45 || t.normal.Size2() < .1 {
		return false
	}
	runner := &m.Players[b.Last]
	stroke := (t.rangeTo - .45) / (3.6 + 2.7*p.Touch)
	coming := b.V.Sub(p.V)
	load := p.balance(p.Facing.X*t.normal.Y - p.Facing.Y*t.normal.X)
	// The inside of the boot can cushion a ball travelling towards it.
	// A glancing contact or a retreating boot has much less purchase.
	across := math.Abs(t.normal.X*coming.Y - t.normal.Y*coming.X)
	margin := runner.arrivalAt(b.P, .45, m.Tick) - stroke
	if margin > Step && across*stroke < (.16+.19*p.Touch)*load {
		return false
	}
	p.Challenges++
	p.animate(m.Tick, "stretch", 6)
	return m.dislodge(t.player, b.Last, t.normal, p.Steal*p.power(), t.rangeTo-.42, false)
}

func (m *Match) dislodge(j, i int, axis Vec, skill, gap float64, slide bool) bool {
	b, p, q := &m.Ball, &m.Players[j], &m.Players[i]
	fromPush := b.Flight == "push"
	relative := b.V.Sub(p.V)
	// Deflect along the reaching foot, retaining some tangential ball
	// speed. Brush past the carrier's nearer shoulder rather than through it.
	across := Vec{-axis.Y, axis.X}
	hip := q.P.Sub(b.P)
	// A planted player can hook a lateral ball back across his
	// stride; a sliding player can only push away from his boot.
	outside := across.Times(-math.Copysign(1, hip.Add(q.V.Times(.16)).Dot(across)))
	toe := axis.Add(outside.Times(1.4)).Unit()
	if !slide {
		hook := clamp(p.Facing.Dot(axis)*skill*(1-gap), 0, 1)
		toe = outside.Sub(axis.Times(hook)).Unit()
		if m.regroups() && fromPush {
			p.commitLeg(.20 + .4*gap)
		}
		recovery := .13 + .32*gap + .10*(1-skill)
		if m.regroups() {
			recovery += .21 * p.Load
		}
		p.Busy = m.Tick + int(math.Ceil(Hz*recovery))
	}
	speed := 2.4 + .45*max(0, -relative.Dot(axis)) + .4*max(0, p.V.Dot(axis))
	v := toe.Times(speed).Add(across.Times(.42 * b.V.Dot(across)))
	*b = Ball{P: b.P, V: v, Z: Radius, Last: j, Owner: -1, Intended: -1, Launched: m.Tick, Flight: "loose", Scramble: &Dispute{j, i}}
	m.emit("poke", p.Side, j, i, p.Name+"把球捅开，双方争抢第二点")
	e := &m.Events[len(m.Events)-1]
	e.Technique = "stand"
	if fromPush {
		e.Flight = "push"
	}
	if slide {
		e.Technique = "slide"
		e.Text = p.Name + "倒地铲开皮球"
	}
	return true
}

func (m *Match) settlePoke(i int) {
	b, p := &m.Ball, &m.Players[i]
	r := b.Scramble
	defender := &m.Players[r.Defender]
	if p.Side == defender.Side {
		m.Teams[p.Side].Stats.Tackles++
		m.emit("tackle", p.Side, r.Defender, r.Victim, defender.Name+"破坏后，"+p.Name+"控稳了球")
		m.Events[len(m.Events)-1].Flight = "poke"
	}
	// The recipient gets a touch. The tackle credit is bookkeeping only.
	m.emit("receive", p.Side, i, -1, p.Name+"控制住第二点")
	p.animate(m.Tick, "receive", 7)
	if m.regroups() {
		// Reaching across the body takes longer to play out than an
		// easy ball which has already stopped under the foot.
		p.commitLeg(.09 * clamp(b.V.Sub(p.V).Len()/4, 0, 1))
	}
	at, z := b.P, b.Z
	b.Last = r.Victim // transition measured from the previous controlled side
	m.trap(i)
	if m.regroups() && !p.keeper() {
		b.PlantUntil = m.Tick + int(math.Ceil(Hz*(.05+.23*p.Load+.075*(1-p.Touch))))
	}
	b.P, b.Z = p.P.Add(at.Sub(p.P).Limit(.43)).Field(.02), z
}

// A runner reaching the ball across the loaded leg may fail to take
// the sideways speed out of it before the next stride.
func (m *Match) fumbleReturn(t touch) bool {
	b, p := &m.Ball, &m.Players[t.player]
	d := t.normal
	side := Vec{-p.Facing.Y, p.Facing.X}
	slip := b.V.Sub(p.V).Dot(side)
	balance := p.balance(side.Dot(d))
	across := math.Abs(side.Dot(d))
	capacity := (2.5 + 2*p.Touch) * (.5 + .5*balance)
	// The boot must take up sideways drift before the runner
	// overtakes the ball. On the wrong shoulder there is less stroke.
	closing := max(0, p.V.Sub(b.V).Dot(d))
	stroke := max(0, .32-d.Dot(p.Facing)*t.rangeTo)
	correction := math.Abs(slip)*Step + stroke*across + closing*Step*(1-balance)
	// A defender alongside the receiving foot can physically remove
	// the space for an outward swing. A chaser behind cannot.
	if j, gap := m.nearest(1-p.Side, b.P, -1, false); j >= 0 && gap < 1.2 {
		opponent := &m.Players[j]
		shoulder := opponent.P.Sub(p.P).Add(opponent.V.Sub(p.V).Times(.1))
		extend := clamp(shoulder.Dot(d.Unit()), 0, .45)
		clearance := shoulder.Sub(d.Times(extend)).Len()
		// Limit the lateral stroke to the gap between hip and boot.
		capacity *= clamp((clearance-.27)/.32, .2, 1)
	}
	if correction <= capacity*Step {
		return false
	}
	b.V = p.V.Add(side.Times(math.Copysign(max(0, math.Abs(slip)-.5*capacity), slip))).Add(d.Times(across))
	b.Flight, b.Intended, b.Launched = "loose", -1, m.Tick
	m.flagBeyond(t.player)
	p.Busy = m.Tick + int(math.Ceil(Hz/(1.65+2.5*p.V.Len()/p.top())))
	m.emit("miscontrol", p.Side, t.player, t.player, p.Name+"趟球后没能收住")
	m.Events[len(m.Events)-1].Flight = "push"
	return true
}

// If the new path clips the runner before he can prepare a new step,
// resolve it relative to the moving boot. A gentle ball can settle.
// A sharper change may rebound or roll past the foot, still contested.
func (m *Match) reboundFoot(t touch) bool {
	p, b := &m.Players[t.player], &m.Ball
	v := b.V.Sub(p.V)
	normal := min(0, v.Dot(t.normal))
	load := p.balance(p.Facing.X*t.normal.Y - p.Facing.Y*t.normal.X)
	absorb := (1.1 + 1.7*p.Touch) * load * p.power()
	if v.Len() <= absorb {
		return false
	}
	b.V = p.V.Add(v.Sub(t.normal.Times(1.4 * normal)).Times(.67))
	m.emit("miscontrol", p.Side, t.player, b.Last, p.Name+"来不及收脚，球碰脚弹开")
	b.Last, b.Launched, b.Flight = t.player, m.Tick, "loose"
	b.Intended = -1
	p.Busy = m.Tick + int(math.Ceil(Hz*(.16+.1*(1-load))))
	return true
}
