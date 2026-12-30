package scorecard_test

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"

	"match-engine/internal/domain"
	"match-engine/internal/pitch"
	"match-engine/internal/scorecard"
)

func makeTeam(side int, level int) domain.TeamSetup {
	tag := []string{"H", "A"}[side]
	src := domain.TeamSetup{
		TeamID:      "team_" + tag,
		Name:        "Team " + tag,
		FormationID: "F01",
		Tactics: domain.TacticalSetup{
			PassingStyle:         2,
			AttackWidth:          2,
			AttackTempo:          2,
			CrossingStrategy:     2,
			ShootingMentality:    2,
			DefensiveLineHeight:  2,
			PressingIntensity:    2,
			DefensiveCompactness: 1,
			TacklingAggression:   1,
		},
	}
	positions := []string{"GK", "DF", "DF", "MF", "MF", "MF", "FW", "FW", "GK", "DF", "MF", "FW", "DF"}
	for i, pos := range positions {
		attrs := map[string]int{}
		for _, k := range []string{"SPD", "ACC", "STA", "CON", "PAS", "VIS", "DRI", "FIN", "SHO", "HEA", "TKL", "DEF", "STR", "SAV", "REF", "CRO"} {
			attrs[k] = level
		}
		p := domain.PlayerSetup{
			PlayerID:   fmt.Sprintf("%s_p%d", tag, i),
			Name:       fmt.Sprintf("%s_%s_%d", tag, pos, i),
			Position:   pos,
			Number:     i + 1,
			Stamina:    100,
			Height:     178,
			Attributes: attrs,
		}
		if i < 8 {
			src.Players = append(src.Players, p)
		} else {
			src.Bench = append(src.Bench, p)
		}
	}
	return src
}

func makeSpec(seed int64, knockout bool) pitch.Spec {
	return pitch.Spec{
		MatchID:  fmt.Sprintf("gemini_match_%d", seed),
		Home:     makeTeam(0, 12),
		Away:     makeTeam(1, 12),
		Knockout: knockout,
		Seed:     seed,
	}
}

// syntheticFinished creates a clean, valid finished pitch.Match at tick 66000 (50m + 5m break)
// with only start, half, second-half start, and end events so each test can append exact events.
func syntheticMatch(t *testing.T, spec pitch.Spec) *pitch.Match {
	t.Helper()
	m, err := pitch.New(spec)
	if err != nil {
		t.Fatalf("pitch.New failed: %v", err)
	}
	// Reset to a clean baseline with start at tick 0
	m.Events = []pitch.Event{
		{Seq: 1, Tick: 0, Stage: pitch.First, Time: 0, Kind: "start", Side: 0, Actor: 6, Other: -1, Text: "上半场开始"},
	}
	m.Teams[0].Stats = pitch.Stats{Possession: 1000}
	m.Teams[1].Stats = pitch.Stats{Possession: 1000}
	m.Score = [2]int{0, 0}
	m.Penalties = [2]int{0, 0}
	m.Result = "regular"
	m.Winner = -1
	m.Stage = pitch.Finished
	m.PriorPhase = pitch.Second
	m.Tick = 66000
	return m
}

func appendEvent(m *pitch.Match, ev pitch.Event) {
	ev.Seq = len(m.Events) + 1
	ev.Score = m.Score
	if ev.Text == "" {
		ev.Text = ev.Kind
	}
	m.Events = append(m.Events, ev)
}

func finishSynthetic(m *pitch.Match) {
	if m.Score[0] > m.Score[1] {
		m.Winner = 0
	} else if m.Score[1] > m.Score[0] {
		m.Winner = 1
	} else if m.Result == "penalties" {
		if m.Penalties[0] > m.Penalties[1] {
			m.Winner = 0
		} else {
			m.Winner = 1
		}
	} else {
		m.Winner = -1
	}
	endTime := 2 * pitch.Half
	if m.Result == "extra_time" || m.Result == "penalties" {
		endTime = 2 * (pitch.Half + pitch.Extra)
	}
	appendEvent(m, pitch.Event{
		Tick:  m.Tick,
		Stage: pitch.Finished,
		Time:  endTime,
		Kind:  "end",
		Side:  m.Winner,
		Actor: -1,
		Other: -1,
		Text:  "比赛结束",
	})
}

func findPlayer(t *testing.T, res *scorecard.Result, id string) *scorecard.Appearance {
	t.Helper()
	for i := range res.Players {
		if res.Players[i].PlayerID == id {
			return &res.Players[i]
		}
	}
	return nil
}

