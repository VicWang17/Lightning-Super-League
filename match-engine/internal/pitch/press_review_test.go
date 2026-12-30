package pitch

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Sample deep pressure windows at least eight seconds apart before observing
// how each one ends. Compare two eight-second continuations of exactly that state.
// Never count a long kick, deflection or a foul as a controlled exit.
type buildUp struct {
	Seed, Side, Tick, Carrier, Marker                           int
	X, Y, Arrival, Draw, Progress                               float64
	Pass, To, Receive, Release, Outlet, Third, Exit, Lost, Shot int
	Body, Gap, Motion, Delay                                    float64
	End                                                         string
	Offer, Seen, Kept, Turnover, CrossedPath                    int
	FirstGain, ThirdGain                                        float64
}

func followPress(start *Match, version string, clip bool) (buildUp, []byte) {
	m := *start
	m.Version = version
	m.Players = append([]Player(nil), start.Players...)
	m.Events = nil
	i := m.Ball.Owner
	s := m.Players[i].Side
	b := &m.Ball
	c := m.chaseBall(1-s, b.P)
	o := buildUp{Side: s, Tick: m.Tick, Carrier: i, Marker: c.first, X: mm(m.attacking(s, b.P.X)), Y: mm(b.P.Y), Arrival: mm(c.arrival), To: -1, Outlet: -1, End: "live"}
	var frames []Frame

	reception := make([]Vec, len(m.Players))
	done := false
	link := 0
	exitAt := 0
	for n := 0; n <= 8*Hz && m.Stage != Finished; n++ {
		if clip {
			frames = append(frames, m.Frame())
		}
		if done && !clip || n == 8*Hz {
			break
		}
		count := len(m.Events)
		m.TickOnce()
		dt := n + 1
		if c := b.Check; c != nil && !done && link == 1 && c.Via == o.To && c.From == i {
			o.Offer = c.Third + 1
			if c.Seen > 0 {
				o.Seen = c.Seen - o.Tick
			}
		}
		for _, e := range m.Events[count:] {
			if done {
				break
			}
			switch e.Kind {
			case "added", "bounce", "post":
				continue
			case "corner", "goal_kick", "throw", "offside", "foul", "goal", "half", "end":
				o.End, done = e.Kind, true
				continue
			}
			if e.Side != s {
				o.End, done = e.Kind, true
				if (e.Kind == "intercept" || e.Kind == "tackle" || e.Kind == "receive") && m.attacking(s, e.Spot[0]) < Length/3 {
					o.Turnover = dt
				}
				if m.attacking(s, e.Spot[0]) < Length/3 {
					o.Lost = dt
				}
				continue
			}
			switch e.Kind {
			case "pass", "chip", "cross":
				if link == 0 && e.Actor == i {
					link = 1
					o.Pass, o.To = dt, e.Other
					a := start.Players[c.first].P
					o.Draw = mm(a.Sub(start.Ball.P).Len() - m.Players[c.first].P.Sub(start.Ball.P).Len())
					for j, p := range m.Players {
						reception[j] = p.P
					}
				} else if link == 2 && e.Actor == o.To {
					link = 3
					o.Release, o.Outlet = dt, e.Other
					o.Delay = mm(float64(dt-o.Receive) * Step)
					thirdStart := reception[o.Outlet]
					o.Motion = mm(m.Players[o.Outlet].P.Sub(thirdStart).Len())
				} else {
					link = -1
				}
			case "receive":
				if link == 1 && e.Actor == o.To && e.Other == i {
					link = 2
					o.FirstGain = mm(m.attacking(s, e.Spot[0]) - o.X)
					o.Receive = dt
					_, gap := m.nearest(1-s, b.P, -1, false)
					o.Gap = mm(gap)
					o.Body = mm(start.SideSign(s) * m.Players[e.Actor].Facing.X)
				} else if link == 3 && e.Actor == o.Outlet && e.Actor != i && e.Other == o.To {
					link = -1
					o.ThirdGain = mm(m.attacking(s, e.Spot[0]) - o.X)
					o.Third = dt
				} else {
					link = -1
				}
			case "header", "miscontrol", "deflection":
				if link == 1 && e.Actor != o.To && e.Kind == "miscontrol" {
					o.CrossedPath = dt
				}
				link = -1
			case "shot":
				o.Shot, o.End, done = dt, "shot", true
			}
		}
		if !done && b.Owner >= 0 && m.Players[b.Owner].Side == s {
			x := m.attacking(s, b.P.X)
			o.Progress = max(o.Progress, mm(x-o.X))
			if x > Length/2 {
				if exitAt == 0 {
					exitAt = dt
				}
				if dt-exitAt >= Hz && o.Kept == 0 {
					o.Kept = dt
				}
			} else {
				exitAt = 0
			}
			if x > Length/2 && o.Exit == 0 {
				o.Exit = dt
			}
		}
	}
	if !clip {
		return o, nil
	}
	data, err := json.Marshal(map[string]any{"frames": frames, "events": m.Events, "tick": o.Tick, "info": m.Info(), "fixture": m.ID})
	if err != nil {
		panic(err)
	}
	return o, data
}

