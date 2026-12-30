package pitch

import (
	"encoding/json"
	"errors"
	"fmt"
	"match-engine/internal/domain"
	"strings"
)

type Tactics [12]int

const (
	passing = iota
	width
	tempo
	cross
	shooting
	focus
	line
	press
	compact
	marking
	offside
	aggression
)

var Key = [12]string{"passing_style", "attack_width", "attack_tempo", "crossing_strategy", "shooting_mentality", "playmaker_focus", "defensive_line_height", "pressing_intensity", "defensive_compactness", "marking_strategy", "offside_trap", "tackling_aggression"}
var Max = [12]int{4, 4, 4, 4, 4, 4, 4, 4, 2, 2, 2, 3}

func fromSetup(s domain.TacticalSetup) Tactics {
	return Tactics{s.PassingStyle, s.AttackWidth, s.AttackTempo, s.CrossingStrategy, s.ShootingMentality, s.PlaymakerFocus,
		s.DefensiveLineHeight, s.PressingIntensity, s.DefensiveCompactness, s.MarkingStrategy, s.OffsideTrap, s.TacklingAggression}
}
func (a Tactics) validate() error {
	for i, x := range a {
		if x < 0 || x > Max[i] {
			return fmt.Errorf("%s 超出档位范围", Key[i])
		}
	}
	return nil
}

type Swap struct {
	Out string `json:"out"`
	In  string `json:"in"`
}
type Change struct {
	Values map[string]int `json:"tactics,omitempty"`
	Subs   []Swap         `json:"subs,omitempty"`
	Shape  string         `json:"formation,omitempty"`
	Order  []string       `json:"order,omitempty"`
}
type Request struct {
	Key      string `json:"key"`
	Revision int    `json:"revision"`
	Change
}
type Plan struct {
	Minute int    `json:"minute"`
	Score  string `json:"score"`
	Below  int    `json:"below,omitempty"`
	Watch  string `json:"watch,omitempty"`
	Done   bool   `json:"done,omitempty"`
	Change
}
type Instruction struct {
	Request
	Submitted int  `json:"submitted"`
	Auto      bool `json:"automatic"`
}
type Receipt struct {
	Revision    int    `json:"revision"`
	Submitted   int    `json:"submitted"`
	State       string `json:"state"`
	Message     string `json:"message"`
	Fingerprint string
}

// Fingerprints are canonical JSON, kept private even when clients retry.

func (m *Match) player(side int, id string) int {
	if id == "" {
		return -1
	}
	for i := range m.Players {
		if m.Players[i].Side == side && m.Players[i].ID == id {
			return i
		}
	}
	return -1
}

func (m *Match) installPlans(side int, plans []Plan) error {
	if len(plans) > 12 {
		return errors.New("单队预设超过实验上限")
	}
	for _, p := range plans {
		switch p.Score {
		case "", "any", "leading", "trailing", "level":
		default:
			return errors.New("未知比分条件")
		}
		if p.Minute < 0 || p.Minute > 70 || p.Below < 0 || p.Below > 100 || p.Done || p.Watch != "" && m.player(side, p.Watch) < 0 ||
			p.Below > 0 && p.Watch == "" {
			return errors.New("时间或体能条件不合法")
		}
		if _, _, err := m.checked(side, p.Change); err != nil {
			return fmt.Errorf("条件计划无效，%w", err)
		}
	}
	m.Teams[side].Plans = append([]Plan(nil), plans...)
	return nil
}

