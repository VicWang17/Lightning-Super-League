package pitch

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// The geometric oracle samples distances directly. It does not call the
// quadratic intersection routines being tested. Ignore only a sub-sample
// grazing case when no sample is inside and the clearance is below 0.5 mm.
func TestSweptGeometry(t *testing.T) {
	rng := rand.New(rand.NewSource(21817))
	var post, bar, miss int
	for k := 0; k < 4096; k++ {
		x := Length
		y := (Width + GoalSpan) / 2
		z := Bar
		from := Vec{x - rng.Float64()*1.25, y + rng.Float64()*1.6 - .8}
		up := rng.Float64()*1.7 - .85
		alt := z + rng.Float64()*1.6 - .8
		a := path{from, Vec{.1 + rng.Float64()*1.25, rng.Float64()*1.4 - .7}, alt, up, -4.905 * Step * Step}
		h := a.boundary()
		closest := math.Inf(1)
		want := 2.
		for j := 0; j <= 512; j++ {
			u := float64(j) / 512
			px, py := from.X+u*a.delta.X, from.Y+u*a.delta.Y
			pz := alt + u*up - 4.905*(u*Step)*(u*Step)
			if px > Length+Radius {
				break
			}
			dPost := math.Hypot(math.Hypot(x-px, y-py), max(0, pz-z))
			dBar := math.Hypot(math.Hypot(x-px, z-pz), max(0, py-y))
			dist := min(dPost, dBar)
			if j == 0 && dist <= frameRadius {
				want = -1
				break
			}
			closest = min(closest, dist)
			if dist <= frameRadius {
				if dPost <= dBar {
					post++
				} else {
					bar++
				}
				want = u
				break
			}
		}
		if want < 0 {
			continue
		}
		if want <= 1 {
			if h.kind != "frame" || math.Abs(want-h.at) > 1./512+1e-8 {
				t.Fatalf("case %d expected %.5f, got %+v, path %+v", k, want, h, a)
			}
		} else if closest > frameRadius+.0005 {
			miss++
			if h.kind == "frame" {
				// Last fractional interval may be shorter than 1/512.
				if a.xy(h.at).X < Length+Radius-1.5/512 {
					t.Fatalf("spurious frame contact %d, gap=%.5f", k, closest-frameRadius)
				}
			}
		}
	}
	if min(post, bar, miss) < 100 {
		t.Fatalf("inadequate sample %d %d %d", post, bar, miss)
	}
	t.Logf("4096 trajectories, post %d, bar %d, clear %d", post, bar, miss)
}

func TestMovingContactAndReach(t *testing.T) {
	m := laneFixture(t)
	a := path{Vec{20, 20}, Vec{1.2, 0}, Radius, 0, 0}
	p0, p1 := Vec{20, 20.72}, Vec{20, 21.06}
	if hit, ok := m.encounter(2, a, p0, p1, 1); !ok || hit.at > 0 {
		t.Fatal("missed contact at launch", hit)
	}
	if hit, ok := m.encounter(2, a, p1, p0, 1); ok {
		t.Fatal("retroactive contact", hit)
	}
	// A descending ball reaches head height after entering the horizontal disk.
	m.Players[2].Height = 178
	a = path{Vec{20, 20}, Vec{1.2, 0}, 2.15, -.56, -4.905 * Step * Step}
	hit, ok := m.encounter(2, a, Vec{20.5, 20}, Vec{20.5, 20}, 1)
	if !ok || hit.kind != "header" || math.Abs(hit.height-1.88) > 1e-7 {
		t.Fatalf("descending ball %+v", hit)
	}
	if _, ok = m.encounter(2, a, Vec{20.5, 20}, Vec{20.5, 20}, .3); ok {
		t.Fatal("header before ball is low enough")
	}
	// Archive the chance-based miss in exactly the version that used it.
	// TestLayerMiss checks the same ordering on a physically clear path.
	// The first blocker can miss. The keeper must still get a chance.
	successes := 0
	for n := int64(1); n <= 64; n++ {
		m = match(t, n)
		m.Version = "pitch/20"
		m.Tick = 99
		m.Restart = nil
		for i := range m.Players {
			m.Players[i].P = Vec{9, 6}
		}
		k, j := m.Teams[1].Slots[0], m.Teams[1].Slots[1]
		m.Players[j].P = Vec{62.4, 21}
		m.Players[k].P = Vec{63.6, 21}
		m.Ball = Ball{P: Vec{61.85, 21}, Z: Radius, V: Vec{24, 0}, Last: 7, Intended: -1, Owner: -1, Flight: "shot"}
		m.advanceBall()
		if m.Players[j].Busy > m.Tick && m.Teams[1].Stats.Saves == 1 {
			successes++
		}
	}
	if successes == 0 {
		t.Fatal("miss by defender swallowed keeper save")
	}
	t.Logf("keeper saved after first miss in %d/64", successes)
}

