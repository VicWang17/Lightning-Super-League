package pitch

import "math"

// The tactical layer chooses space. Motion and ball tests use the resulting
// continuous positions, never the tactical slot or an interpolated event zone.
func role(shape string, slot int) (unit, place, count int) {
	if slot == 0 {
		return 0, 0, 1
	}
	k := slot - 1
	for r, n := range shapes[shape] {
		if k < n {
			return r + 1, k, n
		}
		k -= n
	}
	panic("position outside formation")
}
func (m *Match) nearest(s int, point Vec, skip int, includeKeeper bool) (int, float64) {
	id, best := -1, math.Inf(1)
	for slot, i := range m.Teams[s].Slots {
		if i < 0 || i == skip || !includeKeeper && slot == 0 {
			continue
		}
		if d := m.Players[i].P.Sub(point).Size2(); d < best {
			id, best = i, d
		}
	}
	return id, math.Sqrt(best)
}
func (m *Match) lineAt(s int) float64 {
	a, b := 0.0, 0.0
	for _, i := range m.Teams[other(s)].Slots {
		if i < 0 {
			continue
		}
		d := m.attacking(s, m.Players[i].P.X)
		if d > a {
			a, b = d, a
		} else if d > b {
			b = d
		}
	}
	return max(Length/2, b, m.attacking(s, m.Ball.P.X))
}