func (m *Match) checked(s int, c Change) (Tactics, [8]int, error) {
	t := &m.Teams[s]
	next, slots := t.Current, t.Slots
	bad := func(msg string) (Tactics, [8]int, error) { return t.Current, t.Slots, errors.New(msg) }
	// Replacing a pending batch with the current lineup and tactics is
	// legitimate. Keep the original deadline and resolve at the dead ball.
	if t.Pending == nil && len(c.Values)+len(c.Subs) == 0 && c.Shape == "" && len(c.Order) == 0 {
		return bad("空指令")
	}
	mid := m.Stage == Interval
	if !mid && (len(c.Order) > 0 || c.Shape != "") {
		return bad("仅中场可换阵或换位")
	}
	if c.Shape != "" {
		if _, ok := shapes[c.Shape]; !ok {
			return bad("未知阵型")
		}
	}
	found := 0
	for i, k := range Key {
		x, ok := c.Values[k]
		if !ok {
			continue
		}
		found++
		if !mid && (i == focus || i == marking || i == offside) && x != t.Current[i] {
			return bad("核心组织、盯防和越位陷阱只在中场可调")
		}
		base, d := t.Base[i], 1
		if mid {
			base, d = t.Initial[i], 2
		}
		if x < 0 || x > Max[i] || x < base-d || x > base+d {
			return bad(k + " 超出本阶段允许范围")
		}
		next[i] = x
	}
	if found != len(c.Values) {
		return bad("含有未知指令")
	}
	if t.Count+len(c.Subs) > 3 {
		return bad("每场最多换 3 人")
	}
	incoming := map[int]bool{}
	for _, pair := range c.Subs {
		a, b := m.player(s, pair.Out), m.player(s, pair.In)
		if a < 0 || b < 0 || !m.Players[a].active() || m.Players[b].Status != "bench" || incoming[b] {
			return bad("上下场人选无效或重复")
		}
		slot := m.Players[a].Slot
		if slots[slot] != a {
			return bad("同一名球员不能换下两次")
		}
		if slot == 0 && m.Players[b].Position != "GK" {
			return bad("换下门将须指定替补门将")
		}
		incoming[b] = true
		slots[slot] = b
	}
	if len(c.Order) > 0 {
		if len(c.Order) != 8 {
			return bad("请提交完整的八个位置")
		}
		valid := map[int]bool{}
		for _, p := range slots {
			if p >= 0 {
				valid[p] = true
			}
		}
		for k, id := range c.Order {
			if id == "" {
				slots[k] = -1
				continue
			}
			p := m.player(s, id)
			if !valid[p] {
				return bad("换位名单有重复或不在场的球员")
			}
			delete(valid, p)
			slots[k] = p
		}
		if len(valid) > 0 || slots[0] < 0 || m.Players[slots[0]].Position != "GK" && slots[0] != t.Slots[0] {
			return bad("不能遗漏在场球员或门将")
		}
	}
	if slots == t.Slots && next == t.Current && (c.Shape == "" || c.Shape == t.Shape) && t.Pending == nil {
		return bad("指令未改变当前安排")
	}
	return next, slots, nil
}

func (m *Match) prior(s int, r Request) (Receipt, bool, error) {
	if s < 0 || s > 1 || len(r.Key) > 80 || strings.TrimSpace(r.Key) == "" {
		return Receipt{}, false, errors.New("指令编号或球队无效")
	}
	old, ok := m.Teams[s].Handled[r.Key]
	if !ok {
		return Receipt{}, false, nil
	}
	payload, _ := json.Marshal(r)
	if old.Fingerprint != string(payload) {
		return Receipt{}, false, errors.New("相同编号已用于另一条指令")
	}
	return old, true, nil
}

