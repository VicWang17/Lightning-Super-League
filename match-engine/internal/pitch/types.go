// Package pitch owns the continuous, deterministic simulation. It depends on
// game input types, never on the renderer, HTTP, storage or a system clock.
package pitch

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"match-engine/internal/domain"
	"math"
)

// SI units. X axis runs goal to goal. Ball height is measured at its centre.
const (
	Version  = "pitch/21"
	Hz       = 20
	Step     = 1.0 / Hz
	Length   = 64.0
	Width    = 42.0
	Radius   = .11
	GoalSpan = 5.5
	Bar      = 2.12
	Half     = 25 * 60 * Hz
	Break    = 5 * 60 * Hz
	Extra    = 10 * 60 * Hz
	Cooldown = 5 * 60 * Hz
	NoPlayer = -1
)

type Stage string

const (
	First    Stage = "first"
	Interval Stage = "interval"
	Second   Stage = "second"
	ExtraA   Stage = "extra_first"
	ExtraB   Stage = "extra_second"
	Shootout Stage = "shootout"
	Finished Stage = "finished"
)

// Reportable versions include completed, digest-bound archives.
func Reportable(v string) bool {
	return v == Version || v == "pitch/20" || v == "pitch/19" || v == "pitch/18" || v == "pitch/17" || v == "pitch/16" || v == "pitch/15" || v == "pitch/14" || v == "pitch/13" || v == "pitch/12" || v == "pitch/11" || v == "pitch/10" || v == "pitch/9" || v == "pitch/8" || v == "pitch/7" || v == "pitch/6" || v == "pitch/5" || v == "pitch/4" || v == "pitch/3" || v == "pitch/2"
}

func (m *Match) layers() bool   { return m.Version == Version }
func (m *Match) regroups() bool { return m.Version == "pitch/20" || m.Version == Version }
func (m *Match) readsContest() bool {
	return m.Version == "pitch/19" || m.Version == "pitch/20" || m.Version == Version
}
func (m *Match) readsCarry() bool  { return m.readsContest() || m.Version == "pitch/18" }
func (m *Match) readsStride() bool { return m.readsCarry() || m.Version == "pitch/17" }
func (m *Match) readsSpace() bool {
	return m.Version == "pitch/16" || m.Version == "pitch/17" || m.Version == "pitch/18" || m.Version == "pitch/19" || m.Version == "pitch/20" || m.Version == Version
}
func (m *Match) readsRelay() bool { return m.readsSpace() || m.Version == "pitch/15" }
func (m *Match) readsFinal() bool { return m.readsRelay() || m.Version == "pitch/14" }
func (m *Match) readsBreak() bool { return m.readsFinal() || m.Version == "pitch/13" }
func (m *Match) readsLines() bool { return m.readsBreak() || m.Version == "pitch/12" }
func (m *Match) readsPress() bool { return m.readsLines() || m.Version == "pitch/11" }
func (m *Match) readsDuel() bool  { return m.readsPress() || m.Version == "pitch/10" }
func (m *Match) liveShots() bool  { return m.readsDuel() || m.Version == "pitch/9" }
func (m *Match) attacksBox() bool { return m.liveShots() || m.Version == "pitch/8" }

// Keep the touch gate small enough to inline. Changing the evaluation
// order in move can change archived arm64 replays by one rounding bit.
func (m *Match) readsTouch() bool {
	return m.readsSpace() || m.Version == "pitch/15" || m.Version == "pitch/14" || m.Version == "pitch/13" || m.Version == "pitch/12" || m.Version == "pitch/11" || m.Version == "pitch/10" || m.Version == "pitch/9" || m.Version == "pitch/8" || m.Version == "pitch/7"
}
func (m *Match) coordinated() bool   { return m.readsTouch() || m.Version == "pitch/6" }
func (m *Match) readsPressure() bool { return m.coordinated() || m.Version == "pitch/5" }
func (m *Match) readsPlay() bool     { return m.readsPressure() || m.Version == "pitch/4" }

