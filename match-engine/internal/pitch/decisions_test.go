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

// The observer has no dependency on the decision logic. Count a possession
// once, even if the same runner repeatedly enters a shooting window.
type decisionAudit struct {
	Headers, Deflections, SameStepHeaders, FastHeaders, FiveHeaders                                                           int
	HeaderGoals, FromShots, Own, FromPass, Rebound, Long, Close, SideAngle, Wide, Near, GkOutlet, QuickGoals                  int
	Carries, Looks, Shots, Released, Dispossessed, StillWaiting, Reversed, FreeReverse, Oscillation, Stalled, Goals, Attempts int
	MaxFreeReverse                                                                                                            float64
	ExampleLoss, ExampleBack                                                                                                  int
}

func through(m *Match, i int) bool {
	p := &m.Players[i]
	goal := m.spot(p.Side, Length, Width/2)
	d := goal.Sub(p.P)
	if d.Len() > 13 || math.Abs(d.X) < .76*d.Len() || math.Abs(d.X) < 2 {
		return false
	}
	for k, j := range m.Teams[1-p.Side].Slots {
		if k == 0 || j < 0 {
			continue
		}
		q := m.Players[j].P.Sub(p.P)
		if q.Size2() < 2.7*2.7 || q.Dot(d) > 0 && q.Dot(d) < d.Size2() && math.Abs(q.X*d.Y-q.Y*d.X) < 2.5*d.Len() {
			return false
		}
	}
	return true
}
func auditDecisions(g Spec) (decisionAudit, error) {
	m, e := studyMatch(g)
	var a decisionAudit
	if e != nil {
		return a, e
	}
	i := -1
	var freeStart, peak float64
	var start, look, run, turns, sign, slow int
	var back, free bool
	var header bool
	var lastHeaders []int
	var x, y, dist float64
	var gkTick, turnover = -500, -500
	for m.Stage != Finished {
		n := len(m.Events)
		m.TickOnce()
		for k, ev := range m.Events[n:] {
			switch ev.Kind {
			case "header":
				a.Headers++
				end := len(lastHeaders)
				if end > 0 {
					dt := m.Tick - lastHeaders[end-1]
					if dt == 0 {
						a.SameStepHeaders++
					}
					if dt < 4 {
						a.FastHeaders++
					}
					if end >= 4 && m.Tick-lastHeaders[end-4] <= Hz {
						a.FiveHeaders++
					}
				}
				lastHeaders = append(lastHeaders, m.Tick)
			case "deflection":
				a.Deflections++
			case "shot":
				header = k > 0 && m.Events[n+k-1].Kind == "header"
				x, y = Length-m.attacking(ev.Side, ev.Spot[0]), math.Abs(ev.Spot[1]-Width/2)
				dist = math.Hypot(x, y)
			case "chip", "pass", "cross":
				if ev.Actor >= 0 && m.Players[ev.Actor].keeper() {
					gkTick = m.Tick
				}
			case "intercept", "tackle":
				turnover = m.Tick
			case "goal":
				if m.Tick-gkTick < 8*Hz {
					a.GkOutlet++
				}
				if m.Tick-turnover < 4*Hz {
					a.QuickGoals++
				}
				if m.Players[ev.Actor].Side != ev.Side {
					a.Own++
				}
				if ev.Flight == "shot" {
					a.FromShots++
					if header {
						a.HeaderGoals++
					}
					if dist > 12 {
						a.Long++
					}
					if dist < 7 {
						a.Close++
					}
					if y > x {
						a.SideAngle++
					}
					if y > 5 {
						a.Wide++
					}
					if y < 2.75 {
						a.Near++
					}
				} else if ev.Flight == "post" {
					a.Rebound++
				} else {
					a.FromPass++
				}
			}
		}
		if m.Tick > 100000 {
			return a, fmt.Errorf("stalled")
		}
		if i >= 0 && m.Ball.Owner != i {
			if turns >= 3 {
				a.Oscillation++
			}
			if look > 0 {
				a.Looks++
				if m.Tick-look >= Hz {
					a.StillWaiting++
				}
				end := "loss"
				for _, ev := range m.Events[n:] {
					if ev.Actor == i {
						end = ev.Kind
					}
				}
				switch end {
				case "shot":
					a.Shots++
				case "chip", "pass", "cross":
					a.Released++
				default:
					a.Dispossessed++
					if a.ExampleLoss == 0 {
						a.ExampleLoss = look
					}
				}
			}
			i = -1
		}
		if m.Restart != nil || m.Ball.Owner < 0 || m.Players[m.Ball.Owner].keeper() {
			continue
		}
		if i < 0 {
			i = m.Ball.Owner
			start = m.Tick
			peak = m.attacking(m.Players[i].Side, m.Players[i].P.X)
			freeStart = peak
			look, run, turns, sign, slow = 0, 0, 0, 0, 0
			back, free = false, false
			a.Carries++
		}
		p := &m.Players[i]
		x := m.attacking(p.Side, p.P.X)
		if through(m, i) {
			run++
			if run == 6 && look == 0 {
				look = m.Tick - 5
			}
		} else {
			run = 0
		}
		if m.Tick-start < 10 {
			peak = x
			freeStart = x
			continue
		}
		_, d := m.nearest(1-p.Side, p.P, -1, true)
		if d < 4 {
			freeStart = x
		}
		peak = max(peak, x)
		freeStart = max(freeStart, x)
		a.MaxFreeReverse = max(a.MaxFreeReverse, freeStart-x)
		if !back && peak-x >= 1.5 {
			a.Reversed++
			back = true
		}
		if !free && freeStart-x >= 1.5 {
			a.FreeReverse++
			free = true
			if a.ExampleBack == 0 {
				a.ExampleBack = m.Tick
			}
		}
		if math.Abs(p.V.Y) > 1.25 {
			v := int(math.Copysign(1, p.V.Y))
			if sign != 0 && sign != v {
				turns++
			}
			sign = v
		}
		if p.V.Size2() < .45*.45 && d >= 4 {
			slow++
			if slow == Hz {
				a.Stalled++
			}
		} else {
			slow = 0
		}
	}
	a.Goals = m.Score[0] + m.Score[1]
	a.Attempts = m.Teams[0].Stats.Shots + m.Teams[1].Stats.Shots
	return a, nil
}
func TestDecisionAudit(t *testing.T) {
	dir := studyDir(t)
	specs := lockedStudy(t)
	rows := make([]decisionAudit, len(specs))
	ch := make(chan int)
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range ch {
				a, e := auditDecisions(specs[i])
				if e != nil {
					t.Errorf("fixture %d %s", i, e)
				}
				rows[i] = a
			}
		}()
	}
	for i := range specs {
		ch <- i
	}
	close(ch)
	wg.Wait()
	raw, e := json.MarshalIndent(rows, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, "decisions.json"), raw, 0600); e != nil {
		t.Fatal(e)
	}
}
