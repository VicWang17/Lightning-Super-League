// Package scorecard reduces an immutable, finished pitch match to league
// accounting data. It has no simulation, database, network or clock.
package scorecard

import (
	"errors"
	"fmt"
	"match-engine/internal/domain"
	"match-engine/internal/engine"
	"match-engine/internal/pitch"
	"math"
	"math/rand/v2"
	"strings"
)

type Event struct {
	domain.MatchEvent
	Tick         int           `json:"tick"`
	Stage        pitch.Stage   `json:"stage"`
	Clock        int           `json:"clock_ticks"`
	Added        int           `json:"added_ticks"`
	Spot         [3]float64    `json:"spot"`
	Kind         string        `json:"kind"`
	PenaltyScore *domain.Score `json:"penalty_score,omitempty"`
	OwnGoal      bool          `json:"own_goal,omitempty"`
}

type Appearance struct {
	domain.PlayerResultStat
	Number       int `json:"number"`
	Minutes      int `json:"minutes_played"`
	Played       int `json:"played_ticks"`
	GoalsAgainst int `json:"conceded_on_pitch"`
	OwnGoals     int `json:"own_goals"`
	PassesWon    int `json:"passes_succ"`
	TacklesWon   int `json:"tackles_succ"`
	CrossesWon   int `json:"crosses_succ"`
	HeadersWon   int `json:"headers_succ"`
	DribblesWon  int `json:"dribbles_succ"`
	Distance     int `json:"distance_m"`
}

type Result struct {
	MatchID     string         `json:"match_id"`
	InputDigest string         `json:"input_digest"`
	Version     string         `json:"simulation"`
	Hz          int            `json:"hz"`
	Tick        int            `json:"tick"`
	HomeTeam    string         `json:"home_team"`
	AwayTeam    string         `json:"away_team"`
	Score       domain.Score   `json:"score"`
	Winner      string         `json:"winner_team_id,omitempty"`
	Resolution  string         `json:"resolution"`
	Penalties   *domain.Score  `json:"penalty_score,omitempty"`
	Events      []Event        `json:"events"`
	Stats       map[string]any `json:"stats"`
	Players     []Appearance   `json:"player_stats"`
}

var sides = [2]string{"home", "away"}
var kinds = map[string]string{
	"start": "KICK_OFF", "half": "HALF_TIME", "end": "FULL_TIME", "yellow": "YELLOW_CARD", "red": "RED_CARD",
	"sub": "SUBSTITUTION", "chip": "LOFTED_PASS", "post": "WOODWORK", "throw": "THROW_IN", "added": "ADDED_TIME",
}

func score(v [2]int) domain.Score { return domain.Score{Home: v[0], Away: v[1]} }
func pct(x, n int) float64 {
	if n <= 0 {
		return 0
	}
	return math.Round(float64(x)*10000/float64(n)) / 100
}

type record struct {
	stats               domain.PlayerMatchStats
	health              domain.PlayerRuntime
	start, end, lost    int
	actualIn, actualOut int
	entered, departed   bool
}
type play struct {
	players                                     []record
	time                                        int
	elapsed, previous                           int
	breakTime                                   bool
	penalty, free, provider, receiver, dribbler int
	goals                                       [2]int
}

func (s *play) endRun(success bool) {
	if s.dribbler >= 0 {
		if success {
			s.players[s.dribbler].stats.DribblesSucc++
		}
		s.dribbler = -1
	}
}