// 1. 正常比赛结束 + 平局 + 上下半场 + 球队与个人统计平衡
func TestGeminiScorecardFullSimulatedMatches(t *testing.T) {
	draws, wins := 0, 0
	for seed := int64(1); seed <= 25; seed++ {
		spec := makeSpec(seed, false)
		m, err := pitch.New(spec)
		if err != nil {
			t.Fatalf("seed %d: New failed: %v", seed, err)
		}
		m.Advance(100000)
		res, err := scorecard.Build(m, spec)
		if err != nil {
			t.Fatalf("seed %d: Build failed on valid finished match: %v", seed, err)
		}
		if res.Resolution != "regular" {
			t.Errorf("seed %d: expected regular resolution, got %q", seed, res.Resolution)
		}
		if res.Score.Home == res.Score.Away {
			draws++
			if res.Winner != "" {
				t.Errorf("seed %d: draw match has winner %q", seed, res.Winner)
			}
		} else {
			wins++
			want := spec.Home.TeamID
			if res.Score.Away > res.Score.Home {
				want = spec.Away.TeamID
			}
			if res.Winner != want {
				t.Errorf("seed %d: winner=%q want=%q", seed, res.Winner, want)
			}
		}
		// Possession sums to 100.00
		ph := res.Stats["possession_home"].(float64)
		pa := res.Stats["possession_away"].(float64)
		if math.Abs((ph+pa)-100.0) > 0.011 {
			t.Errorf("seed %d: possession sum %.2f + %.2f != 100", seed, ph, pa)
		}
		// Unused bench players must not appear
		seen := map[string]bool{}
		for _, a := range res.Players {
			if seen[a.PlayerID] {
				t.Errorf("seed %d: duplicate player %s in scorecard", seed, a.PlayerID)
			}
			seen[a.PlayerID] = true
			if a.Minutes < 0 || a.Played < 0 {
				t.Errorf("seed %d: negative play time for %s: min=%d ticks=%d", seed, a.PlayerID, a.Minutes, a.Played)
			}
		}
		for _, p := range m.Players {
			if p.OnAt < 0 && seen[p.ID] {
				t.Errorf("seed %d: unused bench player %s appeared in scorecard", seed, p.ID)
			}
			if p.OnAt >= 0 && !seen[p.ID] {
				t.Errorf("seed %d: active/played player %s missing from scorecard", seed, p.ID)
			}
		}
	}
	if wins == 0 {
		t.Error("expected at least one decisive regular match")
	}
	t.Logf("25 simulated regular matches passed scorecard.Build: wins=%d draws=%d", wins, draws)
}

// 2. 加时赛与点球大战（验证点球大战不污染常规进球/射门/扑救统计）
func TestGeminiScorecardExtraTimeAndShootout(t *testing.T) {
	foundET, foundPK := 0, 0
	for seed := int64(1); seed <= 80 && (foundET == 0 || foundPK == 0); seed++ {
		spec := makeSpec(seed, true)
		m, err := pitch.New(spec)
		if err != nil {
			t.Fatal(err)
		}
		m.Advance(200000)
		res, err := scorecard.Build(m, spec)
		if err != nil {
			t.Fatalf("knockout seed %d: Build failed: %v", seed, err)
		}
		if res.Winner == "" {
			t.Fatalf("knockout seed %d: missing winner", seed)
		}
		if res.Resolution == "extra_time" {
			foundET++
			if res.Penalties != nil {
				t.Errorf("seed %d: extra_time match should not have penalty_score", seed)
			}
			// Non-subbed, non-dismissed starter should have 70 minutes
			for _, p := range m.Players {
				if p.OnAt == 0 && p.OutAt < 0 {
					a := findPlayer(t, res, p.ID)
					if a == nil || a.Minutes != 70 {
						t.Errorf("seed %d: full extra-time player %s minutes=%v want 70", seed, p.ID, a)
					}
					break
				}
			}
		}
		if res.Resolution == "penalties" {
			foundPK++
			if res.Penalties == nil {
				t.Fatalf("seed %d: shootout missing penalty_score", seed)
			}
			if res.Score.Home != res.Score.Away {
				t.Errorf("seed %d: shootout regular+ET score not level: %+v", seed, res.Score)
			}
			// Verify shootout goals did NOT pollute player Goals or PenaltyGoals
			totalGoals := 0
			totalPenGoals := 0
			for _, a := range res.Players {
				totalGoals += a.Goals + a.OwnGoals
				totalPenGoals += a.PenaltyGoals
			}
			if totalGoals != res.Score.Home+res.Score.Away {
				t.Errorf("seed %d: shootout polluted Goals: sum=%d score=%+v", seed, totalGoals, res.Score)
			}
			// Count in-play penalty goals from events (excluding penalty_result)
			inPlayPK := 0
			for _, e := range m.Events {
				if e.Kind == "penalty" {
					inPlayPK++
				}
			}
			if totalPenGoals > inPlayPK {
				t.Errorf("seed %d: shootout polluted PenaltyGoals: %d > in-play penalties %d", seed, totalPenGoals, inPlayPK)
			}
		}
	}
	if foundET == 0 || foundPK == 0 {
		t.Fatalf("failed to observe both extra_time (%d) and penalties (%d) in 80 knockout seeds", foundET, foundPK)
	}
	t.Logf("observed extra_time=%d penalties=%d", foundET, foundPK)
}

