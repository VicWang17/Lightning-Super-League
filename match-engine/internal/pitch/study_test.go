package pitch

// Explicit opt-in. All measurements are downstream of TickOnce. The match
// never reads this file, consumes measurement RNG or branches on the result.
import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"match-engine/internal/domain"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

type observation struct {
	OwnFlank, RivalFlank                                                                                        flankCounts
	CloseShots, CloseAgainst, FromRegain, RivalRegainShots, ImmediateShots, RivalImmediateShots                 int
	Arm                                                                                                         string
	Pair, Side                                                                                                  int
	Goals, Against, Shots, Conceded, Target, Direct, Wood, SavedWide, SavedFrame, Unresolved, Saves, OnGoalSave int
	Passes, Complete, Crosses, HighRegain, Behind, Offside, Fouls, Cards, Pressured, Entries, Touches, InBox    int
	Possession, Metres, Fitness, ShotRange                                                                      float64
	Events, Motion                                                                                              string `json:",omitempty"`
}
type studyJob struct {
	arm        string
	pair, side int
	spec       Spec
}

// Where would this specific launch go with no intervening player?
// A frame strike remains a separate class, even if it could bounce in.
func unopposed(b Ball) string {
	for tick := 0; tick < 10*Hz; tick++ {
		for left := Step; left > 1e-10; {
			a, dt, ground := b.arc(left)
			h := a.boundary()
			if h.kind != "" {
				if h.kind == "frame" {
					return "frame"
				}
				if h.kind == "endline" && math.Abs(a.xy(h.at).Y-Width/2)+Radius < GoalSpan/2 && a.height(h.at)+Radius < Bar {
					return "goal"
				}
				return "wide"
			}
			b.travel(a, 1, dt)
			if !ground {
				break
			}
			b.bounce()
			left -= dt
		}
	}
	return "short"
}
func observe(j studyJob, hash bool) (observation, error) {
	s := j.side
	m, err := studyMatch(j.spec)
	o := observation{Pair: j.pair, Side: s, Arm: j.arm}
	if err != nil {
		return o, err
	}
	pathClass := ""
	regained, regainSide := -1, -1
	var projectedAt float64
	target := -1
	var lanes [2]flankTrace
	for m.Stage != Finished {
		n := len(m.Events)
		m.TickOnce()
		if m.Tick > 100000 {
			return o, fmt.Errorf("stalled fixture %v", j.pair)
		}
		for _, e := range m.Events[n:] {
			lanes[s].track(m, e, s, &o.OwnFlank)
			lanes[1-s].track(m, e, 1-s, &o.RivalFlank)
			// Attribute at most the first shot in an unbroken five-second
			// sequence after a tackle/interception in the attacking third.
			switch e.Kind {
			case "tackle", "intercept":
				regainSide = -1
				if m.attacking(e.Side, e.Spot[0]) > 2*Length/3 {
					regained, regainSide = m.Tick, e.Side
				}
			case "receive", "pass", "cross", "chip", "header", "block", "save", "miscontrol":
				if e.Side != regainSide {
					regainSide = -1
				}
			case "corner", "goal", "throw", "goal_kick", "foul", "offside", "half", "end":
				regainSide = -1
			case "shot":
				close := math.Hypot(m.ownEnd(1-e.Side)-e.Spot[0], e.Spot[1]-Width/2) < 8
				rapid := regainSide == e.Side && m.Tick-regained <= 5*Hz
				first := e.Seq >= 2 && m.Events[e.Seq-2].OneTouch
				if e.Side == s {
					if close {
						o.CloseShots++
					}
					if rapid {
						o.FromRegain++
					}
					if first {
						o.ImmediateShots++
					}
				} else {
					if close {
						o.CloseAgainst++
					}
					if rapid {
						o.RivalRegainShots++
					}
					if first {
						o.RivalImmediateShots++
					}
				}
				regainSide = -1
			}
			if e.Kind == "save" && e.Flight == "shot" && e.Side == other(s) {
				o.Saves++
				switch pathClass {
				case "wide", "short":
					o.SavedWide++
				case "frame":
					o.SavedFrame++
				case "goal":
					o.OnGoalSave++
				default:
					o.Unresolved++
				}
			}
			if e.Side != s {
				continue
			}
			x := m.attacking(s, e.Spot[0])
			switch e.Kind {
			case "shot":
				o.ShotRange += math.Hypot(Length-x, e.Spot[1]-Width/2)
				if Length-x <= 10 && math.Abs(e.Spot[1]-Width/2) <= 10 {
					o.InBox++
				}
				pathClass = unopposed(m.Ball)
				if pathClass == "goal" {
					o.Direct++
				} else if pathClass == "frame" {
					o.Wood++
				}
			case "pass", "chip", "cross":
				target, projectedAt = e.Other, m.lineAt(s)
				if e.Kind == "cross" {
					o.Crosses++
				}
			case "receive":
				o.Touches++
				if e.Actor == target && (e.Flight == "pass" || e.Flight == "chip" || e.Flight == "cross") && x > projectedAt {
					o.Behind++
				}
				if x > 2*Length/3 {
					o.Entries++
				}
				if _, d := m.nearest(other(s), Vec{e.Spot[0], e.Spot[1]}, -1, true); d < 2.7 {
					o.Pressured++
				}
			case "intercept", "tackle":
				if x > 2*Length/3 {
					o.HighRegain++
				}
			}
		}
	}
	a := m.Teams[s].Stats
	o.Goals, o.Against = m.Score[s], m.Score[other(s)]
	o.Shots, o.Conceded, o.Target = a.Shots, m.Teams[other(s)].Stats.Shots, a.OnTarget
	o.Possession = 100 * float64(a.Possession) / float64(a.Possession+m.Teams[other(s)].Stats.Possession)
	o.Passes, o.Complete, o.Offside, o.Fouls, o.Cards = a.Passes, a.Completed, a.Offside, a.Fouls, a.Yellow+2*a.Red
	for _, p := range m.Players {
		if p.Side == s && p.OnAt == 0 {
			o.Fitness += p.Fitness / 8
			o.Metres += p.Metres / 8
		}
	}
	if hash {
		raw, e := json.Marshal(m.Events)
		if e != nil {
			return o, e
		}
		o.Events = fmt.Sprintf("%x", sha256.Sum256(raw))
		// Exclude base attributes, ratings, setup and the input digest.
		h := sha256.New()
		for _, p := range m.Players {
			fmt.Fprintln(h, p.P, p.V, p.Work, p.Fitness, p.Metres, p.Challenges, p.AerialAttempts, p.Decision, p.Status)
		}
		o.Motion = fmt.Sprintf("%x", h.Sum(nil))
	}
	return o, nil
}

