package pitch

import "math"

// Only the owner evaluates finishing options. This is a local assessment at
// the current instant, not a rollout of the future simulation or a goal roll.
type viewOfGoal struct {
	distance, angle, clear, edge float64
}

func (m *Match) shootingView(side int, from Vec) viewOfGoal {
	if m.readsDuel() {
		f, _ := m.readMouth(side, from, 0, 19)
		return f
	}
	goal := m.spot(side, Length, Width/2)
	v := goal.Sub(from)
	half := GoalSpan*.5 - Radius
	// Actual angle subtended by the posts; a close but very wide shot is poor.
	angle := math.Atan2(2*half*math.Abs(v.X), v.Size2()-half*half)
	f := viewOfGoal{distance: v.Len(), angle: angle}
	// Check three projected corridors. A defender running into the line counts
	// more than a stationary player a metre behind the ball.
	var open = [3]float64{1, 1, 1}
	for slot, j := range m.Teams[1-side].Slots {
		if j < 0 {
			continue
		}
		q := &m.Players[j]
		rel := q.P.Sub(from)
		reach := .85
		if slot == 0 {

			if m.inArea(1-side, q.P) {
				reach = .85 + .52*q.Keeping
			}
		}
		if rel.Size2() > v.Size2()+36 {
			continue
		}
		for k := range open {
			ray := Vec{v.X, v.Y + float64(k-1)*half*.79}
			u := rel.Dot(ray) / max(.01, ray.Size2())
			if u <= 0 || u > 1.05 {
				continue
			}
			at := rel.Add(q.V.Times(min(.32, f.distance*u/21)))
			d := at.Sub(ray.Times(clamp(at.Dot(ray)/max(.01, ray.Size2()), 0, 1))).Len()
			open[k] = min(open[k], clamp((d-reach+.26)/.76, 0, 1))
		}
	}
	f.edge = open[2] - open[0]
	f.clear = (open[0] + .55*open[1] + open[2]) / 2.55
	return f
}
func (v viewOfGoal) quality() float64 {
	return .39*clamp(v.angle/.78, 0, 1) + .41*v.clear + .20*clamp((16-v.distance)/11, 0, 1)
}

type choice struct {
	release, finish, carry float64
	to                     int
}

