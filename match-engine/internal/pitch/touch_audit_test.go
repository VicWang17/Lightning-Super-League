package pitch

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

type touchAudit struct {
	Other                                                                                                            map[string]int
	Fixture, Passes, Completed, OneTouch, DirectShots, FirstTimeToTarget, Loose, Recovered, TeamMate, Opponent, Dead int
	Gathers, Contested, MaxGather, LongestLoose, SwitchWide, ProgressAfter, ShotAfter                                int
}

func TestTouchAudit(t *testing.T) {
	dir := studyDir(t)
	games := lockedStudy(t)
	rows := make([]touchAudit, len(games))
	for k, g := range games {
		m, err := studyMatch(g)
		if err != nil {
			t.Fatal(err)
		}
		a := &rows[k]
		a.Fixture = k + 1
		a.Other = map[string]int{}
		first, loose, begin, pending, chain, switched, wings, release := -1, -1, 0, -1, 0, -1, -1, 0
		var x float64
		for m.Stage != Finished {
			start := len(m.Events)
			m.TickOnce()
			if b := m.Ball; b.Gather != nil {
				if b.Last != pending {
					a.Gathers++
					if pending != -1 {
						a.Contested++
					}
					pending = b.Last
				}
				chain++
				a.MaxGather = max(a.MaxGather, chain)
			} else {
				pending, chain = -1, 0
			}
			for _, e := range m.Events[start:] {
				if e.Kind == "bounce" || e.Kind == "added" {
					continue
				}
				if loose >= 0 {
					a.LongestLoose = max(a.LongestLoose, m.Tick-begin)
					if e.Kind == "intercept" || e.Kind == "receive" || e.Kind == "save" {
						switch {
						case e.Actor == loose:
							a.Recovered++
						case e.Side == m.Players[loose].Side:
							a.TeamMate++
						default:
							a.Opponent++
						}
						loose = -1
					} else if e.Kind != "deflection" {
						a.Dead++
						a.Other[e.Kind]++
						loose = -1
					}
				}
				if e.Kind == "miscontrol" {
					a.Loose++
					loose, begin = e.Actor, m.Tick
				}
				if first >= 0 && e.Kind != "pass" {
					if e.Kind == "receive" && e.Actor == first {
						a.FirstTimeToTarget++
					}
					first = -1
				}
				if e.OneTouch {
					if e.Kind != "receive" || e.Seq >= len(m.Events) || m.Events[e.Seq].Actor != e.Actor || m.Events[e.Seq].Tick != m.Tick {
						t.Fatal("invalid one-touch pass")
					}
					switch next := m.Events[e.Seq]; next.Kind {
					case "pass":
						first = next.Other
						a.OneTouch++
					case "shot":
						if !m.attacksBox() || next.Other != -1 {
							t.Fatal("unexpected direct shot")
						}
						a.DirectShots++
					default:
						t.Fatal("invalid one-touch action")
					}
				}
				if e.Side != switched || m.Tick-release > 8*Hz || e.Restart != "" {
					switched = -1
				}
				if switched >= 0 {
					if e.Kind == "shot" {
						a.ShotAfter++
						switched = -1
					}
					if e.Kind == "receive" && (e.Spot[0]-x)*m.SideSign(e.Side) > 5 {
						a.ProgressAfter++
						x = m.spot(e.Side, Length, 0).X
					}
				}
				if e.Kind == "receive" && e.Actor == wings {
					a.SwitchWide++
					switched, release, x = e.Side, m.Tick, e.Spot[0]
				}
				wings = -1
				if (e.Kind == "pass" || e.Kind == "chip" || e.Kind == "cross") && e.Restart == "" && e.Other >= 0 {
					y0, y1 := e.Spot[1]-Width/2, m.Players[e.Other].P.Y-Width/2
					if y0 >= 7 && y1 <= -7 || y0 <= -7 && y1 >= 7 {
						wings = e.Other
					}
				}
			}
		}
		a.Passes = m.Teams[0].Stats.Passes + m.Teams[1].Stats.Passes
		a.Completed = m.Teams[0].Stats.Completed + m.Teams[1].Stats.Completed
		if a.MaxGather > 12 || a.Loose != a.Dead+a.Opponent+a.Recovered+a.TeamMate || a.Completed > a.Passes {
			t.Fatal("unresolved first touch", a)
		}
	}
	data, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "touch.json"), data, 0644); err != nil {
		t.Fatal(err)
	}
}

// Select examples from complete live simulations, then replay exactly those
// ticks from the original inputs. No private plans go to the renderer.
func TestTouchExamples(t *testing.T) {
	dir := studyDir(t)
	want := map[string]bool{"relay": true, "loss": true, "recover": true, "switch": true, "blocked": true}
	for k, g := range lockedStudy(t) {
		if len(want) == 0 {
			break
		}
		m, err := studyMatch(g)
		if err != nil {
			t.Fatal(err)
		}
		loose, start, far, release := -1, 0, -1, 0
		for m.Stage != Finished && len(want) > 0 {
			n := len(m.Events)
			m.TickOnce()
			for _, e := range m.Events[n:] {
				if e.Kind == "bounce" || e.Kind == "added" {
					continue
				}
				name, tick := "", m.Tick
				if e.OneTouch && e.Seq < len(m.Events) && m.Events[e.Seq].Kind == "pass" {
					name = "relay"
				}
				if loose >= 0 && m.Tick-start >= 5 && (e.Kind == "intercept" || e.Kind == "receive") {
					if e.Side != m.Players[loose].Side {
						name = "loss"
					} else if e.Actor == loose {
						name = "recover"
					}
					tick = start
				}
				if far >= 0 {
					if e.Kind == "receive" && e.Actor == far {
						name = "switch"
						tick = release
					}
					if e.Kind == "intercept" && m.Tick-release >= 6 {
						name = "blocked"
						tick = release
					}
				}
				loose, far = -1, -1
				if e.Kind == "miscontrol" {
					loose, start = e.Actor, m.Tick
				}
				if (e.Kind == "chip" || e.Kind == "pass") && e.Restart == "" && e.Other >= 0 {
					a, z := e.Spot[1]-Width/2, m.Players[e.Other].P.Y-Width/2
					if a*z < -90 {
						far, release = e.Other, m.Tick
					}
				}
				if !want[name] {
					continue
				}
				delete(want, name)
				c, err := studyMatch(g)
				if err != nil {
					t.Fatal(err)
				}
				c.Advance(max(0, tick-20))
				var frames []Frame
				for c.Tick <= m.Tick+25 && c.Stage != Finished {
					frames = append(frames, c.Frame())
					c.TickOnce()
				}
				data, err := json.Marshal(map[string]any{"info": c.Info(), "frames": frames, "tick": tick, "fixture": k + 1})
				if err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(filepath.Join(dir, name+".json"), data, 0600); err != nil {
					t.Fatal(err)
				}
				t.Logf("%s fixture %d tick %d to %d", name, k+1, tick, e.Tick)
			}
		}
	}
	if len(want) != 0 {
		t.Fatal(fmt.Sprint("missing cases ", want))
	}
}