type Vec struct{ X, Y float64 }

func (v Vec) Add(p Vec) Vec       { return Vec{v.X + p.X, v.Y + p.Y} }
func (v Vec) Sub(p Vec) Vec       { return Vec{v.X - p.X, v.Y - p.Y} }
func (v Vec) Times(s float64) Vec { return Vec{v.X * s, v.Y * s} }
func (v Vec) Size2() float64      { return v.X*v.X + v.Y*v.Y }
func (v Vec) Len() float64        { return math.Sqrt(v.Size2()) }
func (v Vec) Dot(w Vec) float64   { return v.X*w.X + v.Y*w.Y }
func (v Vec) Unit() Vec {
	if x := v.Len(); x > 1e-7 {
		return v.Times(1 / x)
	}
	return Vec{}
}
func (v Vec) Limit(a float64) Vec {
	if v.Size2() <= a*a {
		return v
	}
	return v.Unit().Times(a)
}
func (v Vec) Field(b float64) Vec   { return Vec{clamp(v.X, b, Length-b), clamp(v.Y, b, Width-b)} }
func clamp(x, a, b float64) float64 { return min(max(x, a), b) }
func other(s int) int               { return 1 - s }

// A checkpoint holds the random stream position. Draws never depend on wall
// time, connected spectators, map iteration order or refresh frequency.
func (m *Match) roll() float64 {
	x := m.Random
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	m.Random = x
	return float64(x>>11) / 9007199254740992
}
func (m *Match) spread(max float64) float64 { return (m.roll()*2 - 1) * max }

type Spec struct {
	MatchID  string           `json:"match_id"`
	Home     domain.TeamSetup `json:"home_team"`
	Away     domain.TeamSetup `json:"away_team"`
	Knockout bool             `json:"requires_winner"`
	Seed     int64            `json:"seed"`
	Plans    [2][]Plan        `json:"plans,omitempty"`
}

// Digest binds the final whistle to the exact lineup, seed, attributes,
// tactics and plans at kickoff. It is never sent to spectators.
func (s Spec) Digest() (string, error) {
	data, err := json.Marshal(s)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(data)), nil
}

type Stats struct {
	Clearances    int `json:"clearances,omitempty"`
	Possession    int `json:"possession_ticks"`
	Passes        int `json:"passes"`
	Completed     int `json:"completed"`
	Interceptions int `json:"interceptions"`
	Tackles       int `json:"tackles"`
	Headers       int `json:"headers"`
	Shots         int `json:"shots"`
	OnTarget      int `json:"on_target"`
	Saves         int `json:"saves"`
	Corners       int `json:"corners"`
	Offside       int `json:"offside"`
	Fouls         int `json:"fouls"`
	Yellow        int `json:"yellow"`
	Red           int `json:"red"`
	Injuries      int `json:"injuries"`
}
type Team struct {
	// A defensive step is a short-lived shared signal, not an offside ruling.
	StepUntil, Reorganize int `json:",omitempty"`
	ID, Name, Shape       string
	// Slots contain player indices. An empty slot after dismissal is -1.
	Slots                  [8]int
	Initial, Base, Current Tactics
	Bench                  []int
	Count                  int
	Stats                  Stats
	Revision               int
	BlockedUntil           int
	Pending                *Instruction
	Plans                  []Plan
	Handled                map[string]Receipt
}
type Player struct {
	// Mark is the tracked opponent index plus one. A zero value means free.
	Mark, RunUntil                                                                                                            int     `json:",omitempty"`
	Inclination                                                                                                               float64 `json:",omitempty"`
	Challenges, AerialAttempts                                                                                                int
	ID, Name, Position                                                                                                        string
	Side, Slot, Number, Height                                                                                                int
	Skills                                                                                                                    Skills
	Pace, Accel, Staying, Touch, Pass, Vision, Dribble, Finish, Strike, Head, Steal, Read, Strength, Keeping, Reaction, Cross float64
	Fitness, Work, Metres                                                                                                     float64
	P, V, Target, Facing                                                                                                      Vec
	Activity                                                                                                                  string
	Started, Duration                                                                                                         int
	Busy, Decision                                                                                                            int
	OnAt, OutAt                                                                                                               int
	Cards                                                                                                                     int
	Status                                                                                                                    string
	FootPhase                                                                                                                 float64 `json:",omitempty"`
	Strain                                                                                                                    float64 `json:",omitempty"`
	Load                                                                                                                      float64 `json:",omitempty"`
}

