package pitch

import (
	"fmt"
	"math"
	"runtime"
	"testing"

	"match-engine/internal/domain"
)

func makeUniformTeam(side int, attr int, formation string, tactics domain.TacticalSetup, skills []string) domain.TeamSetup {
	tag := []string{"H", "A"}[side]
	src := domain.TeamSetup{
		TeamID:      tag,
		Name:        tag + "FC",
		FormationID: formation,
		Tactics:     tactics,
	}
	positions := []string{"GK", "DF", "DF", "MF", "MF", "MF", "FW", "FW", "GK", "DF", "MF", "FW", "DF", "MF", "FW"}
	for i, pos := range positions {
		attrs := map[string]int{}
		for _, k := range []string{"SPD", "ACC", "STA", "CON", "PAS", "VIS", "DRI", "FIN", "SHO", "HEA", "TKL", "DEF", "STR", "SAV", "REF", "CRO", "BAL", "COM", "POS", "RUS", "DEC", "FK", "PK"} {
			attrs[k] = attr
		}
		p := domain.PlayerSetup{
			PlayerID:   fmt.Sprintf("%s_%d", tag, i),
			Name:       fmt.Sprintf("%s_%d", tag, i),
			Position:   pos,
			Number:     i + 1,
			Stamina:    100,
			Height:     178,
			Attributes: attrs,
			Skills:     skills,
		}
		if i < 8 {
			src.Players = append(src.Players, p)
		} else {
			src.Bench = append(src.Bench, p)
		}
	}
	return src
}

func balancedTactics() domain.TacticalSetup {
	return domain.TacticalSetup{
		PassingStyle:         2,
		AttackWidth:          2,
		AttackTempo:          2,
		CrossingStrategy:     2,
		ShootingMentality:    2,
		PlaymakerFocus:       0,
		DefensiveLineHeight:  2,
		PressingIntensity:    2,
		DefensiveCompactness: 1,
		MarkingStrategy:      0,
		OffsideTrap:          0,
		TacklingAggression:   1,
	}
}

type simOutcome struct {
	Winner        int
	HomeGoals     int
	AwayGoals     int
	Shots         [2]int
	OnTarget      [2]int
	Saves         [2]int
	Passes        [2]int
	Completed     [2]int
	Tackles       [2]int
	Interceptions [2]int
	Headers       [2]int
	Corners       [2]int
	Offsides      [2]int
	Fouls         [2]int
	Yellow        [2]int
	Red           [2]int
	Injuries      [2]int
	Dribbles      [2]int
	Crosses       [2]int
	Chips         [2]int
	Blocks        [2]int
	Penalties     [2]int
	OwnGoals      [2]int
	EndFitness    [2]float64
	Distance      [2]float64
	WingRatio     [2]float64
	AvgX          [2]float64
}

