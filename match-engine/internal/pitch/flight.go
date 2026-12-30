package pitch

import "math"

// A piece of flight ends on an impact or at the end of this 50 ms tick.
// u is a fraction of this piece. XY uses the existing explicit drag step,
// while vertical motion is ballistic. Splitting at impact keeps the full
// approach speed up to the instant the ball actually touches the ground.
const (
	gravity     = 9.81
	frameRadius = Radius + .035
)

type path struct {
	start, delta   Vec
	z, rise, curve float64
}

func (a path) xy(u float64) Vec         { return a.start.Add(a.delta.Times(u)) }
func (a path) height(u float64) float64 { return a.z + (a.rise+a.curve*u)*u }

func (b *Ball) arc(left float64) (path, float64, bool) {
	if b.Spin != 0 {
		a, dt, ground := b.straightArc(left)
		// Sweep along the chord of this tick, including the fraction
		// before a bounce. The tangent turns by twice the chord angle.
		a.delta = rotate(a.delta, .5*b.turnRate(a.curve < 0)*dt)
		return a, dt, ground
	}
	return b.straightArc(left)
}
func (b *Ball) straightArc(left float64) (path, float64, bool) {
	if b.Z <= Radius && b.VZ <= 0 {
		b.Z, b.VZ = Radius, 0
		return path{start: b.P, delta: b.V.Times(left), z: Radius}, left, false
	}
	ground := b.Z+(b.VZ-.5*gravity*left)*left <= Radius
	if ground {
		left = clamp((b.VZ+math.Sqrt(b.VZ*b.VZ+2*gravity*max(0, b.Z-Radius)))/gravity, 0, left)
	}
	return path{b.P, b.V.Times(left), b.Z, b.VZ * left, -.5 * gravity * left * left}, left, ground
}

func (b *Ball) travel(a path, u, dt float64) {
	b.P = a.xy(u)
	b.Z = max(Radius, a.height(u))
	drag := .17
	if a.curve < 0 {
		b.VZ -= gravity * dt
		drag = .044
	}
	if b.Spin != 0 {
		airborne := a.curve < 0
		b.V = rotate(b.V, b.turnRate(airborne)*dt)
		decay := 1.65
		if airborne {
			decay = .28
		}
		b.Spin *= math.Exp(-decay * dt)
		if math.Abs(b.Spin) < .05 {
			b.Spin = 0
		}
	}
	b.V = b.V.Times(1 - drag*dt)
	if b.V.Size2() < .002 {
		b.V = Vec{}
	}
}
func (b *Ball) bounce() {
	b.Z = Radius
	b.VZ *= -.47
	if b.VZ < .85 {
		b.VZ = 0
	}
	b.Spin *= .52
	b.Bounces++
	b.V = b.V.Times(.83)
}
func (b *Ball) fly() {
	for left := Step; left > 1e-10; {
		a, dt, ground := b.arc(left)
		b.travel(a, 1, dt)
		if !ground {
			return
		}
		b.bounce()
		left -= dt
	}
}

// Earliest interval when two moving horizontal points are within reach.
// Keeping the exit is essential when the ball descends into reach later.
func disk(rel, velocity Vec, radius float64) (lo, hi float64, ok bool) {
	n := velocity.Size2()
	c := rel.Size2() - radius*radius
	if n < 1e-16 {
		return 0, 1, c <= 0
	}
	d := rel.Dot(velocity)
	disc := d*d - n*c
	if disc < 0 {
		return
	}
	root := math.Sqrt(disc)
	lo = max(0, (-d-root)/n)
	hi = min(1, (-d+root)/n)
	return lo, hi, lo <= hi
}

// Find the first moment the ball centre enters [low,high] while the
// horizontal contact window is open. There can be two roots near the apex.
func (a path) band(lo, hi, low, high float64) (float64, bool) {
	v := a.height(lo)
	if v >= low && v <= high {
		return lo, true
	}
	level := low
	if v > high {
		level = high
	}
	if a.curve == 0 {
		if a.rise == 0 {
			return 0, false
		}
		u := (level - a.z) / a.rise
		return u, u >= lo && u <= hi
	}
	d := a.rise*a.rise - 4*a.curve*(a.z-level)
	if d < 0 {
		return 0, false
	}
	root := math.Sqrt(d)
	// curve < 0, so the positive square root yields the earlier time.
	u := (-a.rise + root) / (2 * a.curve)
	if u < lo {
		u = (-a.rise - root) / (2 * a.curve)
	}
	return u, u >= lo && u <= hi
}

type impact struct {
	at       float64
	kind     string
	axis     Vec
	vertical float64
}