func (p *Player) active() bool                      { return p.Status == "playing" && p.Slot >= 0 }
func (p *Player) keeper() bool                      { return p.Slot == 0 && p.active() }
func (p *Player) power() float64                    { return .68 + .32*p.Fitness/100 }
func (p *Player) top() float64                      { return (5.25 + 3.65*p.Pace) * (p.power() * (1 - .12*p.Strain)) }
func (p *Player) animate(t int, what string, n int) { p.Started = t; p.Activity = what; p.Duration = n }
func (p *Player) pose(t int) string {
	if t < p.Started+p.Duration {
		return p.Activity
	}
	if p.V.Size2() > .8 {
		return "run"
	}
	return "idle"
}
func (p *Player) heightAt(t int) float64 {
	if p.Activity != "jump" && p.Activity != "header" {
		return 0
	}
	u := float64(t-p.Started) / float64(max(p.Duration, 1))
	return max(0, 4*u*(1-u)) * (.28 + .40*p.Head + .065*p.Skills["空中堡垒"])
}

// The passer has picked a runner but still needs to plant a foot.
// The challenge and both teams keep moving during that time.
type Release struct {
	Receiver, StrikeAt int
	To                 Vec
	Loft, Wide         bool
	Turning            bool `json:",omitempty"`
}

// The ball is still being drawn in. Last is the touching player, From
// the origin of the delivery, credited only if this player gains control.
type Gathering struct {
	From   int
	Flight string
}
type Ball struct {
	Spill                           bool           `json:",omitempty"` // loose after a save or a shot block, through failed gathers
	Attempt                         *Challenge     `json:",omitempty"`
	Scramble                        *Dispute       `json:",omitempty"`
	Spin                            float64        `json:",omitempty"` // rad/s about the vertical axis
	PlantUntil                      int            `json:",omitempty"`
	Break                           *Transition    `json:",omitempty"`
	Check                           *ShoulderCheck `json:",omitempty"`
	Gather                          *Gathering     `json:",omitempty"`
	Plan                            *Release       `json:",omitempty"`
	Beyond                          uint64         `json:",omitempty"`
	P, V                            Vec
	Z, VZ                           float64
	Owner, Last, Intended, Launched int
	Flight                          string
	Bounces                         int
	Offside                         bool
	ReboundShot                     bool `json:",omitempty"`
}
type Restart struct {
	Why         string
	Side        int
	Spot        Vec
	TakeAt      int
	Taker       int
	Celebration *Celebration `json:",omitempty"`
}
type Event struct {
	Technique    string     `json:"technique,omitempty"`
	OneTouch     bool       `json:"one_touch,omitempty"`
	PenaltyScore *[2]int    `json:"penalty_score,omitempty"`
	Flight       string     `json:"flight,omitempty"`
	Restart      string     `json:"restart,omitempty"`
	Seq          int        `json:"seq"`
	Tick         int        `json:"tick"`
	Stage        Stage      `json:"stage"`
	Time         int        `json:"time"`
	Added        int        `json:"added"`
	Kind         string     `json:"kind"`
	Side         int        `json:"side"`
	Actor        int        `json:"actor"`
	Other        int        `json:"other"`
	Text         string     `json:"text"`
	Score        [2]int     `json:"score"`
	Spot         [3]float64 `json:"spot"`
}
type Match struct {
	InputDigest                       string `json:",omitempty"`
	Version, ID                       string
	Knockout                          bool
	Random                            uint64
	Teams                             [2]Team
	Players                           []Player
	Ball                              Ball
	Tick, PeriodTick, Stoppage, Added int
	Stage                             Stage
	Kickoff                           int
	PriorPhase                        Stage
	Score                             [2]int
	Penalties, Attempts               [2]int
	Result                            string
	Winner                            int
	Restart                           *Restart
	Events                            []Event
	collision                         impactCall // local to a single movement step, always consumed before the next snapshot
}