// Compare shooting now, a grounded assist, and keeping the ball to improve
// the angle. The same small personal variation persists through a touch.
// Otherwise waiting four frames would give the attacker a new lottery ticket.
func (m *Match) weigh(i int) choice {
	b, p := &m.Ball, &m.Players[i]
	side := p.Side
	t := &m.Teams[side]
	aim := m.spot(side, Length, Width/2).Sub(b.P).Unit()
	pressure := m.chaseBall(1-side, b.P)
	var plan shotPlan
	var view viewOfGoal
	if !m.readsDuel() {
		view = m.shootingView(side, b.P)
	} else {
		plan = m.shotPlan(p, m.spot(side, Length, Width/2).Sub(b.P).Len(), pressure.arrival, false, false)
		view, _ = m.readMouth(side, b.P, 0, plan.pace)
	}
	shot := p.finishing(view.distance, false)
	play := (p.Pass+p.Vision)*.5 + .06*p.Skills["手术刀传球"]
	take := p.Dribble + .055*p.Skills["盘带大师"]
	urgency := clamp((.97-pressure.arrival)/.85, 0, 1)
	facing := clamp(aim.Dot(p.Facing), -1, 1)
	age := float64(m.Tick-b.Launched) * Step
	extra := clamp((age-.36)/1.75, 0, 1)
	preference := float64(t.Current[shooting] - 2)
	c := choice{to: -1, release: -1}
	c.finish = view.quality() + .54*(shot-.5*(take+play)) + .034*preference + .084*p.Inclination
	// A marker at the shoulder makes setting up a long shot harder.
	if !m.liveShots() {
		c.finish -= clamp((view.distance-8)/7, 0, 1) * (.26 + .13*urgency)
	}
	if m.readsSpace() && b.Owner == i && m.chipTime(p, m.spot(side, Length, Width/2).Sub(b.P), pressure.arrival) > 0 {
		// A goalkeeper blocking a low finish does not occupy the air above him.
		c.finish += .25 * (1 - view.clear) * p.Touch
	}
	c.finish -= .125*(1-facing) + .04*(1-p.power())
	c.carry = .73 + .38*(take-.5*(shot+play)) - .07*urgency - .085*extra - .018*float64(t.Current[tempo]-2)
	// Compare another touch with the window already available. A
	// dribbler should commit to a run only while it buys space or angle.
	horizon := min(.45, pressure.arrival)
	next := b.P.Add(p.V.Times(horizon)).Field(.1)
	stride := m.readsFinal() && b.Owner == i && m.attacking(side, b.P.X) >= 2*Length/3
	if stride {
		horizon = .48 - .12*p.Touch
		next = m.nextStride(p, horizon)
	}
	var gain float64
	if m.readsDuel() {
		// The defensive line moves during the extra touch too. The
		// shooting instruction expresses appetite for a marginal effort,
		// with little reason to refuse a tap-in at any setting.
		future, _ := m.readMouth(side, next, horizon, plan.pace)
		gain = future.quality() - view.quality()
		if stride {
			gain += .41 * (future.window(plan.scatter) - future.clear - view.window(plan.scatter) + view.clear)
		}
		c.finish -= .034 * preference * clamp((9-view.distance)/5, 0, 1)
	} else {
		gain = m.shootingView(side, next).quality() - view.quality()
	}
	c.carry += clamp(gain, -.17, .11) * .76
	// A keeper rushing out narrows the window. A dribbler may go around him,
	// but keeping the ball right into reach is increasingly unattractive.
	if keeper := m.Teams[1-side].Slots[0]; keeper >= 0 {
		k := &m.Players[keeper]
		rel := k.P.Sub(b.P)
		// Compare a keeper's arrival with the other defenders and
		// the carrier's moving touch. Cover behind the play arrives late.
		intercept := b.P.Add(p.V.Times(.38))
		if stride {
			intercept = next
		}
		reach := m.challengeReach(keeper, intercept)
		meet := k.arrivalAt(intercept, reach, m.Tick)
		danger := clamp((.92-meet)/.67, 0, 1)
		ahead := clamp(aim.Dot(rel.Unit())+.25, 0, 1)
		threat := danger * ahead * max(clamp((pressure.arrival-meet+.15)/.6, .15, 1), clamp((.31-meet)/.25, 0, 1))
		c.carry -= threat * .31
		c.finish += threat * .046 * clamp(view.angle/.65, 0, 1)
	}
	if m.liveShots() {
		if !m.readsDuel() {
			plan = m.shotPlan(p, view.distance, pressure.arrival, false, false)
		}
		c.finish += .41 * (view.window(plan.scatter) - view.clear)
		// Compare the time needed for one more stride with the defender's
		// arrival there. Do not reward shooting just because a marker is near.
		if pressure.first >= 0 {
			q := &m.Players[pressure.first]
			nextTouch := b.P.Add(p.V.Times(.4))
			contest := clamp((.4-q.arrivalAt(nextTouch, .89, m.Tick))/.4, 0, 1)
			if stride {
				opponent := m.chaseBall(1-side, next)
				q = &m.Players[opponent.first]
				nextTouch = next
				contest = clamp((horizon-opponent.arrival)/horizon, 0, 1)
			}
			if stride && m.readsContest() {
				// Compare the projected reaching foot with the far shoulder.
				// A defender arriving through the carrier cannot reach the ball.
				hip := next.Sub(p.Facing.Times(.34))
				from := q.P.Add(q.V.Times(horizon))
				axis := next.Sub(from).Unit()
				brace := q.balance(q.Facing.X*axis.Y - q.Facing.Y*axis.X)
				exposed := clamp(.5+.5*p.Facing.Dot(axis.Times(-1)), 0, 1)
				if screened(from, next, hip) {
					exposed = 0
				}
				reach := .45 + (.29+.18*q.Steal*q.power())*brace*(.75+.25*q.Facing.Dot(axis))
				available := clamp((horizon-q.arrivalAt(next, reach, m.Tick))/horizon, 0, 1)
				// Only the threatened share of the existing carry value is
				// at risk. A closed passing lane also need not force a bad shot.
				c.carry *= 1 - available*(.10+.40*exposed)*(1-.35*p.Strength)
			} else if m.readsDuel() {
				// Carrying keeps its value only if the next stride is
				// protectable. Use the same physical matchup as a tackle
				// without knowing aggression, the eventual roll or outcome.
				defend := (q.Steal*.56 + q.Strength*.22 + q.Read*.22) * q.power()
				shield := (p.Dribble*.58 + p.Strength*.22 + p.Touch*.2) * p.power()
				exposed := nextTouch.Sub(q.P).Unit().Dot(p.Facing)
				risk := clamp(.32+.93*(defend-shield), .12, .94)
				c.carry = (c.carry + .07*urgency) * (1 - risk*contest*(.75-.25*exposed))
			} else {
				c.carry += .07*urgency - .12*contest*clamp(1-take+q.Steal, 0, 1)
			}
		}
	} else if m.attacksBox() {
		// One exposed post can be enough. If the opening is closing, waiting
		// for both posts to appear may cost the chance altogether.
		viable := clamp((view.angle-.2)/.43, 0, 1)
		// If there is space ahead, setting the ball for a better look
		// can be more valuable than an early attempt from the edge of the box.
		space := clamp((pressure.arrival-.35)/.58, 0, 1) * clamp((view.distance-7)/4, 0, 1)
		c.carry += space * .10 * clamp(p.V.Dot(aim)/2, 0, 1)
		c.finish += viable * (.18*math.Abs(view.edge) + .04*view.clear)
		c.carry -= viable * (.09*clamp(-gain/.14, 0, 1) + .095*urgency)
	}
	// A player who has not yet turned can still shield or lay off.
	if stride && m.readsSpace() {
		m.closingWindow(p, next, horizon, &c, plan)
	}
	if m.readsCarry() && stride {
		m.weighRange(p, &c, plan, view, next, horizon, pressure.arrival, facing)
	}
	if stride && facing < -.12 {
		c.finish = -1
	}
	if stride && m.readsContest() {
		m.nextAttack(i, &c, view, pressure.arrival)
		return c
	}
	limit := m.lineAt(side)
	for k, j := range t.Slots {
		if k == 0 || j < 0 || j == i {
			continue
		}
		q := &m.Players[j]
		if q.Busy > m.Tick || m.attacking(side, q.P.X) > limit+.18 {
			continue
		}
		d := q.P.Sub(b.P).Len()
		if d < 2 || d > 15 || m.attacking(side, q.P.X) < Length-12 {
			continue
		}
		route := m.lead(p, q, b.P)
		w := m.passingWindow(p, q, b.P, route)
		next := route.point
		var future viewOfGoal
		if m.readsDuel() {
			future, _ = m.readMouth(side, next, w.flight, 19)
		} else {
			future = m.shootingView(side, next)
		}
		// Include transit time, detection of a runner, passing accuracy and
		// pressure on the recipient. No automatic success for a square pass.
		score := future.quality() - .082 - .012*d + .40*(play-shot) + .15*(q.Touch-.6)
		score -= .62*clamp((.16-w.lane)/.24, 0, 1) + .31*clamp((.34-w.receive)/.44, 0, 1)
		score += .048*urgency - .046*p.Inclination
		if m.attacksBox() {
			score += m.cutbackValue(p, q, b.P, route, w)
		}
		if m.readsRelay() && b.Owner == i {
			score -= .24 * m.pivotRisk(p, q, route, w)
		}
		if score > c.release {
			c.to, c.release = j, score
		}
	}
	return c
}

