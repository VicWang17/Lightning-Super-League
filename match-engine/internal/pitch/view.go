package pitch

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
)

// Immutable identity information is sent once. Private instructions, RNG,
// stamina, player ratings and bench order are never serialized into public frames.
type Bio struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Number   int    `json:"number"`
	Position string `json:"position"`
	Side     int    `json:"side"`
}
type Club struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Formation string `json:"formation"`
	Used      int    `json:"used"`
	Stats     Stats  `json:"stats"`
}
type Actor struct {
	I        int     `json:"i"`
	Slot     int     `json:"slot"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	VX       float64 `json:"vx"`
	VY       float64 `json:"vy"`
	Z        float64 `json:"z"`
	Angle    float64 `json:"angle"`
	Pose     string  `json:"pose"`
	Started  int     `json:"started"`
	Duration int     `json:"duration"`
}
type Flight struct {
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Z     float64 `json:"z"`
	VX    float64 `json:"vx"`
	VY    float64 `json:"vy"`
	VZ    float64 `json:"vz"`
	Owner int     `json:"owner"`
	Kind  string  `json:"kind"`
}
type Frame struct {
	Tick      int     `json:"tick"`
	Time      int     `json:"time"`
	Added     int     `json:"added"`
	Interval  int     `json:"interval"`
	Stage     Stage   `json:"stage"`
	Direction int     `json:"direction"`
	Score     [2]int  `json:"score"`
	Penalties [2]int  `json:"penalties"`
	Result    string  `json:"result,omitempty"`
	Winner    int     `json:"winner"`
	Clubs     [2]Club `json:"clubs"`
	Actors    []Actor `json:"actors"`
	Ball      Flight  `json:"ball"`
	Seq       int     `json:"seq"`
}
type Info struct {
	Version  string     `json:"version"`
	MatchID  string     `json:"match_id"`
	Hz       int        `json:"hz"`
	Pitch    [4]float64 `json:"pitch"`
	Players  []Bio      `json:"players"`
	Knockout bool       `json:"knockout"`
}
type Manager struct {
	Tick      int                       `json:"tick"`
	Stage     Stage                     `json:"stage"`
	Revision  int                       `json:"revision"`
	Side      int                       `json:"side"`
	Used      int                       `json:"used"`
	Remaining int                       `json:"remaining"`
	Base      map[string]int            `json:"base"`
	Tactics   map[string]int            `json:"tactics"`
	Formation string                    `json:"formation"`
	Pending   *Instruction              `json:"pending"`
	Status    map[string]string         `json:"status"`
	Fitness   map[string]int            `json:"fitness"`
	Slots     [8]string                 `json:"slots"`
	Receipts  map[string]Acknowledgment `json:"receipts"`
}
type Acknowledgment struct {
	Revision  int    `json:"revision"`
	Submitted int    `json:"submitted"`
	State     string `json:"state"`
	Message   string `json:"message"`
}

func (r Receipt) Ack() Acknowledgment {
	return Acknowledgment{r.Revision, r.Submitted, r.State, r.Message}
}
func (m *Match) Manager(s int) Manager {
	t := &m.Teams[s]
	data := Manager{Tick: m.Tick, Stage: m.Stage, Revision: t.Revision, Side: s, Used: t.Count, Remaining: max(0, t.BlockedUntil-m.Tick),
		Base: map[string]int{}, Tactics: map[string]int{}, Formation: t.Shape, Pending: t.Pending, Status: map[string]string{}, Fitness: map[string]int{}, Receipts: map[string]Acknowledgment{}}
	for k, r := range t.Handled {
		data.Receipts[k] = r.Ack()
	}
	for i, k := range Key {
		data.Base[k] = t.Base[i]
		data.Tactics[k] = t.Current[i]
	}
	for j, p := range t.Slots {
		if p >= 0 {
			data.Slots[j] = m.Players[p].ID
		}
	}
	for _, p := range m.Players {
		if p.Side != s {
			continue
		}
		data.Status[p.ID] = p.Status
		data.Fitness[p.ID] = int(math.Round(p.Fitness))
	}
	return data
}
func (m *Match) Info() Info {
	out := Info{m.Version, m.ID, Hz, [4]float64{Length, Width, GoalSpan, Bar}, make([]Bio, len(m.Players)), m.Knockout}
	for i, p := range m.Players {
		out.Players[i] = Bio{p.ID, p.Name, p.Number, p.Position, p.Side}
	}
	return out
}
func mm(x float64) float64 { return math.Round(x*1000) / 1000 }
func (m *Match) Frame() Frame {
	b := m.Ball
	time, extra := m.stamp()
	f := Frame{Tick: m.Tick, Time: time, Added: extra, Stage: m.Stage, Direction: int(m.SideSign(0)), Score: m.Score, Penalties: m.Penalties, Result: m.Result, Winner: m.Winner,
		Actors: make([]Actor, 0, 16), Ball: Flight{mm(b.P.X), mm(b.P.Y), mm(b.Z), mm(b.V.X), mm(b.V.Y), mm(b.VZ), b.Owner, b.Flight}, Seq: len(m.Events)}
	if m.Stage == Interval {
		f.Interval = max(0, Break-m.PeriodTick)
	}
	for s := range m.Teams {
		t := &m.Teams[s]
		f.Clubs[s] = Club{t.ID, t.Name, t.Shape, t.Count, t.Stats}
		for slot, i := range t.Slots {
			if i < 0 {
				continue
			}
			p := &m.Players[i]
			f.Actors = append(f.Actors, Actor{i, slot, mm(p.P.X), mm(p.P.Y), mm(p.V.X), mm(p.V.Y), mm(p.heightAt(m.Tick)),
				mm(math.Atan2(p.Facing.Y, p.Facing.X)), p.pose(m.Tick), p.Started, p.Duration})
		}
	}
	return f
}
func (m *Match) Since(seq int) ([]Event, error) {
	if seq < 0 || seq > len(m.Events) {
		return nil, errors.New("事件游标无效")
	}
	return m.Events[seq:], nil
}
func (m *Match) Save() ([]byte, error) { return json.Marshal(m) }
func Recover(raw []byte) (*Match, error) {
	var m Match
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	// A completed broadcast remains watchable. An unfinished pre-sweep simulation
	// must finish with its own executable. Never continue under new physics.
	known := (m.readsPlay() || m.Version == "pitch/3" || Reportable(m.Version) && m.Stage == Finished) && len(m.InputDigest) == 64 || m.Version == "pitch/1" && m.Stage == Finished
	if !known || m.ID == "" || m.Tick < 0 || m.PeriodTick < 0 || m.Random == 0 || m.Kickoff < 0 || m.Kickoff > 1 ||
		len(m.Players) < 16 || len(m.Players) > 36 || len(m.Events) == 0 {
		return nil, errors.New("比赛存档版本或内容错误")
	}
	switch m.Stage {
	case First, Interval, Second, ExtraA, ExtraB, Shootout, Finished:
	default:
		return nil, errors.New("存档比赛阶段错误")
	}
	seen := map[int]bool{}
	ids := map[string]bool{}
	valid := func(i int) bool { return i >= 0 && i < len(m.Players) }
	for s, t := range m.Teams {
		_, ok := shapes[t.Shape]
		if !ok || t.ID == "" || t.Count < 0 || t.Count > 3 || t.Handled == nil || t.Base.validate() != nil || t.Current.validate() != nil {
			return nil, errors.New("存档球队错误")
		}
		for k, i := range t.Slots {
			if i == -1 {
				continue
			}
			if !valid(i) || m.Players[i].Side != s || m.Players[i].Slot != k || !m.Players[i].active() || seen[i] {
				return nil, errors.New("无效的在场名单")
			}
			seen[i] = true
		}
		for _, i := range t.Bench {
			if !valid(i) || m.Players[i].Side != s {
				return nil, errors.New("替补记录与球队不一致")
			}
		}
		for _, p := range t.Plans {
			if p.Below > 0 && m.player(s, p.Watch) < 0 {
				return nil, errors.New("预设的球员不存在")
			}
		}
	}
	for i, p := range m.Players {
		if p.ID == "" || ids[p.ID] || p.Side < 0 || p.Side > 1 || p.active() != seen[i] || p.Fitness < 0 || p.Fitness > 100 {
			return nil, errors.New("球员记录错误")
		}
		if p.FootPhase < 0 || p.FootPhase >= 2 || !m.readsStride() && p.FootPhase != 0 {
			return nil, errors.New("步态记录错误")
		}
		if p.Load < 0 || p.Load > 1 || !m.regroups() && p.Load != 0 {
			return nil, errors.New("对抗恢复状态错误")
		}
		if p.Strain < 0 || p.Strain > 1 || (!m.readsLines() && p.Strain != 0) {
			return nil, errors.New("短时疲劳记录错误")
		}
		if p.Mark < 0 || p.Mark > len(m.Players) || p.Mark > 0 && m.Players[p.Mark-1].Side == p.Side || p.RunUntil < 0 {
			return nil, errors.New("跑位或盯人记录错误")
		}
		ids[p.ID] = true
	}
	b := m.Ball
	if a := b.Attempt; a != nil && (!m.readsContest() || !seen[b.Owner] || b.Flight != "controlled" || !seen[a.Defender] || m.Players[a.Defender].keeper() || m.Players[a.Defender].Side == m.Players[b.Owner].Side || a.At <= m.Tick || a.At > m.Tick+3 || m.Players[a.Defender].Busy < a.At || a.Aim != a.Aim.Field(.02) || m.Restart != nil || m.Stage == Finished || m.Stage == Interval || m.Stage == Shootout) {
		return nil, errors.New("出脚准备记录错误")
	}
	if r := b.Scramble; r != nil && (!m.readsContest() || !seen[r.Defender] || !seen[r.Victim] || m.Players[r.Defender].Side == m.Players[r.Victim].Side || b.Owner != -1 || b.Flight != "loose" && b.Flight != "gather" && b.Flight != "post" || m.Restart != nil || m.Stage == Finished || m.Stage == Interval || m.Stage == Shootout) {
		return nil, errors.New("捅球争夺记录错误")
	}
	if b.Spin != 0 && (!m.readsSpace() || math.Abs(b.Spin) > 90 || b.Owner != -1 || !seen[b.Last] || m.Restart != nil || b.Flight != "pass" && b.Flight != "chip" && b.Flight != "cross" && b.Flight != "shot") {
		return nil, errors.New("侧旋球状态错误")
	}
	if b.Flight == "push" && (!m.readsSpace() || b.Owner != -1 || b.Intended != b.Last || !seen[b.Last] || m.Players[b.Last].keeper() || b.Launched > m.Tick || b.Launched < 0 || b.Plan != nil || m.Restart != nil || b.Offside || b.Z != Radius || b.VZ != 0) {
		return nil, errors.New("拨球状态错误")
	}
	if b.PlantUntil != 0 && (!m.readsRelay() || b.PlantUntil <= m.Tick || b.PlantUntil > m.Tick+Hz || b.Plan != nil || b.Flight != "controlled" || b.Last != b.Owner || !seen[b.Owner] || m.Players[b.Owner].keeper() || m.Restart != nil || m.Stage == Finished || m.Stage == Interval || m.Stage == Shootout) {
		return nil, errors.New("转身支撑脚记录错误")
	}
	if r := b.Break; r != nil && (!m.liveBreak() || r.Drive < 0 || r.Drive > 1 || r.Drive != 0 && b.Owner < 0) {
		return nil, errors.New("反击运动记录错误")
	}
	if c := b.Check; c != nil {
		valid := seen[c.Via] && seen[c.From] && seen[c.Third] && c.Via != c.From && c.Via != c.Third && c.From != c.Third
		timing := c.Started > 0 && c.Started <= m.Tick && (c.Seen == 0 || c.Seen >= c.Started && c.Seen <= m.Tick)
		if !valid || !timing || !m.currentCheck(c) || b.Launched < 0 || b.Launched > m.Tick || c.Point != c.Point.Field(0) {
			return nil, errors.New("接球观察记录错误")
		}
		p := &m.Players[c.Via]
		if p.keeper() || p.Side != m.Players[c.From].Side || p.Side != m.Players[c.Third].Side || m.Players[c.Third].keeper() {
			return nil, errors.New("第三人接应位置错误")
		}
		if b.Owner >= 0 && (b.Flight != "controlled" || b.Last != c.Via || b.Intended != -1 || c.Started > b.Launched || c.Seen > b.Launched) ||
			b.Owner < 0 && b.Gather == nil && c.Started <= b.Launched {
			return nil, errors.New("接球观察与球路不符")
		}
	}
	if b.Spill && (!m.layers() || m.Stage == Interval || m.Stage == Finished || b.Owner != -1 || b.Scramble != nil || m.Restart != nil || !valid(b.Last) ||
		(!b.rebound() && b.Flight != "loose" && b.Flight != "gather" && b.Flight != "post") ||
		(b.Gather != nil && b.Gather.Flight != "loose") || b.ReboundShot) {
		return nil, errors.New("第二点来源错误")
	}
	if b.ReboundShot && (!m.liveShots() || b.Flight != "post" || b.Owner != -1 || !valid(b.Last) || m.Restart != nil) {
		return nil, errors.New("门框反弹记录错误")
	}
	if g := b.Gather; (g != nil) != (b.Flight == "gather") || g != nil && (!m.readsTouch() || !valid(g.From) || !seen[b.Last] || b.Intended != b.Last || b.Owner != -1 || b.Plan != nil || m.Restart != nil || b.Launched > m.Tick || m.Tick-b.Launched > 12 || (g.Flight != "pass" && g.Flight != "chip" && g.Flight != "cross" && g.Flight != "loose" && !(m.readsContest() && g.Flight == "clearance") && !(m.readsSpace() && g.Flight == "push"))) {
		return nil, errors.New("接球过程记录错误")
	}
	if a := b.Plan; a != nil && (a.Turning && !m.readsFinal() || !m.coordinated() || !seen[b.Owner] || !seen[a.Receiver] || a.Receiver == b.Owner || m.Players[a.Receiver].Side != m.Players[b.Owner].Side || a.StrikeAt <= m.Tick || a.StrikeAt > m.Tick+Hz || a.To != a.To.Field(0)) {
		return nil, errors.New("预备传球记录错误")
	}
	if b.Owner != -1 && !seen[b.Owner] || b.Last != -1 && !valid(b.Last) || b.Intended != -1 && !valid(b.Intended) || b.Z < 0 ||
		m.Restart == nil && b.Last < 0 && m.Stage != Interval && m.Stage != Finished {
		return nil, errors.New("控球记录错误")
	}
	if r := m.Restart; r != nil && (!valid(r.Taker) || r.Side < 0 || r.Side > 1) {
		return nil, errors.New("死球记录错误")
	}
	if !m.validCelebration(seen) {
		return nil, errors.New("进球回位记录错误")
	}
	prior := 0
	for j, e := range m.Events {
		if e.Seq != j+1 || e.Tick < prior || e.Tick > m.Tick {
			return nil, fmt.Errorf("第 %d 个事件顺序错误", j+1)
		}
		prior = e.Tick
	}
	return &m, nil
}
