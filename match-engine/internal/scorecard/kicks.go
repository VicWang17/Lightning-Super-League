package scorecard

import (
	"errors"
	"match-engine/internal/pitch"
)

// The running count is structured data. Never parse localized commentary.
// A legacy replay with no per-kick evidence remains viewable but is not posted.
func verifyKicks(m *pitch.Match) error {
	var attempts, goals [2]int
	started, decided := false, false
	for _, e := range m.Events {
		switch e.Kind {
		case "shootout":
			if started || !m.Knockout || e.Stage != pitch.Shootout || e.Score[0] != e.Score[1] {
				return errors.New("点球决胜开场异常")
			}
			started = true
		case "penalty_result":
			side := (attempts[0] + attempts[1]) % 2
			if decided || !started || e.PenaltyScore == nil || e.Stage != pitch.Shootout || e.Side != side || e.Actor < 0 || e.Actor >= len(m.Players) || m.Players[e.Actor].Side != side || m.Players[e.Actor].Status != "playing" {
				return errors.New("点球决胜顺序或主罚球员异常")
			}
			now := *e.PenaltyScore
			if now[1-side] != goals[1-side] || now[side] < goals[side] || now[side] > goals[side]+1 {
				return errors.New("点球比分跳变")
			}
			attempts[side]++
			goals = now
			if attempts[0] <= 5 || attempts[0] == attempts[1] {
				for i := 0; i < 2; i++ {
					if goals[i] > goals[1-i]+max(0, 5-attempts[1-i]) {
						decided = true
					}
				}
			}
		case "end":
		default:
			if started || e.PenaltyScore != nil {
				return errors.New("点球阶段出现其他事件")
			}
		}
	}
	if attempts != m.Attempts || goals != m.Penalties || decided != (m.Result == "penalties") || started && !decided && m.Result != "abandoned" {
		return errors.New("点球决胜结果与逐球记录不一致")
	}
	return nil
}