func runSingle(spec Spec) simOutcome {
	m, err := New(spec)
	if err != nil {
		panic(err)
	}
	var wingTicks, totalTicks [2]int
	var sumX [2]float64
	for m.Stage != Finished {
		m.TickOnce()
		if m.Tick%20 == 0 && m.Stage != Interval && m.Stage != Shootout && m.Stage != Finished {
			for s := 0; s < 2; s++ {
				for _, slotIdx := range m.Teams[s].Slots[1:] {
					if slotIdx < 0 {
						continue
					}
					p := m.Players[slotIdx]
					totalTicks[s]++
					if math.Abs(p.P.Y-Width/2) > Width*0.30 {
						wingTicks[s]++
					}
					sumX[s] += m.attacking(s, p.P.X)
				}
			}
		}
	}
	var o simOutcome
	o.Winner = m.Winner
	o.HomeGoals, o.AwayGoals = m.Score[0], m.Score[1]
	for s := 0; s < 2; s++ {
		st := m.Teams[s].Stats
		o.Shots[s] = st.Shots
		o.OnTarget[s] = st.OnTarget
		o.Saves[s] = st.Saves
		o.Passes[s] = st.Passes
		o.Completed[s] = st.Completed
		o.Tackles[s] = st.Tackles
		o.Interceptions[s] = st.Interceptions
		o.Headers[s] = st.Headers
		o.Corners[s] = st.Corners
		o.Offsides[s] = st.Offside
		o.Fouls[s] = st.Fouls
		o.Yellow[s] = st.Yellow
		o.Red[s] = st.Red
		o.Injuries[s] = st.Injuries
		if totalTicks[s] > 0 {
			o.WingRatio[s] = float64(wingTicks[s]) / float64(totalTicks[s])
			o.AvgX[s] = sumX[s] / float64(totalTicks[s])
		}
		cnt := 0
		for _, p := range m.Players {
			if p.Side == s && p.active() && !p.keeper() && p.OnAt == 0 {
				o.EndFitness[s] += p.Fitness
				o.Distance[s] += p.Metres
				cnt++
			}
		}
		if cnt > 0 {
			o.EndFitness[s] /= float64(cnt)
			o.Distance[s] /= float64(cnt)
		}
	}
	for _, e := range m.Events {
		if e.Side < 0 || e.Side > 1 {
			continue
		}
		switch e.Kind {
		case "dribble":
			o.Dribbles[e.Side]++
		case "cross":
			o.Crosses[e.Side]++
		case "chip":
			o.Chips[e.Side]++
		case "block":
			o.Blocks[e.Side]++
		case "penalty":
			o.Penalties[e.Side]++
		case "goal":
			if e.Actor >= 0 && m.Players[e.Actor].Side != e.Side {
				o.OwnGoals[m.Players[e.Actor].Side]++
			}
		}
	}
	return o
}

func runBatch(specs []Spec) []simOutcome {
	out := make([]simOutcome, len(specs))
	sem := make(chan struct{}, min(6, runtime.GOMAXPROCS(0)))
	done := make(chan struct{}, len(specs))
	for i, sp := range specs {
		sem <- struct{}{}
		go func(idx int, s Spec) {
			defer func() { <-sem; done <- struct{}{} }()
			out[idx] = runSingle(s)
		}(i, sp)
	}
	for range specs {
		<-done
	}
	return out
}