// 3. 乌龙球、助攻归属、补射与扑救后进球、传球/抢断/射门/射正/扑救/门将零封
func TestGeminiScorecardCoreStatsAndCleanSheets(t *testing.T) {
	spec := makeSpec(101, false)
	m := syntheticMatch(t, spec)
	// Home players: 0=GK, 1=DF, 2=DF, 3=MF, 4=MF, 5=MF, 6=FW, 7=FW, 8=bench GK, 9=bench DF
	// Away players: 13=GK, 14=DF, 15=DF, 16=MF, 17=MF, 18=MF, 19=FW, 20=FW

	// Event sequence:
	// (a) H_MF(3) passes to H_FW(6), H_FW(6) shoots, A_GK(13) saves, H_FW(7) receives parry, shoots and scores!
	//     Expected: H_MF(3): Passes=1, PassesWon=1, KeyPasses=1, Assists=0 (rebound cleared assist!)
	//               H_FW(6): Shots=1, ShotsOnTarget=1, Goals=0
	//               A_GK(13): Saves=1, GoalsAgainst=1 (concedes rebound)
	//               H_FW(7): Shots=1, ShotsOnTarget=1, Goals=1
	appendEvent(m, pitch.Event{Tick: 100, Stage: pitch.First, Time: 100, Kind: "pass", Side: 0, Actor: 3, Other: 6})
	m.Teams[0].Stats.Passes++
	appendEvent(m, pitch.Event{Tick: 120, Stage: pitch.First, Time: 120, Kind: "receive", Side: 0, Actor: 6, Other: 3, Flight: "pass"})
	m.Teams[0].Stats.Completed++
	appendEvent(m, pitch.Event{Tick: 140, Stage: pitch.First, Time: 140, Kind: "shot", Side: 0, Actor: 6, Other: -1})
	m.Teams[0].Stats.Shots++
	appendEvent(m, pitch.Event{Tick: 150, Stage: pitch.First, Time: 150, Kind: "save", Side: 1, Actor: 13, Other: 6, Flight: "shot"})
	m.Teams[1].Stats.Saves++
	m.Teams[0].Stats.OnTarget++
	appendEvent(m, pitch.Event{Tick: 170, Stage: pitch.First, Time: 170, Kind: "receive", Side: 0, Actor: 7, Other: 13, Flight: "parry"})
	appendEvent(m, pitch.Event{Tick: 180, Stage: pitch.First, Time: 180, Kind: "shot", Side: 0, Actor: 7, Other: -1})
	m.Teams[0].Stats.Shots++
	m.Score[0]++
	m.Teams[0].Stats.OnTarget++
	appendEvent(m, pitch.Event{Tick: 190, Stage: pitch.First, Time: 190, Kind: "goal", Side: 0, Actor: 7, Other: -1, Flight: "shot"})

	// (b) H_MF(4) crosses to H_FW(6) header -> shot -> goal (Direct assist from cross!)
	appendEvent(m, pitch.Event{Tick: 500, Stage: pitch.First, Time: 500, Kind: "cross", Side: 0, Actor: 4, Other: 6})
	m.Teams[0].Stats.Passes++
	m.Players[6].AerialAttempts = 2
	appendEvent(m, pitch.Event{Tick: 520, Stage: pitch.First, Time: 520, Kind: "header", Side: 0, Actor: 6, Other: 4, Flight: "cross"})
	m.Teams[0].Stats.Completed++
	m.Teams[0].Stats.Headers++
	appendEvent(m, pitch.Event{Tick: 520, Stage: pitch.First, Time: 520, Kind: "shot", Side: 0, Actor: 6, Other: -1})
	m.Teams[0].Stats.Shots++
	m.Score[0]++
	m.Teams[0].Stats.OnTarget++
	appendEvent(m, pitch.Event{Tick: 530, Stage: pitch.First, Time: 530, Kind: "goal", Side: 0, Actor: 6, Other: -1, Flight: "shot"})

	// (c) Own goal by A_DF(14) -> Home scores 3rd goal; A_DF(14) OwnGoals=1, Goals=0, Shots=0
	m.Score[0]++
	appendEvent(m, pitch.Event{Tick: 900, Stage: pitch.First, Time: 900, Kind: "goal", Side: 0, Actor: 14, Other: -1, Flight: "pass"})

	// (d) Tackle & missed tackle: H_DF(1) makes 4 challenges, 3 successful tackles -> 75% accuracy
	m.Players[1].Challenges = 4
	for k := 0; k < 3; k++ {
		appendEvent(m, pitch.Event{Tick: 1200 + k*20, Stage: pitch.First, Time: 1200 + k*20, Kind: "tackle", Side: 0, Actor: 1, Other: 19})
		m.Teams[0].Stats.Tackles++
	}

	// (e) Halftime + substitute Home GK(0) off at 25:00 (tick 30000) for bench GK(8)
	//     Then Away scores at 40:00 (tick 54000, time 48000) against bench GK(8)!
	//     Home GK(0) must have conceded_on_pitch == 0 (clean sheet while on pitch!),
	//     while bench GK(8) has conceded_on_pitch == 1!
	appendEvent(m, pitch.Event{Tick: 30000, Stage: pitch.First, Time: 30000, Kind: "half", Side: -1, Actor: -1, Other: -1})
	m.Players[0].OutAt = 30000
	m.Players[0].Status = "substituted"
	m.Players[0].Slot = -1
	m.Players[8].OnAt = 30000
	m.Players[8].Status = "playing"
	m.Players[8].Slot = 0
	m.Teams[0].Slots[0] = 8
	m.Teams[0].Count = 1
	appendEvent(m, pitch.Event{Tick: 30000, Stage: pitch.Interval, Time: 30000, Kind: "sub", Side: 0, Actor: 8, Other: 0})
	appendEvent(m, pitch.Event{Tick: 36000, Stage: pitch.Second, Time: 30000, Kind: "start", Side: 1, Actor: 19, Other: -1})

	// Non-shot GK claim by H_GK(8) -> must NOT count as Save or ShotsOnTarget!
	appendEvent(m, pitch.Event{Tick: 40000, Stage: pitch.Second, Time: 34000, Kind: "pass", Side: 1, Actor: 16, Other: 19})
	m.Teams[1].Stats.Passes++
	appendEvent(m, pitch.Event{Tick: 40020, Stage: pitch.Second, Time: 34020, Kind: "save", Side: 0, Actor: 8, Other: 16, Flight: "pass"})

	// Away goal at tick 54000 (time 48000)
	appendEvent(m, pitch.Event{Tick: 53980, Stage: pitch.Second, Time: 47980, Kind: "shot", Side: 1, Actor: 19, Other: -1})
	m.Teams[1].Stats.Shots++
	m.Score[1]++
	m.Teams[1].Stats.OnTarget++
	appendEvent(m, pitch.Event{Tick: 54000, Stage: pitch.Second, Time: 48000, Kind: "goal", Side: 1, Actor: 19, Other: -1, Flight: "shot"})

	finishSynthetic(m)

	res, err := scorecard.Build(m, spec)
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	if res.Score != (domain.Score{Home: 3, Away: 1}) {
		t.Fatalf("score=%+v want 3:1", res.Score)
	}

	p3 := findPlayer(t, res, "H_p3")
	if p3.Passes != 1 || p3.PassesWon != 1 || p3.PassAccuracy != 100 || p3.KeyPasses != 1 || p3.Assists != 0 {
		t.Errorf("rebound passer H_p3 wrong: %+v", p3)
	}
	p4 := findPlayer(t, res, "H_p4")
	if p4.Crosses != 1 || p4.CrossesWon != 1 || p4.CrossAccuracy != 100 || p4.KeyPasses != 1 || p4.Assists != 1 {
		t.Errorf("cross assister H_p4 wrong: %+v", p4)
	}
	p6 := findPlayer(t, res, "H_p6")
	if p6.Shots != 2 || p6.ShotsOnTarget != 2 || p6.Goals != 1 || p6.Headers != 2 || p6.HeadersWon != 1 || p6.HeaderAccuracy != 50 {
		t.Errorf("shooter/header H_p6 wrong: %+v", p6)
	}
	p7 := findPlayer(t, res, "H_p7")
	if p7.Shots != 1 || p7.ShotsOnTarget != 1 || p7.Goals != 1 {
		t.Errorf("rebound scorer H_p7 wrong: %+v", p7)
	}
	p14 := findPlayer(t, res, "A_p1")
	if p14.OwnGoals != 1 || p14.Goals != 0 || p14.ShotsOnTarget != 0 {
		t.Errorf("own goal player A_p1 wrong: %+v", p14)
	}
	p1 := findPlayer(t, res, "H_p1")
	if p1.Tackles != 4 || p1.TacklesWon != 3 || p1.TackleAccuracy != 75 {
		t.Errorf("tackler H_p1 wrong: %+v", p1)
	}
	gk0 := findPlayer(t, res, "H_p0")
	gk8 := findPlayer(t, res, "H_p8")
	if gk0.Minutes != 25 || gk0.GoalsAgainst != 0 {
		t.Errorf("starting GK H_p0 should have 25 min & 0 conceded: min=%d conceded=%d", gk0.Minutes, gk0.GoalsAgainst)
	}
	if gk8.Minutes != 25 || gk8.GoalsAgainst != 1 || gk8.Saves != 0 {
		t.Errorf("sub GK H_p8 should have 25 min, 1 conceded, 0 saves (claim!=save): min=%d conceded=%d saves=%d", gk8.Minutes, gk8.GoalsAgainst, gk8.Saves)
	}
	agk := findPlayer(t, res, "A_p0")
	if agk.Saves != 1 || agk.GoalsAgainst != 3 {
		t.Errorf("away GK A_p0 wrong: saves=%d conceded=%d", agk.Saves, agk.GoalsAgainst)
	}
	// Check own goal event flag
	foundOG := false
	for _, ev := range res.Events {
		if ev.OwnGoal {
			foundOG = true
			if ev.PlayerID != "A_p1" || ev.Team != "home" {
				t.Errorf("own goal event wrong attribution: %+v", ev)
			}
		}
	}
	if !foundOG {
		t.Error("expected OwnGoal=true event")
	}
}