func (m *Match) targets() {
	b := &m.Ball
	look := b.P.Add(b.V.Times(.33)).Field(.5)
	possession := -1
	if b.Owner >= 0 {
		possession = m.Players[b.Owner].Side
	} else if b.Last >= 0 {
		possession = m.Players[b.Last].Side
	}
	if m.regroups() && (b.secondBall() || m.layers() && b.rebound()) {
		possession = -1
	}
	if m.Restart != nil {
		possession = m.Restart.Side
		look = m.Restart.Spot
	}
	for side := 0; side < 2; side++ {
		t := &m.Teams[side]
		q := t.Current
		forward := m.SideSign(side)
		attack := possession == side
		progress := m.attacking(side, look.X)
		first, _ := m.nearest(side, look, -1, false)
		second, _ := m.nearest(side, look, first, false)
		if m.readsPlay() && !attack && m.Restart == nil {
			duel := m.chaseBall(side, look)
			first, second = duel.first, duel.cover
		}
		limit := m.lineAt(side)
		for slot, i := range t.Slots {
			if i < 0 {
				continue
			}
			p := &m.Players[i]
			if m.Restart != nil && m.Restart.Taker == i {
				p.Target = m.Restart.Spot
				continue
			}
			if slot == 0 {
				if m.liveShots() && m.Restart != nil && !attack && m.Restart.Why == "penalty" {
					p.Target = m.spot(side, .14, Width/2)
					continue
				}
				if m.liveShots() && m.Restart == nil && possession >= 0 && !attack {
					if b.isShot() {
						continue
					}
					if b.Owner >= 0 || b.Flight == "pass" || b.Flight == "cross" || b.Flight == "chip" || b.Flight == "push" || b.Gather != nil {
						lead := .14
						if b.Owner < 0 {
							lead = .32
						}
						point := b.P.Add(b.V.Times(lead))
						if m.readsDuel() {
							p.Target = m.setForFinish(p, point)
							if m.readsFinal() {
								m.defendSpace(p)
							}
						} else {
							p.Target = m.guardGoal(side, point)
						}
						continue
					}
				}
				x := clamp(1.3+.10*progress, 1.2, 6.5)
				y := Width/2 + clamp((look.Y-Width/2)*.33, -2.6, 2.6)
				if b.Flight == "shot" && b.V.X*forward < 0 {
					// The keeper reads the strike after a reaction delay and dives within reach.
					x = clamp(m.attacking(side, p.P.X), .6, 4)
					if m.Tick-b.Launched > int(7-4*p.Reaction-1.2*p.Skills["神反应"]) {
						eta := (m.spot(side, x, y).X - b.P.X) / b.V.X
						if eta >= 0 && eta < 1.1 {
							y = clamp(b.P.Y+b.V.Y*eta, Width/2-3.5, Width/2+3.5)
							if eta < .38 && m.Tick >= p.Busy && math.Abs(p.P.Y-y) > .52 {
								p.animate(m.Tick, "dive", 16)
								p.Busy = m.Tick + 20
								p.V = Vec{-.5 * forward, math.Copysign(3.5+2.9*p.Reaction, y-p.P.Y)}
							}
						}
					}
				} else if b.Owner >= 0 && !attack && progress < 12 && math.Abs(look.Y-Width/2) < 8 {
					// Close the angle when the attacker breaks through.
					x = clamp(progress*.70, 1, 5)
					y = Width/2 + clamp(.74*(look.Y-Width/2), -3.5, 3.5)
					if m.readsPlay() {
						// Stay on the angle bisector. A screened effort from distance
						// needs cover of the far post more than a full charge at the ball.
						x = clamp(2.1+clamp((10-progress)/4, 0, 1)*2.15, 1, max(1, progress))
						y = Width/2 + clamp((look.Y-Width/2)*x/max(.5, progress), -2.45, 2.45)
					}
					if progress <= 5.5 && math.Abs(look.Y-Width/2) < 4 {
						p.Target = look.Field(.2)
						continue
					}
				} else if b.Owner < 0 && progress < 6 && math.Abs(look.Y-Width/2) < 7 && m.Restart == nil {
					p.Target = look
					continue
				}
				p.Target = m.spot(side, x, y)
				continue
			}
			if i == b.Owner {
				// Carry through the less crowded shoulder of the nearest marker.
				y := p.P.Y + (Width/2-p.P.Y)*(.21+.18*boolf(progress > Length-14))
				if j, d := m.nearest(other(side), p.P, -1, true); j >= 0 && d < 5 {
					if m.readsPlay() {
						marker := m.Players[j].P
						delta := p.P.Y - marker.Y
						// Commit to one shoulder when centred and preserve momentum.
						bias := delta + .42*p.V.Y
						if math.Abs(bias) < .16 {
							bias = Width/2 - marker.Y
							if bias == 0 {
								bias = p.Inclination
							}
						}
						across := clamp((5-d)*.5, 0, 1) * clamp(((marker.X-p.P.X)*forward+1)*.6, 0, 1)
						if m.Players[j].keeper() {
							across = max(across, clamp((5-d)*1.18, 0, 1)*clamp((marker.X-p.P.X)*forward, 0, 1))
							across *= 1 + max(0, p.Dribble-p.Finish)
						}
						y += math.Copysign((1.8+p.Dribble)*across, bias)
					} else {
						y += math.Copysign(1.8+p.Dribble, m.Players[i].P.Y-m.Players[j].P.Y)
					}
				}
				advance := clamp((Length-progress-6)*.57, .08, 3.6)
				if progress > Length-9 {
					y += (Width/2 - p.P.Y) * .35
				}
				if m.readsPlay() {
					// Having gone past a marker, continue through the free shoulder
					// instead of stopping at the old six-metre dribble target.
					if progress > Length-9 && math.Abs(p.P.Y-Width/2) > 1.5 {
						advance = max(advance, clamp((Length-progress-2)*.37, 0, 1.7))
					}
					progress = max(progress, m.attacking(side, p.P.X)-advance)
				}
				p.Target = m.spot(side, min(Length-.9, progress+advance), y).Field(.7)
				if m.readsTouch() && progress < Length-15 {
					m.carryLane(i)
				}
				continue
			}
			r, k, n := role(t.Shape, slot)
			lane := (float64(k)+.5)/float64(n) - .5
			if n == 1 {
				lane = 0
			}
			spread := .74 + .115*float64(q[width])
			if !attack {
				spread = .98 - .16*float64(q[compact])
			}
			lateral := Width/2 + lane*Width*spread + (look.Y-Width/2)*.22
			x := 0.0
			if attack {
				ahead := []float64{0, -17, -3, 10}[r]
				x = clamp(progress+ahead, []float64{0, 7, 13, 21}[r], []float64{0, 38, 53, 62}[r])
				// Prefer a forward run when a passing window opens.
				if m.readsPlay() && !m.coordinated() && r >= 2 {
					run := m.runWeight(i, forward, limit)
					if m.readsPressure() {
						// A quick option starts moving before the carrier has fully turned.
						// Give a nearby player an angle for support when pinned in.
						run = clamp(run+.10*float64(q[tempo]-2), 0, 1)
						x += 5.8 * run
						if r == 2 && b.Owner >= 0 && p.P.Sub(b.P).Size2() < 120 {
							x -= 2.5 * (1 - run)
							lateral += math.Copysign(1.8*(1-run), p.P.Y-b.P.Y)
						}
					} else {
						x += (3.8 + float64(q[tempo])) * run
					}
				} else if !m.coordinated() && r >= 2 && math.Sin(float64(m.Tick)/52+float64(i)*2) > .28 {
					x += 3.8 + float64(q[tempo])
				}
				// A central outlet offers a second line for a cutback and a
				// recovery route if the pass is intercepted.
				if !m.coordinated() && m.readsPlay() && r == 2 && n >= 2 && k == (n-1)/2 {
					hold := clamp((progress-28)/18, 0, 1) * clamp(1-.18*float64(q[tempo]-2), .6, 1)
					x += (progress - 9 - x) * hold
				}
				if r == 3 && progress > Length-14 {
					lateral = Width/2 + lane*19 + (look.Y-Width/2)*.11
				}
				x = min(x, limit-.7)
				if i == first && p.P.Sub(look).Len() < 3 && b.Owner >= 0 {
					lateral += math.Copysign(4, lateral-Width/2)
				}
			} else {
				back := clamp(progress*.68-2.6+float64(q[line])*.9, 4, 35)
				if !m.coordinated() && q[offside] > 0 && progress > 18 {
					back += float64(q[offside]) * 1.5
				}
				x = back + []float64{0, 0, 9, 18}[r]
				if !m.coordinated() && q[marking] > 0 && r <= 2 {
					target := m.spot(side, x, lateral)
					j, d := m.nearest(other(side), target, -1, false)
					if j >= 0 && d < 12 {
						qtarget := m.Players[j].P
						w := .29 * float64(q[marking])
						x += (m.attacking(side, qtarget.X) - 1.1 - x) * w
						lateral += (qtarget.Y - lateral) * w
					}
				}
			}
			p.Target = m.spot(side, x, lateral).Field(1)
			if m.readsPlay() && !attack && m.Restart == nil {
				p.Target = m.protect(side, r, i, first, second, p.Target, look, progress).Field(.4)
			}
			if !attack && b.Owner >= 0 && m.Players[b.Owner].keeper() && b.Z > .5 {
				// The keeper has secured the ball. Attackers must let him release it.
				p.Target.X = m.spot(side, min(Length-10, x), 0).X
				continue
			}
			if m.Restart != nil {
				r := m.Restart
				if m.liveShots() && r.Why == "penalty" {
					// Run to a waiting position behind the spot. Use the same
					// area line and restart clearance as other dead balls.
					dist := max(4.5, areaDepth-m.attacking(1-r.Side, r.Spot.X)+.5)
					x := m.attacking(r.Side, p.Target.X)
					p.Target = m.spot(r.Side, min(x, m.attacking(r.Side, r.Spot.X)-dist), p.Target.Y)
				}
				if r.Why == "kickoff" {
					unit, _, _ := role(t.Shape, slot)
					p.Target = m.spot(side, []float64{1.5, 12, 22, 29}[unit], lateral).Field(1)
				}
				if !attack && p.Target.Sub(r.Spot).Len() < 4.5 {
					d := p.Target.Sub(r.Spot).Unit()
					p.Target = r.Spot.Add(d.Times(4.5)).Field(.2)
				}
				continue
			}
			if b.Owner < 0 {
				if m.coordinated() {
					continue
				}
				if i == b.Intended || i == first || i == second && p.P.Sub(look).Size2() < 64 && (!m.readsPlay() || attack || b.Intended < 0) {
					// A receiver follows the real decelerating trajectory. Defenders can
					// cut a pass early instead of pursuing its nominal end point.
					eta := clamp(p.P.Sub(b.P).Len()/max(1, b.V.Len()+p.top()), .04, .77)
					p.Target = b.P.Add(b.V.Times(eta)).Field(.18)
				}
			} else if !attack && m.readsPressure() && !m.coordinated() {
				if i == first || i == second {
					weight := m.closeDown(i, first, second, look, progress)
					point := look.Add(Vec{-.25 * forward, 0}).Field(.2)
					p.Target = p.Target.Add(point.Sub(p.Target).Times(weight))
				}
			} else if !m.coordinated() && !attack && (i == first || i == second && q[press] >= 3 && p.P.Sub(look).Size2() < 90 && progress < 30) {
				d := p.P.Sub(look).Len()
				if d < 9+float64(q[press])*4 || progress < Length*.55 {
					p.Target = look.Add(Vec{-.25 * forward, 0}).Field(.2)
				}
			}
		}
		if m.coordinated() && m.Restart == nil {
			if b.Owner < 0 {
				if !m.regroups() || !b.secondBall() && !(m.layers() && b.rebound()) {
					m.pursue(side, first, second)
				}
			} else if attack {
				m.support(side, limit)
			} else {
				m.cover(side, first, second, look, progress)
			}
			if m.readsRelay() && attack {
				m.guardBuildUp(side)
				if m.readsSpace() {
					m.giveRoom(side, limit)
				}
			}
		}
	}
	if m.readsStride() && m.Restart == nil {
		m.approachPass()
		m.guardLoss()
	}
	if m.readsLines() && m.Restart != nil && m.Restart.Why == "throw" {
		m.defendThrow()
	}
	if m.Restart != nil && m.Restart.Celebration != nil {
		m.celebrationTargets()
	}
}
func boolf(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// A team-mate standing on the route to a restart must not pin the taker
// indefinitely. Steer around the nearest obstacle without warping either actor.
func (m *Match) approach(i int, delta Vec) Vec {
	if delta.Size2() < .9*.9 {
		return delta
	}
	unit := delta.Unit()
	perp := Vec{-unit.Y, unit.X}
	closest := min(delta.Len(), 2.4)
	offset := 0.0
	for s := range m.Teams {
		for _, j := range m.Teams[s].Slots {
			if j < 0 || i == j {
				continue
			}
			d := m.Players[j].P.Sub(m.Players[i].P)
			ahead, cross := d.Dot(unit), d.Dot(perp)
			if ahead <= 0 || ahead >= closest || math.Abs(cross) >= .65 {
				continue
			}
			closest = ahead
			offset = -math.Copysign(.9, cross)
			if m.Players[i].P.Add(perp.Times(offset)).Field(.14).Sub(m.Players[i].P).Len() < .65 {
				offset = -offset
			}
		}
	}
	if offset == 0 {
		return delta
	}
	return unit.Times(closest).Add(perp.Times(offset))
}

// Keep the archived stride loop numerically stable. Inserting a new
// velocity branch into it changes fused operations in older arm64 games.
func (m *Match) archivedMove() {
	if m.Tick%4 == 0 {
		m.targets()
	}
	var active [16]int
	var origin positions
	count := 0
	for s := range m.Teams {
		t := &m.Teams[s]
		for _, i := range t.Slots {
			if i < 0 {
				continue
			}
			active[count] = i
			count++
			p := &m.Players[i]
			if m.liveShots() {
				origin[i] = p.P
			}
			diff := p.Target.Sub(p.P)
			if m.Restart != nil && i == m.Restart.Taker {
				diff = m.approach(i, diff)
			}
			d := diff.Len()
			speed := p.top()
			if i == m.Ball.Owner {
				if m.readsPressure() {
					if m.Ball.Break != nil {
						speed = m.carryingSpeed(p)
					} else {
						speed *= .302 + .11*p.Dribble
					}
				} else {
					speed *= .22 + .041*float64(t.Current[tempo]) + .11*p.Dribble
				}
				if math.Abs(p.P.Y-Width/2) > Width*.31 {
					speed *= 1 + .09*p.Skills["边路尖刀"]
				}
			} else if m.coordinated() && m.Restart == nil && p.RunUntil > m.Tick {
				// A committed run can use the same personal top speed as a
				// recovery sprint. Acceleration and work still apply below.
			} else if i != m.Ball.Intended && (m.Ball.Owner >= 0 || d > 10) && m.Restart == nil {
				if m.readsPressure() {
					speed *= .527 + .12*boolf(d > 13)
				} else {
					speed *= .493 + .017*float64(t.Current[press]) + .12*boolf(d > 13)
				}
			} else if d < 6 {
				speed *= .82
			}
			if m.readsLines() && !p.keeper() && i != m.Ball.Owner {
				speed = m.shiftSpeed(p, i, d, speed)
			}
			accel := p.acceleration()
			// Brake toward a moving target and avoid instant 180-degree changes.
			desired := diff.Unit().Times(min(speed, d*1.68, math.Sqrt(2*accel*d)))
			if p.pose(m.Tick) == "dive" {
				p.V = p.V.Times(.94)
			} else {
				p.V = p.V.Add(desired.Sub(p.V).Limit(accel * Step))
			}
			p.P = p.P.Add(p.V.Times(Step)).Field(.14)
			velocity := p.V.Len()
			if p.keeper() && m.Ball.Owner == i {
				p.Facing = Vec{m.SideSign(s), 0}
			} else if p.keeper() && p.pose(m.Tick) != "dive" {
				p.Facing = m.Ball.P.Sub(p.P).Unit()
			} else if m.readsTouch() && m.Ball.Intended == i && m.Ball.P.Sub(p.P).Size2() < 64 && m.Ball.Gather == nil {
				// Check the pass over a shoulder without reversing a run.
				toBall := m.Ball.P.Sub(p.P).Unit()
				goal := Vec{m.SideSign(s), 0}
				if toBall.Dot(goal) < -.6 {
					goal.Y = math.Copysign(.85, Width/2-p.P.Y)
				}
				face := toBall.Add(goal.Times(.66)).Add(p.V.Unit().Times(.42)).Unit()
				p.Facing = turnToward(p.Facing, face, .27+.12*p.Vision)
			} else if velocity > .55 {
				p.Facing = p.V.Unit()
			} else if m.Ball.Owner != i {
				p.Facing = m.Ball.P.Sub(p.P).Unit()
			}
			p.Metres += velocity * Step
			work := .0118 + velocity*.0027 + velocity*velocity*.000285
			if p.keeper() {
				work = .0055 + velocity*.002
			}
			if m.readsPressure() {
				work *= (1 - .15*p.Skills["铁人"]) * (1.33 - .59*p.Staying)
			} else {
				work *= (1 - .15*p.Skills["铁人"]) * (1.33 - .59*p.Staying) * (1 + .04*float64(t.Current[press]-2))
			}
			p.Fitness = max(0, p.Fitness-work*Step)
			p.Work += work * Step
		}
	}
	m.separate(&active, &origin, count)
}

func (m *Match) separate(active *[16]int, origin *positions, count int) {
	if m.regroups() && m.Restart == nil {
		m.collision = m.contactCall(origin)
	}
	// With three bodies, resolving B-C can push B back through A.
	// Recheck every displacement in pitch/7. Earlier replays rechecked
	// only recognized clusters and contacts against the edge.
	for pass := 0; pass < 5; pass++ {
		recheck := false
		var occupied uint32
		for j := 0; j < count; j++ {
			a := &m.Players[active[j]]
			for k := j + 1; k < count; k++ {
				b := &m.Players[active[k]]
				d := a.P.Sub(b.P)
				if math.Abs(d.X) > .59 || math.Abs(d.Y) > .59 {
					continue
				}
				n := d.Len()
				if n >= .59-1e-8 {
					continue
				}
				if m.readsTouch() || occupied&((1<<j)|(1<<k)) != 0 {
					recheck = true
				}
				occupied |= (1 << j) | (1 << k)
				if n < .00001 {
					d = Vec{0, 1}
					n = 1e-5
				} else {
					d = d.Times(1 / n)
				}
				amount := (.59 - n) * .5
				// Two sprinting players can exchange sides within one tick.
				// Resolve that crossing on the original side of contact,
				// retaining the sideways motion that lets them pass.
				if m.liveShots() && pass == 0 {
					prior := origin[active[j]].Sub(origin[active[k]])
					if prior.Dot(d) < 0 && prior.Size2() > .01 {
						d = prior.Unit()
						amount = (.59 - a.P.Sub(b.P).Dot(d)) * .5
					}
				}
				push := d.Times(amount)
				pa, pb := a.P.Add(push), b.P.Sub(push)
				if m.readsContest() && pass == 0 && m.Restart == nil && a.Side != b.Side && !a.keeper() && !b.keeper() {
					share := shoulder(a, b, d)
					pa, pb = a.P.Add(push.Times(2*share)), b.P.Sub(push.Times(2*(1-share)))
				}
				a.P, b.P = pa.Field(.14), pb.Field(.14)
				if pa != a.P || pb != b.P {
					recheck = true
				}
			}
		}
		// Even one correction can push a body into a pair that was
		// already checked. Revisit until clear or the bounded pass limit.
		if !recheck {
			break
		}
	}
}

func (m *Match) move() {
	if !m.readsCarry() {
		m.archivedMove()
		return
	}
	if m.Tick%4 == 0 {
		m.targets()
	}
	// Read the same pre-step positions regardless of the carrier's side.
	carryPace := -1.
	if i := m.Ball.Owner; i >= 0 && !m.Players[i].keeper() && m.Restart == nil {
		p := &m.Players[i]
		carryPace = m.controlPace(p, p.Target.Sub(p.P).Unit(), m.carryingSpeed(p))
		if m.layers() {
			carryPace = m.turnOut(i, carryPace)
		}
		if m.Tick%4 == 0 {
			m.containCarrier(p)
		}
	}
	if m.readsContest() && m.Tick%4 == 0 && m.Restart == nil {
		m.coverRun()
	}
	var active [16]int
	var origin positions
	count := 0
	for s := range m.Teams {
		t := &m.Teams[s]
		for _, i := range t.Slots {
			if i < 0 {
				continue
			}
			active[count] = i
			count++
			p := &m.Players[i]
			origin[i] = p.P
			diff := p.Target.Sub(p.P)
			if m.Restart != nil && i == m.Restart.Taker {
				diff = m.approach(i, diff)
			}
			d := diff.Len()
			speed := p.top()
			if i == m.Ball.Owner {
				speed = m.carryingSpeed(p)
				if carryPace >= 0 {
					speed = carryPace
				}
				if math.Abs(p.P.Y-Width/2) > Width*.31 {
					speed *= 1 + .09*p.Skills["边路尖刀"]
				}
			} else if m.Restart == nil && p.RunUntil > m.Tick {
				// A committed run can use the same personal top speed as a
				// recovery sprint. Acceleration and work still apply below.
			} else if i != m.Ball.Intended && (m.Ball.Owner >= 0 || d > 10) && m.Restart == nil {
				speed *= .527 + .12*boolf(d > 13)
			} else if d < 6 {
				speed *= .82
			}
			if !p.keeper() && i != m.Ball.Owner {
				speed = m.shiftSpeed(p, i, d, speed)
			}
			accel := p.acceleration()
			// Brake toward a moving target and avoid instant 180-degree changes.
			desired := diff.Unit().Times(min(speed, d*1.68, math.Sqrt(2*accel*d)))
			inDuel := m.duelStep(p, i)
			sliding := m.contestMotion(p)
			if sliding {
				p.V = slideMotion(p.V)
			} else if p.pose(m.Tick) == "dive" {
				p.V = p.V.Times(.94)
			} else if inDuel {
				p.V = p.V.Add(p.cutStep(desired, accel*Step))
			} else {
				p.V = p.V.Add(desired.Sub(p.V).Limit(accel * Step))
			}
			p.P = p.P.Add(p.V.Times(Step)).Field(.14)
			velocity := p.V.Len()
			if sliding { /* hips stay committed along the slide */
			} else if p.keeper() && m.Ball.Owner == i {
				p.Facing = Vec{m.SideSign(s), 0}
			} else if p.keeper() && p.pose(m.Tick) != "dive" {
				p.Facing = m.Ball.P.Sub(p.P).Unit()
			} else if m.Ball.Intended == i && m.Ball.P.Sub(p.P).Size2() < 64 && m.Ball.Gather == nil {
				// Check the pass over a shoulder without reversing a run.
				toBall := m.Ball.P.Sub(p.P).Unit()
				goal := Vec{m.SideSign(s), 0}
				if toBall.Dot(goal) < -.6 {
					goal.Y = math.Copysign(.85, Width/2-p.P.Y)
				}
				face := toBall.Add(goal.Times(.66)).Add(p.V.Unit().Times(.42)).Unit()
				p.Facing = turnToward(p.Facing, face, .27+.12*p.Vision)
			} else if inDuel && i != m.Ball.Owner {
				p.Facing = p.trackStep(m.Ball.P.Sub(p.P))
			} else if inDuel && velocity > .55 {
				p.Facing = turnToward(p.Facing, p.V.Unit(), .21+.13*p.Dribble)
			} else if velocity > .55 {
				p.Facing = p.V.Unit()
			} else if m.Ball.Owner != i {
				p.Facing = m.Ball.P.Sub(p.P).Unit()
			}
			p.Metres += velocity * Step
			work := .0118 + velocity*.0027 + velocity*velocity*.000285
			if p.keeper() {
				work = .0055 + velocity*.002
			}
			work *= (1 - .15*p.Skills["铁人"]) * (1.33 - .59*p.Staying)
			p.Fitness = max(0, p.Fitness-work*Step)
			p.Work += work * Step
		}
	}
	m.separate(&active, &origin, count)
}
