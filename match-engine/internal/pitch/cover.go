package pitch

import "math"

// Read the passer, the local challenge and the deepest outfield player
// together. A step is an instruction to move. It does not move the
// offside line used by the referee or alter anyone's actual velocity.
func (m *Match) stepSignal(s, first int, depth float64) (float64, bool) {
	t := &m.Teams[s]
	cancel := func() (float64, bool) {
		if t.StepUntil != 0 {
			t.StepUntil = 0
			t.Reorganize = m.Tick + Hz
		}
		return 0, false
	}
	if first < 0 || m.Ball.Owner < 0 || t.Current[offside] == 0 || depth < 18 || depth > 48 || t.Reorganize > m.Tick || t.StepUntil != 0 && t.StepUntil <= m.Tick {
		return cancel()
	}
	carrier := &m.Players[m.Ball.Owner]
	pressing := &m.Players[first]
	closed := pressing.arrivalAt(m.Ball.P, .89, m.Tick)
	turning := carrier.Facing.X * m.SideSign(s)
	if pressing.Busy > m.Tick || closed > .35+.22*float64(t.Current[offside]) || turning < -.45 && closed > .29 {
		return cancel()
	}
	near, far := Length, 0.
	count := 0
	for slot, j := range t.Slots {
		if j < 0 || slot == 0 {
			continue
		}
		p := &m.Players[j]
		at := m.attacking(s, p.P.X)
		near = min(near, at)
		unit, _, _ := role(t.Shape, slot)
		if unit == 1 && j != first {
			if p.Busy > m.Tick || p.V.X*m.SideSign(s) < -1.8 {
				return cancel()
			}
			count++
			far = max(far, at)
		}
	}
	if depth <= far+2 || count < 2 || far-near > 1.2+.55*float64(t.Current[offside]) || near < 9 || near > Length/2-1 {
		return cancel()
	}
	threat := false
	for k, j := range m.Teams[1-s].Slots {
		if k == 0 || j < 0 || j == m.Ball.Owner {
			continue
		}
		p := &m.Players[j]
		x := m.attacking(s, p.P.X)
		if x >= near-.4 && x < far+4.5 && p.V.X*m.SideSign(s) < .5 {
			threat = true
		}
	}
	if !threat {
		return cancel()
	}
	if t.StepUntil == 0 {
		t.StepUntil = m.Tick + 13
	}
	return min(Length/2, far+min(2.6, depth-far-2)), true
}