type qualification struct {
	Games, Steps, LiveSteps, Contacts, Goals, Shots, Saves, Headers, Offsides, Corners, Red, Injuries int
	Restarts, LongestExtraWait, InvalidRestarts, FrameContacts, GroundBounces                         int
	HighSpeedChanges, DeepOverlap, Detached, InvalidPositions, FailedRecoveries                       int
	MaxPlayerStep, MaxBallSpeed                                                                       float64
}

func inspectGame(s Spec, capture string) (qualification, error) {
	var q qualification
	m, err := New(s)
	if err != nil {
		return q, err
	}
	saved := false
	var clone *Match
	var frames []Frame
	for m.Stage != Finished {
		var old positions
		for i := range m.Players {
			old[i] = m.Players[i].P
		}
		r, phase, n := m.Restart, m.Stage, len(m.Events)
		m.TickOnce()
		q.Steps++
		for _, e := range m.Events[n:] {
			switch e.Kind {
			case "post":
				q.FrameContacts++
			case "bounce":
				q.GroundBounces++
			case "goal":
				q.Goals++
			case "shot":
				q.Shots++
			case "header":
				q.Headers++
			case "offside":
				q.Offsides++
			case "corner":
				q.Corners++
			case "red":
				q.Red++
			case "injury":
				q.Injuries++
			}
			if e.Kind == "save" && e.Flight == "shot" {
				q.Saves++
			}
			if e.Kind == "save" || e.Kind == "header" || e.Kind == "receive" || e.Kind == "intercept" || e.Kind == "block" {
				q.Contacts++
			}
		}
		if m.Tick > 95*60*Hz {
			return q, fmt.Errorf("match stalled, restart=%+v", m.Restart)
		}
		if phase != m.Stage || phase == Interval || phase == Shootout {
			continue
		}
		if r != nil && m.Restart == nil {
			q.Restarts++
			q.LongestExtraWait = max(q.LongestExtraWait, m.Tick-r.TakeAt)
			if m.Tick < r.TakeAt || m.Players[r.Taker].P.Sub(r.Spot).Len() > .900001 {
				q.InvalidRestarts++
			}
		}
		if r == nil {
			q.LiveSteps++
		}
		var ids [16]int
		count := 0
		for i := range m.Players {
			p := &m.Players[i]
			if !p.active() || p.OnAt >= m.Tick {
				continue
			}
			step := p.P.Sub(old[i]).Len()
			q.MaxPlayerStep = max(step, q.MaxPlayerStep)
			if step > .60 {
				q.HighSpeedChanges++
			}
			if math.IsNaN(p.P.Len()+p.V.Len()+p.Fitness) || p.P.X < 0 || p.P.X > Length || p.P.Y < 0 || p.P.Y > Width {
				q.InvalidPositions++
			}
			for _, j := range ids[:count] {
				v := p.P.Sub(m.Players[j].P)
				if v.Size2() < .4*.4 {
					q.DeepOverlap++
					if q.DeepOverlap == 1 {
						fmt.Printf("overlap %s tick %d pair %d,%d p=%v,%v gap=%.4f restart=%v\n", s.MatchID, m.Tick, i, j, p.P, m.Players[j].P, v.Len(), r)
					}
				}
			}
			ids[count] = i
			count++
		}
		b := &m.Ball
		if math.IsNaN(b.P.X+b.P.Y+b.Z+b.V.Len()+b.VZ) || b.Z < Radius-1e-8 {
			q.InvalidPositions++
		}
		if b.Owner >= 0 && (!m.Players[b.Owner].active() || b.P.Sub(m.Players[b.Owner].P).Len() > .45) {
			q.Detached++
		}
		q.MaxBallSpeed = max(q.MaxBallSpeed, math.Hypot(b.V.Len(), b.VZ))
		if capture != "" && len(frames) < 101 && m.Tick > 10*Hz {
			frames = append(frames, m.Frame())
		}
		if !saved && m.Tick > Half && m.Stage == Second && m.Restart == nil && b.Owner < 0 {
			raw, err := m.Save()
			if err != nil {
				return q, err
			}
			clone, err = Recover(raw)
			if err != nil {
				return q, err
			}
			saved = true
		}
	}
	if !saved {
		return q, fmt.Errorf("no live checkpoint")
	}
	clone.Advance(100000)
	raw, _ := m.Save()
	other, _ := clone.Save()
	if len(raw) == 0 || !bytes.Equal(raw, other) {
		q.FailedRecoveries++
	}
	if q.Goals != m.Score[0]+m.Score[1] || q.Shots != m.Teams[0].Stats.Shots+m.Teams[1].Stats.Shots || q.Saves != m.Teams[0].Stats.Saves+m.Teams[1].Stats.Saves {
		return q, fmt.Errorf("event totals diverged")
	}
	if capture != "" {
		data, err := json.Marshal(map[string]any{"frames": frames, "info": m.Info()})
		if err != nil {
			return q, err
		}
		if err = os.WriteFile(capture, data, 0600); err != nil {
			return q, err
		}
	}
	q.Games = 1
	return q, nil
}

