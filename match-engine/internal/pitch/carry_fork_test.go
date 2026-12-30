package pitch

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sync"
	"testing"
)

type carryOutcome struct {
	Self, Miss, Stolen, Team, HardTurn, Burst, Past, Shot, Near, Long, Goal, Pass, Cut, Forward, Tackled, Still, Released int
	Speed, Gain                                                                                                           float64
}
type carryPair struct {
	Game, Tick                 int
	Arm                        string
	Speed, Gap, Strike, Margin float64
	Old, New                   carryOutcome
}

// Same state and random stream. Use only information available at the
// snapshot to select cases. Neither branch influences the next snapshot.
func followCarry(z *Match, runner, marker int) (r carryOutcome) {
	p := &z.Players[runner]
	start, s := z.Tick, p.Side
	v := p.V.Len()
	origin := z.Ball.P
	got := z.Ball.Owner == runner
	for z.Tick-start < 4*Hz && z.Stage != Finished && z.Restart == nil {
		n := len(z.Events)
		face := p.Facing
		vel := p.V
		z.TickOnce()
		dt := z.Tick - start
		if dt <= 10 && z.Ball.Owner == runner && got {
			if face.Dot(p.Facing) < .5 {
				r.HardTurn = 1
			}
			r.Gain = (z.Ball.P.X - origin.X) * z.SideSign(s)
			if vel.Len() > .7 && p.V.Dot(vel.Unit()) < .87*p.V.Len() {
				r.Cut = 1
			}
			if dt == 10 {
				r.Still = 1
				r.Speed = p.V.Len()
				if r.Speed > v+.15 {
					r.Burst = 1
				}
			}
		} else if dt <= 10 {
			got = false
		}
		if z.Ball.Owner == runner && marker >= 0 && (p.P.X-z.Players[marker].P.X)*z.SideSign(s) > .3 {
			r.Past = 1
		}
		if z.Ball.Owner >= 0 && z.Players[z.Ball.Owner].Side == s && (z.Ball.P.X-origin.X)*z.SideSign(s) >= 4 {
			r.Forward = 1
		}
		for _, e := range z.Events[n:] {
			switch e.Kind {
			case "miscontrol":
				r.Miss = 1
			case "shot":
				if e.Side != s || r.Shot != 0 {
					return r
				}
				r.Shot = 1
				d := math.Hypot(Length-z.attacking(s, e.Spot[0]), e.Spot[1]-Width/2)
				if d < 8 {
					r.Near = 1
				}
				if d >= 12 {
					r.Long = 1
				}
			case "pass", "chip", "cross":
				if e.Side == s {
					r.Pass = 1
				}
			case "goal":
				if e.Side == s && r.Shot != 0 {
					r.Goal = 1
				}
				return r
			case "receive", "tackle", "intercept", "save":
				if e.Side != s {
					if r.Shot == 0 {
						r.Stolen = 1
					}
					if e.Kind == "tackle" && e.Other == runner {
						r.Tackled = 1
					}
					return r
				}
				if e.Flight == "push" && e.Actor == runner {
					r.Self = 1
				}
				if e.Actor != runner {
					r.Team = 1
				}
			case "dribble":
				if e.Flight == "push" && e.Actor == runner {
					r.Released = 1
				}
			}
		}
	}
	return r
}
func takeCarryPair(m *Match, game int, wait map[string]int) (carryPair, bool) {
	b := &m.Ball
	if m.Restart != nil || m.Stage != First && m.Stage != Second || m.PeriodTick+4*Hz >= Half || b.Last < 0 || b.Plan != nil {
		return carryPair{}, false
	}
	i := b.Last
	p := &m.Players[i]
	if p.keeper() {
		return carryPair{}, false
	}
	age := m.Tick - b.Launched
	arm := ""
	if b.Flight == "push" && age == 0 {
		arm = "flight"
	} else if i == b.Owner {
		if age == 0 && len(m.Events) > 0 {
			e := m.Events[len(m.Events)-1]
			if e.Kind == "receive" && e.Flight == "push" && e.Other == i {
				arm = "return"
			}
		}
		if arm == "" && (p.Busy > m.Tick || age < 5 || age%4 != 1) {
			return carryPair{}, false
		}
	} else {
		return carryPair{}, false
	}
	j, gap := m.nearest(1-p.Side, b.P, -1, false)
	if j < 0 {
		return carryPair{}, false
	}
	q := &m.Players[j]
	delta := q.P.Sub(p.P)
	v := m.spot(p.Side, Length, Width/2).Sub(b.P)
	if arm == "" {
		switch {
		case gap < 1.4 && delta.Dot(p.Facing) < 0:
			arm = "shield"
		case gap < 3.8 && gap > 1.1 && p.V.X*m.SideSign(p.Side) > 1.15 && delta.Dot(p.Facing) > .68 && q.V.Len() > 2.5 && m.attacking(p.Side, b.P.X) > 15:
			arm = "approach"
		case v.Len() >= 12 && v.Len() <= 17 && v.Unit().Dot(p.Facing) > .65 && gap > 1.35 && age >= 9:
			arm = "look"
		default:
			return carryPair{}, false
		}
	}
	if m.Tick < wait[arm] {
		return carryPair{}, false
	}
	wait[arm] = m.Tick + 25*Hz
	row := carryPair{Game: game, Tick: m.Tick, Arm: arm, Speed: p.V.Len(), Gap: gap, Strike: p.Strike, Margin: v.Len()}
	clone := *m
	clone.Events = m.Events[max(0, len(m.Events)-40):]
	raw, err := clone.Save()
	if err != nil {
		panic(err)
	}
	fork := func(ver string) carryOutcome {
		var z Match
		if err := json.Unmarshal(raw, &z); err != nil {
			panic(err)
		}
		z.Version = ver
		return followCarry(&z, i, j)
	}
	row.Old = fork("pitch/17")
	row.New = fork("pitch/18")
	return row, true
}
func TestCarryForks(t *testing.T) {
	d := studyDir(t)
	specs := lockedStudy(t)
	rows := make([][]carryPair, len(specs))
	var wg sync.WaitGroup
	for w := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := w; k < len(specs); k += 4 {
				m, err := NewReplay(specs[k], "pitch/17")
				if err != nil {
					t.Error(err)
					return
				}
				wait := map[string]int{}
				for m.Stage != Finished && m.Tick < 100000 {
					m.TickOnce()
					if x, ok := takeCarryPair(m, k+1, wait); ok {
						rows[k] = append(rows[k], x)
					}
				}
				if m.Stage != Finished {
					t.Error("unfinished", k)
				}
			}
		}()
	}
	wg.Wait()
	var all []carryPair
	for _, group := range rows {
		all = append(all, group...)
	}
	if !t.Failed() {
		t.Log(len(all), "matched states")
		writeLineRows(t, d, "pairs.json", all)
	}
}

