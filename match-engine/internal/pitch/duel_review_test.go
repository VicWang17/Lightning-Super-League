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

// Retain only local geometry and action history, with no names or identifiers.
type localFrame struct {
	tick, owner int
	b           Vec
	p           positions
	busy        [36]int
	active      uint64
}
type approachSample struct {
	BallRange, ShooterRange, Gap, KeeperGap float64
	Ahead, Busy, Cover                      int
	Own                                     bool
}
type buildup struct {
	Game, Tick, Side, Age, Challenges, LostBallAgo                                                           int
	Action, Result                                                                                           string
	Samples                                                                                                  [5]approachSample
	KeeperSpeed, KeeperDepth, Pace, Angle, Nearest                                                           float64
	Crowded, FrontBusy, Marked, Overrun, Central, BodyLine, Sliced, Saved, Held, Goal, Deflected, AfterSpill bool
}

func (m *Match) observeApproach(f *localFrame, e Event) approachSample {
	s := e.Side
	goal := m.spot(s, Length, Width/2)
	pos := f.p[e.Actor]
	aim := goal.Sub(pos)
	x := approachSample{Own: f.owner == e.Actor, BallRange: mm(goal.Sub(f.b).Len()), ShooterRange: mm(aim.Len()), Gap: 99, KeeperGap: 99}
	for k, j := range m.Teams[1-s].Slots {
		if j < 0 || f.active&(1<<j) == 0 {
			continue
		}
		delta := f.p[j].Sub(pos)
		if k == 0 {
			x.KeeperGap = mm(delta.Len())
			continue
		}
		x.Gap = min(x.Gap, mm(delta.Len()))
		u := delta.Dot(aim) / max(.01, aim.Size2())
		if u < 0 || u > 1 {
			continue
		}
		if delta.Sub(aim.Times(u)).Len() < .8 {
			x.Ahead++
			if f.busy[j] > f.tick {
				x.Busy++
			}
		}
		if delta.Len() < 3 && f.busy[j] <= f.tick {
			x.Cover++
		}
	}
	return x
}

func inspectBuildup(spec Spec, game int) ([]buildup, error) {
	m, err := studyMatch(spec)
	if err != nil {
		return nil, err
	}
	var out []buildup
	var ring [41]localFrame
	var live *buildup
	lastLost := [2]int{-1000, -1000}
	lastSpill := -1000
	var challenged [36]int
	for m.Stage != Finished {
		f := &ring[m.Tick%len(ring)]
		f.tick, f.owner, f.b, f.active = m.Tick, m.Ball.Owner, m.Ball.P, 0
		for i := range m.Players {
			q := &m.Players[i]
			if !q.active() {
				continue
			}
			f.p[i], f.busy[i] = q.P, q.Busy
			f.active |= 1 << i
		}
		before, n := m.Ball, len(m.Events)
		m.TickOnce()
		if m.Tick > 100000 {
			return nil, fmt.Errorf("timeout %d", game)
		}
		for i := range m.Players {
			p := &m.Players[i]
			if p.Activity == "tackle" && p.Started == m.Tick {
				challenged[i] = m.Tick
			}
		}
		for _, e := range m.Events[n:] {
			switch e.Kind {
			case "intercept", "tackle":
				lastLost[e.Side] = m.Tick
			case "save":
				if m.Ball.Owner < 0 {
					lastSpill = m.Tick
				}
			case "throw", "corner", "goal_kick", "foul", "goal", "offside", "half":
				lastLost = [2]int{-1000, -1000}
				lastSpill = -1000
			}
			if live != nil && e.Kind != "bounce" && e.Kind != "post" && e.Kind != "added" {
				live.Result = e.Kind
				live.Goal = e.Kind == "goal" && live.Side == e.Side
				live.Saved = e.Kind == "save" && e.Flight == "shot"
				live.Held = e.Kind == "save" && m.Ball.Owner == e.Actor
				live.Deflected = e.Kind == "block" || e.Kind == "deflection"
				live = nil
			}
			if e.Kind != "shot" {
				continue
			}
			out = append(out, buildup{Game: game, Tick: m.Tick, Side: e.Side, Action: "carry", Age: m.Tick - before.Launched, LostBallAgo: m.Tick - lastLost[e.Side], AfterSpill: m.Tick-lastSpill <= 40})
			r := &out[len(out)-1]
			live = r
			if e.Restart != "" {
				r.Action = e.Restart
			} else if e.Seq >= 2 {
				evt := m.Events[e.Seq-2]
				if evt.Kind == "header" {
					r.Action = "header"
				} else if evt.OneTouch {
					r.Action = "first"
				}
			}
			for k, ago := range []int{40, 30, 20, 10, 1} {
				if m.Tick >= ago {
					r.Samples[k] = m.observeApproach(&ring[(m.Tick-ago)%len(ring)], e)
				}
			}
			pos := Vec{e.Spot[0], e.Spot[1]}
			a := m.spot(e.Side, Length, Width/2).Sub(pos)
			r.Angle = mm(m.shootingView(e.Side, pos).angle)
			r.Pace = mm(m.Ball.V.Len())
			r.Central = math.Abs(pos.Y-Width/2) < 3
			r.Nearest = 99
			v := m.Ball.V
			for k, j := range m.Teams[1-e.Side].Slots {
				if j < 0 {
					continue
				}
				p := &m.Players[j]
				d := p.P.Sub(pos)
				if k == 0 {
					r.KeeperDepth = mm(m.attacking(p.Side, p.P.X))
					r.KeeperSpeed = mm(p.V.Len())
					continue
				}
				if challenged[j] > 0 && m.Tick-challenged[j] <= 40 {
					r.Challenges++
				}
				r.Nearest = min(r.Nearest, mm(d.Len()))
				if d.Len() < 2 {
					r.Crowded = true
				}
				if p.Mark == e.Actor+1 {
					r.Marked = true
				}
				if d.Dot(a) > 0 && d.Len() < 2.5 && p.Busy > m.Tick {
					r.FrontBusy = true
				}
				if d.Dot(a) < 0 && d.Len() < 2.5 && f.p[j].Sub(f.p[e.Actor]).Dot(a) >= 0 {
					r.Overrun = true
				}
				dv := v.Sub(p.V)
				eta := d.Dot(dv) / max(.01, dv.Size2())
				if eta > 0 && eta < .18 && d.Sub(dv.Times(eta)).Len() < .36 && e.Spot[2]+m.Ball.VZ*eta < 1.65 {
					r.BodyLine = true
					if p.Busy > m.Tick {
						r.Sliced = true
					}
				}
			}
		}
	}
	return out, nil
}