func TestRoundQualification(t *testing.T) {
	src := os.Getenv("LSL_ROUND")
	if src == "" {
		t.Skip("set LSL_ROUND to the 128 locked specs")
	}
	f, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var specs []Spec
	scan := bufio.NewScanner(f)
	for scan.Scan() {
		var s Spec
		if err = json.Unmarshal(scan.Bytes(), &s); err != nil {
			t.Fatal(err)
		}
		specs = append(specs, s)
	}
	if scan.Err() != nil || len(specs) != 128 {
		t.Fatal("expected 128 fixtures", len(specs), scan.Err())
	}
	out := os.Getenv("LSL_QA_OUT")
	ch := make(chan int)
	var wg sync.WaitGroup
	results := make([]qualification, len(specs))
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range ch {
				dst := ""
				if i == 0 && out != "" {
					dst = filepath.Join(out, "capture.json")
				}
				q, e := inspectGame(specs[i], dst)
				if e != nil {
					t.Errorf("fixture %d: %s", i+1, e)
				}
				results[i] = q
			}
		}()
	}
	for i := range specs {
		ch <- i
	}
	close(ch)
	wg.Wait()
	totals := map[string]float64{}
	for _, q := range results {
		raw, _ := json.Marshal(q)
		var row map[string]float64
		if err = json.Unmarshal(raw, &row); err != nil {
			t.Fatal(err)
		}
		for k, v := range row {
			if k == "LongestExtraWait" || k == "MaxPlayerStep" || k == "MaxBallSpeed" {
				totals[k] = max(totals[k], v)
			} else {
				totals[k] += v
			}
		}
	}
	raw, _ := json.MarshalIndent(totals, "", "  ")
	t.Log(string(raw))
	if out != "" {
		if err = os.WriteFile(filepath.Join(out, "round.json"), append(raw, '\n'), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range []string{"InvalidRestarts", "InvalidPositions", "HighSpeedChanges", "DeepOverlap", "Detached", "FailedRecoveries"} {
		if totals[key] > 0 {
			t.Errorf("%s=%.0f", key, totals[key])
		}
	}
}
