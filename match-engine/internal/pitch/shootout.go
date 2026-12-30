package pitch

import (
	"fmt"
	"math"
)

func (m *Match) setupPenalty() {
	s := (m.Attempts[0] + m.Attempts[1]) % 2
	var takers []int
	for j := 1; j <= 8; j++ {
		if i := m.Teams[s].Slots[j%8]; i >= 0 {
			takers = append(takers, i)
		}
	}
	keep := m.Teams[other(s)].Slots[0]
	if len(takers) == 0 || keep < 0 {
		winner := s
		if len(takers) == 0 {
			winner = other(s)
		}
		m.finish("abandoned", winner)
		return
	}
	taker := takers[m.Attempts[s]%len(takers)]
	spot := Vec{Length - 9, Width / 2}
	for side := range m.Teams {
		for j, i := range m.Teams[side].Slots {
			if i < 0 {
				continue
			}
			p := &m.Players[i]
			p.V = Vec{}
			p.Facing = Vec{1, 0}
			p.Duration = 0
			p.P = Vec{Length/2 - 2 + 4*float64(side), Width/2 - 7 + 2*float64(j)}
			if i == taker {
				p.P = spot.Sub(Vec{2.4, 0})
			}
			if i == keep {
				p.P = Vec{Length - .2, Width / 2}
				p.Facing = Vec{-1, 0}
			}
		}
	}
	m.Ball = Ball{P: spot, Z: Radius, Owner: -1, Last: -1, Intended: -1, Flight: "dead"}
	m.Restart = &Restart{Why: "shootout", Side: s, Spot: spot, TakeAt: m.Tick + 6*Hz, Taker: taker}
}
func (m *Match) penaltyTick() {
	b, r := &m.Ball, m.Restart
	if r == nil {
		return
	}
	s := r.Side
	kicker := &m.Players[r.Taker]
	gk := &m.Players[m.Teams[other(s)].Slots[0]]
	elapsed := m.Tick - r.TakeAt
	if elapsed < 0 {
		if elapsed >= -16 {
			kicker.V = Vec{2.6, 0}
			kicker.P = kicker.P.Add(kicker.V.Times(Step))
		}
		return
	}
	if elapsed == 0 {
		kicker.V = Vec{}
		y := math.Copysign(1.98, m.roll()-.5) + m.spread(1.18-.48*kicker.Finish-.07*kicker.Skills["点球专家"])
		m.kick(r.Taker, Vec{19 + 5*kicker.Strike, y * 2.4}, m.roll()*5.6, "penalty", -1)
		kicker.animate(m.Tick, "shoot", 14)
		gk.V = Vec{-.92, math.Copysign(3.3+1.65*gk.Reaction, m.roll()-.5)}
		gk.animate(m.Tick, "dive", 16)
		return
	}
	if b.Flight == "over" {
		if elapsed >= 2*Hz {
			m.setupPenalty()
		}
		return
	}
	saved, goal, settled := m.penaltyFlight(gk)
	if !settled {
		return
	}
	m.Attempts[s]++
	msg := kicker.Name + "未能罚进"
	if goal {
		m.Penalties[s]++
		msg = kicker.Name + "命中点球"
	} else if saved {
		msg = gk.Name + "扑出点球"
	}
	m.emit("penalty_result", s, r.Taker, m.Teams[other(s)].Slots[0], fmt.Sprintf("%s，点球 %d 比 %d", msg, m.Penalties[0], m.Penalties[1]))
	b.Flight = "over"
	b.V = Vec{}
	b.VZ = 0
	gk.V = Vec{}
	for j := 0; j < 2; j++ {
		remaining := max(0, 5-m.Attempts[other(j)])
		if m.Penalties[j] > m.Penalties[other(j)]+remaining &&
			(m.Attempts[0] <= 5 || m.Attempts[0] == m.Attempts[1]) {
			m.finish("penalties", j)
			return
		}
	}
}

// Use the ordinary ball, frame and goal plane during a shoot-out. Its
// dedicated dive reach and maximum touch height are unchanged. A shot
// rebounding towards goal is still live until saved or beyond the line.
func (m *Match) penaltyFlight(gk *Player) (saved, goal, settled bool) {
	b := &m.Ball
	old := gk.P
	gk.P = gk.P.Add(gk.V.Times(Step)).Field(.14)
	for left := Step; left > 1e-10; {
		a, dt, ground := b.arc(left)
		h := a.boundary()
		delta := gk.P.Sub(old)
		before := gk.P.Sub(delta.Times(left / Step))
		if lo, hi, ok := disk(before.Sub(a.start), delta.Times(dt/Step).Sub(a.delta), .62+gk.Keeping*.49); ok {
			if u, valid := a.band(lo, hi, 0, 1.3+.48*gk.Reaction); valid && u < h.at {
				b.travel(a, u, dt*u)
				return true, false, true
			}
		}
		u := min(1, h.at)
		b.travel(a, u, dt*u)
		left -= dt * u
		switch h.kind {
		case "frame":
			b.reflectFrame(h)
			if b.V.X <= 0 {
				return false, false, true
			}
		case "endline":
			return false, b.P.X > Length && math.Abs(b.P.Y-Width/2)+Radius < GoalSpan/2 && b.Z+Radius < Bar, true
		case "touchline":
			return false, false, true
		default:
			if ground {
				b.bounce()
			}
		}
	}
	return false, false, b.V.X <= 0
}
