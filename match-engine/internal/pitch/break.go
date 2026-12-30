package pitch

import "math"

// Private observation shared by the side which regained the ball. A new
// possession has to establish its own runs. No result depends on a preset.
type Transition struct {
	Side, Started int
	Drive         float64
}

func (m *Match) startBreak(s int) {
	if !m.readsBreak() {
		return
	}
	b := &m.Ball
	b.Break = nil
	if m.Tick <= 0 || m.Restart != nil || m.attacking(s, b.P.X) > Length-20 {
		return
	}
	if m.bypassed(s) >= 2 {
		b.Break = &Transition{Side: s, Started: m.Tick}
	}
}

// Count bodies actually left upfield. A backwards release that brings
// the entire block goal-side ends the transition, even inside its time cap.
func (m *Match) bypassed(s int) int {
	b := &m.Ball
	out := 0
	for k, i := range m.Teams[1-s].Slots {
		if i >= 0 && k != 0 && (b.P.X-m.Players[i].P.X)*m.SideSign(s) > 1 {
			out++
		}
	}
	return out
}

func (m *Match) liveBreak() bool {
	b := &m.Ball
	c := b.Break
	if c == nil || !m.readsBreak() || m.Restart != nil || m.Stage == Finished || m.Stage == Interval || m.Stage == Shootout || c.Side < 0 || c.Side > 1 || c.Started <= 0 || c.Started > m.Tick || m.Tick-c.Started >= 12*Hz {
		return false
	}
	i := b.Last
	if b.Gather != nil {
		i = b.Gather.From
	}
	if i < 0 || i >= len(m.Players) || m.Players[i].Side != c.Side {
		return false
	}
	if b.Owner >= 0 {
		return b.Owner == i && b.Gather == nil && b.Flight == "controlled" && (m.Tick == c.Started || m.Tick%4 != 0 || m.bypassed(c.Side) > 0)
	}
	return b.Gather != nil || b.Flight == "push" || b.Flight == "pass" || b.Flight == "chip" || b.Flight == "cross"
}

// A short controlling touch remains the fallback. Model a longer stride
// by allowing more of the runner's own speed while he can still reach the
// next two touches before an opponent. Foot contact, turning, braking,
// tackles, energy use and the 0.45 m control envelope all still apply.
func (m *Match) driveLane(i int) {
	b, p := &m.Ball, &m.Players[i]
	r := b.Break
	r.Drive = 0
	s := p.Side
	if p.keeper() || p.Busy > m.Tick || b.Plan != nil || b.Z > .38 || m.attacking(s, b.P.X) > Length-13 {
		return
	}
	sign := m.SideSign(s)
	if p.Facing.X*sign < -.1 {
		return
	}
	v := p.top() * (.62 + .15*p.Dribble + .08*p.Touch)
	a := p.acceleration()
	forward := p.Target.Sub(p.P).Unit()
	if forward.X*sign < .2 {
		return
	}
	best := 0.
	for _, dir := range [...]Vec{forward, {sign, 0}, {.8 * sign, .6}, {.8 * sign, -.6}} {
		facing := p.Facing.Dot(dir)
		if facing < .35 {
			continue
		}
		// Use actual velocity projected on this shoulder, including a
		// change of direction. Recheck the near stride as well as the exit.
		u := min(v, p.V.Dot(dir))
		buffer := 1.
		for _, dt := range [...]float64{.35, .85} {
			accel := min(dt, (v-u)/a)
			d := max(0, u*accel+.5*a*accel*accel+v*(dt-accel))
			at := b.P.Add(dir.Times(d))
			if at != at.Field(.65) {
				buffer = -1
				break
			}
			c := m.chaseBall(1-s, at)
			buffer = min(buffer, c.arrival-dt)
			if buffer < -.08 {
				break
			}
		}
		// Turning into traffic or braking with the ball takes more margin.
		room := clamp((buffer+.08)/(.56-.2*p.Touch), 0, 1)
		value := room * (.37*dir.X*sign + .35*facing + .18*dir.Dot(forward) + .1*dir.Dot(p.V.Unit()))
		if value > best {
			best = value
			r.Drive = clamp(value, 0, 1)
			p.Target = p.P.Add(dir.Times(5.6)).Field(.65)
		}
	}
}

func (m *Match) carryingSpeed(p *Player) float64 {
	pace := .302 + .11*p.Dribble
	if c := m.Ball.Break; c != nil && c.Side == p.Side {
		pace += c.Drive * (.62 + .15*p.Dribble + .08*p.Touch - pace)
	}
	return p.top() * pace
}

// Read a closing window before the tackler arrives. The player still
// chooses among all actions when his preparation is complete.
func (m *Match) readOutlet(i int) {
	p, b := &m.Players[i], &m.Ball
	age := m.Tick - b.Launched
	if age < 6 || age%4 != 2 || p.Busy > m.Tick || p.Decision <= m.Tick+3 || m.attacking(p.Side, b.P.X) > Length-16 {
		return
	}
	next := b.P.Add(p.V.Times(.4)).Field(.4)
	pressure := m.chaseBall(1-p.Side, next)
	if pressure.arrival > 1.35 || pressure.first < 0 {
		return
	}
	sign, line := m.SideSign(p.Side), m.lineAt(p.Side)
	for k, j := range m.Teams[p.Side].Slots {
		if k == 0 || j < 0 || i == j {
			continue
		}
		q := &m.Players[j]
		if q.Busy > m.Tick || m.attacking(p.Side, q.P.X) > line+.18 || q.P.Sub(b.P).Size2() > 22*22 {
			continue
		}
		d := m.lead(p, q, b.P)
		delta := d.point.Sub(b.P)
		angle := p.Facing.Dot(delta.Unit())
		if delta.X*sign < 2 || angle < .53-.49*p.Vision || m.closeBlock(p.Side, b.P, delta) > .35 {
			continue
		}
		w := m.passingWindow(p, q, b.P, d)
		if w.receive < .1 || w.lane < .045 || q.arrivalAt(d.point, .75, m.Tick) > w.flight+.08 || m.sameShirt(p, q, b.P, d) > .4 {
			continue
		}
		// When there is room for the next stride, give up the carry only
		// for an option which gains more ground before the man closes.
		if b.Break.Drive > .4 && delta.X*sign < min(w.flight+.25, pressure.arrival)*m.carryingSpeed(p) {
			continue
		}
		read := .48 - .22*p.Vision + .14*(1-angle)
		plant := .7 - .28*p.Touch
		p.Decision = min(p.Decision, m.Tick+int(math.Ceil(max(read, plant-float64(age)*Step)*Hz)))
		return
	}
}
