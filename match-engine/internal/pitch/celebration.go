package pitch

import "math"

// The trip to the flank and back belongs to the restart. Store the route
// once: a substitute must never inherit a goal celebration from a slot.
type Celebration struct {
	Start, Until, Scorer int
	Mates                [2]int
	Flank                Vec
}

func (m *Match) celebrate(side, scorer int, own bool) {
	r := m.Restart
	late := m.Stage == Second && Half+m.Added-m.PeriodTick <= 5*60*Hz ||
		m.Stage == ExtraB && Extra+m.Added-m.PeriodTick <= 2*60*Hz
	margin := m.Score[side] - m.Score[other(side)]
	duration := 5 * Hz
	switch {
	case margin < 0 && late:
		duration = Hz * 3 / 2
	case margin < 0:
		duration = Hz * 3
	case margin == 1 && late:
		duration = Hz * 8
	case margin == 0 || margin == 1:
		duration = Hz * 6
	}
	if own {
		duration = min(duration, 3*Hz)
	}
	c := &Celebration{Start: m.Tick, Until: m.Tick + duration, Scorer: -1, Mates: [2]int{-1, -1}}
	r.Celebration = c
	// The opponents can already return. The actual kick also needs both
	// teams back and the taker within reach; stoppage uses actual ticks.
	r.TakeAt = max(m.Tick+9*Hz, c.Until+6*Hz)
	origin := m.Ball.P
	if !own && scorer >= 0 {
		p := &m.Players[scorer]
		origin = p.P
		if p.active() {
			c.Scorer = scorer
		}
	}
	flank := math.Copysign(1, origin.Y-Width/2)
	c.Flank = m.spot(side, clamp(m.attacking(side, origin.X), Length/2, Length-4), Width/2+flank*(Width/2-1))
	if c.Scorer < 0 {
		// An own goal or a player already taken off: acknowledge the goal
		// near the box, without crediting a different player as the scorer.
		c.Flank = origin.Field(2)
	}
	for k := range c.Mates {
		best := min(16., float64(duration)*Step*4)
		for slot, j := range m.Teams[side].Slots {
			if slot == 0 || j < 0 || j == c.Scorer || j == c.Mates[0] {
				continue
			}
			p := &m.Players[j]
			if p.OnAt == m.Tick && m.Tick > 0 {
				continue
			}
			if d := origin.Sub(p.P).Len(); d < best {
				best, c.Mates[k] = d, j
			}
		}
	}
	m.celebrationTargets()
}

func (c *Celebration) remove(i int, at Vec) {
	if c.Scorer == i {
		c.Scorer = -1
		c.Flank = at.Field(2)
	}
	for k, j := range c.Mates {
		if i == j {
			c.Mates[k] = -1
		}
	}
}

func (m *Match) celebrationTargets() {
	c := m.Restart.Celebration
	if m.Tick >= c.Until {
		return
	}
	meeting := c.Flank
	if c.Scorer >= 0 {
		p := &m.Players[c.Scorer]
		p.Target = c.Flank
		meeting = p.P.Add(c.Flank.Sub(p.P).Limit(2.3))
		// Let the player land before lifting the arms.
		if p.heightAt(m.Tick) == 0 && p.pose(m.Tick) != "celebrate" {
			p.animate(m.Tick, "celebrate", c.Until-m.Tick)
		}
	}
	for k, j := range c.Mates {
		if j < 0 {
			continue
		}
		q := &m.Players[j]
		q.Target = meeting.Add(Vec{float64(2*k-1) * 1.28, math.Copysign(1.05, Width/2-meeting.Y)}).Field(.3)
		if q.P.Sub(meeting).Len() < 4 && q.heightAt(m.Tick) == 0 && q.pose(m.Tick) != "join" {
			q.animate(m.Tick, "join", c.Until-m.Tick)
		}
	}
}

func (m *Match) backOnside() bool {
	for s := range m.Teams {
		for _, j := range m.Teams[s].Slots {
			if j < 0 || j == m.Restart.Taker {
				continue
			}
			pos := m.Players[j].P
			if m.attacking(s, pos.X) > Length/2 || s != m.Restart.Side && pos.Sub(m.Restart.Spot).Len() < 4.4 {
				return false
			}
		}
	}
	return true
}

func (m *Match) validCelebration(seen map[int]bool) bool {
	r := m.Restart
	if r == nil || r.Celebration == nil {
		return true
	}
	c := r.Celebration
	if !m.attacksBox() || r.Why != "kickoff" || r.Spot != (Vec{Length / 2, Width / 2}) ||
		m.Stage == Interval || m.Stage == Shootout || m.Stage == Finished ||
		c.Start < 0 || c.Start > m.Tick || c.Until-c.Start < Hz*3/2 || c.Until-c.Start > 8*Hz ||
		r.TakeAt != max(c.Start+9*Hz, c.Until+6*Hz) || c.Flank != c.Flank.Field(0) ||
		(m.Tick < c.Until && m.Ball.Flight != "net") || (m.Tick >= c.Until && m.Ball.Flight != "dead") {
		return false
	}
	used := map[int]bool{}
	for _, j := range c.group() {
		if j == -1 {
			continue
		}
		if !seen[j] || used[j] || m.Players[j].Side == r.Side {
			return false
		}
		used[j] = true
	}
	return true
}

func (c *Celebration) group() [3]int { return [3]int{c.Scorer, c.Mates[0], c.Mates[1]} }

// When a run ends, face the group instead of looking back at the net.
func (m *Match) faceGroup(c *Celebration, prior [3]Vec) {
	var centre Vec
	count := 0
	for _, i := range c.group() {
		if i >= 0 {
			centre = centre.Add(m.Players[i].P)
			count++
		}
	}
	if count < 2 {
		return
	}
	centre = centre.Times(1 / float64(count))
	for k, i := range c.group() {
		if i < 0 {
			continue
		}
		p := &m.Players[i]
		if p.V.Size2() < 2 && p.P.Sub(centre).Size2() < 9 {
			p.Facing = turnToward(prior[k], centre.Sub(p.P).Unit(), .27)
		}
	}
}