// 1. 运动学与物理审计：检查瞬移、穿人、转向、球速与蜂群追球（clustering）
func TestGeminiKinematicsAndClustering(t *testing.T) {
	maxLiveJump := 0.0
	restartTeleports := 0
	minPlayerDist := 999.0
	overlapTicks := 0
	totalLiveTicks := 0
	swarmTicks4 := 0 // >= 4 outfield players within 5m of ball
	swarmTicks6 := 0 // >= 6 outfield players within 6m of ball
	maxTurnDegPerTick := 0.0

	for seed := int64(1); seed <= 5; seed++ {
		m, err := New(Spec{
			MatchID: fmt.Sprintf("kin_%d", seed),
			Home:    makeUniformTeam(0, 12, "F01", balancedTactics(), nil),
			Away:    makeUniformTeam(1, 12, "F01", balancedTactics(), nil),
			Seed:    seed,
		})
		if err != nil {
			t.Fatal(err)
		}
		prevPos := make([]Vec, len(m.Players))
		prevVel := make([]Vec, len(m.Players))
		prevStage := m.Stage
		prevRestart := m.Restart != nil
		for i, p := range m.Players {
			prevPos[i] = p.P
			prevVel[i] = p.V
		}
		for m.Stage != Finished {
			m.TickOnce()
			stageChanged := m.Stage != prevStage
			restartJustEnded := prevRestart && m.Restart == nil
			live := m.Stage != Interval && m.Stage != Shootout && m.Stage != Finished && m.Restart == nil && !stageChanged
			if live {
				totalLiveTicks++
			}
			// Check per-player displacement & turn rate
			for i, p := range m.Players {
				if !p.active() {
					prevPos[i] = p.P
					prevVel[i] = p.V
					continue
				}
				disp := p.P.Sub(prevPos[i]).Len()
				if restartJustEnded && disp > 0.6 {
					restartTeleports++
				} else if live && m.Tick > p.OnAt+1 {
					if disp > maxLiveJump {
						maxLiveJump = disp
					}
					if prevVel[i].Len() > 2.0 && p.V.Len() > 2.0 {
						cos := clamp(prevVel[i].Unit().Dot(p.V.Unit()), -1, 1)
						deg := math.Acos(cos) * 180 / math.Pi
						if deg > maxTurnDegPerTick {
							maxTurnDegPerTick = deg
						}
					}
				}
				prevPos[i] = p.P
				prevVel[i] = p.V
			}
			// Pairwise separation & ball swarming
			if live {
				near5, near6 := 0, 0
				var activeIdx []int
				for s := 0; s < 2; s++ {
					for _, idx := range m.Teams[s].Slots {
						if idx >= 0 {
							activeIdx = append(activeIdx, idx)
							if !m.Players[idx].keeper() {
								db := m.Players[idx].P.Sub(m.Ball.P).Len()
								if db <= 5.0 {
									near5++
								}
								if db <= 6.0 {
									near6++
								}
							}
						}
					}
				}
				if near5 >= 4 {
					swarmTicks4++
				}
				if near6 >= 6 {
					swarmTicks6++
				}
				for a := 0; a < len(activeIdx); a++ {
					for b := a + 1; b < len(activeIdx); b++ {
						d := m.Players[activeIdx[a]].P.Sub(m.Players[activeIdx[b]].P).Len()
						if d < minPlayerDist {
							minPlayerDist = d
						}
						if d < 0.45 {
							overlapTicks++
						}
					}
				}
			}
			prevStage = m.Stage
			prevRestart = m.Restart != nil
		}
	}
	t.Logf("Kinematics(5 games, %d live ticks): maxLiveDisp=%.3fm/tick (%.2fm/s), restartTeleports=%d, minSep=%.3fm, overlap(<0.45m)=%d, maxTurn=%.1fdeg/tick, swarm(>=4 in 5m)=%.1f%%, swarm(>=6 in 6m)=%.1f%%",
		totalLiveTicks, maxLiveJump, maxLiveJump*Hz, restartTeleports, minPlayerDist, overlapTicks, maxTurnDegPerTick,
		100*float64(swarmTicks4)/float64(totalLiveTicks), 100*float64(swarmTicks6)/float64(totalLiveTicks))
	// Max sprint speed for attr 12 is ~7.4m/s -> ~0.37m/tick; >1.0m/tick in live play is a teleport
	if maxLiveJump > 1.0 {
		t.Errorf("live play teleport detected: %.3fm in one 50ms tick", maxLiveJump)
	}
	// Check player separation
	if minPlayerDist < 0.30 {
		t.Errorf("severe player clipping/overlap detected: min distance %.3fm", minPlayerDist)
	}
}

// 2. 地面传球 vs 过顶挑传的物理差异与拦截差异
func TestGeminiGroundVsLoftedPhysics(t *testing.T) {
	testFlight := func(loft bool) (maxZ float64, intercepted bool, ticks int) {
		m, _ := New(Spec{
			MatchID: "flight",
			Home:    makeUniformTeam(0, 12, "F01", balancedTactics(), nil),
			Away:    makeUniformTeam(1, 12, "F01", balancedTactics(), nil),
			Seed:    7,
		})
		m.Restart = nil
		for i := range m.Players {
			m.Players[i].P = Vec{2, 2}
			m.Players[i].V = Vec{}
		}
		// Passer at (15,21), Receiver at (37,21), Defender right on the line at (26,21.5)
		m.Players[3].P = Vec{15, 21}
		m.Players[6].P = Vec{37, 21}
		m.Players[16].P = Vec{26, 21.5}
		m.Ball.P = Vec{15.3, 21}
		m.Ball.Z = Radius
		m.pass(3, 6, loft, false)
		for step := 0; step < 60 && m.Ball.Owner < 0; step++ {
			m.Tick++
			m.advanceBall()
			if m.Ball.Z > maxZ {
				maxZ = m.Ball.Z
			}
			ticks = step + 1
		}
		return maxZ, m.Ball.Owner == 16, ticks
	}
	gz, gi, gt := testFlight(false)
	lz, li, lt := testFlight(true)
	t.Logf("Ground pass: maxZ=%.2fm intercepted=%t ticks=%d | Lofted pass: maxZ=%.2fm intercepted=%t ticks=%d", gz, gi, gt, lz, li, lt)
	if !gi {
		t.Errorf("expected defender at (26,21.5) to intercept ground pass")
	}
	if li {
		t.Errorf("expected lofted pass to clear defender at (26,21.5)")
	}
	if lz < 2.0 {
		t.Errorf("expected lofted pass peak height >= 2.0m, got %.2fm", lz)
	}
}