// 4. 换人前后出场时间、替补登场后再次离场、红牌离场、伤病离场、未出场替补
func TestGeminiScorecardSubReSubRedInjuryMinutes(t *testing.T) {
	spec := makeSpec(102, false)
	m := syntheticMatch(t, spec)
	// Home: 0..7 starters, 8..12 bench
	// 1) Sub H_p9 in for H_p2 at 10:00 (tick 12000, time 12000)
	// 2) Sub H_p10 in for H_p9 (subbed-on player leaves again!) at 20:00 (tick 24000, time 24000)
	// 3) H_p3 gets red card at 15:00 (tick 18000, time 18000)
	// 4) H_p4 gets injured at 30:00 (tick 42000, time 36000) and leaves without sub
	// 5) Away scores at 35:00 (tick 48000, time 42000) -> H_p2, H_p9, H_p3, H_p4 already off pitch => GoalsAgainst == 0!
	//    H_p10 is ON pitch => GoalsAgainst == 1!
	m.Players[2].OutAt = 12000
	m.Players[2].Status = "substituted"
	m.Players[2].Slot = -1
	m.Players[9].OnAt = 12000
	m.Players[9].OutAt = 24000
	m.Players[9].Status = "substituted"
	m.Players[9].Slot = -1
	m.Players[10].OnAt = 24000
	m.Players[10].Status = "playing"
	m.Players[10].Slot = 2
	m.Teams[0].Slots[2] = 10
	m.Teams[0].Count = 2

	m.Players[3].OutAt = 18000
	m.Players[3].Status = "red"
	m.Players[3].Slot = -1
	m.Teams[0].Slots[3] = -1
	m.Teams[0].Stats.Red = 1

	m.Players[4].OutAt = 42000
	m.Players[4].Status = "injured"
	m.Players[4].Slot = -1
	m.Teams[0].Slots[4] = -1
	m.Teams[0].Stats.Injuries = 1

	appendEvent(m, pitch.Event{Tick: 12000, Stage: pitch.First, Time: 12000, Kind: "sub", Side: 0, Actor: 9, Other: 2})
	appendEvent(m, pitch.Event{Tick: 18000, Stage: pitch.First, Time: 18000, Kind: "red", Side: 0, Actor: 3, Other: -1})
	appendEvent(m, pitch.Event{Tick: 24000, Stage: pitch.First, Time: 24000, Kind: "sub", Side: 0, Actor: 10, Other: 9})
	appendEvent(m, pitch.Event{Tick: 30000, Stage: pitch.First, Time: 30000, Kind: "half", Side: -1, Actor: -1, Other: -1})
	appendEvent(m, pitch.Event{Tick: 36000, Stage: pitch.Second, Time: 30000, Kind: "start", Side: 1, Actor: 19, Other: -1})
	appendEvent(m, pitch.Event{Tick: 42000, Stage: pitch.Second, Time: 36000, Kind: "injury", Side: 0, Actor: 4, Other: -1})

	appendEvent(m, pitch.Event{Tick: 47980, Stage: pitch.Second, Time: 41980, Kind: "shot", Side: 1, Actor: 19, Other: -1})
	m.Teams[1].Stats.Shots++
	m.Score[1]++
	m.Teams[1].Stats.OnTarget++
	appendEvent(m, pitch.Event{Tick: 48000, Stage: pitch.Second, Time: 42000, Kind: "goal", Side: 1, Actor: 19, Other: -1, Flight: "shot"})

	finishSynthetic(m)

	res, err := scorecard.Build(m, spec)
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	check := func(id string, wantMin, wantConceded int) *scorecard.Appearance {
		a := findPlayer(t, res, id)
		if a == nil {
			t.Fatalf("missing player %s", id)
		}
		if a.Minutes != wantMin || a.GoalsAgainst != wantConceded {
			t.Errorf("%s: minutes=%d (want %d), conceded=%d (want %d)", id, a.Minutes, wantMin, a.GoalsAgainst, wantConceded)
		}
		return a
	}
	check("H_p2", 10, 0)
	check("H_p9", 10, 0)  // 10:00 -> 20:00
	check("H_p10", 30, 1) // 20:00 -> 50:00
	redP := check("H_p3", 15, 0)
	if redP.RedCards != 1 {
		t.Errorf("H_p3 red_cards=%d want 1", redP.RedCards)
	}
	injP := check("H_p4", 30, 0)
	if injP.InjurySeverity < 2 || injP.InjuryDays <= 0 || injP.InjuryBodyPart == "" {
		t.Errorf("H_p4 injury diagnosis missing: %+v", injP)
	}
	// Unused bench H_p11, H_p12 must not appear
	if findPlayer(t, res, "H_p11") != nil || findPlayer(t, res, "H_p12") != nil {
		t.Error("unused bench players leaked into scorecard")
	}
}

