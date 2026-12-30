package pitch

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sync"
	"testing"
)

type spaceOutcome struct {
	Samples, Close, Short, Attempts, Won, Chain, Third, Forward, Lost, Shot, Wide, Range, Push, Beat int
	Method                                                                                           string
}
type spaceCase struct {
	Game, Group, Tick int
	Arm               string
	Old, New          spaceOutcome
}

// Only the ball holder and the visible positions at the starting tick
// are selection criteria. Keep five seconds, or until the other side
// touches the ball, a shot is released or play stops, whichever is first.
func trackSpace(m *Match) (out spaceOutcome) {
	b := &m.Ball
	a := b.Owner
	s := m.Players[a].Side
	start := m.attacking(s, b.P.X)
	first, def, runner := -1, -1, -1
	for k := 0; k < 5*Hz && m.Stage != Finished && m.Restart == nil; k++ {
		if i := b.Owner; i >= 0 && m.Players[i].Side == s {
			out.Samples++
			if _, gap := m.nearest(s, b.P, i, false); gap < 1.6 {
				out.Close++
			}
		}
		n := len(m.Events)
		m.TickOnce()
		for _, e := range m.Events[n:] {
			if e.Side < 0 {
				continue
			}
			if e.Side != s {
				switch e.Kind {
				case "save", "receive", "tackle", "intercept", "header", "deflection", "block", "miscontrol":
					out.Lost = 1
					return
				}
				continue
			}
			switch e.Kind {
			case "pass", "chip", "cross":
				out.Attempts++
				q := &m.Players[e.Other]
				if q.P.Sub(Vec{e.Spot[0], e.Spot[1]}).Len() <= .65+.3*q.Touch {
					out.Short++
				}
			case "dribble":
				if e.Flight == "push" {
					runner = e.Actor
					def, _ = m.nearest(1-s, b.P, -1, true)
					out.Push++
				}
			case "receive":
				if e.Flight == "push" && runner == e.Actor && def >= 0 && (e.Spot[0]-m.Players[def].P.X)*m.SideSign(s) > .3 {
					out.Beat++
				}
				if e.Flight != "pass" && e.Flight != "chip" && e.Flight != "cross" {
					continue
				}
				out.Won++
				if first < 0 {
					first = e.Actor
				}
				if out.Won >= 2 {
					out.Chain = 1
					if e.Actor != first && e.Actor != a {
						out.Third = 1
					}
				}
			case "shot":
				out.Method = e.Technique
				out.Shot = 1
				if math.Abs(e.Spot[1]-Width/2) > 4 {
					out.Wide = 1
				}
				if math.Hypot(Length-m.attacking(s, e.Spot[0]), e.Spot[1]-Width/2) >= 8 {
					out.Range = 1
				}
				return
			}
		}
		if out.Chain > 0 && b.Owner >= 0 && m.Players[b.Owner].Side == s && m.attacking(s, b.P.X) >= start+5 {
			out.Forward = 1
		}
	}
	return
}

func sampleSpace(m *Match, game, group int) []spaceCase {
	var rows []spaceCase
	var cooldown [3]int
	for m.Tick < 100000 && m.Stage != Finished {
		m.TickOnce()
		b := &m.Ball
		i := b.Owner
		if i < 0 || b.Plan != nil || m.Restart != nil || m.Players[i].keeper() || m.Stage != First && m.Stage != Second || m.PeriodTick+5*Hz >= Half {
			continue
		}
		p := &m.Players[i]
		s := p.Side
		depth := m.attacking(s, b.P.X)
		var include [3]bool
		if m.Tick >= cooldown[0] {
			_, gap := m.nearest(s, b.P, i, false)
			include[0] = gap < 2.2
		}
		include[1] = m.Tick >= cooldown[1] && depth < 2*Length/3 && b.Launched == m.Tick && m.sourceOfTouch(i) >= 0 && m.chaseBall(1-s, b.P).arrival < .7
		if m.Tick >= cooldown[2] && depth > Length-17 {
			v := m.spot(s, Length, Width/2).Sub(b.P)
			include[2] = v.Len() >= 6 && v.Len() <= 17 && p.Facing.Dot(v.Unit()) > .3 && m.bypassed(s) >= 2
		}
		for arm, ok := range include {
			if !ok {
				continue
			}
			cooldown[arm] = m.Tick + 45*Hz
			// Retain current possession history and independent copies
			// of every mutable structure, including the RNG stream.
			z := *m
			z.Events = m.Events[max(0, len(m.Events)-32):]
			raw, err := z.Save()
			if err != nil {
				panic(err)
			}
			play := func(version string) spaceOutcome {
				var copy Match
				if err := json.Unmarshal(raw, &copy); err != nil {
					panic(err)
				}
				copy.Version = version
				return trackSpace(&copy)
			}
			rows = append(rows, spaceCase{game, group, m.Tick, []string{"crowd", "press", "attack"}[arm], play("pitch/15"), play("pitch/16")})
		}
	}
	return rows
}

func TestSpaceForks(t *testing.T) {
	dir := studyDir(t)
	specs, tags := spaceJobs(t)
	rows := make([][]spaceCase, len(specs))
	var wg sync.WaitGroup
	for k := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := k; i < len(rows); i += 4 {
				m, err := NewReplay(specs[i], "pitch/15")
				if err != nil {
					t.Error(err)
					return
				}
				rows[i] = sampleSpace(m, i+1, tags[i].Group)
				if m.Stage != Finished {
					t.Error("incomplete", i)
				}
			}
		}()
	}
	wg.Wait()
	if t.Failed() {
		return
	}
	var all []spaceCase
	for _, r := range rows {
		all = append(all, r...)
	}
	t.Log(len(all), "paired starting positions")
	writeLineRows(t, dir, "forks.json", all)
}

func TestSpaceMovie(t *testing.T) {
	dir := studyDir(t)
	specs, _ := spaceJobs(t)
	var game, tick, span int
	if _, err := fmt.Sscanf(os.Getenv("LSL_MOVIE"), "%d,%d,%d", &game, &tick, &span); err != nil {
		t.Skip("select game,tick,span")
	}
	for _, v := range []string{"pitch/15", "pitch/16"} {
		m, err := NewReplay(specs[game-1], "pitch/15")
		if err != nil {
			t.Fatal(err)
		}
		m.Advance(tick)
		m.Version = v
		n := len(m.Events)
		var frames []Frame
		for i := 0; i <= span && m.Stage != Finished; i++ {
			frames = append(frames, m.Frame())
			m.TickOnce()
		}
		writeLineRows(t, dir, "fork"+v[6:]+".json", map[string]any{"frames": frames, "tick": tick, "info": m.Info(), "events": m.Events[n:]})
	}
}