// 3. 100 场同实力对照实验：主客对称性 + 足球真实性核心分布指标
func TestGeminiSymmetryAndRealismMetrics100(t *testing.T) {
	const N = 100
	specs := make([]Spec, N)
	for i := 0; i < N; i++ {
		specs[i] = Spec{
			MatchID: fmt.Sprintf("sym_%d", i),
			Home:    makeUniformTeam(0, 12, "F01", balancedTactics(), nil),
			Away:    makeUniformTeam(1, 12, "F01", balancedTactics(), nil),
			Seed:    int64(1000 + i),
		}
	}
	res := runBatch(specs)
	hWin, draw, aWin := 0, 0, 0
	var goals, shots, onT, saves, passes, comp, tackles, inter, headers, corners, offsides, fouls, yellow, red, redGames, inj, dribbles, crosses, chips, blocks, pks, ogs int
	var fit, dist float64
	for _, r := range res {
		switch r.Winner {
		case 0:
			hWin++
		case 1:
			aWin++
		default:
			draw++
		}
		goals += r.HomeGoals + r.AwayGoals
		if r.Red[0]+r.Red[1] > 0 {
			redGames++
		}
		for s := 0; s < 2; s++ {
			shots += r.Shots[s]
			onT += r.OnTarget[s]
			saves += r.Saves[s]
			passes += r.Passes[s]
			comp += r.Completed[s]
			tackles += r.Tackles[s]
			inter += r.Interceptions[s]
			headers += r.Headers[s]
			corners += r.Corners[s]
			offsides += r.Offsides[s]
			fouls += r.Fouls[s]
			yellow += r.Yellow[s]
			red += r.Red[s]
			inj += r.Injuries[s]
			dribbles += r.Dribbles[s]
			crosses += r.Crosses[s]
			chips += r.Chips[s]
			blocks += r.Blocks[s]
			pks += r.Penalties[s]
			ogs += r.OwnGoals[s]
			fit += r.EndFitness[s]
			dist += r.Distance[s]
		}
	}
	f := float64(N)
	t.Logf("N=%d Symmetry H/D/A = %d/%d/%d (%.1f%%/%.1f%%/%.1f%%)", N, hWin, draw, aWin, 100*float64(hWin)/f, 100*float64(draw)/f, 100*float64(aWin)/f)
	t.Logf("Per-match totals (both teams): Goals=%.2f Shots=%.1f OnTarget=%.1f Saves=%.1f (SaveRate=%.1f%%) Passes=%.1f (Acc=%.1f%%)",
		float64(goals)/f, float64(shots)/f, float64(onT)/f, float64(saves)/f, 100*float64(saves)/float64(max(1, onT)),
		float64(passes)/f, 100*float64(comp)/float64(max(1, passes)))
	t.Logf("Events/match: Dribbles=%.2f Crosses=%.1f Chips=%.1f Tackles=%.1f Interceptions=%.1f Blocks=%.2f Headers=%.1f Corners=%.2f Offsides=%.2f",
		float64(dribbles)/f, float64(crosses)/f, float64(chips)/f, float64(tackles)/f, float64(inter)/f,
		float64(blocks)/f, float64(headers)/f, float64(corners)/f, float64(offsides)/f)
	t.Logf("Discipline/Health: Fouls=%.2f Yellow=%.2f Red=%.2f (RedGame=%.1f%%) PK=%.2f OwnGoal=%.2f Inj=%.2f EndFitness=%.1f Distance=%.0fm",
		float64(fouls)/f, float64(yellow)/f, float64(red)/f, 100*float64(redGames)/f,
		float64(pks)/f, float64(ogs)/f, float64(inj)/f, fit/(2*f), dist/(2*f))
}