// Match one defender to one threat. Re-evaluate the cost of staying with
// an opponent against the cost of a handoff. An incoming marker has to be
// close enough to take over. A free defender still covers the centre.
func (m *Match) cover(s, first, second int, look Vec, depth float64) {
	t := &m.Teams[s]
	sign := m.SideSign(s)
	step, up := m.stepSignal(s, first, depth)
	var weight [8]float64
	var assignment [8]int
	var duties [8]Vec
	var used uint64
	tight := float64(t.Current[marking]) * .5
	// Estimate threats from current positions and movement, not future
	// assignments or the opponent's tactical sliders.
	for slot, i := range t.Slots {
		if slot == 0 || i < 0 {
			continue
		}
		p := &m.Players[i]
		p.RunUntil = 0
		if i == first || i == second {
			weight[slot] = m.closeDown(i, first, second, look, depth)
		}
	}
	if m.readsLines() {
		m.pressRun(s, first, second, look, depth, &weight)
	}
	pressure := look.Add(Vec{-.25 * sign, 0}).Field(.2)
	var shield Vec
	screen := -1
	if m.readsDuel() && depth < 16 {
		pressure, shield, screen = m.protectShot(s, first, look, depth)
		if m.readsRelay() {
			pressure = m.pressHip(s, first, pressure)
		}
		for k, i := range t.Slots {
			if i < 0 {
				continue
			}
			if i == screen {
				weight[k] = 1
			} else if i == second {
				// Keep a second defender available for a cutback as the
				// ball comes closer, unless he is needed as the screen.
				weight[k] *= clamp((depth-8)/8, 0, 1)
			}
		}
	}
	// Allocate from goal outward. Each attacking player can occupy only
	// one personal assignment. Cover and ball pressure are separate jobs.
	var visited uint64
	for range 7 {
		man := -1
		least := math.MaxFloat64
		for k, j := range m.Teams[1-s].Slots {
			if j < 0 || k == 0 || j == m.Ball.Owner || visited&(1<<j) != 0 {
				continue
			}
			q := &m.Players[j]
			danger := m.attacking(s, q.P.X) + .32*math.Abs(q.P.Y-Width/2) + .32*q.V.X*sign
			if danger < least {
				man, least = j, danger
			}
		}
		if man < 0 {
			break
		}
		visited |= 1 << man
		q := &m.Players[man]
		at := m.attacking(s, q.P.X)
		if at > depth+9 || at > 48 {
			continue
		}
		// Goal side, slightly inside the passing lane. The ball may be on
		// either side of a player who is checking toward it.
		mark := m.shadow(s, q, look, tight)
		if mark.Sub(look).Size2() < 2 {
			continue
		}
		chosen := -1
		best := math.MaxFloat64
		for k, i := range t.Slots {
			if k == 0 || i < 0 || used&(1<<i) != 0 || weight[k] > .65 {
				continue
			}
			p := &m.Players[i]
			r, _, _ := role(t.Shape, k)
			if p.Busy > m.Tick || r == 3 && at < depth-3 || r == 1 && up {
				continue
			}
			spread := mark.Sub(p.Target).Len()
			gap := mark.Sub(p.P).Len()
			following := p.Mark == man+1
			if spread > 8+2*tight+(2+3*tight)*boolf(following) || gap > 10+2*boolf(following) {
				continue
			}
			value := p.arrivalAt(mark, 1, m.Tick) + .105*spread + .5*weight[k]
			if following {
				// A handoff takes communication and a change of direction.
				// Keep contact while the replacement would only save a stride.
				value -= .46 + .48*tight
			} else if p.Mark != 0 {
				prior := &m.Players[p.Mark-1]
				if prior.active() && p.Mark-1 != m.Ball.Owner && prior.P.Sub(p.P).Size2() < 25 {
					value += (.22 + .54*tight) * (1 - .35*p.Read)
				}
			}
			if value < best {
				best, chosen = value, k
			}
		}
		if m.readsLines() && depth >= 16 && depth <= 45 {
			if keep := m.handover(s, man, mark, look, weight, used, up); keep >= 0 {
				chosen = keep
			}
		}
		if chosen >= 0 {
			used |= 1 << t.Slots[chosen]
			assignment[chosen], duties[chosen] = man+1, mark
		}
	}
	for k, i := range t.Slots {
		if k == 0 || i < 0 {
			continue
		}
		p := &m.Players[i]
		r, _, _ := role(t.Shape, k)
		p.Mark = assignment[k]
		if r == 1 && up && i != first {
			p.Target.X = m.spot(s, step, 0).X
		} else if p.Mark > 0 {
			// Zonal players protect a corridor, closing right up when
			// that corridor is threatened. Personal marking follows a decoy
			// further, potentially leaving that same corridor unprotected.
			depthOfMark := m.attacking(s, duties[k].X)
			danger := clamp((32-depthOfMark)/19, 0, 1)
			local := clamp((9-duties[k].Sub(p.Target).Len())/5, 0, 1)
			strength := .50 + .34*max(danger, local)
			strength += (.93 - strength) * tight
			// Avoid giving up the centre to a player checking far from goal.
			if r == 1 && m.attacking(s, duties[k].X) > m.attacking(s, p.Target.X)+3 {
				strength *= .4 + .4*tight
			}
			p.Target = p.Target.Add(duties[k].Sub(p.Target).Times(strength)).Field(.4)
			if m.attacking(s, duties[k].X) < m.attacking(s, p.P.X)-2 {
				p.RunUntil = m.Tick + 5
			}
		}
		if m.readsLines() && i != first && weight[k] < .35 && !up {
			m.recoverInside(s, i, look, depth)
		}
		if weight[k] > 0 {
			point := pressure
			if i == screen {
				point = shield
			}
			p.Target = p.Target.Add(point.Sub(p.Target).Times(weight[k]))
		}
		if m.Players[m.Ball.Owner].keeper() && m.Ball.Z > .5 {
			p.Target.X = m.spot(s, min(Length-10, m.attacking(s, p.Target.X)), 0).X
		}
	}
	if m.readsRelay() && !up {
		m.recoverCentre(s, first, screen, depth)
	}
}

func (m *Match) shadow(s int, q *Player, look Vec, tight float64) Vec {
	goal := m.spot(s, 0, Width/2)
	lane := look.Sub(q.P).Unit()
	return q.P.Add(q.V.Times(.36)).Add(goal.Sub(q.P).Unit().Times(1.7 - .75*tight)).Add(lane.Times(.45))
}
