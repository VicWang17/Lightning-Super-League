package pitch

import (
	"fmt"
	"match-engine/internal/domain"
	"math"
	"os"
	"reflect"
	"runtime"
	"strconv"
	"testing"
)

func team(s, level int) domain.TeamSetup {
	tag := []string{"甲", "乙"}[s]
	src := domain.TeamSetup{TeamID: tag, Name: tag + "队", FormationID: "F01",
		Tactics: domain.TacticalSetup{PassingStyle: 2, AttackWidth: 2, AttackTempo: 2, CrossingStrategy: 2, ShootingMentality: 2,
			DefensiveLineHeight: 2, PressingIntensity: 2, DefensiveCompactness: 1, TacklingAggression: 1}}
	for i, pos := range []string{"GK", "DF", "DF", "MF", "MF", "MF", "FW", "FW", "GK", "DF", "MF", "FW", "DF", "MF", "FW"} {
		id := fmt.Sprintf("%s%d", tag, i)
		attrs := map[string]int{}
		for _, key := range []string{"SPD", "ACC", "STA", "CON", "PAS", "VIS", "DRI", "FIN", "SHO", "HEA", "TKL", "DEF", "STR", "SAV", "REF", "CRO"} {
			attrs[key] = level
		}
		p := domain.PlayerSetup{PlayerID: id, Name: id, Position: pos, Number: i + 1, Stamina: 100, Attributes: attrs, Height: 178}
		if i < 8 {
			src.Players = append(src.Players, p)
		} else {
			src.Bench = append(src.Bench, p)
		}
	}
	return src
}
func pair(seed int64) Spec {
	return Spec{MatchID: "qa", Home: team(0, 12), Away: team(1, 12), Seed: seed}
}
func match(t testing.TB, seed int64) *Match {
	t.Helper()
	m, err := New(pair(seed))
	if err != nil {
		t.Fatal(err)
	}
	return m
}
func TestFullGame(t *testing.T) {
	for seed := int64(0); seed < 3; seed++ {
		m := match(t, seed)
		for m.Stage != Finished {
			m.TickOnce()
			if m.Tick > 85*60*Hz {
				t.Fatal("clock stalled")
			}
			if m.Tick%Hz == 0 {
				audit(t, m)
			}
		}
		counts := map[string]int{}
		for _, ev := range m.Events {
			counts[ev.Kind]++
		}
		if counts["goal"] != m.Score[0]+m.Score[1] {
			t.Fatal("score and goals diverged")
		}
		t.Log(m.Tick/Hz, m.Score, m.Teams[0].Stats, m.Teams[1].Stats, counts)
		t.Logf("fitness %.1f, %.1f, %.1f, %.1f", m.Players[0].Fitness, m.Players[1].Fitness, m.Players[3].Fitness, m.Players[7].Fitness)
	}
}
func audit(t testing.TB, m *Match) {
	t.Helper()
	active := map[int]bool{}
	for s, side := range m.Teams {
		if side.Count > 3 {
			t.Fatal("excess subs")
		}
		for j, id := range side.Slots {
			if id < 0 {
				continue
			}
			p := m.Players[id]
			if active[id] || p.Slot != j || p.Side != s || p.Status != "playing" {
				t.Fatal("corrupt lineup", s, j, id)
			}
			active[id] = true
		}
	}
	for i, p := range m.Players {
		if p.active() != active[i] || p.Fitness < 0 || p.Fitness > 100 || math.IsNaN(p.P.Len()) || p.P.X < 0 || p.P.X > Length || p.P.Y < 0 || p.P.Y > Width {
			t.Fatal("invalid actor", i, p)
		}
	}
	if b := m.Ball; math.IsNaN(b.P.Len()+b.Z) || b.Z < Radius-1e-5 || b.Owner >= 0 && !active[b.Owner] {
		t.Fatal("invalid ball", m.Tick, b)
	}
}
func BenchmarkMatch(b *testing.B) {
	for seed := 0; seed < b.N; seed++ {
		m := match(b, int64(seed))
		m.Advance(100000)
	}
}