// Submit takes an absolute set of changes relative to the current tactics,
// never a delta relative to the pending batch.
func (m *Match) Submit(s int, r Request) (Receipt, error) { return m.submit(s, r, false) }
func (m *Match) submit(s int, r Request, auto bool) (Receipt, error) {
	if strings.HasPrefix(r.Key, "plan:") != auto {
		return Receipt{}, errors.New("指令来源不匹配")
	}
	if prior, seen, err := m.prior(s, r); seen || err != nil {
		return prior, err
	}
	t := &m.Teams[s]
	if m.Stage == Finished || m.Stage == Shootout {
		return Receipt{}, errors.New("本场已停止接收指令")
	}
	if r.Revision != t.Revision {
		return Receipt{}, errors.New("指令已更新，请读取最新版本")
	}
	if t.Pending == nil && m.Stage != Interval && t.BlockedUntil > m.Tick {
		return Receipt{}, errors.New("仍在五分钟冷却中")
	}
	if _, _, err := m.checked(s, r.Change); err != nil {
		return Receipt{}, err
	}
	payload, _ := json.Marshal(r)
	// Detach user-owned slice and map fields from the deterministic state.
	var copy Request
	if err := json.Unmarshal(payload, &copy); err != nil {
		return Receipt{}, err
	}
	submitted := m.Tick
	if t.Pending != nil {
		submitted = t.Pending.Submitted
		t.record(t.Pending.Key, "replaced", "已被较新的指令替换")
	} else if m.Stage != Interval {
		t.BlockedUntil = m.Tick + Cooldown
	}
	t.Revision++
	t.Pending = &Instruction{copy, submitted, auto}
	t.Handled[r.Key] = Receipt{t.Revision, m.Tick, "pending", "等待下一次死球", string(payload)}
	if m.Stage == Interval || m.Restart != nil {
		m.apply(s)
	}
	return t.Handled[r.Key], nil
}
func (t *Team) record(k, state, msg string) {
	r := t.Handled[k]
	r.State = state
	r.Message = msg
	t.Handled[k] = r
}
func (m *Match) apply(s int) {
	t := &m.Teams[s]
	if t.Pending == nil {
		return
	}
	cmd := t.Pending
	next, slots, err := m.checked(s, cmd.Change)
	t.Pending = nil
	if err != nil {
		t.record(cmd.Key, "invalid", err.Error())
		t.Revision++
		return
	}
	for _, pair := range cmd.Subs {
		m.replace(s, m.player(s, pair.Out), m.player(s, pair.In), "substituted")
	}
	t.Slots = slots
	for j, i := range slots {
		if i >= 0 {
			m.Players[i].Slot = j
		}
	}
	if cmd.Shape != "" {
		t.Shape = cmd.Shape
	}
	if next != t.Current || cmd.Shape != "" || len(cmd.Order) > 0 {
		m.emit("tactics", s, -1, -1, t.Name+"调整了战术安排")
	}
	t.Current = next
	t.record(cmd.Key, "applied", "已执行")
	t.Revision++
}
func (m *Match) runPlans() {
	clock, _ := m.stamp()
	for s := range m.Teams {
		t := &m.Teams[s]
		if t.Pending != nil || t.BlockedUntil > m.Tick {
			continue
		}
		for j := range t.Plans {
			p := &t.Plans[j]
			if p.Done || clock < p.Minute*60*Hz {
				continue
			}
			diff := m.Score[s] - m.Score[other(s)]
			if p.Score == "leading" && diff <= 0 || p.Score == "trailing" && diff >= 0 || p.Score == "level" && diff != 0 {
				continue
			}
			if p.Below > 0 {
				who := &m.Players[m.player(s, p.Watch)]
				if !who.active() || who.Fitness >= float64(p.Below) {
					continue
				}
			}
			p.Done = true
			key := fmt.Sprintf("plan:%d", j)
			if _, err := m.submit(s, Request{key, t.Revision, p.Change}, true); err != nil {
				t.Handled[key] = Receipt{t.Revision, m.Tick, "invalid", err.Error(), ""}
			}
			break
		}
	}
}
func (m *Match) replace(s, a, b int, status string) {
	t := &m.Teams[s]
	from := &m.Players[a]
	slot := from.Slot
	from.OutAt = m.Tick
	from.Slot = -1
	from.Status = status
	t.Slots[slot] = b
	if b >= 0 {
		to := &m.Players[b]
		to.Status = "playing"
		to.Slot = slot
		to.OnAt = m.Tick
		to.P = from.P
		to.Target = from.P
		to.Facing = from.Facing
		t.Count++
		m.emit("sub", s, b, a, to.Name+"上场，换下"+from.Name)
	} else if slot == 0 {
		// No keeper left. Move one of the remaining players into goal.
		for j := 7; j > 0; j-- {
			if p := t.Slots[j]; p >= 0 {
				t.Slots[0] = p
				t.Slots[j] = -1
				m.Players[p].Slot = 0
				break
			}
		}
	}
	if m.Ball.Owner == a {
		m.Ball.Owner = -1
	}
	if m.Restart != nil && m.Restart.Celebration != nil {
		m.Restart.Celebration.remove(a, from.P)
	}
	if m.Restart != nil && m.Restart.Taker == a {
		m.Restart.Taker = b
	}
}
func (m *Match) injury(i int) {
	p := &m.Players[i]
	s := p.Side
	t := &m.Teams[s]
	if !p.active() {
		return
	}
	t.Stats.Injuries++
	m.emit("injury", s, i, -1, p.Name+"因伤无法继续比赛")
	chosen := -1
	if t.Count < 3 {
		for _, j := range t.Bench {
			a := m.Players[j]
			if a.Status != "bench" {
				continue
			}
			if a.Position == p.Position {
				chosen = j
				break
			}
			if chosen < 0 {
				chosen = j
			}
		}
	}
	m.replace(s, i, chosen, "injured")
	t.Revision++
}
func (m *Match) dismiss(i int) {
	p := &m.Players[i]
	if !p.active() {
		return
	}
	t := &m.Teams[p.Side]
	t.Stats.Red++
	m.emit("red", p.Side, i, -1, p.Name+"被红牌罚下")
	m.replace(p.Side, i, -1, "red")
	t.Revision++
}
