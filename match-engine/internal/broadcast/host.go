package broadcast

import (
	"errors"
	"fmt"
	"log"
	"match-engine/internal/pitch"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var (
	errBusy   = errors.New("试赛已存在")
	errDisk   = errors.New("写入试赛存档失败，请使用原指令号重试")
	errClosed = errors.New("服务已停止")
	errTeam   = errors.New("只能指挥本队比赛")
)

type Launch struct {
	StartsAt int64      `json:"start_ms,omitempty"`
	Speed    int        `json:"speed"`
	Spec     pitch.Spec `json:"spec"`
}

type Host struct {
	mu          sync.RWMutex
	games       map[string]*game
	unavailable map[string]error // immutable after startup; IDs remain reserved
	done        chan struct{}
	workers     sync.WaitGroup
	dir         string
	now         func() time.Time
	write       func(string, record) (bool, error)
}

type game struct {
	host    *Host
	mu      sync.RWMutex
	trial   string
	speed   int
	started int64
	match   *pitch.Match
	saved   int
	dirty   bool
}

type Snapshot struct {
	Speed int         `json:"speed"`
	Info  pitch.Info  `json:"info"`
	Frame pitch.Frame `json:"frame"`
}
type Update struct {
	Frame  pitch.Frame   `json:"frame"`
	Events []pitch.Event `json:"events"`
}

func Open(dir string) (*Host, error) { return openAt(dir, time.Now) }
func openAt(dir string, now func() time.Time) (*Host, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	h := &Host{unavailable: map[string]error{}, games: map[string]*game{}, done: make(chan struct{}), dir: dir, now: now, write: persist}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		name := entry.Name()
		id := name[:len(name)-len(".json")]
		if !entry.Type().IsRegular() {
			h.unavailable[id] = errors.New("试赛存档必须为普通文件")
			continue
		}
		r, m, err := readRecord(filepath.Join(dir, name), now())
		if err != nil {
			h.unavailable[id] = err
			continue
		}
		h.games[r.Trial] = &game{host: h, trial: r.Trial, speed: r.Speed, started: r.Started, match: m, saved: m.Tick}
	}
	for id, reason := range h.unavailable {
		log.Printf("trial %q unavailable during recovery: %v", id, reason)
	}
	if len(h.unavailable) > 0 && len(h.games) == 0 {
		return nil, fmt.Errorf("全部 %d 场存档未通过检查，拒绝以空白状态启动", len(h.unavailable))
	}
	// Catch up before serving a frame or admitting a new instruction.
	for _, g := range h.games {
		g.match.Advance(g.target())
		h.run(g)
	}
	return h, nil
}

func (h *Host) lookup(id string) *game {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.games[id]
}
func (h *Host) stopped() bool {
	select {
	case <-h.done:
		return true
	default:
		return false
	}
}
func (h *Host) create(id string, req Launch) (*game, error) {
	if !validID.MatchString(id) || !speedOK(req.Speed) {
		return nil, errors.New("试赛编号或倍率错误")
	}
	m, err := pitch.New(req.Spec)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stopped() {
		return nil, errClosed
	}
	if h.games[id] != nil || h.unavailable[id] != nil {
		return nil, errBusy
	}
	stamp := h.now()
	if req.StartsAt != 0 {
		start := time.UnixMilli(req.StartsAt)
		if start.Before(stamp) || start.After(stamp.Add(24*time.Hour)) {
			return nil, errors.New("统一开球时间无效或已经错过")
		}
		stamp = start
	}
	g := &game{host: h, trial: id, started: stamp.UnixNano(), speed: req.Speed, match: m}
	committed, err := g.store(m)
	if committed {
		h.games[id] = g
		h.run(g)
	}
	if err != nil {
		return nil, err
	}
	return g, nil
}

