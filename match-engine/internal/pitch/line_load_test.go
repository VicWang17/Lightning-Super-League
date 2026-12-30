package pitch

import (
	"os"
	"sync"
	"testing"
)

// Four equal regulation windows. Stoppage belongs to the preceding half.
// The thresholds below are diagnostics only and never read tactical sliders.
type phaseWork struct {
	Delay, StrandedLoad, PressLoad                                                                     float64
	Stranded, ClosingSamples, Third, Lost, Conceded                                                    int
	Seconds, Metres, HardMetres, Closing, Impulse, Fitness, Load, Peak                                 float64
	Samples, Bursts, Repeat, Regains, High, Exposed, Through, CounterShots, CounterGoals, Shots, Goals int
}
type workload struct {
	Seed, Side int
	Arm        string
	Phases     [4]phaseWork
}
type closingRun struct {
	last int
	fast bool
}

func pressureWork(m *Match, j studyJob) workload {
	side := j.side
	o := workload{Seed: j.pair, Side: side, Arm: j.arm}
	var runs [36]closingRun
	var prior [36]Vec
	var counter *phaseWork
	regain, start, escaped, third := 0, 0., false, false
	for m.Stage != Finished && m.Tick < 100000 {
		n := len(m.Events)
		m.TickOnce()
		if m.Stage != First && m.Stage != Second {
			counter = nil
			continue
		}
		if counter != nil && m.Tick-regain > 15*Hz {
			counter = nil
		}
		bin := min(1, m.PeriodTick/(Half/2))
		if m.Stage == Second {
			bin += 2
		}
		r := &o.Phases[bin]
		r.Seconds += Step
		for _, e := range m.Events[n:] {
			switch e.Kind {
			case "added", "post", "bounce", "tactics", "sub", "injury", "yellow", "red":
				continue
			case "foul", "goal_kick", "throw", "corner", "offside", "end", "half", "start":
				counter = nil
				continue
			}
			if e.Side == side {
				if counter != nil {
					counter.Lost++
				}
				counter = nil
				switch e.Kind {
				case "goal":
					r.Goals++
				case "shot":
					r.Shots++
				case "tackle", "intercept":
					r.Regains++
					if m.attacking(side, e.Spot[0]) > 2*Length/3 {
						r.High++
					}
				}
				continue
			}
			if e.Side != 1-side {
				continue
			}
			if e.Kind == "goal" {
				r.Conceded++
			}
			if e.Kind == "tackle" || e.Kind == "intercept" {
				counter = nil
				x := m.attacking(side, e.Spot[0])
				if x < Length/2 {
					continue
				}
				out := 0
				delay, strain := 0., 0.
				line := m.spot(side, x-5, e.Spot[1])
				for k, i := range m.Teams[side].Slots {
					if i >= 0 && k != 0 && m.attacking(side, m.Players[i].P.X) > x+1 {
						out++
						p := m.Players[i]
						strain += p.Strain
						delay += p.arrivalAt(line, .9, m.Tick)
						p.Strain = 0
						delay -= p.arrivalAt(line, .9, m.Tick)
					}
				}
				if out < 2 {
					continue
				}
				r.Exposed++
				r.Stranded += out
				r.StrandedLoad += strain
				r.Delay += delay
				counter, regain, start, escaped, third = r, m.Tick, x, false, false
			}
			if counter != nil && m.Tick-regain <= 15*Hz {
				if e.Kind == "shot" {
					counter.CounterShots++
				}
				if e.Kind == "goal" {
					counter.CounterGoals++
					counter = nil
				}
			}
		}
		if counter != nil && m.Ball.Owner >= 0 && m.Players[m.Ball.Owner].Side != side {
			x := m.attacking(side, m.Ball.P.X)
			if !third && x < Length/3 {
				counter.Third++
				third = true
			}
			if !escaped && m.Tick-regain <= 8*Hz && x < Length/2 && start-x > 6 {
				counter.Through++
				escaped = true
			}
		}
		for k, i := range m.Teams[side].Slots {
			if i < 0 || k == 0 {
				continue
			}
			p := &m.Players[i]
			v := p.V.Len()
			r.Metres += v * Step
			r.Impulse += p.V.Sub(prior[i]).Len()
			prior[i] = p.V
			if m.Tick%4 == 0 {
				r.Samples++
				r.Fitness += p.Fitness
				r.Load += p.Strain
				r.Peak = max(r.Peak, p.Strain)
			}
			if m.Restart != nil {
				continue
			}
			run := &runs[i]
			if v > .70*(5.25+3.65*p.Pace) {
				r.HardMetres += v * Step
				if !run.fast {
					if run.last > 0 && m.Tick-run.last > 6 && m.Tick-run.last <= 8*Hz {
						r.Repeat++
					}
					if run.last == 0 || m.Tick-run.last > 6 {
						r.Bursts++
					}
				}
				run.last, run.fast = m.Tick, true
			} else {
				run.fast = false
			}
			if m.Ball.Owner >= 0 && m.Players[m.Ball.Owner].Side != side && m.attacking(side, m.Ball.P.X) > Length/2 {
				d := m.Ball.P.Sub(p.P)
				if d.Size2() < 100 && p.V.Dot(d.Unit()) > 2.5 {
					r.Closing += Step
					r.ClosingSamples++
					r.PressLoad += p.Strain
				}
			}
		}
	}
	return o
}

func TestLineLoad(t *testing.T) {
	dir := studyDir(t)
	_, v := studyPresets()
	count := 8
	if os.Getenv("LSL_CONFIRM") == "1" {
		count = 48
	}
	var jobs []studyJob
	for _, name := range []string{"base", "effort", "line", "high", "staying", "direct"} {
		for k := 865301; k < 865301+count; k++ {
			for s := range 2 {
				g := labSpec(k, s)
				a, b := v[0], v[0]
				switch name {
				case "effort":
					a[press] = 4
				case "line":
					a[line] = 4
				case "high", "direct", "staying":
					a = v[1]
				}
				if name == "direct" {
					b[tempo], b[passing] = 4, 0
				}
				if name == "staying" {
					for _, p := range teamAt(&g, s).Players {
						if p.Position != "GK" {
							p.Attributes["STA"] = 16
						}
					}
				}
				teamAt(&g, s).Tactics = setupLab(a)
				teamAt(&g, 1-s).Tactics = setupLab(b)
				jobs = append(jobs, studyJob{name, k, s, g})
			}
		}
	}
	rows := make([]workload, len(jobs))
	var wg sync.WaitGroup
	for thread := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := thread; k < len(jobs); k += 4 {
				j := jobs[k]
				m, err := studyMatch(j.spec)
				if err != nil {
					t.Error(err)
					return
				}
				rows[k] = pressureWork(m, j)
				if m.Stage != Finished {
					t.Error("stalled", k)
					return
				}
			}
		}()
	}
	wg.Wait()
	if !t.Failed() {
		writeLineRows(t, dir, "work.json", rows)
	}
}
