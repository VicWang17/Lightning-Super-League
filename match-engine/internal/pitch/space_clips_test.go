package pitch

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// Small anonymous excerpts from the same locked inputs used by SpaceFlow.
// Positions are rounded only when exporting. No interpolation, actor names,
// world identifiers or RNG calls are needed by the replay.
type pitchFrame struct {
	Clock   int
	Ball    [3]int
	Players [16][3]int // centimetres, tracked slot + 1
	Step    [2]bool
	Events  []string `json:",omitempty"`
}
type spaceClip struct {
	Fixture, Tick, Side, Focus, From, To int
	Line                                 int
	Frames                               []pitchFrame
}

func cm(d float64) int { return int(math.Round(100 * d)) }
func (m *Match) clipSlot(i int) int {
	if i < 0 || !m.Players[i].active() {
		return -1
	}
	p := m.Players[i]
	return p.Side*8 + p.Slot
}
func (m *Match) clipFrame(begin int) pitchFrame {
	stamp, added := m.stamp()
	f := pitchFrame{Clock: stamp + added, Ball: [3]int{cm(m.Ball.P.X), cm(m.Ball.P.Y), cm(m.Ball.Z)}}
	for s, tm := range m.Teams {
		f.Step[s] = tm.StepUntil >= m.Tick && m.Tick > 0
		for k, j := range tm.Slots {
			f.Players[s*8+k][0] = -1
			if j < 0 {
				continue
			}
			p := &m.Players[j]
			f.Players[s*8+k] = [3]int{cm(p.P.X), cm(p.P.Y), 1 + m.clipSlot(p.Mark-1)}
		}
	}
	for _, e := range m.Events[begin:] {
		f.Events = append(f.Events, e.Kind)
	}
	return f
}

func TestSpaceClips(t *testing.T) {
	dir := studyDir(t)
	const before = 70
	clips := map[string]spaceClip{}
	for k, spec := range lockedStudy(t) {
		if len(clips) == 6 {
			break
		}
		m, err := studyMatch(spec)
		if err != nil {
			t.Fatal(err)
		}
		var history [before + 1]pitchFrame
		var line float64
		var step bool
		var passer, runner, launch, side int
		var taking [16]int
		var lastChange [16]int
		var carrier = -1
		var stepLine [2]float64
		var previous [2]bool
		for m.Stage != Finished {
			n := len(m.Events)
			m.TickOnce()
			if m.Tick%(4*Hz) == 0 && len(clips) == 6 {
				done := true
				for _, cl := range clips {
					if len(cl.Frames) < before+25 {
						done = false
					}
				}
				if done {
					break
				}
			}
			// The moving line is derived from actual positions, before any shot.
			for s, tm := range m.Teams {
				up := tm.StepUntil >= m.Tick
				if up && !previous[s] {
					stepLine[s] = m.lineAt(1 - s)
				}
				previous[s] = up
			}
			frame := m.clipFrame(n)
			history[m.Tick%len(history)] = frame
			for key, cl := range clips {
				if cl.Fixture == k+1 && len(cl.Frames) < before+25 {
					cl.Frames = append(cl.Frames, frame)
					clips[key] = cl
				}
			}
			save := func(key string, attack, focus, from, to int, at float64) {
				if _, ok := clips[key]; ok || m.Tick <= before || m.PeriodTick <= before {
					return
				}
				frames := make([]pitchFrame, 0, before+25)
				for tick := m.Tick - before; tick <= m.Tick; tick++ {
					frames = append(frames, history[tick%len(history)])
				}
				x := -1
				if at > 0 {
					x = cm(m.spot(attack, at, 0).X)
				}
				clips[key] = spaceClip{k + 1, m.Tick, attack, focus, from, to, x, frames}
			}
			if carrier != m.Ball.Owner {
				carrier = m.Ball.Owner
				taking = [16]int{}
				lastChange = [16]int{}
			}
			if carrier >= 0 && m.Restart == nil && m.Tick%4 == 0 {
				var next [16]int
				for i, p := range frame.Players {
					if p[2] == 0 {
						continue
					}
					j := p[2] - 1
					next[j] = i + 1
					if taking[j] != i+1 {
						if taking[j] != 0 && lastChange[j] > 0 && m.Tick-lastChange[j] >= 16 {
							save("handoff", j/8, j, taking[j]-1, i, -1)
						}
						lastChange[j] = m.Tick
					}
				}
				taking = next
			}
			for _, e := range m.Events[n:] {
				switch e.Kind {
				case "chip", "pass", "cross":
					passer, runner, launch, side = e.Actor, e.Other, m.Tick, e.Side
					line = m.lineAt(side)
					step = e.Restart == "" && frame.Step[1-side]
					if e.Restart != "" {
						runner = -1
					}
				case "receive":
					if e.Flight == "head" && e.Other >= 0 && m.Players[e.Other].Side == e.Side && m.Tick-launch < before && runner == e.Actor && passer == e.Other {
						save("layoff", e.Side, m.clipSlot(e.Actor), m.clipSlot(e.Other), m.clipSlot(e.Actor), -1)
					} else if e.Actor == runner && e.Other == passer && m.Tick-launch < before && (e.Flight == "chip" || e.Flight == "cross" || e.Flight == "pass") {
						x := m.attacking(side, e.Spot[0])
						if x > line+1 && step && stepLine[1-side] > line+.2 {
							save("beaten", side, m.clipSlot(runner), m.clipSlot(passer), m.clipSlot(runner), line)
						}
						if e.Flight == "pass" && x > line+1 && x > Length-16 && math.Abs(e.Spot[1]-Width/2) < 9 && !step {
							save("run", side, m.clipSlot(runner), m.clipSlot(passer), m.clipSlot(runner), line)
						}
						if e.Flight == "chip" && m.Tick-launch > 19 {
							save("drop", side, m.clipSlot(runner), m.clipSlot(passer), m.clipSlot(runner), line)
						}
					}
					runner = -1
				case "offside":
					if step && e.Other == passer && e.Actor == runner && m.Tick-launch < before && stepLine[1-side] > line+.2 {
						save("trap", side, m.clipSlot(runner), m.clipSlot(passer), m.clipSlot(runner), line)
					}
					runner = -1
				case "header":
					step = false
					passer, runner, launch = e.Actor, m.Ball.Intended, m.Tick
				case "shot", "intercept", "deflection", "tackle", "save":
					runner = -1
				}
			}
		}
	}
	if len(clips) != 6 {
		for k := range clips {
			t.Log(k)
		}
		t.Fatal("missing clip")
	}
	for k, c := range clips {
		t.Logf("%s fixture %d tick %d", k, c.Fixture, c.Tick)
		if len(c.Frames) != before+25 {
			t.Fatal("short clip", k)
		}
	}
	data, err := json.Marshal(clips)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "sequences.js"), append([]byte("const plays="), data...), 0600); err != nil {
		t.Fatal(err)
	}
}