// 5. [BUG DETECTION] 盘带状态泄漏：球员盘带后被拦截/中场休息，之后再传球却被误记为盘带成功
func TestGeminiScorecardBug_DribbleStateLeakAcrossPossessionLoss(t *testing.T) {
	spec := makeSpec(201, false)
	m := syntheticMatch(t, spec)

	// H_FW(6) dribbles at tick 100
	appendEvent(m, pitch.Event{Tick: 100, Stage: pitch.First, Time: 100, Kind: "dribble", Side: 0, Actor: 6, Other: -1})
	// Possession is lost via throw-in or interception (not tackle/foul!)
	appendEvent(m, pitch.Event{Tick: 120, Stage: pitch.First, Time: 120, Kind: "intercept", Side: 1, Actor: 14, Other: 6, Flight: "pass"})
	m.Teams[1].Stats.Interceptions++
	// Halftime happens
	appendEvent(m, pitch.Event{Tick: 30000, Stage: pitch.First, Time: 30000, Kind: "half", Side: -1, Actor: -1, Other: -1})
	appendEvent(m, pitch.Event{Tick: 36000, Stage: pitch.Second, Time: 30000, Kind: "start", Side: 1, Actor: 19, Other: -1})
	// In the 2nd half (25 minutes later!), H_FW(6) simply makes a pass
	appendEvent(m, pitch.Event{Tick: 40000, Stage: pitch.Second, Time: 34000, Kind: "pass", Side: 0, Actor: 6, Other: 7})
	m.Teams[0].Stats.Passes++

	finishSynthetic(m)

	res, err := scorecard.Build(m, spec)
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	p6 := findPlayer(t, res, "H_p6")
	if p6.Dribbles != 1 {
		t.Fatalf("expected Dribbles=1, got %d", p6.Dribbles)
	}
	// A dribble that ended in interception/halftime MUST NOT be credited as DribblesWon=1
	if p6.DribblesWon != 0 {
		t.Errorf("BUG CONFIRMED: dribble lost to interception & halftime was credited as DribblesWon=%d (want 0) 25 minutes later!", p6.DribblesWon)
	}
}

