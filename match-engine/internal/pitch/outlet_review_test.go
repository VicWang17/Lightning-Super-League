package pitch

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestProbeIsolation(t *testing.T) {
	for s := range 2 {
		m := channel(t, s)
		i := m.Ball.Owner
		j := m.Teams[s].Slots[7]
		if farCandidate(m, i) >= 0 {
			t.Fatal("central ball classified as a switch")
		}
		before, err := m.Save()
		if err != nil {
			t.Fatal(err)
		}
		for _, loft := range []bool{false, true} {
			a := alternative(m, i, j, loft)
			if a.Outcome == "" || a != alternative(m, i, j, loft) {
				t.Fatalf("unstable branch %+v", a)
			}
			after, err := m.Save()
			if err != nil || !bytes.Equal(before, after) {
				t.Fatal("probe changed its source", err)
			}
		}
		m.Ball.P = m.spot(s, 29, 6)
		for _, k := range m.Teams[s].Slots {
			m.Players[k].Busy = m.Tick + 1
		}
		m.Players[j].P = m.spot(s, 32, 31)
		if farCandidate(m, i) >= 0 {
			t.Fatal("busy receiver")
		}
		m.Players[j].Busy = m.Tick
		if farCandidate(m, i) != j {
			t.Fatal("missed open receiver")
		}
		m.Players[j].P = m.spot(s, 59, 31)
		if farCandidate(m, i) >= 0 {
			t.Fatal("offside receiver")
		}
	}
}

// Export only public frames to the local research directory. These are
// frozen pitch/6 examples from the locked set, not broadcast replays.
func TestOutletReview(t *testing.T) {
	dir := studyDir(t)
	if os.Getenv("LSL_OUTLET_REVIEW") != "1" {
		t.Skip("specific to the 2026-12-28 round")
	}
	games := lockedStudy(t)
	for _, tc := range []struct {
		fixture, tick int
		switchPlay    bool
		names, want   [2]string
	}{
		{4, 17879, true, [2]string{"flat", "loft"}, [2]string{"lost", "target"}},
		{9, 14947, true, [2]string{"square", "blocked"}, [2]string{"target", "lost"}},
		{13, 54070, false, [2]string{"early", "late"}, [2]string{"target", "lost"}},
		{6, 28203, false, [2]string{"rushed", "wait"}, [2]string{"lost", "target"}},
	} {
		m, err := NewReplay(games[tc.fixture-1], "pitch/6")
		if err != nil {
			t.Fatal(err)
		}
		m.Advance(tc.tick)
		if m.Tick != tc.tick || len(m.Events) == 0 {
			t.Fatal("different fixture")
		}
		e := m.Events[len(m.Events)-1]
		i := e.Actor
		j := -1
		if tc.switchPlay {
			j = farCandidate(m, i)
		} else {
			j, _ = thirdCandidate(m, e.Other, i)
		}
		if j < 0 {
			t.Fatal("missing outlet", tc.fixture)
		}
		stream := m.Random
		for k, name := range tc.names {
			frames := []Frame{}
			branch := *m
			branch.Players = append([]Player(nil), m.Players...)
			branch.Events = nil
			if !tc.switchPlay {
				for branch.Tick < tc.tick+6+k*9 {
					frames = append(frames, branch.Frame())
					branch.TickOnce()
					if branch.Ball.Owner != i || branch.Ball.Plan != nil || branch.Restart != nil {
						t.Fatal("release unavailable")
					}
				}
			}
			branch.Random = stream
			result := traceAlternative(&branch, i, j, tc.switchPlay && k == 1, func(c *Match) { frames = append(frames, c.Frame()) })
			if result.Outcome != tc.want[k] {
				t.Fatalf("%s %+v", name, result)
			}
			raw, err := json.Marshal(map[string]any{"info": m.Info(), "frames": frames})
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(filepath.Join(dir, name+".json"), raw, 0600); err != nil {
				t.Fatal(err)
			}
			t.Log(name, tc.fixture, tc.tick, i, j, len(frames), frames[len(frames)-1].Ball.Owner)
		}
	}
}

func BenchmarkOutletVersions(b *testing.B) {
	for _, version := range []string{"pitch/6", "pitch/7", "pitch/8", "pitch/9", "pitch/10", "pitch/11", "pitch/12", "pitch/13", "pitch/14", "pitch/15", "pitch/16", "pitch/17", "pitch/18", "pitch/19", "pitch/20", Version} {
		b.Run(version, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				m, err := NewReplay(labSpec(180701+i, 0), version)
				if err != nil {
					b.Fatal(err)
				}
				m.Advance(100000)
				if m.Stage != Finished {
					b.Fatal("did not finish")
				}
			}
		})
	}
}
