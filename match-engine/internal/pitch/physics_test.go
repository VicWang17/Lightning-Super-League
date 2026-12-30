package pitch

import (
	"math"
	"testing"
)

func TestPassHeightAndInterceptionWindow(t *testing.T) {
	for _, example := range []struct {
		name       string
		vz, offset float64
		stolen     bool
	}{{"ground", 0, .93, true}, {"above the same leg", 8, .93, false}, {"just wide", 0, 1.29, false}} {
		t.Run(example.name, func(t *testing.T) {
			m := match(t, 1)
			m.Restart = nil
			for i := range m.Players {
				m.Players[i].P = Vec{4, 3}
			}
			marker := m.Teams[1].Slots[1]
			m.Players[marker].P = Vec{24, 21 + example.offset}
			m.Ball = Ball{P: Vec{14, 21}, Z: Radius, Owner: -1, V: Vec{19, 0}, VZ: example.vz, Last: 2, Intended: 7, Flight: "pass"}
			for m.Tick < 17 && m.Ball.Owner < 0 {
				m.Tick++
				m.advanceBall()
			}
			if example.stolen {
				if m.Ball.Owner != marker || m.Players[marker].pose(m.Tick) != "stretch" || m.Teams[1].Stats.Interceptions != 1 {
					t.Fatal("defender did not control reachable pass", m.Ball)
				}
			} else if m.Ball.Owner != -1 || m.Ball.P.X <= 25 || m.Teams[1].Stats.Interceptions != 0 {
				t.Fatal("unreachable interception", m.Ball)
			}
		})
	}
}
func TestTimedHeaderAndKeeper(t *testing.T) {
	m := match(t, 909)
	m.Tick = 100
	m.Restart = nil
	i := m.Teams[1].Slots[1]
	p := &m.Players[i]
	p.P = Vec{25, 20}
	m.Ball = Ball{P: Vec{25.4, 20}, Z: 2.29, V: Vec{15, 0}, VZ: -.5, Owner: -1, Last: 3, Intended: 7, Flight: "chip"}
	from := Vec{24.6, 20}
	if _, ok := m.contact(i, from, 2.31); ok {
		t.Fatal("took off too late")
	}
	m.Tick += 7
	before := p.heightAt(m.Tick)
	touch, ok := m.contact(i, from, 2.31)
	if !ok || touch.kind != "header" || !m.arrival(touch) || m.Teams[1].Stats.Headers != 1 || p.heightAt(m.Tick) != before {
		t.Fatal("mistimed jump or discontinuous header", p, touch)
	}
	keeper := &m.Players[0]
	keeper.P = Vec{1, 20}
	from = Vec{1.4, 21.46}
	m.Ball = Ball{P: Vec{.6, 21.46}, Z: 1.1, V: Vec{-18, 0}, Owner: -1, Last: i, Intended: -1, Flight: "shot"}
	if _, ok = m.contact(0, from, 1.12); ok {
		t.Fatal("reached wide shot without diving")
	}
	keeper.animate(m.Tick-6, "dive", 16)
	save, ok := m.contact(0, from, 1.12)
	if !ok || save.kind != "keeper" {
		t.Fatal("dive cannot reach shot")
	}
	m.Ball.Z = 2.8
	if _, ok = m.contact(0, from, 2.8); ok {
		t.Fatal("dive reached above bar")
	}
}
func TestTrajectoryAndWholeBallCrossing(t *testing.T) {
	b := Ball{P: Vec{3, 2}, V: Vec{13, 0}, VZ: 6, Z: Radius}
	for range 10 {
		b.fly()
	}
	if math.Abs(b.Z-(Radius+3-.5*9.81*.25)) > 1e-8 {
		t.Fatal("wrong height", b)
	}
	for range 900 {
		v := b.V.Len()
		b.fly()
		if b.Z < Radius || b.V.Len() > v {
			t.Fatal("floor penetration or energy gain", b)
		}
	}
	if b.Bounces < 1 || b.Z != Radius || b.V.Len() >= .1 {
		t.Fatal(b)
	}
	m := match(t, 20)
	m.Restart = nil
	m.Ball = Ball{P: Vec{Length + .02, Width / 2}, Z: .7, Last: 7, Owner: -1, V: Vec{24, 0}, Flight: "shot"}
	m.bounds(Vec{Length - .5, Width / 2}, .72)
	if m.Score[0] != 0 || m.Restart != nil {
		t.Fatal("awarded a goal early")
	}
	m.Ball.P.X = Length + Radius + .05
	m.bounds(Vec{Length + .02, Width / 2}, .7)
	if m.Score[0] != 1 || m.Ball.Flight != "net" || m.Ball.P.X < Length {
		t.Fatal("goal was not held in net")
	}
	if m.Restart.Celebration == nil {
		t.Fatal("missing goal phase")
	}
	m.Advance(m.Restart.Celebration.Until)
	if m.Ball.P.X != Length/2 || m.Restart == nil || m.Restart.Side != 1 {
		t.Fatal("kickoff spot")
	}
	m.Restart = nil
	m.Ball = Ball{P: Vec{Length + .3, Width/2 + GoalSpan/2}, Z: .55, Last: 7, Owner: -1, V: Vec{23, 0}}
	m.bounds(Vec{Length - .5, m.Ball.P.Y}, .6)
	if m.Score[0] != 1 || m.Ball.Flight != "post" || m.Ball.V.X >= 0 {
		t.Fatal("post rebound")
	}
}
func TestTacticsStaminaAndRelevantSkills(t *testing.T) {
	m := match(t, 123)
	m.Restart = nil
	m.trap(4)
	m.Teams[0].Current[width] = 0
	m.targets()
	narrow := m.Players[3].Target.Y
	m.Teams[0].Current[width] = 4
	m.targets()
	if m.Players[3].Target.Y >= narrow-2 {
		t.Fatal("same off-ball lane for narrow/wide")
	}
	normal := m.Players[3]
	skilled := normal
	skilled.Skills = loadSkills([]string{"远射重炮|普通", "远射重炮|传奇", "长传调度|优秀"})
	if skilled.finishing(8, false) != normal.finishing(8, false) || skilled.finishing(17, false) <= normal.finishing(17, false) || skilled.accuracy(8, false, false) != normal.accuracy(8, false, false) || skilled.accuracy(25, false, true) <= normal.accuracy(25, false, true) {
		t.Fatal("skill escaped its context")
	}
	normal.Fitness = 12
	if normal.top() >= skilled.top() || normal.accuracy(8, false, false) >= skilled.accuracy(8, false, false) {
		t.Fatal("fatigue had no effect")
	}
}
