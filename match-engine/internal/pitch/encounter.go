package pitch

import "math"

// The same dimensions are painted in ground.ts. Lines belong to the area.
const areaDepth = 10.
const areaHalfWidth = 10.

func (m *Match) inArea(side int, point Vec) bool {
	x := m.attacking(side, point.X)
	return x >= 0 && x <= areaDepth && math.Abs(point.Y-Width/2) <= areaHalfWidth
}

// Clip a moving point to a closed interval on one axis.
func clipAxis(x, dx, n, f, lo, hi float64) (float64, float64, bool) {
	if dx == 0 {
		return lo, hi, x >= n && x <= f
	}
	a, b := (n-x)/dx, (f-x)/dx
	lo = max(lo, min(a, b))
	hi = min(hi, max(a, b))
	return lo, hi, lo <= hi
}

// Keep the ordinary sweep unchanged, including rounding on arm64.
func (m *Match) liveEncounter(i int, a path, start, end Vec, until float64) (touch, bool) {
	p, b := &m.Players[i], &m.Ball
	busy := p.Busy > m.Tick && p.pose(m.Tick) != "dive"
	if m.layers() && b.isShot() && b.Last >= 0 && p.active() && p.Side != m.Players[b.Last].Side {
		if !p.keeper() {
			return m.legBlock(i, a, start, end, until)
		}
		if m.resetting(p) {
			return m.followReach(i, a, start, end, until)
		}
	}
	if busy && m.regroups() && b.Scramble != nil && b.Gather == nil && i != b.Last && p.active() && !p.keeper() {
		// A recovering player cannot reach out, but the boot planted
		// in his path is solid. Never treat an outgoing ball as a hit.
		rel, dv := start.Sub(a.start), end.Sub(start).Sub(a.delta)
		if t, ok := m.presentedBoot(i, rel, dv, a, until); ok && t.at > 0 && t.normal.Dot(dv) > 0 {
			// If the step starts inside the boot, this is the same
			// contact that just dislodged the ball, not another kick.
			t.kind = "planted"
			return t, true
		}
		return touch{}, false
	}
	return m.encounter(i, a, start, end, until)
}

