package pitch

import "math"

// Times in seconds, measured from this observation. These functions only
// advise intent. No part of contact resolution, statistics or scoring reads
// their predictions. The inputs contain no result, RNG or future orders.
func (p *Player) acceleration() float64 { return (3.8 + 5*p.Accel) * (p.power() * (1 - .32*p.Strain)) }

// Earliest plausible contact on an unobstructed run, not a guarantee. Project
// the actual velocity onto the approach. Braking negative velocity costs
// both time and ground. Sideways momentum consumes part of the acceleration
// budget. A player recovering from a tackle can move but cannot touch yet.
func (p *Player) arrivalAt(point Vec, reach float64, tick int) float64 {
	d := point.Sub(p.P)
	busy := float64(max(0, p.Busy-tick)) * Step
	if d.Size2() <= reach*reach {
		return busy
	}
	length := d.Len()
	v := d.Dot(p.V) / length
	lateral := math.Sqrt(max(0, p.V.Size2()-v*v))
	a, top := p.acceleration(), p.top()
	dist := length - reach
	v = min(v, top)
	seconds := 0.
	if 2*a*dist < top*top-v*v {
		seconds = (math.Sqrt(v*v+2*a*dist) - v) / a
	} else {
		seconds = (top-v)/a + (dist-(top*top-v*v)/(2*a))/top
	}
	// A glancing run may not require a full turn if the target is near.
	drift := max(0, lateral*seconds-reach)
	return max(busy, seconds+min(lateral/a, drift/top))
}

func (m *Match) challengeReach(i int, at Vec) float64 {
	p := &m.Players[i]
	return .89 + .76*boolf(p.keeper() && m.inArea(p.Side, at))
}

type chase struct {
	first, cover    int
	arrival, backup float64
}

func (m *Match) chaseBall(side int, point Vec) chase {
	c := chase{-1, -1, math.Inf(1), math.Inf(1)}
	for slot, i := range m.Teams[side].Slots {
		if i < 0 || slot == 0 {
			continue
		}
		p := &m.Players[i]
		// Discard players who cannot even reach it at full speed before cover.
		if reach := .89 + 9*c.backup; p.P.Sub(point).Size2() > reach*reach {
			continue
		}
		eta := p.arrivalAt(point, .89, m.Tick)
		if eta < c.arrival {
			c.cover, c.backup = c.first, c.arrival
			c.first, c.arrival = i, eta
		} else if eta < c.backup {
			c.cover, c.backup = i, eta
		}
	}
	return c
}

// Nominal lead and ground speed are shared by perception and the actual kick.
// Lift and execution error are applied only when a player strikes the ball.
type delivery struct {
	point        Vec
	pace, ground float64
}

func (m *Match) lead(p, q *Player, from Vec) delivery {
	d := m.meetingPoint(p, q, from)
	if m.readsSpace() {
		d = m.weightPass(p, q, from, d)
	}
	return d
}
func (m *Match) meetingPoint(p, q *Player, from Vec) delivery {
	pace := 13.5 + 5.7*p.Pass + 1.6
	if !m.readsPressure() {
		pace = 13.5 + 5.7*p.Pass + float64(m.Teams[p.Side].Current[tempo])*.8
	}
	eta := clamp(q.P.Sub(from).Len()/pace, .2, 2)
	to := q.P.Add(q.V.Times(eta * .68)).Field(.35)
	route := delivery{to, pace, min(pace, 6+.79*to.Sub(from).Len())}
	if m.coordinated() {
		if m.attacksBox() {
			if d, ok := m.boxLead(p, q, from, route); ok {
				return d
			}
		}
		return m.intoSpace(p, q, from, route)
	}
	return route
}

// Time margins for a ground ball. A negative Lane means an opponent can
// reach the trajectory before the ball. Receive includes the intended
// player's own approach. It is possible to be free and still arrive late.
type passWindow struct{ lane, receive, flight float64 }

func (m *Match) passingWindow(p, q *Player, from Vec, route delivery) passWindow {
	delta := route.point.Sub(from)
	length := delta.Len()
	// First order correction for the same ground retardation used by travel.
	eta := length / route.ground
	flight := eta * (1 + .085*eta)
	receive := max(flight, q.arrivalAt(route.point, .65+.30*q.Touch, m.Tick))
	w := passWindow{math.Inf(1), math.Inf(1), flight}
	for slot, j := range m.Teams[1-p.Side].Slots {
		if j < 0 {
			continue
		}
		opp := &m.Players[j]
		rel := opp.P.Sub(from)
		radius := .82 + .30*opp.Touch + .23*opp.Steal + .085*opp.Skills["拦截专家"]
		if slot == 0 && m.inArea(opp.Side, route.point) {
			radius = .85 + .52*opp.Keeping
		}
		w.receive = min(w.receive, opp.arrivalAt(route.point, radius, m.Tick)-receive)
		// Closest approach in relative motion, corrected for whether the player
		// can actually get there. A later interception is also checked at target.
		path := delta.Sub(opp.V.Times(flight))
		u := clamp(rel.Dot(path)/max(.01, path.Size2()), .05, 1)
		v := from.Add(delta.Times(u))
		if slot == 0 {
			if m.inArea(opp.Side, v) {
				radius = .85 + .52*opp.Keeping
			} else {
				radius = .82 + .30*opp.Touch + .23*opp.Steal
			}
		}
		// A trailing marker behind the ball cannot stretch through
		// the passer to intercept a pass breaking away from him.
		if m.readsContest() && u <= .05 && rel.Dot(delta) < 0 && screened(opp.P, from, p.P) {
			continue
		}
		w.lane = min(w.lane, opp.arrivalAt(v, radius, m.Tick)-eta*u*(1+.085*eta*u))
	}
	return w
}