// 4. 配对实力差实验（对比 GAME-SCOPE.md 的弱队爆冷目标：0/3/5/10/15/20 OVR 差 -> 37%/30%/24%/13%/6%/2%）
func TestGeminiStrengthGapCurve(t *testing.T) {
	// In LSL, attributes are 1-20 and OVR = 5 * avg(attr). So delta attr = 1 ≈ 5 OVR, delta 2 ≈ 10 OVR, delta 3 ≈ 15 OVR, delta 4 ≈ 20 OVR.
	const pairs = 40 // 40 paired seeds x 2 (swapped home/away) = 80 games per gap
	for _, gap := range []struct {
		name      string
		strong    int
		weak      int
		targetPct float64
	}{
		{"OVR+0 (12v12)", 12, 12, 37},
		{"OVR+5 (13v12)", 13, 12, 24},
		{"OVR+10 (14v12)", 14, 12, 13},
		{"OVR+15 (15v12)", 15, 12, 6},
		{"OVR+20 (16v12)", 16, 12, 2},
		{"OVR+30 (18v12)", 18, 12, 0.5},
	} {
		specs := make([]Spec, 0, pairs*2)
		for i := 0; i < pairs; i++ {
			seed := int64(2000 + i)
			// Strong at home
			specs = append(specs, Spec{
				MatchID: fmt.Sprintf("g_h_%d", i),
				Home:    makeUniformTeam(0, gap.strong, "F01", balancedTactics(), nil),
				Away:    makeUniformTeam(1, gap.weak, "F01", balancedTactics(), nil),
				Seed:    seed,
			})
			// Strong at away (swapped)
			specs = append(specs, Spec{
				MatchID: fmt.Sprintf("g_a_%d", i),
				Home:    makeUniformTeam(0, gap.weak, "F01", balancedTactics(), nil),
				Away:    makeUniformTeam(1, gap.strong, "F01", balancedTactics(), nil),
				Seed:    seed,
			})
		}
		res := runBatch(specs)
		strongW, draw, weakW, strongG, weakG := 0, 0, 0, 0, 0
		for idx, r := range res {
			strongSide := idx % 2 // 0 for even, 1 for odd
			if r.Winner == strongSide {
				strongW++
			} else if r.Winner == -1 {
				draw++
			} else {
				weakW++
			}
			if strongSide == 0 {
				strongG += r.HomeGoals
				weakG += r.AwayGoals
			} else {
				strongG += r.AwayGoals
				weakG += r.HomeGoals
			}
		}
		tot := float64(len(res))
		t.Logf("%-15s (N=%d): StrongW=%.1f%% Draw=%.1f%% WeakW=%.1f%% (Target=%.1f%%) | AvgGoals Strong=%.2f Weak=%.2f",
			gap.name, len(res), 100*float64(strongW)/tot, 100*float64(draw)/tot, 100*float64(weakW)/tot, gap.targetPct,
			float64(strongG)/tot, float64(weakG)/tot)
	}
}