func studyDir(t *testing.T) string {
	t.Helper()
	d := os.Getenv("LSL_RESEARCH_DIR")
	if d == "" {
		t.Skip("opt in with LSL_RESEARCH_DIR")
	}
	if !filepath.IsAbs(d) {
		t.Fatal("absolute output directory required")
	}
	if err := os.MkdirAll(d, 0755); err != nil {
		t.Fatal(err)
	}
	return d
}
func runStudy(t *testing.T, name string, jobs []studyJob) {
	dir := studyDir(t)
	rows := make([]observation, len(jobs))
	queue := make(chan int)
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range queue {
				row, e := observe(jobs[i], name == "abilities" || name == "instructions")
				if e != nil || row.Unresolved != 0 {
					t.Errorf("%s %d: %v, unmatched=%d", name, i, e, row.Unresolved)
				}
				rows[i] = row
			}
		}()
	}
	for i := range jobs {
		queue <- i
	}
	close(queue)
	wg.Wait()
	if t.Failed() {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	enc := json.NewEncoder(f)
	for _, r := range rows {
		if err = enc.Encode(r); err != nil {
			f.Close()
			t.Fatal(err)
		}
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	t.Log(name, len(rows), "observations")
}
func labSpec(pair, side int) Spec {
	a := balancedTactics()
	return Spec{MatchID: fmt.Sprintf("lab-%d-%d", pair, side), Seed: int64(pair), Home: makeUniformTeam(0, 12, "F01", a, nil), Away: makeUniformTeam(1, 12, "F01", a, nil)}
}
func teamAt(g *Spec, side int) *domain.TeamSetup {
	if side == 0 {
		return &g.Home
	}
	return &g.Away
}
func TestAttributeCoverage(t *testing.T) {
	studyDir(t)
	var jobs []studyJob
	for _, k := range []string{"SPD", "ACC", "STA", "CON", "PAS", "VIS", "DRI", "FIN", "SHO", "HEA", "TKL", "DEF", "STR", "SAV", "REF", "CRO", "BAL", "COM", "POS", "RUS", "DEC", "FK", "PK"} {
		for pair := 98731; pair < 98747; pair++ {
			for s := range 2 {
				for _, v := range []int{8, 16} {
					g := labSpec(pair, s)
					a := teamAt(&g, s)
					for _, p := range a.Players {
						p.Attributes[k] = v
					}
					jobs = append(jobs, studyJob{fmt.Sprintf("%s%d", k, v), pair, s, g})
				}
			}
		}
	}
	runStudy(t, "abilities", jobs)
}
func lockedStudy(t *testing.T) []Spec {
	file := os.Getenv("LSL_ROUND")
	if file == "" {
		t.Fatal("missing LSL_ROUND")
	}
	f, e := os.Open(file)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	var specs []Spec
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		var s Spec
		if e = json.Unmarshal(scanner.Bytes(), &s); e != nil {
			t.Fatal(e)
		}
		specs = append(specs, s)
	}
	if scanner.Err() != nil || len(specs) != 128 {
		t.Fatal("invalid round", len(specs), scanner.Err())
	}
	return specs
}
func TestShotAudit(t *testing.T) {
	studyDir(t)
	var jobs []studyJob
	for pair, g := range lockedStudy(t) {
		for side := range 2 {
			jobs = append(jobs, studyJob{"locked", pair, side, g})
		}
	}
	runStudy(t, "shots", jobs)
}