// A single contact may complete a delivery and start a new flight.
// Its two event records must agree on who, when and where.
func validRedirect(m *pitch.Match, i int) bool {
	e := m.Events[i]
	if i+1 >= len(m.Events) || e.Kind != "receive" || e.Actor < 0 || e.Other < 0 || e.Actor == e.Other ||
		m.Players[e.Actor].Side != e.Side || m.Players[e.Other].Side != e.Side {
		return false
	}
	if m.Version == "pitch/8" || m.Version == "pitch/9" || m.Version == "pitch/10" || m.Version == "pitch/11" || m.Version == "pitch/12" || m.Version == "pitch/13" || m.Version == "pitch/14" || m.Version == "pitch/15" || m.Version == "pitch/16" || m.Version == "pitch/17" || m.Version == "pitch/18" || m.Version == "pitch/19" || m.Version == "pitch/20" || m.Version == pitch.Version {
		// A bounce or the added-time announcement can fall in the middle
		// of a delivery. Neither transfers credit to another passer.
		prior := i - 1
		for prior >= 0 && (m.Events[prior].Kind == "bounce" || m.Events[prior].Kind == "added") {
			prior--
		}
		if prior < 0 {
			return false
		}
		pass := m.Events[prior]
		if pass.Kind != e.Flight || pass.Actor != e.Other || pass.Other != e.Actor || pass.Side != e.Side || pass.Stage != e.Stage {
			return false
		}
	}
	next := m.Events[i+1]
	if next.Actor != e.Actor || next.Side != e.Side || next.Tick != e.Tick || next.Stage != e.Stage ||
		next.Spot != e.Spot || next.Restart != "" || next.OneTouch {
		return false
	}
	if next.Kind == "pass" {
		return (m.Version == "pitch/7" || m.Version == "pitch/8" || m.Version == "pitch/9" || m.Version == "pitch/10" || m.Version == "pitch/11" || m.Version == "pitch/12" || m.Version == "pitch/13" || m.Version == "pitch/14" || m.Version == "pitch/15" || m.Version == "pitch/16" || m.Version == "pitch/17" || m.Version == "pitch/18" || m.Version == "pitch/19" || m.Version == "pitch/20" || m.Version == pitch.Version) && e.Flight == "pass" && next.Other >= 0 && next.Other != e.Actor
	}
	return (m.Version == "pitch/8" || m.Version == "pitch/9" || m.Version == "pitch/10" || m.Version == "pitch/11" || m.Version == "pitch/12" || m.Version == "pitch/13" || m.Version == "pitch/14" || m.Version == "pitch/15" || m.Version == "pitch/16" || m.Version == "pitch/17" || m.Version == "pitch/18" || m.Version == "pitch/19" || m.Version == "pitch/20" || m.Version == pitch.Version) && next.Kind == "shot" && next.Other == -1 && (e.Flight == "pass" || e.Flight == "chip" || e.Flight == "cross")
}

// The previous intervention stays on the original player. Only the
// first actual recovery can carry a rebound tag.
func validRebound(m *pitch.Match, i int) bool {
	e := m.Events[i]
	if m.Version != pitch.Version || e.Kind != "receive" || e.OneTouch || e.Actor < 0 || e.Other != -1 || m.Players[e.Actor].Side != e.Side {
		return false
	}
	switch e.Flight {
	case "parry", "deflection", "loose", "post":
	default:
		return false
	}
	return pitch.ReboundSource(m.Events[:i])
}

// A delayed tackle credit needs the original challenge and the actual
// recovery. Ignore only events which cannot establish possession.
func validRegain(m *pitch.Match, i int) bool {
	e := m.Events[i]
	if i+1 >= len(m.Events) {
		return false
	}
	n := m.Events[i+1]
	if n.Kind != "receive" || n.Other != -1 || n.Side != e.Side || n.Stage != e.Stage || n.Tick != e.Tick || n.Spot != e.Spot {
		return false
	}
	for k := i - 1; k >= 0; k-- {
		p := m.Events[k]
		switch p.Kind {
		case "miscontrol", "added", "bounce", "post", "tactics":
			continue
		case "poke":
			return p.Actor == e.Actor && p.Other == e.Other && p.Side == e.Side && p.Stage == e.Stage
		default:
			return false
		}
	}
	return false
}