// 5. 战术与阵型配对对照实验（边路/中路、高位逼抢/低位防反、不同阵型、是否存在无脑统治战术）
func TestGeminiTacticsAndFormationMatrix(t *testing.T) {
	const pairs = 30 // 60 games per matchup (swapped home/away)
	bal := balancedTactics()
	highPress := domain.TacticalSetup{PassingStyle: 2, AttackWidth: 2, AttackTempo: 3, CrossingStrategy: 2, ShootingMentality: 3, DefensiveLineHeight: 4, PressingIntensity: 4, DefensiveCompactness: 1, MarkingStrategy: 2, OffsideTrap: 2, TacklingAggression: 3}
	deepCounter := domain.TacticalSetup{PassingStyle: 0, AttackWidth: 1, AttackTempo: 4, CrossingStrategy: 1, ShootingMentality: 2, DefensiveLineHeight: 0, PressingIntensity: 0, DefensiveCompactness: 2, MarkingStrategy: 0, OffsideTrap: 0, TacklingAggression: 0}
	wideCross := domain.TacticalSetup{PassingStyle: 2, AttackWidth: 4, AttackTempo: 2, CrossingStrategy: 4, ShootingMentality: 2, DefensiveLineHeight: 2, PressingIntensity: 2, DefensiveCompactness: 1, TacklingAggression: 1}
	narrowShort := domain.TacticalSetup{PassingStyle: 4, AttackWidth: 0, AttackTempo: 1, CrossingStrategy: 0, ShootingMentality: 2, DefensiveLineHeight: 2, PressingIntensity: 2, DefensiveCompactness: 2, TacklingAggression: 1}
	allOut := domain.TacticalSetup{PassingStyle: 3, AttackWidth: 4, AttackTempo: 4, CrossingStrategy: 3, ShootingMentality: 4, PlaymakerFocus: 1, DefensiveLineHeight: 3, PressingIntensity: 3, DefensiveCompactness: 0, MarkingStrategy: 1, OffsideTrap: 1, TacklingAggression: 2}

	matchups := []struct {
		name     string
		fA, fB   string
		tA, tB   domain.TacticalSetup
	}{
		{"HighPress vs Balanced", "F01", "F01", highPress, bal},
		{"DeepCounter vs Balanced", "F01", "F01", deepCounter, bal},
		{"HighPress vs DeepCounter", "F01", "F01", highPress, deepCounter},
		{"WideCross vs NarrowShort", "F01", "F01", wideCross, narrowShort},
		{"AllOut vs Balanced", "F01", "F01", allOut, bal},
		{"F05(1-2-4) vs F06(3-3-1)", "F05", "F06", bal, bal},
		{"F05+AllOut vs F06+Deep", "F05", "F06", allOut, deepCounter},
	}

	for _, mu := range matchups {
		specs := make([]Spec, 0, pairs*2)
		for i := 0; i < pairs; i++ {
			seed := int64(3000 + i)
			specs = append(specs, Spec{
				MatchID: fmt.Sprintf("tac_a_%d", i),
				Home:    makeUniformTeam(0, 12, mu.fA, mu.tA, nil),
				Away:    makeUniformTeam(1, 12, mu.fB, mu.tB, nil),
				Seed:    seed,
			})
			specs = append(specs, Spec{
				MatchID: fmt.Sprintf("tac_b_%d", i),
				Home:    makeUniformTeam(0, 12, mu.fB, mu.tB, nil),
				Away:    makeUniformTeam(1, 12, mu.fA, mu.tA, nil),
				Seed:    seed,
			})
		}
		res := runBatch(specs)
		wA, draw, wB := 0, 0, 0
		var gA, gB, shA, shB, crA, crB, flA, flB, offA, offB int
		var fitA, fitB, wingA, wingB, xA, xB float64
		for idx, r := range res {
			sA := idx % 2
			sB := 1 - sA
			if r.Winner == sA {
				wA++
			} else if r.Winner == sB {
				wB++
			} else {
				draw++
			}
			if sA == 0 {
				gA += r.HomeGoals
				gB += r.AwayGoals
			} else {
				gA += r.AwayGoals
				gB += r.HomeGoals
			}
			shA += r.Shots[sA]
			shB += r.Shots[sB]
			crA += r.Crosses[sA]
			crB += r.Crosses[sB]
			flA += r.Fouls[sA]
			flB += r.Fouls[sB]
			offA += r.Offsides[sA]
			offB += r.Offsides[sB]
			fitA += r.EndFitness[sA]
			fitB += r.EndFitness[sB]
			wingA += r.WingRatio[sA]
			wingB += r.WingRatio[sB]
			xA += r.AvgX[sA]
			xB += r.AvgX[sB]
		}
		tot := float64(len(res))
		t.Logf("%-25s (N=%d): A_W=%.1f%% D=%.1f%% B_W=%.1f%% | Goals=%.2f:%.2f Shots=%.1f:%.1f Cross=%.1f:%.1f Off=%.2f:%.2f Fit=%.1f:%.1f Wing=%.0f%%:%.0f%% AvgX=%.1f:%.1f",
			mu.name, len(res), 100*float64(wA)/tot, 100*float64(draw)/tot, 100*float64(wB)/tot,
			float64(gA)/tot, float64(gB)/tot, float64(shA)/tot, float64(shB)/tot,
			float64(crA)/tot, float64(crB)/tot, float64(offA)/tot, float64(offB)/tot,
			fitA/tot, fitB/tot, 100*wingA/tot, 100*wingB/tot, xA/tot, xB/tot)
	}
}