// 6. [BUG DETECTION] 补时阶段替补登场出场时间为 0（e.Time 被截断在 50:00，忽略 e.Added）
func TestGeminiScorecardBug_AddedTimeSubZeroMinutes(t *testing.T) {
	spec := makeSpec(202, false)
	m := syntheticMatch(t, spec)
	m.Tick = 67800 // 50:00 + 5m break + 90s added time
	m.Players[7].OutAt = 66100
	m.Players[7].Status = "substituted"
	m.Players[7].Slot = -1
	m.Players[11].OnAt = 66100
	m.Players[11].Status = "playing"
	m.Players[11].Slot = 7
	m.Teams[0].Slots[7] = 11
	m.Teams[0].Count = 1

	appendEvent(m, pitch.Event{Tick: 30000, Stage: pitch.First, Time: 30000, Kind: "half", Side: -1, Actor: -1, Other: -1})
	appendEvent(m, pitch.Event{Tick: 36000, Stage: pitch.Second, Time: 30000, Kind: "start", Side: 1, Actor: 19, Other: -1})
	appendEvent(m, pitch.Event{Tick: 66000, Stage: pitch.Second, Time: 60000, Added: 0, Kind: "added", Side: -1, Actor: -1, Other: -1})
	// Sub comes on 5 seconds into added time, plays 85 seconds until tick 67800 (Added=1800)
	appendEvent(m, pitch.Event{Tick: 66100, Stage: pitch.Second, Time: 60000, Added: 100, Kind: "sub", Side: 0, Actor: 11, Other: 7})
	appendEvent(m, pitch.Event{Tick: 67800, Stage: pitch.Finished, Time: 60000, Added: 1800, Kind: "end", Side: -1, Actor: -1, Other: -1, Text: "比赛结束"})

	res, err := scorecard.Build(m, spec)
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	sub := findPlayer(t, res, "H_p11")
	if sub == nil {
		t.Fatal("missing added-time sub H_p11")
	}
	if sub.Played <= 0 || sub.Minutes <= 0 {
		t.Errorf("BUG CONFIRMED: sub who played 85s in added time recorded Played=%d ticks, Minutes=%d (want >0) because Added ticks are ignored", sub.Played, sub.Minutes)
	}
}

// 7. [BUG DETECTION] 弃赛裁决 abandoned：pitch 会生成 Result="abandoned"，但 scorecard.Build 拒绝结算
func TestGeminiScorecardBug_AbandonedMatchRejected(t *testing.T) {
	spec := makeSpec(203, false)
	m := syntheticMatch(t, spec)
	m.Result = "abandoned"
	m.Winner = 1
	appendEvent(m, pitch.Event{Tick: 30000, Stage: pitch.First, Time: 30000, Kind: "half", Side: -1, Actor: -1, Other: -1})
	appendEvent(m, pitch.Event{Tick: 36000, Stage: pitch.Second, Time: 30000, Kind: "start", Side: 1, Actor: 19, Other: -1})
	appendEvent(m, pitch.Event{Tick: m.Tick, Stage: pitch.Finished, Time: 60000, Kind: "end", Side: 1, Actor: -1, Other: -1, Text: "比赛结束"})

	if _, err := scorecard.Build(m, spec); err != nil {
		t.Errorf("BUG CONFIRMED: pitch produces Result=\"abandoned\" (play.go:257, shootout.go:22) but scorecard.Build rejects it: %v", err)
	}
}

// 8. [BUG DETECTION] 赛后评分公式错用增量修正值：帽子戏法 + 2 助攻无法达到 8.0 分
func TestGeminiScorecardBug_RatingFormulaCapsHatTrickBelow8(t *testing.T) {
	spec := makeSpec(204, false)
	m := syntheticMatch(t, spec)
	// H_FW(6) scores 3 goals, 2 assists, 5/5 shots on target
	for k := 0; k < 3; k++ {
		tk := 200 + k*100
		appendEvent(m, pitch.Event{Tick: tk, Stage: pitch.First, Time: tk, Kind: "shot", Side: 0, Actor: 6, Other: -1})
		m.Teams[0].Stats.Shots++
		m.Score[0]++
		m.Teams[0].Stats.OnTarget++
		appendEvent(m, pitch.Event{Tick: tk + 10, Stage: pitch.First, Time: tk + 10, Kind: "goal", Side: 0, Actor: 6, Other: -1, Flight: "shot"})
	}
	for k := 0; k < 2; k++ {
		tk := 600 + k*100
		appendEvent(m, pitch.Event{Tick: tk, Stage: pitch.First, Time: tk, Kind: "pass", Side: 0, Actor: 6, Other: 7})
		m.Teams[0].Stats.Passes++
		appendEvent(m, pitch.Event{Tick: tk + 10, Stage: pitch.First, Time: tk + 10, Kind: "receive", Side: 0, Actor: 7, Other: 6, Flight: "pass"})
		m.Teams[0].Stats.Completed++
		appendEvent(m, pitch.Event{Tick: tk + 20, Stage: pitch.First, Time: tk + 20, Kind: "shot", Side: 0, Actor: 7, Other: -1})
		m.Teams[0].Stats.Shots++
		m.Score[0]++
		m.Teams[0].Stats.OnTarget++
		appendEvent(m, pitch.Event{Tick: tk + 30, Stage: pitch.First, Time: tk + 30, Kind: "goal", Side: 0, Actor: 7, Other: -1, Flight: "shot"})
	}
	appendEvent(m, pitch.Event{Tick: 30000, Stage: pitch.First, Time: 30000, Kind: "half", Side: -1, Actor: -1, Other: -1})
	appendEvent(m, pitch.Event{Tick: 36000, Stage: pitch.Second, Time: 30000, Kind: "start", Side: 1, Actor: 19, Other: -1})
	finishSynthetic(m)

	res, err := scorecard.Build(m, spec)
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	p6 := findPlayer(t, res, "H_p6")
	if p6.Goals != 3 || p6.Assists != 2 {
		t.Fatalf("unexpected stats: %+v", p6)
	}
	if p6.Rating < 8.0 {
		t.Errorf("BUG CONFIRMED: player with 3 goals + 2 assists got Rating=%.1f (expected >= 8.0) because scorecard uses incremental adjustment 6+CalculatePostMatchRating as full rating", p6.Rating)
	}
}