func Build(m *pitch.Match, input pitch.Spec) (*Result, error) {
	hash, err := input.Digest()
	if err != nil {
		return nil, err
	}
	if m == nil || !pitch.Reportable(m.Version) || m.Stage != pitch.Finished || m.ID != input.MatchID || m.InputDigest != hash {
		return nil, errors.New("未到终场或开球输入与存档不一致")
	}
	if m.Result != "regular" && m.Result != "extra_time" && m.Result != "penalties" && m.Result != "abandoned" {
		return nil, errors.New("未定义的比赛裁决")
	}
	if len(m.Events) < 2 || (len(m.Events) < 4 && m.Result != "abandoned") || m.Events[0].Kind != "start" || m.Events[len(m.Events)-1].Kind != "end" || m.Events[len(m.Events)-1].Tick != m.Tick {
		return nil, errors.New("缺少开球或终场")
	}
	out := Result{MatchID: m.ID, InputDigest: hash, Version: m.Version, Hz: pitch.Hz, Tick: m.Tick, HomeTeam: m.Teams[0].Name, AwayTeam: m.Teams[1].Name, Score: score(m.Score), Resolution: m.Result, Stats: map[string]any{}, Events: make([]Event, 0, len(m.Events))}
	if m.Knockout != input.Knockout || (m.Result == "penalties" || m.Result == "extra_time") && !m.Knockout {
		return nil, errors.New("赛事类型不符")
	}
	if err := verifyPeriods(m); err != nil {
		return nil, err
	}
	if err := verifyKicks(m); err != nil {
		return nil, err
	}
	decide := m.Score
	if m.Result == "penalties" {
		if m.Score[0] != m.Score[1] || m.Penalties[0] == m.Penalties[1] {
			return nil, errors.New("点球结果无效")
		}
		pk := score(m.Penalties)
		out.Penalties = &pk
		decide = m.Penalties
	}
	winner := -1
	if decide[0] > decide[1] {
		winner = 0
	} else if decide[0] < decide[1] {
		winner = 1
	}
	// Preserve a referee's decision separately from the played score.
	// No administrative goals or league points can be inferred here.
	if m.Result == "abandoned" {
		winner = m.Winner
		if winner < 0 || winner > 1 || m.Events[len(m.Events)-1].Side != winner {
			return nil, errors.New("中止比赛缺少明确裁决")
		}
	}
	if m.Winner != winner || winner < 0 && m.Knockout {
		return nil, errors.New("胜者与比分不符")
	}
	if winner >= 0 {
		out.Winner = m.Teams[winner].ID
	}
	s := play{provider: -1, receiver: -1, dribbler: -1, penalty: -1, free: -1}
	for side, t := range []domain.TeamSetup{input.Home, input.Away} {
		if t.TeamID != m.Teams[side].ID || t.Name != m.Teams[side].Name {
			return nil, errors.New("参赛队不符")
		}
		for group, list := range [][]domain.PlayerSetup{t.Players, t.Bench} {
			for _, p := range list {
				i := len(s.players)
				if i >= len(m.Players) || m.Players[i].ID != p.PlayerID || m.Players[i].Side != side || m.Players[i].Number != p.Number || m.Players[i].Position != p.Position || m.Players[i].Name != p.Name || (group == 0) != (m.Players[i].OnAt == 0) {
					return nil, errors.New("参赛球员不符")
				}
				s.players = append(s.players, record{health: domain.PlayerRuntime{PlayerSetup: p}, end: -1, entered: group == 0})
			}
		}
	}
	if len(s.players) != len(m.Players) {
		return nil, errors.New("参赛人数不符")
	}
	prior := 0
	for i, e := range m.Events {
		if e.Seq != i+1 || e.Tick < prior || e.Tick > m.Tick || e.Side < -1 || e.Side > 1 || e.Actor < -1 || e.Actor >= len(m.Players) || e.Other < -1 || e.Other >= len(m.Players) || e.Text == "" {
			return nil, fmt.Errorf("事件 %d 无效", i+1)
		}
		if e.Kind == "poke" || e.Kind == "clearance" || e.Kind == "tackle" && e.Flight == "poke" {
			if (m.Version != "pitch/19" && m.Version != "pitch/20" && m.Version != pitch.Version) || e.Actor < 0 || e.Side < 0 || e.Kind == "clearance" && e.Other != -1 ||
				e.Kind == "poke" && (e.Other < 0 || m.Players[e.Other].Side == e.Side) || e.Kind == "tackle" && !validRegain(m, i) {
				return nil, fmt.Errorf("事件 %d 捅球或解围归属错误", i+1)
			}
		}
		if e.Technique == "rebound" && !validRebound(m, i) {
			return nil, fmt.Errorf("事件 %d 第二点来源错误", i+1)
		}
		if e.OneTouch && !validRedirect(m, i) {
			return nil, errors.New("一脚出球与接球事件不一致")
		}
		prior = e.Tick
		ev, err := s.apply(m, e)
		if err != nil {
			return nil, fmt.Errorf("事件 %d %w", i+1, err)
		}
		if s.goals != e.Score {
			return nil, fmt.Errorf("事件 %d 累计得分不符", i+1)
		}
		out.Events = append(out.Events, ev)
	}
	if s.goals != m.Score {
		return nil, errors.New("进球总数与终场不符")
	}
	for i, p := range m.Players {
		if (p.OnAt >= 0) != s.players[i].entered || (p.OutAt >= 0) != s.players[i].departed || p.OnAt < -1 || p.OutAt < -1 {
			return nil, fmt.Errorf("%s 出场记录不完整", p.Name)
		}
		if p.OnAt < 0 {
			continue
		}
		a, err := s.appearance(p, i, input.Seed)
		if err != nil {
			return nil, err
		}
		out.Players = append(out.Players, a)
	}
	if err := out.summarize(m); err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *play) apply(m *pitch.Match, e pitch.Event) (Event, error) {
	if e.Time < s.time || e.Time > 2*(pitch.Half+pitch.Extra) || e.Added < 0 {
		return Event{}, errors.New("赛钟异常")
	}
	// Only play periods advance elapsed ticks. Interval instructions and
	// shootout kicks count towards neither fitness wear nor playing time.
	if !s.breakTime {
		s.elapsed += e.Tick - s.previous
	}
	s.previous = e.Tick
	switch e.Kind {
	case "half", "shootout":
		s.breakTime = true
	case "start":
		s.breakTime = false
	}
	s.time = e.Time
	ev := Event{Tick: e.Tick, Stage: e.Stage, Clock: e.Time, Added: e.Added, Kind: e.Kind, Spot: e.Spot}
	if e.PenaltyScore != nil {
		pk := score(*e.PenaltyScore)
		ev.PenaltyScore = &pk
	}
	ev.ID = e.Seq
	ev.Minute = float64(e.Time) / (pitch.Hz * 60)
	ev.Narrative = e.Text
	ev.Type = kinds[e.Kind]
	if ev.Type == "" {
		ev.Type = strings.ToUpper(e.Kind)
	}
	ev.Detail = e.Restart
	if e.Side >= 0 {
		ev.Team = sides[e.Side]
	}
	i, j := e.Actor, e.Other
	if i >= 0 {
		p := m.Players[i]
		ev.PlayerID, ev.PlayerName, ev.PlayerNumber = p.ID, p.Name, p.Number
	}
	if j >= 0 {
		p := m.Players[j]
		if p.Side == e.Side {
			ev.Player2ID, ev.Player2Name, ev.Player2Number = p.ID, p.Name, p.Number
		} else {
			ev.OpponentID, ev.OpponentName, ev.OpponentNumber = p.ID, p.Name, p.Number
		}
	}
	switch e.Kind {
	case "post":
		if (m.Version == "pitch/9" || m.Version == "pitch/10" || m.Version == "pitch/11" || m.Version == "pitch/12" || m.Version == "pitch/13" || m.Version == "pitch/14" || m.Version == "pitch/15" || m.Version == "pitch/16" || m.Version == "pitch/17" || m.Version == "pitch/18" || m.Version == "pitch/19" || m.Version == "pitch/20" || m.Version == pitch.Version) && e.Flight == "shot" {
			break
		}
		fallthrough
	case "start", "end", "half", "shootout", "penalty", "throw", "goal_kick", "corner", "offside", "foul", "red", "injury", "intercept", "tackle", "save", "block", "deflection", "miscontrol", "clearance", "poke":
		s.endRun(false)
		s.provider, s.receiver = -1, -1
		s.free, s.penalty = -1, -1
	}
	switch e.Kind {
	case "start", "half", "end", "added", "shootout", "penalty_result", "throw", "goal_kick", "corner", "tactics", "post", "bounce", "penalty":
		sc := score(e.Score)
		if e.Kind == "end" {
			ev.Score = &sc
		}
		return ev, nil
	}
	if i < 0 || e.Side < 0 {
		return ev, errors.New("缺少球员或队伍")
	}
	if m.Players[i].Side != e.Side && e.Kind != "goal" {
		return ev, errors.New("所属球队错误")
	}
	r := &s.players[i]
	if e.Kind != "sub" && (!r.entered || r.departed) {
		return ev, errors.New("事件球员不在场")
	}
	ps := &r.stats
	var second *domain.PlayerMatchStats
	if j >= 0 {
		second = &s.players[j].stats
	}
	switch e.Kind {
	case "pass", "chip", "cross", "shot", "dribble", "receive", "header", "tackle", "save", "intercept", "block", "deflection", "miscontrol", "clearance", "poke":
		// A first-time pass or shot is one physical touch. The next
		// event records the kick, the receipt still credits its supplier.
		if !e.OneTouch && !(e.Kind == "tackle" && e.Flight == "poke") {
			ps.Touches++
		}
	}
	switch e.Kind {
	case "pass", "chip", "cross":
		s.endRun(s.dribbler == i)
		s.provider, s.receiver = -1, -1
		s.free, s.penalty = -1, -1
		ps.Passes++
		if e.Kind == "cross" {
			ps.Crosses++
		}
		if e.Restart == "free" {
			ps.FreeKicks++
			s.free = i
		}
		if m.Players[i].Position == "GK" {
			engine.ApplyMatchWear(&r.health, "keeper_kick", 1)
		}
	case "receive", "header":
		if e.Kind == "receive" && e.Flight == "push" && (m.Version == "pitch/16" || m.Version == "pitch/17" || m.Version == "pitch/18" || m.Version == "pitch/19" || m.Version == "pitch/20" || m.Version == pitch.Version) {
			if j < 0 || s.dribbler != j || m.Players[j].Side != e.Side {
				return ev, errors.New("拨球归属错误")
			}
			// Recovering one's own touch does not erase the original
			// provider. A teammate picking it up cannot earn a pass.
			if i == j {
				break
			}
			s.endRun(false)
		}
		s.provider, s.receiver = -1, -1
		if j >= 0 && i != j {
			if m.Players[j].Side != e.Side {
				if e.Kind == "header" {
					ps.Intercepts++
					second.Turnovers++
				}
			} else if e.Flight == "pass" || e.Flight == "chip" || e.Flight == "cross" {
				second.PassesSucc++
				if e.Flight == "cross" {
					second.CrossesSucc++
				}
				s.provider, s.receiver = j, i
			}
		}
		if e.Kind == "header" {
			ps.HeaderWins++
			engine.ApplyMatchWear(&r.health, "header", 1)
		}
	case "dribble":
		s.endRun(s.dribbler == i)
		ps.Dribbles++
		s.dribbler = i
		engine.ApplyMatchWear(&r.health, "sprint", 1)
	case "shot":
		s.endRun(s.dribbler == i)
		ps.Shots++
		s.free, s.penalty = -1, -1
		if e.Restart == "free" {
			ps.FreeKicks++
			s.free = i
		}
		if e.Restart == "penalty" {
			ps.Penalties++
			s.penalty = i
		}
		if s.receiver == i && s.provider >= 0 {
			s.players[s.provider].stats.KeyPasses++
		}
		engine.ApplyMatchWear(&r.health, "shot", 1)
	case "goal":
		s.goals[e.Side]++
		sc := score(e.Score)
		ev.Score = &sc
		for k, p := range m.Players {
			if p.Side != e.Side && p.OnAt >= 0 && p.OnAt < e.Tick && (p.OutAt < 0 || p.OutAt >= e.Tick) {
				s.players[k].lost++
			}
		}
		if m.Players[i].Side != e.Side {
			ev.OwnGoal = true
			ps.OwnGoals++
		} else {
			ps.Goals++
			if e.Flight == "shot" {
				ps.ShotsOnTarget++
			}
			if s.penalty == i {
				ps.PenaltyGoals++
			}
			if s.free == i {
				ps.FreeKickGoals++
			}
			if s.receiver == i && s.provider >= 0 && e.Flight == "shot" {
				a := m.Players[s.provider]
				s.players[s.provider].stats.Assists++
				ev.Player2ID, ev.Player2Name, ev.Player2Number = a.ID, a.Name, a.Number
			}
		}
		s.provider, s.receiver = -1, -1
		s.penalty, s.free = -1, -1
	case "save":
		if e.Flight == "shot" {
			if second == nil {
				return ev, errors.New("扑救没有射门人")
			}
			ps.Saves++
			second.ShotsOnTarget++
			engine.ApplyMatchWear(&r.health, "keeper_dive", 1)
		} else {
			ev.Type = "KEEPER_CLAIM"
		}
	case "clearance":
		ps.Clearances++
	case "poke":
	// Touch only. A later recovery, if any, carries the tackle credit.
	case "miscontrol":
	// A loose touch does not complete a pass or award an interception.
	case "deflection":
		// Incidental contact is neither a won header nor control of the ball.
	case "intercept", "block":
		ps.Intercepts++
		if e.Kind == "block" {
			ps.Blocks++
		}
		if second != nil && e.Kind != "block" {
			second.Turnovers++
		}
	case "foul", "tackle":
		if second == nil {
			return ev, errors.New("缺少对抗球员")
		}
		s.endRun(false)
		if e.Kind == "tackle" {
			ps.TacklesSucc++
			second.Turnovers++
		} else {
			ps.Fouls++
			second.FoulsDrawn++
		}
		engine.ApplyMatchWear(&r.health, "tackle", 1)
		engine.ApplyMatchWear(&s.players[j].health, "tackled", 1)
	case "yellow":
		ps.YellowCards++
	case "red", "injury":
		status := "injured"
		if e.Kind == "red" {
			ps.RedCards++
			status = "red"
		}
		if m.Players[i].Status != status || m.Players[i].OutAt != e.Tick {
			return ev, errors.New("离场记录不符")
		}
		r.end, r.actualOut, r.departed = e.Time, s.elapsed, true
	case "offside":
		ps.Offsides++
	case "sub":
		if j < 0 || m.Players[j].Side != e.Side || m.Players[i].OnAt != e.Tick || m.Players[j].OutAt != e.Tick {
			return ev, errors.New("换人时刻不符")
		}
		from := &s.players[j]
		if !from.entered || r.entered || (from.departed && m.Players[j].Status != "injured") || (!from.departed && m.Players[j].Status != "substituted") {
			return ev, errors.New("换人次序不符")
		}
		from.end, from.actualOut, from.departed = e.Time, s.elapsed, true
		r.start, r.actualIn, r.entered = e.Time, s.elapsed, true
	default:
		return ev, fmt.Errorf("未知事件 %q", e.Kind)
	}
	return ev, nil
}