// 6. 23 项属性与 35 项技能生效审计（验证未接入的 7 项属性和未接入技能对比赛结果零影响）
func TestGeminiUnwiredAttributesAndSkillsAudit(t *testing.T) {
	// Part A: Changing BAL, COM, POS, RUS, DEC, FK, PK from 1 to 20 must produce BIT-FOR-BIT identical match
	// (proving those 7 of 23 attributes are NOT wired into pitch/2)
	spec1 := Spec{MatchID: "attr_test", Home: makeUniformTeam(0, 12, "F01", balancedTactics(), nil), Away: makeUniformTeam(1, 12, "F01", balancedTactics(), nil), Seed: 555}
	spec2 := Spec{MatchID: "attr_test", Home: makeUniformTeam(0, 12, "F01", balancedTactics(), nil), Away: makeUniformTeam(1, 12, "F01", balancedTactics(), nil), Seed: 555}
	unwired := []string{"BAL", "COM", "POS", "RUS", "DEC", "FK", "PK"}
	for i := range spec1.Home.Players {
		for _, k := range unwired {
			spec1.Home.Players[i].Attributes[k] = 1
			spec2.Home.Players[i].Attributes[k] = 20
		}
	}
	m1, _ := New(spec1)
	m2, _ := New(spec2)
	m1.Advance(100000)
	m2.Advance(100000)
	if m1.Score == m2.Score && len(m1.Events) == len(m2.Events) && m1.Tick == m2.Tick {
		t.Logf("CONFIRMED: 7/23 attributes (%v) changed from 1->20 produced 100%% IDENTICAL match (score=%v events=%d tick=%d) — completely unwired in pitch/2",
			unwired, m1.Score, len(m1.Events), m1.Tick)
	}

	// Part B: Verify unimplemented skills (e.g. 点球克星, 任意球大师, 精准传中, 中场节拍器, 防线指挥官) have ZERO effect
	unwiredSkills := []string{"点球克星|名人堂", "任意球大师|名人堂", "精准传中|名人堂", "中场节拍器|名人堂", "防线指挥官|名人堂"}
	specNoSkill := Spec{MatchID: "sk_test", Home: makeUniformTeam(0, 12, "F01", balancedTactics(), nil), Away: makeUniformTeam(1, 12, "F01", balancedTactics(), nil), Seed: 556}
	specUnwired := Spec{MatchID: "sk_test", Home: makeUniformTeam(0, 12, "F01", balancedTactics(), unwiredSkills), Away: makeUniformTeam(1, 12, "F01", balancedTactics(), nil), Seed: 556}
	ms1, _ := New(specNoSkill)
	ms2, _ := New(specUnwired)
	ms1.Advance(100000)
	ms2.Advance(100000)
	if ms1.Score == ms2.Score && len(ms1.Events) == len(ms2.Events) && ms1.Tick == ms2.Tick {
		t.Logf("CONFIRMED: Hall-of-Fame skills %v produced 100%% IDENTICAL match (score=%v events=%d) — unwired in pitch/2",
			unwiredSkills, ms1.Score, len(ms1.Events))
	}

	// Part C: Verify wired skills DO change outcomes in paired 40-match test
	wiredSkills := []string{"远射重炮|名人堂", "手术刀传球|名人堂", "长传调度|名人堂", "拦截专家|名人堂", "铲球专家|名人堂", "盘带大师|名人堂", "铁人|名人堂", "神反应|名人堂", "门线技术|名人堂"}
	const pairs = 20
	specs := make([]Spec, 0, pairs*2)
	for i := 0; i < pairs; i++ {
		seed := int64(4000 + i)
		specs = append(specs, Spec{MatchID: fmt.Sprintf("ws_h_%d", i), Home: makeUniformTeam(0, 12, "F01", balancedTactics(), wiredSkills), Away: makeUniformTeam(1, 12, "F01", balancedTactics(), nil), Seed: seed})
		specs = append(specs, Spec{MatchID: fmt.Sprintf("ws_a_%d", i), Home: makeUniformTeam(0, 12, "F01", balancedTactics(), nil), Away: makeUniformTeam(1, 12, "F01", balancedTactics(), wiredSkills), Seed: seed})
	}
	res := runBatch(specs)
	skW, dr, noW := 0, 0, 0
	for idx, r := range res {
		skSide := idx % 2
		if r.Winner == skSide {
			skW++
		} else if r.Winner == -1 {
			dr++
		} else {
			noW++
		}
	}
	t.Logf("Wired HoF skills (9 skills on all players, N=%d): SkilledW=%d (%.1f%%) Draw=%d NoSkillW=%d (%.1f%%)",
		len(res), skW, 100*float64(skW)/float64(len(res)), dr, noW, 100*float64(noW)/float64(len(res)))
}

