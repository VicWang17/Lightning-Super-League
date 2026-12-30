package pitch

import "math"

// Pressing is willingness to vacate an assignment. The next defender
// covers a beaten team-mate or closes the inside lane, never gets a
// faster body because a coach moved a slider.
func (m *Match) closeDown(i, first, second int, point Vec, depth float64) float64 {
	p := &m.Players[i]
	effort := float64(m.Teams[p.Side].Current[press] - 2)
	carrier := &m.Players[m.Ball.Owner]
	forward := m.SideSign(p.Side)
	turn := clamp(.5+.5*carrier.Facing.X*forward, 0, 1)
	sideline := clamp((math.Abs(point.Y-Width/2)-12)/8, 0, 1)
	window := p.arrivalAt(point, .89, m.Tick)
	// A loose first touch and a player facing his own goal invite pressure.
	cue := .38*turn + .25*sideline + .32*(1-carrier.Touch)
	danger := clamp((32-depth)/12, 0, 1)
	if i == first {
		budget := 1.96 + .49*effort + cue + danger*1.9
		return clamp((budget-window)/.85+.5, 0, 1)
	}
	if i != second || first < 0 {
		return 0
	}
	lead := &m.Players[first]
	recover := clamp(float64(lead.Busy-m.Tick)*Step, 0, 1)
	// Only commit the supporting player with actual cover behind him.
	spare := 0
	for slot, j := range m.Teams[p.Side].Slots {
		if slot == 0 || j < 0 || j == i || j == first {
			continue
		}
		if m.attacking(p.Side, m.Players[j].P.X) < depth {
			spare++
		}
	}
	cover := min(1, float64(spare)*.5)
	return max(recover*danger, cover*clamp((.31*effort+cue-.22)*1.6, 0, 1)*clamp((2-window)/.92, 0, 1))
}

// The ordinary deadline is an upper bound. If a challenge is imminent,
// scan for a release. Facing away, a poor first touch and limited vision
// cost actual preparation time, even on the quickest setting.
func (m *Match) scanPressure(i int) {
	b, p := &m.Ball, &m.Players[i]
	age := m.Tick - b.Launched
	if age < 4 || age%4 != 0 || m.Tick >= p.Decision {
		return
	}
	q := m.Teams[p.Side].Current
	tempoBias := float64(q[tempo] - 2)
	delay := max(1, int((.64-.27*p.Vision-.16*p.Touch)*Hz))
	if m.Tick+delay >= p.Decision {
		return
	}
	// Include where the next touch will carry the ball. A defender behind
	// a runner moving away should not force a needless backwards pass.
	at := b.P.Add(p.V.Times(.27))
	pressure := m.chaseBall(1-p.Side, at)
	if pressure.first < 0 {
		return
	}
	horizon := .33 + .085*tempoBias + .17*p.Vision
	if m.readsPress() {
		m.drawPress(i, at, pressure)
	}
	if pressure.arrival < horizon {
		next := max(b.Launched+int((1.3-.46*p.Touch-.29*p.Vision)*Hz), m.Tick+delay)
		if m.readsPress() {
			next = min(next, p.Decision)
		}
		p.Decision = next
	}
}

// A back-pass is live at the keeper's feet. Reserve time to plant and
// release before a closing forward reaches the next touch. The handling
// clock and the protections on a caught ball are deliberately separate.
func (m *Match) readBackPass(i int) {
	p, b := &m.Players[i], &m.Ball
	age := m.Tick - b.Launched
	if age > 1 && age%3 != 0 || p.Decision <= m.Tick {
		return
	}
	at := b.P.Add(p.V.Times(.23)).Field(.2)
	press := m.chaseBall(1-p.Side, at)
	if press.first < 0 || press.arrival > 1+.5*p.Vision {
		return
	}
	plant := int(math.Ceil((.53 - .17*p.Touch - .12*p.Pass) * Hz))
	margin := .19 + .23*p.Vision
	deadline := m.Tick + int((press.arrival-margin)*Hz)
	p.Decision = min(p.Decision, max(p.Busy, b.Launched+plant, deadline))
}