func setupLab(a Tactics) domain.TacticalSetup {
	return domain.TacticalSetup{PassingStyle: a[passing], AttackWidth: a[width], AttackTempo: a[tempo], CrossingStrategy: a[cross], ShootingMentality: a[shooting], PlaymakerFocus: a[focus], DefensiveLineHeight: a[line], PressingIntensity: a[press], DefensiveCompactness: a[compact], MarkingStrategy: a[marking], OffsideTrap: a[offside], TacklingAggression: a[aggression]}
}

func studyPresets() ([]string, []Tactics) {
	base := fromSetup(balancedTactics())
	extreme := Tactics{2, 3, 4, 3, 4, 0, 4, 4, 1, 2, 2, 3}
	// First seven configurations reproduce the legacy sliders of the presets
	// in Tactics.tsx. X is the historical stress test, not the UI preset.
	names := []string{"base", "press", "short", "break", "low", "wide", "all", "X"}
	set := []Tactics{base, {2, 2, 3, 2, 3, 0, 4, 4, 1, 2, 2, 3}, {4, 2, 1, 1, 1, 2, 3, 2, 2, 1, 1, 1}, {1, 2, 4, 2, 2, 0, 1, 1, 2, 0, 0, 1}, {1, 1, 2, 2, 2, 0, 0, 0, 2, 0, 0, 0}, {2, 4, 3, 4, 3, 0, 2, 2, 1, 0, 0, 2}, {1, 3, 4, 3, 4, 0, 3, 3, 0, 1, 1, 3}, extreme}
	return names, set
}

