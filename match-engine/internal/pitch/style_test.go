package pitch

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func attackCase(t *testing.T, seed, s, scene, style int) *Match {
	t.Helper()
	spec := labSpec(seed, s)
	player := teamAt(&spec, s).Players[6]
	for k, v := range []map[string]int{
		{"FIN": 19, "SHO": 19, "VIS": 10, "PAS": 10, "DRI": 10},
		{"PAS": 19, "VIS": 19, "FIN": 10, "SHO": 10, "DRI": 10},
		{"DRI": 19, "CON": 19, "FIN": 10, "SHO": 10, "PAS": 10, "VIS": 10},
		{},
	}[style] {
		player.Attributes[k] = v
	}
	m, err := studyMatch(spec)
	if err != nil {
		t.Fatal(err)
	}
	m.Tick, m.PeriodTick = 400, 400
	m.Restart = nil
	m.Events = nil
	for side := range 2 {
		for k, j := range m.Teams[side].Slots {
			p := &m.Players[j]
			p.P = m.spot(s, 20+float64(k)*1.7+float64(side)*4, 3+float64(k)*4)
			p.Facing = Vec{m.SideSign(side), 0}
			p.Target = p.P
		}
	}
	carrier := m.Teams[s].Slots[6]
	runner := m.Teams[s].Slots[7]
	keeper := m.Teams[1-s].Slots[0]
	m.Players[m.Teams[s].Slots[0]].P = m.spot(s, 4, 21)
	m.Players[keeper].P = m.spot(s, 60.8, 19.7)
	m.Players[carrier].P = m.spot(s, 55.6, 18.3)
	m.Players[runner].P = m.spot(s, 55.2, 24.2)
	m.Players[runner].V = Vec{m.SideSign(s) * 2.5, 0}
	m.Players[carrier].V = Vec{m.SideSign(s) * 2.2, 0}
	// Keep the square option onside by putting a recovering full-back wide.
	m.Players[m.Teams[1-s].Slots[1]].P = m.spot(s, 59, 34)
	switch scene {
	case 0: // clear break
		m.Players[runner].P = m.spot(s, 35, 31)
		m.Players[carrier].P = m.spot(s, 55.6, 21)
		m.Players[keeper].P = m.spot(s, 62, 21)
	case 1: // 2v1
	case 2: // a defender intercepts the square ball
		m.Players[m.Teams[1-s].Slots[2]].P = m.spot(s, 55.7, 21.4)
	case 3: // goalkeeper stranded
		m.Players[carrier].P = m.spot(s, 57.8, 21)
		m.Players[keeper].P = m.spot(s, 55.6, 10)
	case 4: // runner beyond the second-last defender and the ball
		m.Players[runner].P = m.spot(s, 60, 24.2)
	}
	// Independently vary the geometry across seeds while mirroring the
	// same circumstances for all styles and both directions.
	if seed != 47001 {
		for _, idx := range []int{keeper, carrier, runner} {
			pl := &m.Players[idx]
			pl.P = pl.P.Add(Vec{m.SideSign(s) * m.spread(.65), m.spread(.85)})
			pl.Target = pl.P
		}
	}
	m.trap(carrier)
	return m
}

type clipFrame struct {
	Ball    [3]float64
	Players [16][2]float64
	Actions []string `json:",omitempty"`
}

func frameFor(m *Match, n int) clipFrame {
	round := func(f float64) float64 { return math.Round(100*f) / 100 }
	f := clipFrame{Ball: [3]float64{round(m.Ball.P.X), round(m.Ball.P.Y), round(m.Ball.Z)}}
	for s := range 2 {
		for k, i := range m.Teams[s].Slots {
			if i >= 0 {
				p := m.Players[i].P
				f.Players[s*8+k] = [2]float64{round(p.X), round(p.Y)}
			}
		}
	}
	for _, e := range m.Events[n:] {
		f.Actions = append(f.Actions, e.Kind)
	}
	return f
}
func TestStyleChoices(t *testing.T) {
	var clips = map[string][]clipFrame{}
	var report [5][4][4]int
	for scene := range 5 {
		for style := range 4 {
			counts := [4]int{}
			var time float64
			for seed := 47001; seed <= 47064; seed++ {
				for s := range 2 {
					m := attackCase(t, seed, s, scene, style)
					i := m.Ball.Owner
					typ, elapsed := 3, 60
					capture := s == 0 && seed == 47001 && os.Getenv("LSL_RESEARCH_DIR") != ""
					key := fmt.Sprintf("%d-%d", scene, style)
					if capture {
						clips[key] = append(clips[key], frameFor(m, 0))
					}
					for tick := 1; tick <= 60; tick++ {
						n := len(m.Events)
						m.TickOnce()
						if capture {
							clips[key] = append(clips[key], frameFor(m, n))
						}
						if m.Ball.Owner != i && typ == 3 {
							typ, elapsed = 2, tick
							for _, ev := range m.Events[n:] {
								if ev.Actor != i {
									continue
								}
								if ev.Kind == "shot" {
									typ = 0
								}
								if ev.Kind == "pass" || ev.Kind == "cross" || ev.Kind == "chip" {
									typ = 1
								}
							}
							if !capture {
								break
							}
						}
					}
					counts[typ]++
					time += float64(elapsed) / Hz
				}
			}
			report[scene][style] = counts
			t.Logf("scene %d style %d shot/pass/loss/kept %v release-or-cutoff %.3f", scene, style, counts, time/128)
		}
	}
	// Hard invariants about the ordering of preferences, never a target
	// conversion rate. The reference run explicitly records pre-fix defects.
	if os.Getenv("LSL_REFERENCE") == "" {
		if report[1][0][0] <= report[1][1][0] || report[1][0][1] >= report[1][1][1] {
			t.Fatal("style vanished", report[1])
		}
		if report[2][1][1] >= report[1][1][1] {
			t.Fatal("ignoring the defender in the square lane")
		}
		for style, r := range report[3] {
			if r[0] <= r[1]+r[2]+r[3] {
				t.Fatal("open goal", style, r)
			}
		}
		for style, r := range report[0] {
			if r[0] <= r[2]+r[3] {
				t.Fatal("clean break", style, r)
			}
		}
	}
	if len(clips) > 0 {
		b, e := json.Marshal(clips)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(studyDir(t), "clips.json"), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
}
