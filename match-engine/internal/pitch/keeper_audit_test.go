package pitch

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// Keep one row per strike. Even a save, a rebound and a second shot in
// the same attack must be explainable separately.
type shotTrace struct {
	Game, Tick, Side, Age, React, Dive, Contact                      int
	Action, Path, Result                                             string
	Distance, Angle, Pace, Depth, Offset, Gap, Face, Clear, KeeperV  float64
	First, Header, Pressed, Quick, Frame, Credited, Goal, Save, Hold bool
}

func traceShots(spec Spec, id int) ([]shotTrace, error) {
	m, err := studyMatch(spec)
	if err != nil {
		return nil, err
	}
	var out []shotTrace
	var shot *shotTrace
	lastRegain := -1000
	for m.Stage != Finished {
		prev, n := m.Ball, len(m.Events)
		shooter := prev.Owner
		if shooter < 0 {
			shooter = prev.Intended
		}
		face := Vec{}
		if shooter >= 0 {
			face = m.Players[shooter].Facing
		}
		var launch Ball
		seq, residual := 0, Step
		m.tickOnce(func(n int, b Ball, left float64) {
			seq, launch, residual = n, b, left
		})
		if m.Tick > 100000 {
			return nil, fmt.Errorf("stalled match %d", id)
		}
		if shot != nil && shot.Dive < 0 {
			k := m.Teams[1-shot.Side].Slots[0]
			if k >= 0 && m.Players[k].pose(m.Tick) == "dive" && m.Players[k].Started == m.Tick && (m.liveShots() || m.Ball.Flight == "shot") {
				shot.Dive = m.Tick - shot.Tick
			}
		}
		for _, e := range m.Events[n:] {
			if e.Kind == "tackle" || e.Kind == "intercept" {
				lastRegain = m.Tick
			}
			if e.Kind == "shot" {
				out = append(out, shotTrace{Game: id, Tick: m.Tick, Side: e.Side, Age: m.Tick - prev.Launched, Dive: -1, Contact: -1, Quick: m.Tick-lastRegain < 4*Hz, Path: "unknown", Action: "carry", Result: "other"})
				shot = &out[len(out)-1]
				if e.Seq >= 2 {
					a := m.Events[e.Seq-2]
					shot.First = a.OneTouch
					shot.Header = a.Kind == "header"
				}
				switch {
				case e.Restart != "":
					shot.Action = e.Restart
				case shot.First:
					shot.Action = "first"
				case shot.Header:
					shot.Action = "header"
				}
				point := Vec{e.Spot[0], e.Spot[1]}
				view := m.shootingView(e.Side, point)
				goal := m.spot(e.Side, Length, Width/2)
				shot.Distance, shot.Angle, shot.Clear = mm(view.distance), mm(view.angle), mm(view.clear)
				shot.Face = mm(face.Dot(goal.Sub(point).Unit()))
				_, gap := m.nearest(1-e.Side, point, -1, false)
				shot.Pressed = gap < 2
				k := m.Teams[1-e.Side].Slots[0]
				if k >= 0 {
					g := m.Players[k]
					shot.Depth = mm(m.attacking(g.Side, g.P.X))
					shot.KeeperV = mm(g.V.Y)
					shot.Offset = mm(math.Abs(g.P.Y - Width/2 - (point.Y-Width/2)*shot.Depth/max(.1, math.Abs(goal.X-point.X))))
					shot.React = keeperDelay(m, &g)
					if g.pose(m.Tick) == "dive" && g.Started == m.Tick {
						shot.Dive = 0
					}
				}
				// A first-time shot or header can meet a keeper before
				// the end of this tick. Reproject from the actual launch,
				// without consulting the keeper's credited outcome.
				b, left := m.Ball, Step
				if e.Seq == seq {
					b, left = launch, residual
				}
				if b.isShot() && b.Last == e.Actor {
					shot.Pace = mm(math.Hypot(b.V.Len(), b.VZ))
					goal, wood := goalPath(b, left, goal.X)
					wood = wood || b.ReboundShot
					shot.Path = "wide"
					if goal {
						shot.Path = "in"
					} else if wood {
						shot.Path = "wood"
					}
					shot.Frame = wood
				}
				continue
			}
			if shot == nil {
				continue
			}
			switch e.Kind {
			case "added", "bounce", "post":
				continue
			case "goal":
				shot.Goal = e.Side == shot.Side
				shot.Credited = shot.Goal && e.Flight == "shot"
			case "save":
				shot.Save = true
				shot.Hold = m.Ball.Owner == e.Actor
				shot.Credited = e.Flight == "shot"
				shot.Contact = m.Tick - shot.Tick
				shot.Gap = mm(m.Players[e.Actor].P.Sub(Vec{e.Spot[0], e.Spot[1]}).Len())
			}
			if shot.Path == "unknown" && m.Tick == shot.Tick && !shot.Save && !shot.Goal {
				// A second player touched the first-time effort before the
				// end of the launch tick. No untouched sample remains.
				shot.Path = "immediate"
			}
			shot.Result = e.Kind
			shot = nil
		}
	}
	if m.liveShots() {
		var target, saves [2]int
		for _, r := range out {
			if r.Path == "unknown" || r.Credited != (r.Goal || r.Save && r.Path == "in") || r.Hold && r.Contact < r.React {
				return nil, fmt.Errorf("unreconciled shot: %+v", r)
			}
			if r.Credited {
				target[r.Side]++
				if r.Save {
					saves[1-r.Side]++
				}
			}
		}
		for s, t := range m.Teams {
			if t.Stats.OnTarget != target[s] || t.Stats.Saves != saves[s] {
				return nil, fmt.Errorf("match %d team %d shots or saves diverged", id, s)
			}
		}
	}
	return out, nil
}