func TestTacticalStudy(t *testing.T) {
	studyDir(t)
	names, set := studyPresets()
	base, extreme := set[0], set[7]
	var jobs []studyJob
	series := func(name string, a, b Tactics, form string, n int) {
		if a.validate() != nil || b.validate() != nil {
			t.Fatal(name)
		}
		for k := 0; k < n; k++ {
			for side := range 2 {
				pair := 80201 + k
				spec := labSpec(pair, side)
				teamAt(&spec, side).FormationID = form
				teamAt(&spec, side).Tactics = setupLab(a)
				teamAt(&spec, 1-side).Tactics = setupLab(b)
				jobs = append(jobs, studyJob{name, pair, side, spec})
			}
		}
	}
	series("base", base, base, "F01", 64)
	for i := range base {
		for v := 0; v <= Max[i]; v++ {
			if v == base[i] {
				continue
			}
			a := base
			a[i] = v
			series(fmt.Sprintf("%s.%d", Key[i], v), a, base, "F01", 32)
		}
		if base[i] != extreme[i] {
			a := extreme
			a[i] = base[i]
			series("minus."+Key[i], a, base, "F01", 64)
		}
	}
	for i := 2; i <= 8; i++ {
		f := fmt.Sprintf("F%02d", i)
		series(f, base, base, f, 32)
	}
	for i := 1; i < len(set); i++ {
		for j := 0; j < i; j++ {
			series(names[i]+"-"+names[j], set[i], set[j], "F01", 64)
		}
	}
	for n := 0; n < 16; n++ {
		a := base
		for bit, idx := range []int{tempo, press, shooting, line} {
			if n&(1<<bit) != 0 {
				a[idx] = 4
			}
		}
		series(fmt.Sprintf("mix.%02d", n), a, base, "F01", 32)
	}
	series("X.F05", extreme, base, "F05", 64)
	runStudy(t, "factor", jobs)
	jobs = nil
	// Out-of-sample players, fitness, skills, seeds and positions. Both arms
	// play both teams to cancel the quality gap. Keep the original shape.
	for pair, g := range lockedStudy(t) {
		for idx := range set {
			for side := range 2 {
				h := g
				teamAt(&h, side).Tactics = setupLab(set[idx])
				teamAt(&h, 1-side).Tactics = setupLab(base)
				jobs = append(jobs, studyJob{names[idx], pair, side, h})
			}
		}
	}
	runStudy(t, "holdout", jobs)
}
func TestInstructionProbe(t *testing.T) {
	studyDir(t)
	var jobs []studyJob
	for k := 0; k < 8; k++ {
		for s := range 2 {
			for _, name := range []string{"none", "route", "transition", "personal", "keeper", "trigger", "rules", "legacy"} {
				g := labSpec(4510+k, s)
				a := teamAt(&g, s)
				inst := domain.DeriveTeamInstructions(a.Tactics)
				switch name {
				case "route":
					inst.InPossession.AttackRoute = "left"
				case "transition":
					inst.Transition.AfterPossessionLost = "counter_press"
					inst.Transition.AfterPossessionWon = "counter"
				case "personal":
					p := domain.DefaultPlayerInstruction()
					p.PlayerID = a.Players[4].PlayerID
					p.ForwardRuns = 4
					p.HoldPosition = 0
					inst.PlayerInstructions = []domain.PlayerInstruction{p}
				case "keeper":
					inst.GoalkeeperDistribution.DistributionTarget = "target_forward"
					inst.GoalkeeperDistribution.DistributionLength = "long"
				case "trigger":
					inst.OutOfPossession.PressingTrigger = "wide_trap"
				case "rules":
					v, minute := 3, 1
					inst.SituationalRules = []domain.SituationalRule{{ID: "early", Name: "early", Enabled: true, Condition: domain.SituationalRuleCondition{MinuteGte: &minute}, Override: domain.SituationalRuleOverride{Tempo: &v}}}
				case "legacy":
					a.Tactics.AttackTempo = 3
				}
				a.TeamInstructions = &inst
				jobs = append(jobs, studyJob{name, k, s, g})
			}
		}
	}
	runStudy(t, "instructions", jobs)
}

// Recreate the exact pre-decision baseline with the same physical integrator.
func studyMatch(s Spec) (*Match, error) {
	if v := os.Getenv("LSL_REFERENCE"); v != "" {
		return NewReplay(s, v)
	}
	return New(s)
}