func TestPressForks(t *testing.T) {
	dir := studyDir(t)
	_, v := studyPresets()
	begin, end := 236100, 236112
	if os.Getenv("LSL_CONFIRM") == "1" {
		begin, end = 643001, 643065
	}
	var rows [][2]buildUp
	saved := map[string]bool{}
	for seed := begin; seed < end; seed++ {
		for s := range 2 {
			g := labSpec(seed, s)
			teamAt(&g, 1-s).Tactics = setupLab(v[1])
			m, err := NewReplay(g, "pitch/10")
			if err != nil {
				t.Fatal(err)
			}
			next := 0
			for m.Stage != Finished {
				m.TickOnce()
				if m.Tick > 100000 {
					t.Fatal("stalled", seed, s)
				}
				b := &m.Ball
				if m.Tick < next || m.Restart != nil || b.Owner < 0 || m.Players[b.Owner].Side != s || m.Players[b.Owner].keeper() || m.attacking(s, b.P.X) > Length/3 || b.Plan != nil {
					continue
				}
				c := m.chaseBall(1-s, b.P)
				if c.arrival > 1.65 || c.arrival < .25 {
					continue
				}
				next = m.Tick + 8*Hz
				a, _ := followPress(m, "pitch/10", false)
				b2, _ := followPress(m, Version, false)
				a.Seed, b2.Seed = seed, seed
				rows = append(rows, [2]buildUp{a, b2})
				key := ""
				switch {
				case a.Kept == 0 && b2.Lost == 0 && b2.Kept > 0 && b2.Third > 0 && b2.Delay <= .65 && b2.Motion > 1 && b2.Draw > 1 && b2.Seen > 0 && b2.Offer == b2.Outlet+1 && b2.Exit >= b2.Third:
					key = "triangle"
				case a.Kept > 0 && a.Lost == 0 && b2.Exit == 0 && b2.Turnover > 0:
					key = "caught"
				case a.Turnover > 0 && a.Exit == 0 && b2.Lost == 0 && b2.Kept > 0 && b2.Draw > 1:
					key = "escape"
				case a.Turnover > 0 && a.Receive > 0 && b2.To == a.To && b2.Seen > 0 && b2.Third > 0 && b2.Outlet+1 == b2.Offer && b2.Progress > 10 && b2.Lost == 0:
					key = "read"
				case a.Receive > 0 && a.Gap > 3 && a.Lost > 0 && a.Release == 0:
					key = "trap"
				case a.Third > 0 && a.Exit > 0:
					key = "oldthird"
				case a.Pass == 0 && a.Lost > 0 && a.Arrival > 1:
					key = "late"
				}
				if key != "" && !saved[key] {
					for k, ver := range []string{"pitch/10", Version} {
						_, data := followPress(m, ver, true)
						label := fmt.Sprintf("%s%d", key, k+10)
						if err := os.WriteFile(filepath.Join(dir, label+".json"), data, 0600); err != nil {
							t.Fatal(err)
						}
					}
					t.Log(key, a, b2)
					saved[key] = true
				}
			}
		}
	}
	data, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "forks.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	t.Log(len(rows), "paired situations")
}

// A separate whole-game holdout. Change only a defender and a midfielder's
// preparation attributes in the skill arm, never the opponent or RNG.
func TestPressValidation(t *testing.T) {
	studyDir(t)
	_, v := studyPresets()
	var jobs []studyJob
	for _, arm := range []string{"even", "high", "tight", "direct", "wide", "vision", "touch"} {
		for seed := 758501; seed < 758565; seed++ {
			for s := range 2 {
				spec := labSpec(seed, s)
				a, b := v[0], v[1]
				if arm == "even" {
					b = v[0]
				}
				if arm == "tight" || arm == "wide" {
					b[compact] = 2
				}
				if arm == "wide" {
					a[width] = 4
				}
				if arm == "direct" {
					a[tempo] = 4
					a[passing] = 0
				}
				team := teamAt(&spec, s)
				if arm == "vision" || arm == "touch" {
					attr := "VIS"
					if arm == "touch" {
						attr = "CON"
					}
					for _, slot := range []int{1, 4} {
						team.Players[slot].Attributes[attr] = 16
					}
				}
				team.Tactics = setupLab(a)
				teamAt(&spec, 1-s).Tactics = setupLab(b)
				jobs = append(jobs, studyJob{arm, seed, s, spec})
			}
		}
	}
	runStudy(t, "validation", jobs)
}