// A coach's tempo is the ordinary decision deadline. Before it, re-read
// promising situations at 5 Hz, with control and orientation costing time.
func (m *Match) opportunity(i int) bool {
	p, b := &m.Players[i], &m.Ball
	elapsed := m.Tick - b.Launched
	ready := int(12 - 5*p.Touch - 3*p.Vision)
	close := m.attacksBox() && m.attacking(p.Side, b.P.X) > Length-13 && math.Abs(b.P.Y-Width/2) < 10
	if close {
		turn := 1 - p.Facing.Dot(m.spot(p.Side, Length, Width/2).Sub(b.P).Unit())
		ready = int(math.Ceil((.39 - .16*p.Touch - .10*p.Vision + .11*turn) * Hz))
	}
	if p.keeper() || p.Busy > m.Tick || elapsed < ready {
		return false
	}
	due := m.Tick >= p.Decision
	if !due && !close && elapsed%4 != 0 {
		return false
	}
	v := m.spot(p.Side, Length, Width/2).Sub(b.P)
	maxRange := 17.
	if m.liveShots() {
		maxRange = max(maxRange, 14+1.7*float64(m.Teams[p.Side].Current[shooting]))
	}
	if v.Size2() > maxRange*maxRange {
		return false
	}
	c := m.weigh(i)
	if due {
		c.carry -= .035
	}
	if c.to >= 0 && c.release > max(c.finish, c.carry) {
		if m.readsFinal() && m.shapePass(i, c.to, false, false) {
			return true
		}
		m.pass(i, c.to, false, false)
		return true
	}
	if c.finish > c.carry {
		m.shoot(i, false)
		return true
	}
	// If no shot or through ball wins, ordinary support, pressure and
	// the existing pass deadline remain live. No renewal of the deadline
	// merely because a shot was declined.

	return false
}