func TestCarryMovie(t *testing.T)    { matchMovie(t, "pitch/17", "pitch/18") }
func TestDefenceMovie(t *testing.T)  { matchMovie(t, "pitch/18", "pitch/19") }
func TestRecoveryMovie(t *testing.T) { matchMovie(t, "pitch/19", "pitch/20") }
func TestLayerMovie(t *testing.T)    { matchMovie(t, "pitch/20", Version) }
func matchMovie(t *testing.T, before, after string) {
	dir := studyDir(t)
	var game, tick, span int
	if _, err := fmt.Sscanf(os.Getenv("LSL_MOVIE"), "%d,%d,%d", &game, &tick, &span); err != nil {
		t.Skip("choose game,tick,span")
	}
	specs := lockedStudy(t)
	if game < 1 || game > len(specs) || tick < 0 || span < 1 {
		t.Fatal("invalid clip")
	}
	for _, ver := range []string{before, after} {
		m, err := NewReplay(specs[game-1], before)
		if err != nil {
			t.Fatal(err)
		}
		if os.Getenv("LSL_FULL") == "1" {
			m.Version = ver
		}
		m.Advance(tick)
		if m.Tick != tick {
			t.Fatal("outside game")
		}
		m.Version = ver
		if before == "pitch/20" && ver == Version && os.Getenv("LSL_FULL") != "1" {
			startLayerBranch(m)
		}
		n := len(m.Events)
		var frames []Frame
		for k := 0; k <= span; k++ {
			frames = append(frames, m.Frame())
			if k == span || m.Stage == Finished {
				break
			}
			m.TickOnce()
		}
		writeLineRows(t, dir, ver[6:]+".json", map[string]any{"tick": tick, "info": m.Info(), "frames": frames, "events": m.Events[n:]})
	}
}
