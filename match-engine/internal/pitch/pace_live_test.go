package pitch

import "testing"

// Observe whole new matches without reseeding, reloading or overriding
// a decision. A second shot after an opponent touches it is a new phase.
type transitionRecord struct {
	Game, Side, Tick, Third, Box, Shot, Close, Stop, Passes, Receives, Busy, Across, Pressed, Missed int
	End                                                                                              string
	Best, Open, Seconds, Start, Width                                                                float64
}

func TestPaceLive(t *testing.T) {
	dir := studyDir(t)
	for _, v := range []string{"pitch/12", Version} {
		var rows []transitionRecord
		clips := map[string]bool{}
		for k, g := range lockedStudy(t) {
			m, err := NewReplay(g, v)
			if err != nil {
				t.Fatal(err)
			}
			var r *transitionRecord
			end := func(reason string) {
				if r == nil {
					return
				}
				r.End = reason
				r.Stop = m.Tick
				rows = append(rows, *r)
				r = nil
			}
			for m.Stage != Finished && m.Tick < 100000 {
				seq := len(m.Events)
				m.TickOnce()
				if r != nil && m.Tick-r.Tick > 15*Hz {
					end("time")
				}
				for _, e := range m.Events[seq:] {
					switch e.Kind {
					case "added", "post", "bounce", "tactics", "sub", "injury", "red", "yellow":
						continue
					case "half", "end", "throw", "corner", "goal_kick", "foul", "offside", "goal":
						end(e.Kind)
						continue
					}
					if r != nil && e.Side != r.Side {
						end(e.Kind)
					}
					if (e.Kind == "tackle" || e.Kind == "intercept") && m.Ball.Owner >= 0 && m.Players[m.Ball.Owner].Side == e.Side {
						end("new")
						x := m.attacking(e.Side, e.Spot[0])
						if x < Length/2 && m.bypassed(e.Side) >= 2 {
							r = &transitionRecord{Game: k + 1, Side: e.Side, Tick: m.Tick, Start: x, Width: e.Spot[1] - Width/2}
						}
					}
					if r == nil {
						continue
					}
					dt := m.Tick - r.Tick
					switch e.Kind {
					case "miscontrol":
						r.Missed++
					case "pass", "chip", "cross":
						r.Passes++
						if m.chaseBall(1-e.Side, Vec{e.Spot[0], e.Spot[1]}).arrival <= .5 {
							r.Pressed++
						}
						if e.Other >= 0 && m.chaseBall(1-e.Side, m.Players[e.Other].P).arrival < .6 {
							r.Busy++
						}
					case "receive":
						r.Receives++
						y := e.Spot[1] - Width/2
						if (r.Width > 5 && y < -3 || r.Width < -5 && y > 3) && m.attacking(r.Side, e.Spot[0]) > r.Start+5 {
							r.Across++
						}
					case "shot":
						r.Shot = dt
						if m.attacking(r.Side, e.Spot[0]) > Length-8 {
							r.Close++
						}
						end("shot")
					}
				}
				if r != nil && m.Ball.Owner >= 0 && m.Players[m.Ball.Owner].Side == r.Side {
					dt := m.Tick - r.Tick
					at := m.Ball.P
					x := m.attacking(r.Side, at.X)
					r.Best = max(r.Best, x-r.Start)
					if x > 2*Length/3 && r.Third == 0 {
						r.Third = dt
					}
					if m.inArea(1-r.Side, at) && r.Box == 0 {
						r.Box = dt
					}
					p := m.Players[m.Ball.Owner]
					if !p.keeper() && p.V.X*m.SideSign(r.Side) > 1 && m.chaseBall(1-r.Side, at).arrival > .85 {
						r.Open += p.V.Len() * Step
						r.Seconds += Step
					}
				}
			}
			if m.Stage != Finished {
				t.Fatal("stalled", k)
			}
			end("end")
			if v != Version {
				continue
			}
			for n := len(rows) - 1; n >= 0 && rows[n].Game == k+1; n-- {
				q := rows[n]
				name := ""
				switch {
				case q.Shot > 0 && q.Receives >= 2:
					name = "attack"
				case q.Across > 0 && q.Third > 0 && q.End == "intercept":
					name = "switch"
				case q.Open >= 8 && q.Box > 0 && q.End == "tackle":
					name = "recovery"
				}
				if name == "" || clips[name] {
					continue
				}
				a, err := NewReplay(g, v)
				if err != nil {
					t.Fatal(err)
				}
				a.Advance(q.Tick - Hz)
				from := len(a.Events)
				var frames []Frame
				for a.Tick <= q.Stop+Hz && a.Stage != Finished {
					frames = append(frames, a.Frame())
					a.TickOnce()
				}
				writeLineRows(t, dir, name+".json", map[string]any{"fixture": k + 1, "frames": frames, "events": a.Events[from:], "info": a.Info(), "tick": q.Tick})
				t.Log(name, q)
				clips[name] = true
			}
		}
		writeLineRows(t, dir, "live"+v[6:]+".json", rows)
		t.Log(v, len(rows))
	}
}

// Reproduce the two weak-side decisions selected after reviewing the
// paired sample. The same optional test overlay can disable just joinAcross.
func TestPaceFocus(t *testing.T) {
	dir := studyDir(t)
	_, preset := studyPresets()
	for _, pick := range []struct {
		seed, side, tick int
		name             string
		direct           bool
	}{
		{987801, 1, 13571, "join", true}, {987782, 1, 53991, "exposed", false},
	} {
		g := labSpec(pick.seed, 1-pick.side)
		teamAt(&g, 1-pick.side).Tactics = setupLab(preset[1])
		if pick.direct {
			a := preset[0]
			a[tempo], a[passing] = 4, 0
			teamAt(&g, pick.side).Tactics = setupLab(a)
		}
		m, err := NewReplay(g, "pitch/12")
		if err != nil {
			t.Fatal(err)
		}
		m.Advance(pick.tick)
		if m.Ball.Owner < 0 || m.Players[m.Ball.Owner].Side != pick.side {
			t.Fatal("missing turnover")
		}
		m.Events = nil
		raw, err := m.Save()
		if err != nil {
			t.Fatal(err)
		}
		f := pacePair{Seed: pick.seed, Tick: pick.tick, Side: pick.side, Clip: pick.name}
		got := playPace(t, raw, f, Version, true)
		writeLineRows(t, dir, pick.name+"-result.json", got)
	}
}