// 9. [BUG DETECTION] 直接任意球射门进球未计入 FreeKicks / FreeKickGoals（shot 分支清空 s.free）
func TestGeminiScorecardBug_DirectFreeKickShot(t *testing.T) {
	spec := makeSpec(205, false)
	m := syntheticMatch(t, spec)
	appendEvent(m, pitch.Event{Tick: 500, Stage: pitch.First, Time: 500, Kind: "shot", Restart: "free", Side: 0, Actor: 6, Other: -1})
	m.Teams[0].Stats.Shots++
	m.Score[0]++
	m.Teams[0].Stats.OnTarget++
	appendEvent(m, pitch.Event{Tick: 510, Stage: pitch.First, Time: 510, Kind: "goal", Side: 0, Actor: 6, Other: -1, Flight: "shot"})
	appendEvent(m, pitch.Event{Tick: 30000, Stage: pitch.First, Time: 30000, Kind: "half", Side: -1, Actor: -1, Other: -1})
	appendEvent(m, pitch.Event{Tick: 36000, Stage: pitch.Second, Time: 30000, Kind: "start", Side: 1, Actor: 19, Other: -1})
	finishSynthetic(m)

	res, err := scorecard.Build(m, spec)
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	p6 := findPlayer(t, res, "H_p6")
	if p6.FreeKicks != 1 || p6.FreeKickGoals != 1 {
		t.Errorf("BUG CONFIRMED: direct free-kick shot goal recorded FreeKicks=%d FreeKickGoals=%d (want 1, 1)", p6.FreeKicks, p6.FreeKickGoals)
	}
}

// 10. [BUG DETECTION] 缺失 sub/red/injury 事件但球员 OutAt >= 0 时 Build 未报错，静默按全场算时间
func TestGeminiScorecardBug_MissingLeaveEventNotDetected(t *testing.T) {
	spec := makeSpec(206, false)
	m := syntheticMatch(t, spec)
	// Player 1 left at tick 10000, but corresponding event was dropped/missing
	m.Players[1].OutAt = 10000
	m.Players[1].Status = "substituted"
	m.Players[1].Slot = -1
	appendEvent(m, pitch.Event{Tick: 30000, Stage: pitch.First, Time: 30000, Kind: "half", Side: -1, Actor: -1, Other: -1})
	appendEvent(m, pitch.Event{Tick: 36000, Stage: pitch.Second, Time: 30000, Kind: "start", Side: 1, Actor: 19, Other: -1})
	finishSynthetic(m)

	res, err := scorecard.Build(m, spec)
	if err == nil {
		p1 := findPlayer(t, res, "H_p1")
		t.Errorf("BUG CONFIRMED: player H_p1 has OutAt=10000 without any sub/red/injury event, yet Build succeeded and gave Minutes=%d!", p1.Minutes)
	}
}

// 11. [BUG DETECTION] 点球大战事件与 m.Penalties 比分不一致未被 scorecard.Build 校验
func TestGeminiScorecardBug_ShootoutEventsNotValidatedAgainstPenaltyScore(t *testing.T) {
	spec := makeSpec(207, true)
	m := syntheticMatch(t, spec)
	m.Result = "penalties"
	m.Penalties = [2]int{4, 3}
	m.PriorPhase = pitch.Shootout
	m.Tick = 92000
	appendEvent(m, pitch.Event{Tick: 30000, Stage: pitch.First, Time: 30000, Kind: "half", Side: -1, Actor: -1, Other: -1})
	appendEvent(m, pitch.Event{Tick: 36000, Stage: pitch.Second, Time: 30000, Kind: "start", Side: 1, Actor: 19, Other: -1})
	appendEvent(m, pitch.Event{Tick: 90000, Stage: pitch.Shootout, Time: 84000, Kind: "shootout", Side: -1, Actor: -1, Other: -1})
	// Zero penalty_result events despite Penalties=[4,3]!
	finishSynthetic(m)

	if _, err := scorecard.Build(m, spec); err == nil {
		t.Errorf("BUG CONFIRMED: Build accepted Penalties=[4,3] with ZERO penalty_result events!")
	}
}