// A disk and a height interval must overlap at the same instant.
// The candidate time is first entry. Closest approach within the available
// path measures how much extension the existing save/block model needs.
func (m *Match) encounter(i int, a path, start, end Vec, until float64) (touch, bool) {
	p, b := &m.Players[i], &m.Ball
	busy := p.Busy > m.Tick && p.pose(m.Tick) != "dive"
	if b.Gather != nil && i == b.Last {
		return touch{}, false
	}
	loose := m.readsTouch() && (b.Flight == "loose" || b.Flight == "push" || b.Gather != nil)
	if busy && m.readsDuel() && b.isShot() && p.active() && !p.keeper() && b.Last >= 0 && p.Side != m.Players[b.Last].Side {
		return m.screenContact(i, a, start, end, until)
	}
	if !p.active() || !loose && i == b.Last && m.Tick-b.Launched < 9 || busy && (!m.readsPressure() || max(a.z, a.height(until))-a.curve*.25 < 1.1) {
		return touch{}, false
	}
	rel := start.Sub(a.start)
	dv := end.Sub(start).Sub(a.delta)
	if b.Flight == "push" && i == b.Last && rel.Dot(dv) > 0 {
		return touch{}, false
	}
	if math.Abs(rel.X) > 2+math.Abs(dv.X) || math.Abs(rel.Y) > 2+math.Abs(dv.Y) {
		return touch{}, false
	}
	if !loose && m.Tick-b.Launched <= 3 && rel.Dot(a.delta) < 0 && (!m.readsPressure() || a.z < 1.1) {
		return touch{}, false
	}
	body := float64(p.Height) / 100
	best := touch{player: -1, at: 2}
	// Preserve the archived arm64 order of fused multiply-adds for
	// closest approach. A one-bit change here can alter a loose touch.
	n := dv.X*dv.X + float64(dv.Y*dv.Y)
	closest := clamp(-rel.Dot(dv)/max(1e-16, n), 0, until)
	delta := rel.Add(dv.Times(closest))
	d := math.Sqrt(float64(delta.X*delta.X) + delta.Y*delta.Y)
	if d > 2 {
		return touch{}, false
	}
	check := func(kind string, reach, low, high, left, right float64) {
		if d > reach || left >= best.at {
			return
		}
		lo, hi, ok := disk(rel, dv, reach)
		if !ok {
			return
		}
		lo, hi = max(left, lo), min(right, hi, until)
		if hi < lo || lo >= best.at {
			return
		}
		if u, ok := a.band(lo, hi, low, high); ok && u < best.at {
			// Preserve the archived rounding of the X product, including
			// on keeper saves where the parry speed depends on this gap.
			atClosest := rel.Add(dv.Times(clamp(closest, lo, hi)))
			best = touch{player: i, at: u, rangeTo: math.Sqrt(float64(atClosest.X*atClosest.X) + atClosest.Y*atClosest.Y), height: max(Radius, a.height(u)), kind: kind}
			if (m.readsStride() && (b.delivery() || b.Flight == "clearance" || m.layers() && b.rebound()) || m.readsCarry() && b.Flight == "push") && kind != "keeper" && kind != "header" {
				gap := rel.Add(dv.Times(u))
				best.rangeTo = gap.Len()
				// A contact at exactly the owner's .45 m boundary should not
				// become a failed gather because of a rounding bit.
				if b.Flight == "push" && i == b.Last {
					best.rangeTo = min(best.rangeTo, .45)
				}
				best.normal = gap.Times(-1).Unit()
			}
			if m.readsDuel() && b.isShot() && (kind == "stretch" || kind == "chest") {
				best.normal = rel.Add(dv.Times(u)).Times(-1).Unit()
			}
		}
	}
	if busy {
		return m.glance(i, a, start, end, until)
	}
	if p.keeper() && !(b.Scramble != nil && p.Side == m.Players[b.Scramble.Defender].Side) {
		x, dx := m.attacking(p.Side, a.start.X), m.SideSign(p.Side)*a.delta.X
		shot := m.liveShots() && b.isShot() && b.Last >= 0 && m.Players[b.Last].Side != p.Side
		line := 0.
		if shot {
			line = -Radius
		} // the whole ball must leave the pitch
		if lo, hi, ok := clipAxis(x, dx, line, areaDepth, 0, until); ok {
			if lo, hi, ok = clipAxis(a.start.Y-Width/2, a.delta.Y, -areaHalfWidth, areaHalfWidth, lo, hi); ok {
				if shot {
					m.shotReach(p, rel, dv, lo, hi, closest, check)
				} else {
					reach, limit := .85+p.Keeping*.52, body+.49
					if p.pose(m.Tick) == "dive" {
						reach += .48
						limit -= .32
					}
					if p.Skills["门线技术"] > 0 {
						if l, r, valid := clipAxis(x, dx, 0, 2, lo, hi); valid {
							check("keeper", reach+.085*p.Skills["门线技术"], 0, limit, l, r)
						}
					}
					check("keeper", reach, 0, limit, lo, hi)
				}
				// Never let the keeper use an outfielder's second, simultaneous
				// stretch inside the area on a shot crossing its edge.
				if lo == 0 && (hi == until || shot) {
					return best, best.player >= 0
				}
			}
		}
	}
	// During a controlled inward stroke, two overlapping maximum
	// reaches are not two new plays. An opponent must get to the
	// ball itself before it reaches the receiving foot.
	if b.Scramble != nil && b.Gather == nil {
		if i == b.Scramble.Victim && m.Tick-b.Launched <= 2 {
			return m.presentedBoot(i, rel, dv, a, until)
		}

		// A missed tackle does not grant either player a full, spherical
		// trap radius. Reach again only on the loaded, facing foot.
		reach := m.pokingDistance(p, a.start.Sub(start), float64(m.Tick-b.Launched)*Step)
		if rel.Dot(dv) > 0 {
			reach = .45
		}
		check("control", reach, 0, .47, 0, until)
		return best, best.player >= 0
	}
	if b.Gather != nil {
		check("control", .45, 0, .47, 0, until)
		return best, best.player >= 0
	}
	foe := i != b.Intended && b.Last >= 0 && m.Players[b.Last].Side != p.Side
	if b.Flight == "push" {
		// The dribbler needs to bring the ball back inside his stride.
		// An opponent facing it can also stretch to poke it away.
		reach := .65 + .30*p.Touch
		if i == b.Last {
			reach = .45
		}
		if m.readsCarry() && i != b.Last && !p.keeper() {
			reach = m.pokingDistance(p, a.start.Sub(start), float64(m.Tick-b.Launched)*Step)
		} else if foe && p.Facing.Dot(a.start.Sub(start).Unit()) > 0 {
			reach += (.17 + p.Steal*.23) * clamp(float64(m.Tick-b.Launched)*Step/.22, 0, 1)
		}
		check("control", reach, 0, .47, 0, until)
		return best, best.player >= 0
	}
	if m.readsStride() && (b.delivery() || b.Flight == "clearance" || m.layers() && b.rebound()) && !p.keeper() {
		reach := .65 + .30*p.Touch
		kind := "control"
		if foe {
			reach += .17 + p.Steal*.23 + .085*p.Skills["拦截专家"]
			kind = "stretch"
		}
		if m.layers() && b.rebound() {
			// Nobody was the intended receiver of a ricochet.
			reach = m.footReach(i, rel, dv, .65+.30*p.Touch, false)
		} else {
			reach = m.footReach(i, rel, dv, reach, foe)
		}
		check(kind, reach, 0, .72, 0, until)
		check(kind, min(reach, .49), .72, .89, 0, until)
	} else if foe && !loose {
		if m.readsDuel() && b.isShot() && !p.keeper() {
			// A short flight may not leave time for an intentional stretch.
			// Keep the passive hit as a candidate, even if that stretch misses.
			if t, ok := m.screenContact(i, a, start, end, until); ok {
				best = t
			}
		}
		if m.Tick-b.Launched > 4 || rel.Unit().Dot(a.delta.Unit()) >= .55 && d <= .64 {
			reach := .65 + .30*p.Touch + .17 + p.Steal*.23 + .085*p.Skills["拦截专家"]
			if m.readsDuel() && b.isShot() && !p.keeper() {
				// A planted foot can block nearby. A full lunge takes time.
				sight := float64(m.Tick-b.Launched) * Step
				reach = .385 + (reach-.385)*clamp((sight-.08)/.18, 0, 1)
			}
			check("stretch", reach, 0, .72, 0, until)
			check("stretch", .61, .72, .89, 0, until)
		}
	} else {
		check("control", .65+.30*p.Touch, 0, .89, 0, until)
	}
	if max(a.z, a.height(until))-a.curve*.25 >= .89 {
		chest := .53 + .16*p.Touch
		if m.readsStride() && (b.delivery() || b.Flight == "clearance" || m.layers() && b.rebound()) && !p.keeper() {
			// The torso cannot use the full range of an extended leg.
			chest = .33 + .12*p.Touch*m.footSet(p, rel.Times(-1).Unit())
		}
		check("chest", chest, .89, 1.36, 0, until)
		if !m.readsPressure() || m.prepared(i, rel, dv) && (!m.coordinated() || !m.settle(i)) {
			check("header", .55+.27*p.Head, 1.36, body+.1+p.heightAt(m.Tick), 0, until)
		} else if hit, ok := m.glance(i, a, start, end, until); ok && hit.at < best.at {
			best = hit
		}
	}
	return best, best.player >= 0
}