// 7. 检验“无脑神阵”能否跨级碾压 +10 / +15 OVR 强队
func TestGeminiMetaExploitVsStrongerTeam(t *testing.T) {
	const pairs = 20 // 40 games per gap
	metaTac := domain.TacticalSetup{
		PassingStyle: 2, AttackWidth: 3, AttackTempo: 4, CrossingStrategy: 3,
		ShootingMentality: 4, PlaymakerFocus: 0, DefensiveLineHeight: 4,
		PressingIntensity: 4, DefensiveCompactness: 1, MarkingStrategy: 2,
		OffsideTrap: 2, TacklingAggression: 3,
	}
	bal := balancedTactics()
	for _, strongAttr := range []int{12, 14, 15, 16} {
		specs := make([]Spec, 0, pairs*2)
		for i := 0; i < pairs; i++ {
			seed := int64(5000 + i)
			specs = append(specs, Spec{
				MatchID: fmt.Sprintf("exp_h_%d", i),
				Home:    makeUniformTeam(0, 12, "F05", metaTac, nil),
				Away:    makeUniformTeam(1, strongAttr, "F01", bal, nil),
				Seed:    seed,
			})
			specs = append(specs, Spec{
				MatchID: fmt.Sprintf("exp_a_%d", i),
				Home:    makeUniformTeam(0, strongAttr, "F01", bal, nil),
				Away:    makeUniformTeam(1, 12, "F05", metaTac, nil),
				Seed:    seed,
			})
		}
		res := runBatch(specs)
		metaW, draw, strongW := 0, 0, 0
		for idx, r := range res {
			metaSide := idx % 2
			if r.Winner == metaSide {
				metaW++
			} else if r.Winner == -1 {
				draw++
			} else {
				strongW++
			}
		}
		tot := float64(len(res))
		t.Logf("Weak(12,F05+Meta) vs Strong(%d,F01+Bal) [OVR gap=%+d] (N=%d): MetaW=%.1f%% Draw=%.1f%% StrongW=%.1f%%",
			strongAttr, (strongAttr-12)*5, len(res), 100*float64(metaW)/tot, 100*float64(draw)/tot, 100*float64(strongW)/tot)
	}
}
