package pitch

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sync"
	"testing"
)

// Shadow the previous version's gait from observed velocities. This
// seeds a switch *after* the kick, without changing the reference match
// or starting all sixteen players on a conveniently planted foot.
type shadowFeet [36]float64

func (f *shadowFeet) observe(m *Match) {
	for _, t := range m.Teams {
		for k, i := range t.Slots {
			if k == 0 || i < 0 {
				continue
			}
			p := m.Players[i]
			p.FootPhase = f[i]
			p.stepFeet(m.Ball.Intended == i && m.Ball.delivery() && p.P.Sub(m.Ball.P).Size2() < 36)
			f[i] = p.FootPhase
		}
	}
}
func (f *shadowFeet) apply(m *Match) {
	m.Version = "pitch/17"
	for i := range m.Players {
		m.Players[i].FootPhase = f[i]
	}
}

type strideOutcome struct {
	Boundary                                                                           string
	First                                                                              string
	Tick, Target, Lost, Opponent, Won, One, Shot, Near, Covered, Goal, Stop, Recovered int
}
type strideFork struct {
	Game, Tick int
	Arm        string
	Speed      float64
	Old, New   strideOutcome
}

func followStride(m *Match, side, target int) (r strideOutcome) {
	start := m.Tick
	for m.Stage != Finished && m.Restart == nil && m.Tick-start < 5*Hz {
		n := len(m.Events)
		m.TickOnce()
		for _, e := range m.Events[n:] {
			if e.Side < 0 {
				continue
			}
			switch e.Kind {
			case "goal":
				if e.Side == side && r.Shot > 0 {
					r.Goal = 1
				}
				return
			case "shot":
				if e.Side != side || r.Shot > 0 {
					return
				}
				r.Shot = 1
				at := Vec{e.Spot[0], e.Spot[1]}
				if math.Hypot(Length-m.attacking(side, at.X), at.Y-Width/2) < 8 {
					r.Near = 1
				}
				if m.laneCover(1-side, at) >= .3 {
					r.Covered = 1
				}
			case "receive", "miscontrol", "intercept", "tackle", "header", "save", "deflection", "block":
				if r.First == "" {
					r.First = e.Kind
					r.Tick = m.Tick - start
					if e.Kind == "miscontrol" {
						r.Lost = 1
					}
					if e.Side != side {
						r.Opponent = 1
					}
					if e.Actor == target && e.Kind == "receive" {
						r.Target = 1
					}
					if e.OneTouch {
						r.One = 1
					}
					if e.Side == side && e.Kind == "receive" {
						r.Won = 1
					}
				}
				if e.Side != side {
					if r.Shot == 0 && (e.Kind == "intercept" || e.Kind == "tackle" || e.Kind == "receive") {
						r.Recovered = 1
					}
					return
				}
			}
		}
	}
	if r.First == "" && m.Restart != nil {
		r.Stop = 1
		r.Boundary = m.Restart.Why
	}
	return
}

func strideCases(m *Match, game int) []strideFork {
	var rows []strideFork
	var feet shadowFeet
	wait := make(map[string]int)
	for m.Stage != Finished && m.Tick < 100000 {
		n := len(m.Events)
		m.TickOnce()
		feet.observe(m)
		if len(m.Events) == n || m.Restart != nil || m.PeriodTick+5*Hz >= Half || (m.Stage != First && m.Stage != Second) {
			continue
		}
		e := m.Events[len(m.Events)-1]
		b := m.Ball
		arm := e.Kind
		switch arm {
		case "intercept":
			if b.Owner != e.Actor || m.attacking(e.Side, b.P.X) < 2*Length/3 {
				continue
			}
		case "pass", "chip", "cross":
			if b.Flight != arm || b.Intended < 0 || e.Restart != "" || m.Players[e.Other].keeper() {
				continue
			}
			if arm == "pass" && m.Players[e.Other].V.Dot(b.V.Unit()) < -1.5 {
				arm = "closing"
			}
		default:
			continue
		}
		if m.Tick < wait[arm] {
			continue
		}
		wait[arm] = m.Tick + 55*Hz
		z := *m
		z.Events = m.Events[max(0, len(m.Events)-32):]
		raw, err := z.Save()
		if err != nil {
			panic(err)
		}
		play := func(next bool) strideOutcome {
			var copy Match
			if err := json.Unmarshal(raw, &copy); err != nil {
				panic(err)
			}
			if next {
				feet.apply(&copy)
			}
			return followStride(&copy, e.Side, b.Intended)
		}
		rows = append(rows, strideFork{game, m.Tick, arm, b.V.Len(), play(false), play(true)})
	}
	return rows
}
func TestStrideForks(t *testing.T) {
	dir := studyDir(t)
	specs := lockedStudy(t)
	groups := make([][]strideFork, len(specs))
	var wg sync.WaitGroup
	for w := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := w; j < len(specs); j += 4 {
				m, err := NewReplay(specs[j], "pitch/16")
				if err != nil {
					t.Error(err)
					return
				}
				groups[j] = strideCases(m, j+1)
				if m.Stage != Finished {
					t.Error("incomplete", j)
				}
			}
		}()
	}
	wg.Wait()
	if t.Failed() {
		return
	}
	var rows []strideFork
	for _, g := range groups {
		rows = append(rows, g...)
	}
	t.Log(len(rows), "post-contact pairs")
	writeLineRows(t, dir, "forks.json", rows)
}

func TestStrideMovie(t *testing.T) {
	dir := studyDir(t)
	var game, tick, span int
	if _, err := fmt.Sscanf(os.Getenv("LSL_MOVIE"), "%d,%d,%d", &game, &tick, &span); err != nil {
		t.Skip("choose game,tick,span")
	}
	specs := lockedStudy(t)
	for _, name := range []string{"old", "new"} {
		m, err := NewReplay(specs[game-1], "pitch/16")
		if err != nil {
			t.Fatal(err)
		}
		var feet shadowFeet
		for m.Tick < tick && m.Stage != Finished {
			m.TickOnce()
			feet.observe(m)
		}
		if m.Tick != tick {
			t.Fatal("tick outside game")
		}
		if name == "new" {
			feet.apply(m)
		}
		n := len(m.Events)
		var frames []Frame
		for j := 0; j <= span; j++ {
			frames = append(frames, m.Frame())
			if j == span || m.Stage == Finished {
				break
			}
			m.TickOnce()
		}
		writeLineRows(t, dir, name+".json", map[string]any{"frames": frames, "events": m.Events[n:], "info": m.Info(), "tick": tick})
	}
}