func keeperDelay(m *Match, g *Player) int {
	if m.liveShots() {
		return g.reactionTicks() + 1
	}
	return int(7-4*g.Reaction-1.2*g.Skills["神反应"]) + 1
}

func TestKeeperAudit(t *testing.T) {
	dir := studyDir(t)
	jobs := lockedStudy(t)
	results := make([][]shotTrace, len(jobs))
	var wg sync.WaitGroup
	for k := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := k; n < len(jobs); n += 4 {
				rows, err := traceShots(jobs[n], n+1)
				if err != nil {
					t.Error(err)
					continue
				}
				results[n] = rows
			}
		}()
	}
	wg.Wait()
	var rows []shotTrace
	for _, r := range results {
		rows = append(rows, r...)
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "traces.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
}

// Re-run the actual match to export frames; no event or pose is injected.
func TestKeeperClips(t *testing.T) {
	dir := studyDir(t)
	games := lockedStudy(t)
	raw, err := os.ReadFile(filepath.Join(dir, "traces.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []shotTrace
	if err = json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, r := range rows {
		key := ""
		switch {
		case r.Action == "penalty" && (r.Result == "block" || r.Result == "receive"):
			key = "crowd"
		case r.Action == "penalty" && r.Goal:
			key = "spot"
		case r.Save && r.Path == "wood":
			key = "wood"
		case r.Save && r.Path == "wide":
			key = "wide"
		case r.Goal && r.Frame:
			key = "postIn"
		case r.Goal && r.First:
			key = "first"
		case r.Goal && r.Dive < 0 && r.Distance > 7 && r.Distance < 11:
			key = "late"
		case r.Save && r.Contact < r.React && r.Gap > .65:
			key = "early"
		case r.Save && r.Dive >= 0 && !r.Hold && r.Action != "penalty":
			key = "push"
		case r.Goal && r.Dive >= 0:
			key = "reach"
		case r.Save && r.Hold:
			key = "hold"
		}
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		m, err := studyMatch(games[r.Game-1])
		if err != nil {
			t.Fatal(err)
		}
		m.Advance(r.Tick - 2*Hz)
		var frames []Frame
		n := len(m.Events)
		for m.Tick <= r.Tick+2*Hz && m.Stage != Finished {
			frames = append(frames, m.Frame())
			m.TickOnce()
		}
		raw, err := json.Marshal(map[string]any{"frames": frames, "info": m.Info(), "tick": r.Tick, "events": m.Events[n:], "shot": r})
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, key+".json"), raw, 0600); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s %d %d", key, r.Game, r.Tick)
	}
}