func (m *Match) SideSign(s int) float64 {
	stage := m.Stage
	if stage == Finished {
		stage = m.PriorPhase
	}
	swap := stage == Second || stage == ExtraB
	if (s == 0) != swap {
		return 1
	}
	return -1
}
func (m *Match) ownEnd(s int) float64 {
	if m.SideSign(s) > 0 {
		return 0
	}
	return Length
}
func (m *Match) attacking(s int, x float64) float64 { return (x - m.ownEnd(s)) * m.SideSign(s) }
func (m *Match) spot(s int, x, y float64) Vec       { return Vec{m.ownEnd(s) + m.SideSign(s)*x, y} }
func (m *Match) label(i int) string {
	if i < 0 {
		return ""
	}
	return m.Players[i].Name
}
func (m *Match) stamp() (int, int) {
	period, phase := m.PeriodTick, m.Stage
	if phase == Finished {
		phase = m.PriorPhase
	}
	base, limit := 0, Half
	switch phase {
	case First:
	case Interval:
		return Half, 0
	case Second:
		base = Half
	case ExtraA:
		base, limit = Half*2, Extra
	case ExtraB:
		base, limit = Half*2+Extra, Extra
	case Shootout:
		return Half*2 + 2*Extra, 0
	}
	return base + min(period, limit), max(0, period-limit)
}
func (m *Match) emit(kind string, s, i, j int, text string) {
	clock, extra := m.stamp()
	b := m.Ball
	ev := Event{Seq: len(m.Events) + 1, Tick: m.Tick, Stage: m.Stage, Time: clock, Added: extra,
		Kind: kind, Side: s, Actor: i, Other: j, Text: text, Score: m.Score, Spot: [3]float64{b.P.X, b.P.Y, b.Z}}
	switch kind {
	case "dribble":
		if b.Flight == "push" {
			ev.Flight = b.Flight
		}
	case "penalty_result":
		score := m.Penalties
		ev.PenaltyScore = &score
	case "save", "receive", "header", "goal", "block", "intercept", "deflection", "miscontrol":
		ev.Flight = b.Flight
	case "pass", "cross", "chip", "shot":
		if m.Restart != nil {
			ev.Restart = m.Restart.Why
		}
	}
	if b.ReboundShot && (kind == "goal" || kind == "post") {
		ev.Flight = "shot"
	}
	m.Events = append(m.Events, ev)
}

var shapes = map[string][3]int{
	"F01": {2, 3, 2}, "F02": {2, 2, 3}, "F03": {1, 3, 3}, "F04": {3, 2, 2},
	"F05": {1, 2, 4}, "F06": {3, 3, 1}, "F07": {2, 4, 1}, "F08": {1, 4, 2},
}

func New(input Spec) (*Match, error) { return NewReplay(input, Version) }

