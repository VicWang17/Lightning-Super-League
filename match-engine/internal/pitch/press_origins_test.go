package pitch

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// The last uninterrupted spell of touches leading to a shot. A rebound
// which the opposition touched starts a fresh spell. Distinguish a high
// regain from a restart and a longer move originating near our own goal.
type attackOrigin struct {
	Game, Tick, Side, Start, Pressure, Scans, Passes, Exchange int
	X                                                          float64
	Origin, Restart                                            string
}

func TestPressOrigins(t *testing.T) {
	dir := studyDir(t)
	samples := lockedStudy(t)
	for _, v := range []string{"pitch/10", Version} {
		var shots []attackOrigin
		clips := map[string]bool{}
		for game, g := range samples {
			m, err := NewReplay(g, v)
			if err != nil {
				t.Fatal(err)
			}
			o := attackOrigin{Side: -1}
			prevFrom, prevTo, run, pending := -1, -1, 0, false
			for m.Stage != Finished {
				n := len(m.Events)
				m.TickOnce()
				if m.Tick > 100000 {
					t.Fatal("stalled", game)
				}
				for _, e := range m.Events[n:] {
					switch e.Kind {
					case "pass", "chip", "cross", "shot", "tackle", "receive", "intercept", "save", "block", "deflection", "header", "miscontrol":
					default:
						continue
					}
					if o.Side != e.Side || e.Restart != "" {
						o = attackOrigin{Game: game + 1, Side: e.Side, Start: e.Tick, X: mm(m.attacking(e.Side, e.Spot[0])), Origin: e.Kind, Restart: e.Restart}
					}
					if e.Restart != "" {
						run, pending = 0, false
					}
					// Count only alternating passes that reach the intended player,
					// even if a layoff produces two events at the same instant.
					switch e.Kind {
					case "pass", "chip", "cross":
						if pending || e.Actor != prevTo || e.Other != prevFrom {
							run = 0
						}
						prevFrom, prevTo, pending = e.Actor, e.Other, true
					case "receive":
						if pending && e.Actor == prevTo && e.Other == prevFrom {
							run++
							o.Exchange = max(run, o.Exchange)
						} else {
							run = 0
						}
						pending = false
					default:
						run, pending = 0, false
					}
					switch e.Kind {
					case "pass", "chip", "cross":
						o.Passes++
					case "shot":
						o.Tick = e.Tick
						shots = append(shots, o)
						key := ""
						switch {
						case o.Restart == "" && (o.Origin == "tackle" || o.Origin == "intercept") && o.X > 2*Length/3 && o.Tick-o.Start <= 5*Hz:
							key = "high"
						case o.Pressure > 0 && o.Scans > 0 && o.Tick-o.Pressure < 12*Hz:
							key = "build"
						case o.Pressure > 0 && o.Tick-o.Pressure < 9*Hz:
							key = "long"
						}
						if key != "" && v == Version && !clips[key] {
							start := max(o.Tick-8*Hz, o.Start-Hz)
							r, err := NewReplay(g, v)
							if err != nil {
								t.Fatal(err)
							}
							r.Advance(start)
							seq := len(r.Events)
							var frames []Frame
							for r.Tick <= o.Tick+2*Hz && r.Stage != Finished {
								frames = append(frames, r.Frame())
								r.TickOnce()
							}
							data, err := json.Marshal(map[string]any{"frames": frames, "tick": o.Tick, "info": r.Info(), "events": r.Events[seq:], "fixture": game + 1})
							if err != nil {
								t.Fatal(err)
							}
							if err = os.WriteFile(filepath.Join(dir, key+".json"), data, 0600); err != nil {
								t.Fatal(err)
							}
							t.Log(key, o)
							clips[key] = true
						}
					}
				}
				if c := m.Ball.Check; c != nil && c.Seen == m.Tick && m.Players[c.Via].Side == o.Side {
					o.Scans++
				}
				if m.Ball.Owner >= 0 && o.Side >= 0 && m.Players[m.Ball.Owner].Side == o.Side && m.attacking(o.Side, m.Ball.P.X) < Length/3 && m.Tick%4 == 0 && m.chaseBall(1-o.Side, m.Ball.P).arrival < 1.25 {
					o.Pressure = m.Tick
				}
			}
		}
		data, err := json.Marshal(shots)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, fmt.Sprintf("origins%s.json", v[6:])), data, 0600); err != nil {
			t.Fatal(err)
		}
		t.Log(v, len(shots))
	}
}