func TestDuelReview(t *testing.T) {
	dir := studyDir(t)
	games := lockedStudy(t)
	records := make([][]buildup, len(games))
	var wg sync.WaitGroup
	for k := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := k; n < len(games); n += 4 {
				r, err := inspectBuildup(games[n], n+1)
				if err != nil {
					t.Error(err)
					continue
				}
				records[n] = r
			}
		}()
	}
	wg.Wait()
	var rows []buildup
	for _, rs := range records {
		rows = append(rows, rs...)
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "approach.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	t.Log(len(rows), "shots")
}

func TestDuelClips(t *testing.T) {
	dir := studyDir(t)
	games := lockedStudy(t)
	raw, err := os.ReadFile(filepath.Join(dir, "approach.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []buildup
	if err = json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, r := range rows {
		key := ""
		switch {
		case r.Goal && r.Sliced:
			key = "gap"
		case r.Goal && r.Samples[2].Ahead > 0 && r.Samples[4].Ahead == 0 && r.Challenges > 0:
			key = "lost"
		case r.Goal && r.Action == "carry" && r.KeeperSpeed > 2:
			key = "rush"
		case r.Action == "penalty" && r.Saved:
			key = "spotSave"
		case r.Action == "penalty" && r.Goal:
			key = "spotGoal"
		case r.Deflected && r.BodyLine:
			key = "screen"
		case r.Goal && r.AfterSpill:
			key = "second"
		case r.Saved && r.Held && r.Action == "carry":
			key = "catch"
		case r.Saved && r.KeeperSpeed < .45 && r.Samples[4].Cover == 0 && r.Action == "carry":
			key = "alone"
		}
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		m, err := studyMatch(games[r.Game-1])
		if err != nil {
			t.Fatal(err)
		}
		m.Advance(r.Tick - 40)
		n := len(m.Events)
		var frames []Frame
		for m.Tick <= r.Tick+40 && m.Stage != Finished {
			frames = append(frames, m.Frame())
			m.TickOnce()
		}
		clip, err := json.Marshal(map[string]any{"frames": frames, "tick": r.Tick, "info": m.Info(), "events": m.Events[n:], "shot": r, "fixture": r.Game})
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, key+".json"), clip, 0600); err != nil {
			t.Fatal(err)
		}
		t.Log(key, r.Game, r.Tick)
	}
}

// Separate a fleeting opening near the edge from a clear break still
// present on release. Follow passes to actual receipt or interception.
func TestDuelBreaks(t *testing.T) {
	dir := studyDir(t)
	type look struct {
		Game, Tick, Delay, OpenTicks int
		End, Next                    string
		Release, Closest             float64
		Clear                        bool
	}
	var rows []look
	for k, g := range lockedStudy(t) {
		m, err := studyMatch(g)
		if err != nil {
			t.Fatal(err)
		}
		run, start, pending, passSide := 0, -1, -1, -1
		clearTicks, best := 0, 100.
		for m.Stage != Finished {
			i, n := m.Ball.Owner, len(m.Events)
			here, d := false, 100.
			if i >= 0 && m.Restart == nil && !m.Players[i].keeper() {
				p := &m.Players[i]
				d = p.P.Sub(m.spot(p.Side, Length, Width/2)).Len()
				here = through(m, i)
				if here {
					run++
					best = min(best, d)
					clearTicks++
					if run == 6 && start < 0 {
						start = m.Tick - 5
					}
				} else {
					run = 0
				}
			}
			m.TickOnce()
			if m.Tick > 100000 {
				t.Fatal("stalled fixture", k+1)
			}
			if pending >= 0 {
				for _, e := range m.Events[n:] {
					if e.Kind == "bounce" || e.Kind == "added" || e.Kind == "post" {
						continue
					}
					rows[pending].Next = e.Kind
					if e.Side != passSide && e.Kind == "receive" {
						rows[pending].Next = "other"
					}
					pending = -1
					break
				}
			}
			if m.Ball.Owner == i {
				continue
			}
			if start >= 0 {
				r := look{Game: k + 1, Tick: m.Tick, Delay: m.Tick - start, OpenTicks: clearTicks, End: "lost", Clear: here, Closest: mm(best), Release: mm(d)}
				for _, e := range m.Events[n:] {
					if e.Actor != i {
						continue
					}
					switch e.Kind {
					case "pass", "chip", "cross":
						r.End = "pass"
						pending, passSide = len(rows), e.Side
					case "shot":
						r.End = "shot"
					}
				}
				rows = append(rows, r)
			}
			run, start, clearTicks, best = 0, -1, 0, 100
		}
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "breaks.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	t.Log("open possessions", len(rows))
}