// 12. 异常/篡改/残缺数据校验（验证 Build 的防篡改拦截）
func TestGeminiScorecardRejectsCorruptedArchives(t *testing.T) {
	validPair := func() (*pitch.Match, pitch.Spec) {
		spec := makeSpec(301, false)
		m := syntheticMatch(t, spec)
		appendEvent(m, pitch.Event{Tick: 30000, Stage: pitch.First, Time: 30000, Kind: "half", Side: -1, Actor: -1, Other: -1})
		appendEvent(m, pitch.Event{Tick: 36000, Stage: pitch.Second, Time: 30000, Kind: "start", Side: 1, Actor: 19, Other: -1})
		finishSynthetic(m)
		return m, spec
	}

	t.Run("input_digest_mismatch", func(t *testing.T) {
		m, spec := validPair()
		spec.Seed++
		if _, err := scorecard.Build(m, spec); err == nil {
			t.Error("accepted mismatched spec seed/digest")
		}
	})
	t.Run("unfinished_stage", func(t *testing.T) {
		m, spec := validPair()
		m.Stage = pitch.Second
		if _, err := scorecard.Build(m, spec); err == nil {
			t.Error("accepted unfinished match")
		}
	})
	t.Run("missing_end_event", func(t *testing.T) {
		m, spec := validPair()
		m.Events = m.Events[:len(m.Events)-1]
		if _, err := scorecard.Build(m, spec); err == nil {
			t.Error("accepted match missing end event")
		}
	})
	t.Run("duplicate_seq", func(t *testing.T) {
		m, spec := validPair()
		m.Events[2].Seq = 2
		if _, err := scorecard.Build(m, spec); err == nil {
			t.Error("accepted duplicate event seq")
		}
	})
	t.Run("out_of_order_tick", func(t *testing.T) {
		m, spec := validPair()
		m.Events[2].Tick = 29999
		if _, err := scorecard.Build(m, spec); err == nil {
			t.Error("accepted backwards event tick")
		}
	})
	t.Run("wrong_player_team_attribution", func(t *testing.T) {
		m, spec := validPair()
		m.Events = m.Events[:len(m.Events)-1]
		// Away player (14) attributed to Side 0 on a pass
		appendEvent(m, pitch.Event{Tick: 40000, Stage: pitch.Second, Time: 34000, Kind: "pass", Side: 0, Actor: 14, Other: 15})
		m.Teams[0].Stats.Passes++
		finishSynthetic(m)
		if _, err := scorecard.Build(m, spec); err == nil {
			t.Error("accepted pass with wrong team attribution")
		}
	})
	t.Run("score_mismatch", func(t *testing.T) {
		m, spec := validPair()
		m.Score = [2]int{2, 0}
		if _, err := scorecard.Build(m, spec); err == nil {
			t.Error("accepted score mismatch vs goal events")
		}
	})
	t.Run("knockout_draw_without_winner", func(t *testing.T) {
		spec := makeSpec(302, true)
		m := syntheticMatch(t, spec)
		appendEvent(m, pitch.Event{Tick: 30000, Stage: pitch.First, Time: 30000, Kind: "half", Side: -1, Actor: -1, Other: -1})
		appendEvent(m, pitch.Event{Tick: 36000, Stage: pitch.Second, Time: 30000, Kind: "start", Side: 1, Actor: 19, Other: -1})
		finishSynthetic(m)
		if _, err := scorecard.Build(m, spec); err == nil {
			t.Error("accepted knockout match ending in draw without winner")
		}
	})
}

// 13. Go JSON 输出与 Python 后端消费字段兼容性检查
func TestGeminiScorecardJSONSchemaForPythonConsumer(t *testing.T) {
	spec := makeSpec(401, false)
	m, err := pitch.New(spec)
	if err != nil {
		t.Fatal(err)
	}
	m.Advance(100000)
	res, err := scorecard.Build(m, spec)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	// Fields consumed by MatchSimulator.from_engine_result
	for _, k := range []string{"match_id", "home_team", "away_team", "score", "resolution", "events", "stats", "player_stats"} {
		if _, ok := obj[k]; !ok {
			t.Errorf("missing top-level JSON key %q expected by Python MatchSimulator", k)
		}
	}
	// Check player_stats JSON keys
	players := obj["player_stats"].([]any)
	if len(players) < 16 {
		t.Fatalf("expected >=16 appearances, got %d", len(players))
	}
	first := players[0].(map[string]any)
	for _, k := range []string{
		"player_id", "name", "position", "team", "minutes_played", "conceded_on_pitch",
		"passes", "passes_succ", "pass_accuracy", "tackles", "tackles_succ", "tackle_accuracy",
		"crosses", "crosses_succ", "headers", "headers_succ", "dribbles", "dribbles_succ",
		"shots", "shots_on_target", "saves", "rating", "match_wear",
	} {
		if _, ok := first[k]; !ok {
			t.Errorf("missing player_stats JSON key %q", k)
		}
	}
	// Document known Python consumer mismatch: season_service.py:827/831 reads "player_name" while Go emits "name"
	if _, hasPlayerName := first["player_name"]; hasPlayerName {
		t.Log("player_stats unexpectedly includes player_name")
	} else {
		t.Log("SCHEMA MISMATCH NOTE: Go player_stats emits 'name' (not 'player_name'), while backend season_service.py:827,831 reads ps.get('player_name', '未知')")
	}
	// Document known Python consumer mismatch: scorecard.Result omits 'narratives' and 'match_setup'
	if _, hasNarr := obj["narratives"]; !hasNarr {
		t.Log("SCHEMA NOTE: scorecard.Result omits top-level 'narratives' (events carry per-event 'narrative')")
	}
}