// Off-ball intent uses the passer's facing, the space behind the defence,
// width and a passing lane. Without someone facing forward, offer support
// rather than making identical clock-driven runs on both sides of the field.
func (m *Match) runWeight(i int, forward float64, limit float64) float64 {
	p := &m.Players[i]
	carrier := m.Ball.Owner
	if carrier < 0 {
		carrier = m.Ball.Last
	}
	if carrier < 0 || m.Players[carrier].Side != p.Side || carrier == i {
		return 0
	}
	q := &m.Players[carrier]
	rel := p.P.Sub(q.P)
	x := m.attacking(p.Side, p.P.X)
	facing := q.Facing.X * forward
	room := clamp((limit-x)/5, 0, 1)
	point := p.P.Add(Vec{3 * forward, 0})
	own := p.arrivalAt(point, .65+.30*p.Touch, m.Tick)
	foe := m.chaseBall(1-p.Side, point)
	availability := clamp(.5+(foe.arrival-own), 0, 1)
	ahead := clamp((rel.X*forward+6)/10, 0, 1)
	// A nearby outlet stays available when the passer is turned away.
	return clamp(.42*facing+.31*availability+.25*room+.16*ahead+.19*(p.Pace-p.Pass)-.24, 0, 1)
}

// Recover inside first, then step to the passing lane. The close defender
// can press while the next player screens the near post. Far-side players
// remain responsible for runners and can be pulled away by width.
func (m *Match) protect(side, unit, i, first, second int, shape, look Vec, depth float64) Vec {
	if unit == 3 || i == first || depth > 30 {
		return shape
	}
	p := &m.Players[i]
	danger := clamp((30-depth)/20, 0, 1)
	centre := Width / 2
	along := m.attacking(side, shape.X)
	lateral := shape.Y
	// Scale the line to the width of the goal and the ball-side channel.
	// Preserve ordering. Both centre backs chasing the same man opens the goal.
	if unit == 1 {
		lateral += (centre + (lateral-centre)*.38 + (look.Y-centre)*.20 - lateral) * danger
		along += (clamp(depth*.57, 2, 16) - along) * danger * .62
	} else {
		lateral += (centre + (lateral-centre)*.62 + (look.Y-centre)*.22 - lateral) * danger
		along += (clamp(depth*.89+1, 4, 24) - along) * danger * .79
	}
	if i == second && m.Ball.Owner >= 0 {
		// A team-mate who was just beaten cannot provide reliable cover.
		screen := danger * (.41 + .36*p.Read)
		if first >= 0 && m.Players[first].Busy > m.Tick {
			screen = danger
		}
		along += (max(1.5, depth-2.6) - along) * screen
		lateral += (centre + (look.Y-centre)*.72 - lateral) * screen
	}
	return m.spot(side, along, lateral)
}
