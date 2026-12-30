package pitch

import "math"

func (b *Ball) isShot() bool { return b.Flight == "shot" || b.Flight == "post" && b.ReboundShot }

// Follow only the unimpeded ball. Use the actual residual tick, drag, ground
// and frame response. This calculation is for the scorer, never for the AI.
// A shot that would glance in off a post is still on target.
func goalPath(b Ball, left float64, end float64) (goal, frame bool) {
	for step := 0; step < 60*Hz; step++ {
		for left > 1e-10 {
			a, dt, ground := b.arc(left)
			h := a.boundary()
			u := min(1., h.at)
			b.travel(a, u, dt*u)
			left -= dt * u
			switch h.kind {
			case "frame":
				frame = true
				b.reflectFrame(h)
			case "endline":
				return math.Abs(b.P.X-end) < .2 && math.Abs(b.P.Y-Width/2)+Radius < GoalSpan/2 && b.Z+Radius < Bar, frame
			case "touchline":
				return false, frame
			default:
				if ground {
					b.bounce()
				}
			}
		}
		// A grounded, receding ball cannot reverse without another touch.
		if b.Spin == 0 && (end-b.P.X)*b.V.X < 0 && math.Abs(end-b.P.X) > frameRadius || b.V.Size2() == 0 && b.Z <= Radius {
			return false, frame
		}
		left = Step
	}
	return false, frame
}