func (s *play) appearance(p pitch.Player, i int, seed int64) (Appearance, error) {
	r := &s.players[i]
	ps := r.stats
	if r.end < 0 {
		r.end, r.actualOut = s.time, s.elapsed
	}
	if r.end < r.start || r.actualOut < r.actualIn || (p.OutAt >= 0 && p.OutAt < p.OnAt) {
		return Appearance{}, errors.New("出场时间无效")
	}
	t := r.actualOut - r.actualIn
	seconds := t / pitch.Hz
	minutes := (r.end / (60 * pitch.Hz)) - (r.start / (60 * pitch.Hz))
	// Preserve the official 50/70 minute scale. An added-time-only
	// appearance can still contain whole minutes of play.
	if r.start == r.end {
		minutes = seconds / 60
	}
	ps.Headers = p.AerialAttempts
	ps.Tackles = p.Challenges
	if ps.PassesSucc > ps.Passes || ps.TacklesSucc > ps.Tackles || ps.HeaderWins > ps.Headers || ps.ShotsOnTarget > ps.Shots {
		return Appearance{}, fmt.Errorf("%s 个人统计超出尝试次数 %d/%d %d/%d %d/%d %d/%d", p.Name, ps.PassesSucc, ps.Passes, ps.TacklesSucc, ps.Tackles, ps.HeaderWins, ps.Headers, ps.ShotsOnTarget, ps.Shots)
	}
	for n := 0; n < seconds/60; n++ {
		engine.ApplyMinuteWear(&r.health, 1)
	}
	// The old engine awards event credits before its positional
	// adjustment. Reuse its goal and assist credits, never a rating floor.
	base := 6 + 1.5*float64(ps.Goals) + .7*float64(ps.Assists)
	rating := math.Min(10, math.Max(3, base+engine.CalculatePostMatchRating(&ps, p.Position)))
	line := domain.PlayerResultStat{
		PlayerID: p.ID, Name: p.Name, Position: p.Position, Team: sides[p.Side],
		Goals: ps.Goals, Assists: ps.Assists, Shots: ps.Shots, ShotsOnTarget: ps.ShotsOnTarget,
		Passes: ps.Passes, PassAccuracy: pct(ps.PassesSucc, ps.Passes), KeyPasses: ps.KeyPasses,
		Crosses: ps.Crosses, CrossAccuracy: pct(ps.CrossesSucc, ps.Crosses),
		Dribbles: ps.Dribbles, DribbleAccuracy: pct(ps.DribblesSucc, ps.Dribbles),
		Tackles: ps.Tackles, TackleAccuracy: pct(ps.TacklesSucc, ps.Tackles),
		Interceptions: ps.Intercepts, Clearances: ps.Clearances, Blocks: ps.Blocks, Headers: ps.Headers, HeaderAccuracy: pct(ps.HeaderWins, ps.Headers),
		Saves: ps.Saves, Fouls: ps.Fouls, FoulsDrawn: ps.FoulsDrawn, Offsides: ps.Offsides,
		YellowCards: ps.YellowCards, RedCards: ps.RedCards, FreeKicks: ps.FreeKicks, FreeKickGoals: ps.FreeKickGoals,
		Penalties: ps.Penalties, PenaltyGoals: ps.PenaltyGoals, Turnovers: ps.Turnovers, Touches: ps.Touches,
		Rating: math.Round(rating*10) / 10, MatchWear: r.health.MatchWear,
	}
	if p.Status == "injured" {
		random := rand.New(rand.NewPCG(uint64(seed), uint64(p.OutAt)*64+uint64(i)))
		part, level, days, err := engine.DiagnoseWithdrawal(random, &r.health, "dangerous_foul")
		if err != nil {
			return Appearance{}, err
		}
		line.InjuryBodyPart, line.InjuryName, line.InjurySeverity, line.InjuryDays = part, engine.GetInjuryName(part, level), level, days
	}
	return Appearance{PlayerResultStat: line, Number: p.Number, Minutes: minutes, Played: t, GoalsAgainst: r.lost, OwnGoals: ps.OwnGoals,
		PassesWon: ps.PassesSucc, TacklesWon: ps.TacklesSucc, CrossesWon: ps.CrossesSucc, HeadersWon: ps.HeaderWins, DribblesWon: ps.DribblesSucc, Distance: int(math.Round(p.Metres))}, nil
}