// A reproducible diagnostics sample, kept separate from correctness assertions.
func TestPitchSample(t *testing.T) {
	n := 24
	if x := os.Getenv("PITCH_SAMPLE"); x != "" {
		v, err := strconv.Atoi(x)
		if err != nil || v < 1 {
			t.Fatal("invalid PITCH_SAMPLE")
		}
		n = v
	}
	type totals struct {
		Home, Away, Draw, Half, Goals, Shots, Penalty, Pass, Completed, Tackles, Fouls, Yellow, Red, RedGame, Injuries, Own, Headers int
		Distance, End, Long, LongSuccess, FoulsBox, Play                                                                             float64
		Outfield                                                                                                                     int
	}
	ch := make(chan totals, n)
	queue := make(chan struct{}, min(6, runtime.GOMAXPROCS(0)))
	for j := 0; j < n; j++ {
		queue <- struct{}{}
		go func(j int) {
			defer func() { <-queue }()
			spec := pair(int64(j + 1))
			if os.Getenv("PITCH_GAP") != "" {
				delta, _ := strconv.Atoi(os.Getenv("PITCH_GAP"))
				spec.Home = team(0, 12+delta)
			}
			if s := os.Getenv("PITCH_TACTIC"); s != "" {
				if s == "high" {
					spec.Home.Tactics.DefensiveLineHeight = 4
					spec.Home.Tactics.PressingIntensity = 4
				}
				if s == "long" {
					spec.Home.Tactics.PassingStyle = 0
				}
				if s == "short" {
					spec.Home.Tactics.PassingStyle = 4
				}
			}
			m, err := New(spec)
			if err != nil {
				panic(err)
			}
			m.Advance(100000)
			var a totals
			switch m.Winner {
			case 0:
				a.Home++
			case 1:
				a.Away++
			default:
				a.Draw++
			}
			a.Goals = m.Score[0] + m.Score[1]
			for _, team := range m.Teams {
				b := team.Stats
				a.Pass += b.Passes
				a.Completed += b.Completed
				a.Headers += b.Headers
				a.Shots += b.Shots
				a.Fouls += b.Fouls
				a.Tackles += b.Tackles
				a.Yellow += b.Yellow
				a.Red += b.Red
				a.Injuries += b.Injuries
			}
			if a.Red > 0 {
				a.RedGame++
			}
			for _, p := range m.Players {
				if p.active() && !p.keeper() && p.OnAt == 0 {
					a.End += p.Fitness
					a.Outfield++
					a.Distance += p.Metres
				}
			}
			for _, e := range m.Events {
				if e.Kind == "penalty" {
					a.Penalty++
				}
				if e.Kind == "goal" && m.Players[e.Actor].Side != e.Side {
					a.Own++
				}
				if e.Kind == "goal" && e.Stage == First {
					a.Half++
				}
				if e.Kind == "shot" {
					a.Play += math.Hypot(math.Min(e.Spot[0], Length-e.Spot[0]), Width/2-e.Spot[1])
				}
			}
			ch <- a
		}(j)
	}
	var scores totals
	z := reflect.ValueOf(&scores).Elem()
	for j := 0; j < n; j++ {
		d := reflect.ValueOf(<-ch)
		for k := 0; k < z.NumField(); k++ {
			f := z.Field(k)
			if f.Kind() == reflect.Int {
				f.SetInt(f.Int() + d.Field(k).Int())
			} else {
				f.SetFloat(f.Float() + d.Field(k).Float())
			}
		}
	}
	avg := func(v int) float64 { return float64(v) / float64(n) }
	t.Logf("N=%d H/D/A=%d/%d/%d Goals=%.2f First=%.2f Shots=%.1f at %.1fm PK=%.2f Own=%.2f Pass=%.1f Acc=%.2f Tkl=%.1f Header=%.1f Fouls=%.2f Yellow=%.2f Red=%.2f Inj=%.2f Fitness=%.1f Distance=%.0f", n, scores.Home, scores.Draw, scores.Away, avg(scores.Goals), avg(scores.Half), avg(scores.Shots), scores.Play/float64(scores.Shots), avg(scores.Penalty), avg(scores.Own), avg(scores.Pass), float64(scores.Completed)/float64(scores.Pass), avg(scores.Tackles), avg(scores.Headers), avg(scores.Fouls), avg(scores.Yellow), avg(scores.RedGame), avg(scores.Injuries), scores.End/float64(scores.Outfield), scores.Distance/float64(scores.Outfield))
}

func TestBothGoalLines(t *testing.T) {
	for _, stage := range []Stage{First, Second, ExtraA, ExtraB} {
		for _, side := range []int{0, 1} {
			for _, own := range []bool{true, false} {
				m := match(t, 71)
				m.startPeriod(stage)
				actor := side
				if own {
					actor = other(side)
				}
				m.Ball = Ball{P: m.spot(side, Length+.21, Width/2), Z: .86, Owner: -1, Last: m.Teams[actor].Slots[6], Intended: -1, Flight: "shot"}
				m.bounds(m.spot(side, Length-.61, Width/2), .94)
				if m.Score[side] != 1 || m.Score[other(side)] != 0 || m.Restart.Side == side {
					t.Errorf("stage %s, side %d, own %t credited %v", stage, side, own, m.Score)
				}
			}
		}
	}
}