// Plan a jump at the beginning of the step. Probing alternate contacts
// never consumes random values or starts animations.
func (m *Match) takeOff(i int, point Vec, z float64) {
	p, b := &m.Players[i], &m.Ball
	if !p.active() || p.keeper() || p.Busy > m.Tick || p.pose(m.Tick) == "jump" || b.VZ >= 2 {
		return
	}
	near := point.Sub(p.P).Size2() < 2.45*2.45 && z > float64(p.Height)/100+.12
	expected := z + .31*b.VZ - .5*gravity*.31*.31
	soon := b.VZ < 1.5 && expected > 1.59 && expected < 2.7 && point.Add(b.V.Times(.31)).Sub(p.P.Add(p.V.Times(.27))).Size2() < 2.6
	if (near || soon) && (!m.coordinated() || !m.settle(i)) {
		p.animate(m.Tick, "jump", 14)
		p.AerialAttempts++
	}
}

func (m *Match) contact(i int, from Vec, z float64) (touch, bool) {
	p, b := &m.Players[i], &m.Ball
	m.takeOff(i, from, z)
	return m.encounter(i, path{from, b.P.Sub(from), z, b.Z - z, 0}, p.P, p.P, 1)
}

type positions [36]Vec

func (m *Match) advanceBall() { m.follow(nil, nil) }
func (m *Match) follow(previous *positions, observe func(int, Ball, float64)) {
	call := m.collision
	m.collision = impactCall{}
	b := &m.Ball
	if b.Z > 1.45 {
		for _, team := range m.Teams {
			for _, i := range team.Slots {
				if i >= 0 {
					m.takeOff(i, b.P, b.Z)
				}
			}
		}
	}
	if m.readsTouch() {
		defer m.finishGather()
	}
	remaining := Step
	// Every discontinuity either consumes time or changes a contact's
	// eligibility. A missed block cannot erase a later save on this step.
	var excluded uint64
	for remaining > 1e-10 {
		if b.Gather != nil {
			p := &m.Players[b.Last]
			// Move toward the receiver's foot at a finite speed. The ball
			// remains in the swept contact search, including this very step.
			if m.readsStride() {
				// The player position already includes this step. Aim from
				// the actual contact, not a second step into the future.
				drift := p.V
				if previous != nil {
					drift = p.P.Sub(previous[b.Last]).Times(1 / Step)
				}
				offset := p.P.Sub(drift.Times(remaining)).Sub(b.P)
				b.V = drift.Add(offset.Times(1 / Step).Limit(3.6 + 2.7*p.Touch))
			} else {
				b.V = p.V.Add(p.P.Sub(b.P).Times(1 / Step).Limit(3.6 + 2.7*p.Touch))
			}
		}
		a, dt, ground := b.arc(remaining)
		boundary := a.boundary()
		best := touch{player: -1, at: 2}
		for s := range m.Teams {
			for _, i := range m.Teams[s].Slots {
				if i < 0 || excluded&(1<<i) != 0 {
					continue
				}
				end := m.Players[i].P
				start := end
				if previous != nil {
					shift := end.Sub(previous[i])
					start = end.Sub(shift.Times(remaining / Step))
					end = start.Add(shift.Times(dt / Step))
				}
				if t, ok := m.liveEncounter(i, a, start, end, min(1, boundary.at)); ok &&
					(t.at < best.at || t.at == best.at && t.rangeTo < best.rangeTo) {
					best = t
				}
			}
		}
		u := min(1, boundary.at, best.at)
		if call.reason != "" {
			left := call.at*Step - (Step - remaining)
			// A prior touch, goal or exit invalidates the projected contest.
			// A bounce alone does not. Recheck reach at the incident.
			if left < dt*u || left <= dt*u && best.player < 0 && boundary.at > u {
				p := b.P.Add(a.delta.Times(clamp(left/dt, 0, 1)))
				if p.Sub(call.spot).Size2() <= 1.1*1.1 && a.height(clamp(left/dt, 0, 1)) < .55 {
					m.whistle(call)
					return
				}
				call = impactCall{}
			}
			if boundary.at <= u || best.player >= 0 {
				call = impactCall{}
			}
		}
		onTarget := true
		if best.kind == "keeper" && b.isShot() && m.liveShots() && best.at < boundary.at {
			// Start at the beginning of this arc. Splitting the drag step at
			// a hypothetical save would change a glancing post trajectory.
			onTarget, _ = goalPath(*b, remaining, m.ownEnd(m.Players[best.player].Side))
		}
		b.travel(a, u, dt*u)
		remaining -= dt * u
		switch {
		case boundary.at <= u:
			m.resolveBoundary(boundary)
			if boundary.kind != "frame" {
				return
			}
		case best.player >= 0:
			excluded |= 1 << best.player
			if m.resolveTouch(best, onTarget) {
				if observe != nil && b.Flight == "shot" && b.Launched == m.Tick && len(m.Events) > 0 && m.Events[len(m.Events)-1].Kind == "shot" {
					observe(len(m.Events), *b, remaining)
				}
				if b.Owner >= 0 || m.Restart != nil {
					return
				}
			} else if m.readsDuel() && b.isShot() && !m.Players[best.player].keeper() {
				// A missed active reach sets Busy. Search once more for
				// passive contact in the remaining time, never a second tackle.
				excluded &^= 1 << best.player
			}
		case ground:
			b.bounce()
			if b.Bounces == 1 && b.VZ > .8 {
				m.emit("bounce", -1, -1, -1, "皮球落地弹起")
			}
		default:
			return
		}
	}
}

func (m *Match) presentedBoot(i int, rel, dv Vec, a path, until float64) (touch, bool) {
	p := &m.Players[i]
	// No time to redirect the stride. The ball must actually hit
	// the presented boot. Use the moving foot, not the hip disk.
	offset := p.carryFoot(p.Facing)
	foot := rel.Add(offset)
	if lo, hi, ok := disk(foot, dv, Radius+.095); ok && hi >= 0 && lo <= until {
		u := max(0, lo)
		if a.height(u) <= .35 {
			return touch{player: i, kind: "boot", at: u, rangeTo: rel.Add(dv.Times(u)).Len(), height: a.height(u), normal: foot.Add(dv.Times(u)).Times(-1).Unit()}, true
		}
	}
	return touch{}, false
}