// summarize independently balances the event log and the match counters.
// Team ownership time is counted on possession ticks, including periods
// when only one side had possession, excluding loose balls and stoppages.
func (o *Result) summarize(m *pitch.Match) error {
	var totals [2]pitch.Stats
	var goals [2]int
	duration := m.Teams[0].Stats.Possession + m.Teams[1].Stats.Possession
	if duration <= 0 && m.Result != "abandoned" {
		return errors.New("缺少控球时间")
	}
	for side, name := range sides {
		observed := &totals[side]
		observed.Possession = m.Teams[side].Stats.Possession
		if observed.Possession < 0 {
			return errors.New("控球时间无效")
		}
		attempts, headers, dribbles, dribbled, crosses, crossed := 0, 0, 0, 0, 0, 0
		keys, blocks, drawn, free, freeGoals, penalties, penaltyGoals := 0, 0, 0, 0, 0, 0, 0
		for _, p := range o.Players {
			if p.Team != name {
				continue
			}
			goals[side] += p.Goals
			goals[1-side] += p.OwnGoals
			observed.Passes += p.Passes
			observed.Completed += p.PassesWon
			observed.Interceptions += p.Interceptions
			observed.Tackles += p.TacklesWon
			observed.Clearances += p.Clearances
			observed.Headers += p.HeadersWon
			observed.Shots += p.Shots
			observed.OnTarget += p.ShotsOnTarget
			observed.Saves += p.Saves
			observed.Offside += p.Offsides
			observed.Fouls += p.Fouls
			observed.Yellow += p.YellowCards
			observed.Red += p.RedCards
			if p.InjuryDays > 0 {
				observed.Injuries++
			}
			attempts += p.Tackles
			headers += p.Headers
			dribbles += p.Dribbles
			dribbled += p.DribblesWon
			crosses += p.Crosses
			crossed += p.CrossesWon
			keys += p.KeyPasses
			blocks += p.Blocks
			drawn += p.FoulsDrawn
			free += p.FreeKicks
			freeGoals += p.FreeKickGoals
			penalties += p.Penalties
			penaltyGoals += p.PenaltyGoals
		}
		for _, e := range m.Events {
			if e.Side == side && e.Kind == "corner" {
				observed.Corners++
			}
		}
		if *observed != m.Teams[side].Stats {
			return fmt.Errorf("%s 个人统计合计 %+v 与球队计数 %+v 不符", name, *observed, m.Teams[side].Stats)
		}
		a := observed
		if m.Version == "pitch/19" || m.Version == "pitch/20" || m.Version == pitch.Version {
			o.Stats["clearances_"+name] = a.Clearances
		}
		share := pct(a.Possession, duration)
		if side == 1 && duration > 0 {
			share = math.Round((100-pct(totals[0].Possession, duration))*100) / 100
		}
		for key, value := range map[string]any{
			"possession": share, "shots": a.Shots, "shots_on_target": a.OnTarget,
			"passes": a.Passes, "passes_succ": a.Completed, "pass_accuracy": pct(a.Completed, a.Passes),
			"crosses": crosses, "cross_accuracy": pct(crossed, crosses), "key_passes": keys,
			"dribbles": dribbles, "dribble_accuracy": pct(dribbled, dribbles),
			"tackles": attempts, "tackle_accuracy": pct(a.Tackles, attempts), "tackles_succ": a.Tackles,
			"headers": headers, "header_accuracy": pct(a.Headers, headers), "headers_succ": a.Headers,
			"interceptions": a.Interceptions, "blocks": blocks, "saves": a.Saves, "corners": a.Corners,
			"fouls": a.Fouls, "fouls_drawn": drawn, "offsides": a.Offside, "yellow_cards": a.Yellow,
			"red_cards": a.Red, "injuries": a.Injuries, "free_kicks": free, "free_kick_goals": freeGoals,
			"penalties": penalties, "penalty_goals": penaltyGoals,
		} {
			o.Stats[key+"_"+name] = value
		}
	}
	if goals != m.Score {
		return errors.New("个人进球及乌龙合计与比分不符")
	}
	return nil
}
