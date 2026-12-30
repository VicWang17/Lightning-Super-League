package pitch

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// Counterfactual observations of the same open-play release. Each branch
// starts with the current actors, clock and execution-error stream. A branch
// never modifies the live match or predicts outcomes for a player.
type probeResult struct {
	Fixture, Tick, Selected                              int
	Distance, Gap, Lane, Loft, Margin, LoftMargin, Delta float64
	Flat, Air                                            probeFlight
}
type probeFlight struct {
	Outcome         string
	Steps           int
	Space, Progress float64
}

func alternative(m *Match, i, j int, loft bool) probeFlight {
	return traceAlternative(m, i, j, loft, nil)
}

func traceAlternative(m *Match, i, j int, loft bool, trace func(*Match)) probeFlight {
	c := *m
	c.Players = append([]Player(nil), m.Players...)
	c.Events = nil
	for s := range c.Teams {
		c.Teams[s].Plans = nil
		c.Teams[s].Pending = nil
	}
	ball := &c.Ball
	ball.Owner = i
	ball.Plan = nil
	ball.V = c.Players[i].V
	side := c.Players[i].Side
	start := ball.P
	c.pass(i, j, loft, false)
	if trace != nil {
		trace(&c)
	}
	for k := 1; k <= 3*Hz; k++ {
		n := len(c.Events)
		c.TickOnce()
		if trace != nil {
			trace(&c)
		}
		f := probeFlight{Steps: k}
		for _, e := range c.Events[n:] {
			switch e.Kind {
			case "bounce":
				continue
			case "receive":
				if e.Actor == j {
					f.Outcome = "target"
					_, f.Space = c.nearest(1-side, c.Players[j].P, -1, true)
					f.Progress = (e.Spot[0] - start.X) * m.SideSign(side)
				} else {
					f.Outcome = "other"
				}
			case "header", "deflection", "offside", "miscontrol":
				f.Outcome = e.Kind
			case "intercept", "save":
				f.Outcome = "lost"
			default:
				f.Outcome = "other"
			}
			return f
		}
		if c.Restart != nil || c.Stage != m.Stage {
			f.Outcome = "dead"
			return f
		}
	}
	return probeFlight{Outcome: "unresolved", Steps: 3 * Hz}
}

func farCandidate(m *Match, i int) int {
	p := &m.Players[i]
	from := m.Ball.P
	limit := m.lineAt(p.Side)
	if math.Abs(from.Y-Width/2) < 7 {
		return -1
	}
	best, score := -1, math.Inf(-1)
	for k, j := range m.Teams[p.Side].Slots {
		if k == 0 || j < 0 || j == i {
			continue
		}
		q := &m.Players[j]
		if (q.P.Y-Width/2)*math.Copysign(1, from.Y-Width/2) > -7 || q.Busy > m.Tick {
			continue
		}
		x := m.attacking(p.Side, q.P.X)
		if x > limit+.18 || x < m.attacking(p.Side, from.X)-8 {
			continue
		}
		_, gap := m.nearest(1-p.Side, q.P, -1, true)
		if gap <= 4 {
			continue
		}
		if value := min(gap, 12) + .2*x; value > score {
			best, score = j, value
		}
	}
	return best
}

func TestOutletProbe(t *testing.T) {
	dir := studyDir(t)
	matches := lockedStudy(t)
	all := make([][]probeResult, len(matches))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := range jobs {
				m, err := studyMatch(matches[k])
				if err != nil {
					t.Error(err)
					continue
				}
				for m.Stage != Finished {
					n := len(m.Events)
					m.TickOnce()
					if len(m.Events) == n {
						continue
					}
					e := m.Events[len(m.Events)-1]
					if e.Restart != "" || e.Kind != "pass" && e.Kind != "chip" && e.Kind != "cross" ||
						m.Ball.Last != e.Actor || m.Ball.Launched != m.Tick || m.Restart != nil || m.Players[e.Actor].keeper() {
						continue
					}
					i := e.Actor
					j := farCandidate(m, i)
					if j < 0 {
						continue
					}
					p, q := &m.Players[i], &m.Players[j]
					from := m.Ball.P
					path := m.lead(p, q, from)
					ground := m.passingWindow(p, q, from, path)
					air := m.loftWindow(p, q, from, path)
					_, gap := m.nearest(1-p.Side, q.P, -1, true)
					row := probeResult{Fixture: k + 1, Tick: m.Tick, Distance: from.Sub(q.P).Len(), Gap: gap, Lane: min(5, ground.lane), Loft: min(5, air.lane), Margin: ground.receive, LoftMargin: air.receive, Delta: q.V.Dot(q.P.Sub(from).Unit())}
					if j == e.Other {
						row.Selected = 1
					}
					row.Flat = alternative(m, i, j, false)
					row.Air = alternative(m, i, j, true)
					all[k] = append(all[k], row)
				}
			}
		}()
	}
	for k := range matches {
		jobs <- k
	}
	close(jobs)
	wg.Wait()
	out, err := os.Create(filepath.Join(dir, "probes.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	enc := json.NewEncoder(out)
	n := 0
	for _, rows := range all {
		for _, r := range rows {
			if e := enc.Encode(r); e != nil {
				t.Fatal(e)
			}
			n++
		}
	}
	if err = out.Close(); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d paired trajectories", n)
}