func (a path) boundary() impact {
	hit := impact{at: 2}
	end := a.xy(1)
	if end.Y < -Radius || end.Y > Width+Radius {
		y := -Radius
		if end.Y > Width {
			y = Width + Radius
		}
		if a.delta.Y != 0 {
			hit = impact{at: max(0, (y-a.start.Y)/a.delta.Y), kind: "touchline"}
		}
	}
	if end.X < -Radius || end.X > Length+Radius {
		x := -Radius
		if end.X > Length {
			x = Length + Radius
		}
		if a.delta.X != 0 {
			if u := max(0, (x-a.start.X)/a.delta.X); u < hit.at {
				hit = impact{at: u, kind: "endline"}
			}
		}
	}
	// A post may be struck without the centre ever reaching the goal line.
	if min(end.X, a.start.X) > frameRadius && max(end.X, a.start.X) < Length-frameRadius {
		return hit
	}
	if min(end.Y, a.start.Y) > Width/2+GoalSpan/2+frameRadius || max(end.Y, a.start.Y) < Width/2-GoalSpan/2-frameRadius {
		return hit
	}
	plane := 0.0
	if a.start.X > Length/2 {
		plane = Length
	}
	for _, y := range [2]float64{(Width - GoalSpan) / 2, (Width + GoalSpan) / 2} {
		base := Vec{plane, y}
		lo, hi, ok := disk(a.start.Sub(base), a.delta, frameRadius)
		if !ok || lo >= hit.at {
			continue
		}
		u, ok := a.band(lo, hi, 0, Bar)
		if !ok || u >= hit.at {
			continue
		}
		normal := a.xy(u).Sub(base).Unit()
		if a.delta.Dot(normal) < -1e-10 {
			hit = impact{u, "frame", normal, 0}
		}
	}
	// The crossbar is a finite cylinder with rounded ends. Minimise squared
	// distance in its small candidate window and bisect the entering root.
	// Only shots near bar height pay for this refinement.
	if max(a.z, a.height(1))-a.curve*.25 < Bar-frameRadius || min(a.z, a.height(1)) > Bar+frameRadius {
		return hit
	}
	offset := func(u float64) (Vec, float64) {
		p := a.xy(u)
		return Vec{p.X - plane, p.Y - clamp(p.Y, (Width-GoalSpan)/2, (Width+GoalSpan)/2)}, a.height(u) - Bar
	}
	gap := func(u float64) float64 { v, h := offset(u); return v.Size2() + h*h - frameRadius*frameRadius }
	l, r := 0.0, min(1, hit.at)
	for range 42 {
		m := (l + r) * .5
		v, h := offset(m)
		if v.Dot(a.delta)+h*(a.rise+2*m*a.curve) < 0 {
			l = m
		} else {
			r = m
		}
	}
	if gap(r) > 1e-12 {
		return hit
	}
	l = 0
	for range 40 {
		m := (l + r) * .5
		if gap(m) > 0 {
			l = m
		} else {
			r = m
		}
	}
	v, h := offset(r)
	if v.Dot(a.delta)+h*(a.rise+2*r*a.curve) < -1e-10 && r < hit.at {
		inv := 1 / math.Sqrt(v.Size2()+h*h)
		hit = impact{r, "frame", v.Times(inv), h * inv}
	}
	return hit
}

func (m *Match) resolveBoundary(h impact) {
	b := &m.Ball
	last := m.Players[b.Last].Side
	if h.kind == "touchline" {
		m.emit("throw", other(last), -1, -1, m.Teams[other(last)].Name+"获得界外球")
		m.stop(other(last), "throw", Vec{clamp(b.P.X, .5, Length-.5), clamp(b.P.Y, 0, Width)}, 3*Hz)
		return
	}
	plane, side := Length, 0
	if b.P.X < Length/2 {
		plane, side = 0, 1
	}
	if m.SideSign(0) < 0 {
		side = other(side)
	}
	if h.kind == "frame" {
		b.reflectFrame(h)
		b.Offside = false
		b.Gather = nil
		b.ReboundShot = m.liveShots() && b.isShot()
		b.Flight = "post"
		b.Intended = -1
		b.Launched = m.Tick
		m.emit("post", side, b.Last, -1, "球打在门框上弹回场内")
		return
	}
	y, top := b.P.Y, b.Z
	sign := m.SideSign(side)
	on := math.Abs(y - Width/2)

	if on+Radius < GoalSpan/2 && top+Radius < Bar {
		m.Score[side]++
		msg := m.label(b.Last) + "破门！"
		if last != side {
			msg = m.label(b.Last) + "自摆乌龙，" + m.Teams[side].Name + "得分"
		} else if b.isShot() {
			m.Teams[side].Stats.OnTarget++
		}
		scorer := b.Last
		m.emit("goal", side, scorer, -1, msg)
		m.stop(other(side), "kickoff", Vec{Length / 2, Width / 2}, 9*Hz)
		// Keep the scored ball in the net while players return to the centre.
		m.Ball.P = Vec{plane + sign*.55, y}
		m.Ball.Z = max(Radius, top)
		m.Ball.Flight = "net"
		if m.attacksBox() {
			m.celebrate(side, scorer, last != side)
		}
	} else if last == side {
		m.emit("goal_kick", other(side), -1, -1, m.Teams[other(side)].Name+"获得球门球")
		m.stop(other(side), "goal_kick", m.spot(other(side), 3, Width/2), 5*Hz)
	} else {
		m.Teams[side].Stats.Corners++
		m.emit("corner", side, -1, -1, m.Teams[side].Name+"获得角球")
		y0 := Width
		if b.P.Y < Width/2 {
			y0 = 0
		}
		m.stop(side, "corner", Vec{plane, y0}, 5*Hz)
	}
}

// Direct segment check for replay/geometry tests.
func (m *Match) bounds(from Vec, z float64) {
	b := &m.Ball
	a := path{from, b.P.Sub(from), z, b.Z - z, 0}
	if h := a.boundary(); h.at <= 1 {
		b.P, b.Z = a.xy(h.at), a.height(h.at)
		m.resolveBoundary(h)
	}
}

func (b *Ball) reflectFrame(h impact) {
	b.Spin = 0
	// Apply the original restitution to the normal, not the pitch X axis.
	vn := b.V.Dot(h.axis) + b.VZ*h.vertical
	b.V = b.V.Times(.84).Sub(h.axis.Times((.84 + .65) * vn))
	b.VZ = b.VZ*.84 - (.84+.65)*vn*h.vertical
}
