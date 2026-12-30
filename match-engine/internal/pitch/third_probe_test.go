package pitch

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// At reception B already has control under the reference rules. Identify a
// third player C once, without future positions. Check the same B->C route
// along the real possession at +0.30 and +0.75s. If B released early or lost
// the ball, record it separately instead of resurrecting the possession.
type relayProbe struct {
	Fixture, Tick, Side, Passer, Receiver, Third                        int
	Pressure, RelativeSpeed, Snap, Turn, FacingAngle, Gap, Window, Gain float64
	Early, Late                                                         probeFlight
	Actual                                                              string
	Held                                                                int
}

func thirdCandidate(m *Match, from, via int) (int, float64) {
	p, b := &m.Players[via], &m.Ball
	s := p.Side
	line := m.lineAt(s)
	best, score, slack := -1, math.Inf(-1), 0.
	for k, j := range m.Teams[s].Slots {
		if k == 0 || j < 0 || j == from || j == via {
			continue
		}
		q := &m.Players[j]
		dist := q.P.Sub(b.P).Len()
		if dist < 4 || dist > 18 || q.Busy > m.Tick || m.attacking(s, q.P.X) > line+.18 {
			continue
		}
		destination := m.lead(p, q, b.P)
		progress := (destination.point.X - b.P.X) * m.SideSign(s)
		if progress < -3 {
			continue
		}
		ground := m.passingWindow(p, q, b.P, destination)
		margin := min(ground.receive, ground.lane)
		_, room := m.nearest(1-s, destination.point, -1, true)
		if margin < 0 || q.arrivalAt(destination.point, .85, m.Tick) > ground.flight+.04 || room < 3 {
			continue
		}
		// Neither completion nor an uncontested reception is guaranteed.
		cost := m.closeBlock(s, b.P, destination.point.Sub(b.P))
		value := min(.65, margin) + .035*progress + .04*min(room, 6) - .02*dist - .35*cost
		if value > score {
			score, best, slack = value, j, margin
		}
	}
	return best, slack
}

func sampleRelay(g Spec, fixture int) ([]relayProbe, error) {
	m, err := studyMatch(g)
	if err != nil {
		return nil, err
	}
	var rows []relayProbe
	var pending *relayProbe
	var strikeStream uint64
	for m.Stage != Finished {
		n := len(m.Events)
		before := m.Ball
		m.TickOnce()
		if pending != nil {
			r := pending
			dt := m.Tick - r.Tick
			if m.Ball.Owner != r.Receiver || m.Restart != nil || m.Stage == Interval || m.Stage == Finished {
				r.Held = dt
				r.Actual = "other"
				for _, e := range m.Events[n:] {
					switch e.Kind {
					case "pass", "chip", "cross":
						if e.Actor == r.Receiver {
							r.Actual = "different"
							if e.Other == r.Third && r.Third >= 0 {
								r.Actual = "third"
							} else if e.Other == r.Passer {
								r.Actual = "return"
							}
						}
					case "shot":
						r.Actual = "shot"
					case "tackle":
						r.Actual = "dispossessed"
					}
				}
				pending = nil
			} else if r.Third >= 0 && (dt == 6 || dt == 15) {
				p := m.Players[r.Receiver]
				q := m.Players[r.Third]
				f := probeFlight{}
				switch {
				case m.Ball.Plan != nil || p.Busy > m.Tick:
					f.Outcome = "committed"
				case !q.active() || q.Busy > m.Tick || m.attacking(p.Side, q.P.X) > m.lineAt(p.Side)+.18:
					f.Outcome = "unavailable"
				default:
					// Hold the kick error fixed even when a tackle attempt
					// consumed randomness between the two windows.
					branch := *m
					branch.Random = strikeStream
					f = alternative(&branch, r.Receiver, r.Third, false)
				}
				if dt == 6 {
					r.Early = f
				} else {
					r.Late = f
				}
			}
		}
		if m.Ball.Owner < 0 || m.Restart != nil || m.Stage == Interval || m.Stage == Finished {
			continue
		}
		for _, e := range m.Events[n:] {
			if e.Kind != "receive" || e.Flight != "pass" || before.Last != e.Other || before.Intended != e.Actor || e.Actor != m.Ball.Owner || m.Players[e.Actor].keeper() {
				continue
			}
			p := m.Players[e.Actor]
			at := Vec{e.Spot[0], e.Spot[1]}
			_, gap := m.nearest(1-e.Side, p.P, -1, true)
			r := relayProbe{Fixture: fixture, Tick: m.Tick, Side: e.Side, Passer: e.Other, Receiver: e.Actor, Third: -1, Pressure: gap, RelativeSpeed: before.V.Sub(p.V).Len(), Snap: at.Sub(m.Ball.P).Len()}
			if gap <= 2.7 && m.attacking(e.Side, p.P.X) <= Length*2/3 {
				j, slack := thirdCandidate(m, e.Other, e.Actor)
				r.Third = j
				if j >= 0 {
					q := m.Players[j]
					_, r.Gap = m.nearest(1-e.Side, q.P, -1, true)
					r.Window = slack
					r.Gain = (q.P.X - at.X) * m.SideSign(e.Side)
					r.FacingAngle = math.Acos(clamp(p.Facing.Dot(q.P.Sub(at).Unit()), -1, 1)) * 180 / math.Pi
					r.Turn = math.Acos(clamp(before.V.Unit().Dot(q.P.Sub(at).Unit()), -1, 1)) * 180 / math.Pi
				}
			}
			rows = append(rows, r)
			pending = &rows[len(rows)-1]
			strikeStream = m.Random
		}
	}
	return rows, nil
}
func TestRelayProbe(t *testing.T) {
	dir := studyDir(t)
	games := lockedStudy(t)
	rows := make([][]relayProbe, len(games))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := range jobs {
				r, err := sampleRelay(games[k], k+1)
				if err != nil {
					t.Error(err)
				}
				rows[k] = r
			}
		}()
	}
	for i := range games {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	out, err := os.Create(filepath.Join(dir, "relays.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	enc := json.NewEncoder(out)
	for _, rs := range rows {
		for _, r := range rs {
			if err = enc.Encode(r); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err = out.Close(); err != nil {
		t.Fatal(err)
	}
}