// NewReplay initializes even the kickoff targets with the archived rules.
// The public trial service always calls New to start a new match.
func NewReplay(input Spec, version string) (*Match, error) {
	if version != Version && version != "pitch/20" && version != "pitch/19" && version != "pitch/18" && version != "pitch/17" && version != "pitch/16" && version != "pitch/15" && version != "pitch/14" && version != "pitch/13" && version != "pitch/12" && version != "pitch/11" && version != "pitch/10" && version != "pitch/9" && version != "pitch/8" && version != "pitch/7" && version != "pitch/6" && version != "pitch/5" && version != "pitch/4" && version != "pitch/3" {
		return nil, errors.New("不支持该版本重演")
	}
	if input.MatchID == "" || input.Home.TeamID == input.Away.TeamID {
		return nil, errors.New("比赛编号和参赛双方必须有效")
	}
	m := &Match{Version: version, ID: input.MatchID, Random: uint64(input.Seed) ^ 0x9e3779b97f4a7c15, Stage: First, Winner: -1, Knockout: input.Knockout}
	fingerprint, err := input.Digest()
	if err != nil {
		return nil, err
	}
	m.InputDigest = fingerprint
	if m.Random == 0 {
		m.Random = 47
	}
	// Diffuse adjacent seeds before deciding the opening side.
	for i := 0; i < 6; i++ {
		m.roll()
	}
	m.Kickoff = int(m.roll() * 2)
	ids := map[string]bool{}
	for side, src := range []domain.TeamSetup{input.Home, input.Away} {
		_, valid := shapes[src.FormationID]
		if !valid || src.TeamID == "" || src.Name == "" || len(src.Players) != 8 || len(src.Bench) > 10 {
			return nil, fmt.Errorf("第 %d 队阵型、首发或替补不完整", side+1)
		}
		sliders := fromSetup(src.Tactics)
		if err := sliders.validate(); err != nil {
			return nil, err
		}
		t := &m.Teams[side]
		*t = Team{ID: src.TeamID, Name: src.Name, Shape: src.FormationID, Initial: sliders, Base: sliders, Current: sliders, Handled: map[string]Receipt{}}
		for i, a := range append(append([]domain.PlayerSetup{}, src.Players...), src.Bench...) {
			if a.PlayerID == "" || a.Name == "" || ids[a.PlayerID] || a.Stamina < 0 || a.Stamina > 100 || math.IsNaN(a.Stamina) {
				return nil, fmt.Errorf("球员身份或体能无效 %q", a.PlayerID)
			}
			ids[a.PlayerID] = true
			get := func(k string) float64 { return clamp(.60+.024*(float64(a.Attributes[k])-12), .05, 1) }
			for _, key := range []string{"SPD", "ACC", "STA", "CON", "PAS", "VIS", "DRI", "FIN", "SHO", "HEA", "TKL", "DEF", "STR", "SAV", "REF", "CRO"} {
				if _, ok := a.Attributes[key]; !ok {
					return nil, fmt.Errorf("%s 缺少属性 %s", a.Name, key)
				}
			}
			h := a.Height
			if h < 130 || h > 225 {
				h = 178
			}
			p := Player{ID: a.PlayerID, Name: a.Name, Number: a.Number, Height: h, Side: side, Slot: -1, Position: a.Position, Skills: loadSkills(a.Skills),
				Pace: get("SPD"), Accel: get("ACC"), Staying: get("STA"), Touch: get("CON"), Pass: get("PAS"), Vision: get("VIS"), Dribble: get("DRI"), Finish: get("FIN"), Strike: get("SHO"), Head: get("HEA"), Steal: get("TKL"), Read: get("DEF"), Strength: get("STR"), Keeping: get("SAV"), Reaction: get("REF"), Cross: get("CRO"), Fitness: a.Stamina, Status: "bench", OutAt: -1, OnAt: -1}
			idx := len(m.Players)
			if i < 8 {
				t.Slots[i] = idx
				p.Slot = i
				p.Status = "playing"
				p.OnAt = 0
			} else {
				t.Bench = append(t.Bench, idx)
			}
			m.Players = append(m.Players, p)
		}
		// Legacy auto-selection may send the keeper at a different array index.
		slot := 0
		for j, i := range t.Slots {
			if m.Players[i].Position == "GK" {
				slot = j
				break
			}
		}
		if m.Players[t.Slots[slot]].Position != "GK" {
			return nil, errors.New("首发缺少门将")
		}
		if slot != 0 {
			t.Slots[0], t.Slots[slot] = t.Slots[slot], t.Slots[0]
			m.Players[t.Slots[0]].Slot = 0
			m.Players[t.Slots[slot]].Slot = slot
		}
		if err := m.installPlans(side, input.Plans[side]); err != nil {
			return nil, err
		}
	}
	m.startPeriod(First)
	return m, nil
}