func (g *game) target() int { return elapsed(g.host.now(), g.started, g.speed) }
func (g *game) advance() {
	g.match.Advance(g.target())
}
func (g *game) store(m *pitch.Match) (bool, error) {
	raw, err := m.Save()
	if err != nil {
		return false, err
	}
	done, err := g.host.write(g.host.dir, record{format, g.trial, g.started, g.speed, raw})
	if err != nil || !done {
		log.Printf("checkpoint %q tick=%d committed=%t: %v", g.trial, m.Tick, done, err)
		g.dirty = true
		return done, errDisk
	}
	g.saved = m.Tick
	g.dirty = false
	return true, nil
}

func (h *Host) run(g *game) {
	if g.match.Stage == pitch.Finished && g.saved == g.match.Tick {
		return
	}
	h.workers.Add(1)
	go func() {
		defer h.workers.Done()
		ticker := time.NewTicker(time.Second / pitch.Hz)
		defer ticker.Stop()
		retry := time.Time{}
		for {
			select {
			case <-h.done:
				return
			case <-ticker.C:
				g.mu.Lock()
				g.advance()
				finished := g.match.Stage == pitch.Finished
				if (finished || g.dirty || g.match.Tick-g.saved >= 60*pitch.Hz) && !h.now().Before(retry) {
					if _, err := g.store(g.match); err != nil {
						retry = h.now().Add(5 * time.Second)
					}
				}
				complete := finished && !g.dirty && g.saved == g.match.Tick
				g.mu.Unlock()
				if complete {
					return
				}
			}
		}
	}()
}

// Close stops even unobserved games, then flushes past the last accepted
// command. Flushing at shutdown is an optimization, not required for replay.
func (h *Host) Close() error {
	h.mu.Lock()
	if h.stopped() {
		h.mu.Unlock()
		return nil
	}
	close(h.done)
	h.mu.Unlock()
	h.workers.Wait()
	var result error
	for _, g := range h.games {
		g.mu.Lock()
		if g.saved != g.match.Tick || g.dirty {
			_, err := g.store(g.match)
			result = errors.Join(result, err)
		}
		g.mu.Unlock()
	}
	return result
}

func (g *game) snapshot() Snapshot {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return Snapshot{g.speed, g.match.Info(), g.match.Frame()}
}

func (g *game) update(after int) (Update, error) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	events, err := g.match.Since(after)
	if err != nil {
		return Update{}, err
	}
	// Release the simulation lock before JSON serialization or a slow network
	// write. Completed events are immutable.
	return Update{g.match.Frame(), append([]pitch.Event{}, events...)}, nil
}
func (g *game) side(id string) (int, error) {
	for side := range g.match.Teams {
		if g.match.Teams[side].ID == id {
			return side, nil
		}
	}
	return -1, errTeam
}
func (g *game) manager(id string) (pitch.Manager, error) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	s, err := g.side(id)
	if err != nil {
		return pitch.Manager{}, err
	}
	return g.match.Manager(s), nil
}
func (g *game) submit(id string, req pitch.Request) (pitch.Acknowledgment, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.host.stopped() {
		return pitch.Acknowledgment{}, errClosed
	}
	side, err := g.side(id)
	if err != nil {
		return pitch.Acknowledgment{}, err
	}
	g.advance()
	// The durable receipt, command and any immediate application commit
	// together. Never mutate the live instance on a failed pre-rename write.
	raw, err := g.match.Save()
	if err != nil {
		return pitch.Acknowledgment{}, err
	}
	clone, err := pitch.Recover(raw)
	if err != nil {
		return pitch.Acknowledgment{}, err
	}
	receipt, err := clone.Submit(side, req)
	if err != nil {
		return pitch.Acknowledgment{}, err
	}
	if clone.Teams[side].Revision == g.match.Teams[side].Revision && !g.dirty {
		return receipt.Ack(), nil
	}
	committed, err := g.store(clone)
	if committed {
		g.match = clone
	}
	if err != nil {
		return pitch.Acknowledgment{}, err
	}
	return receipt.Ack(), nil
}
