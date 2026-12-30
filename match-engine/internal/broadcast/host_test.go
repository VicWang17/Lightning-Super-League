package broadcast

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"match-engine/internal/domain"
	"match-engine/internal/pitch"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func lineup(side string) domain.TeamSetup {
	t := domain.TeamSetup{TeamID: side, Name: "Club " + side, FormationID: "F01", Tactics: domain.TacticalSetup{
		PassingStyle: 2, AttackWidth: 2, AttackTempo: 2, CrossingStrategy: 2, ShootingMentality: 2, DefensiveLineHeight: 2, PressingIntensity: 2, DefensiveCompactness: 1, TacklingAggression: 1}}
	for j, pos := range []string{"GK", "DF", "DF", "MF", "MF", "MF", "FW", "FW", "GK", "DF", "MF", "FW"} {
		id := fmt.Sprintf("%s-%d", side, j)
		a := map[string]int{}
		for _, key := range strings.Fields("SHO PAS DRI SPD STR STA DEF HEA VIS TKL ACC CRO CON FIN SAV REF") {
			a[key] = 12
		}
		p := domain.PlayerSetup{PlayerID: id, Name: id, Number: j + 1, Position: pos, Attributes: a, Stamina: 100, Height: 180}
		if j < 8 {
			t.Players = append(t.Players, p)
		} else {
			t.Bench = append(t.Bench, p)
		}
	}
	return t
}
func sample() Launch {
	return Launch{Spec: pitch.Spec{MatchID: "fixture", Home: lineup("h"), Away: lineup("a"), Seed: 1988}, Speed: 1}
}
func order() pitch.Request {
	return pitch.Request{Key: "click-01", Revision: 0, Change: pitch.Change{Values: map[string]int{"attack_width": 3}}}
}

type stopwatch struct{ seconds atomic.Int64 }

func (w *stopwatch) now() time.Time { return time.Unix(1773333300+w.seconds.Load(), 0) }
func (w *stopwatch) host(t *testing.T, dir string) *Host {
	h, e := openAt(dir, w.now)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if err := h.Close(); err != nil {
			t.Error(err)
		}
	})
	return h
}

func TestDurableReplayWithUnobservedTime(t *testing.T) {
	var clock stopwatch
	dir := t.TempDir()
	h := clock.host(t, dir)
	g, err := h.create("trial", sample())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = h.create("trial", sample()); !errors.Is(err, errBusy) {
		t.Fatal(err)
	}
	if _, err = g.manager("other"); !errors.Is(err, errTeam) {
		t.Fatal("unrelated club")
	}
	clock.seconds.Store(3)
	ack, err := g.submit("h", order())
	if err != nil || ack.State != "pending" {
		t.Fatal(ack, err)
	}
	committed, err := os.ReadFile(filepath.Join(dir, "trial.json"))
	if err != nil {
		t.Fatal(err)
	}
	// Copy just the acknowledged file to a cold directory. No Close() or
	// periodic save on the source is needed for an exact replay.
	cold := t.TempDir()
	if err = os.WriteFile(filepath.Join(cold, "trial.json"), committed, 0600); err != nil {
		t.Fatal(err)
	}
	clock.seconds.Store(120)
	recovered := clock.host(t, cold)
	fresh := recovered.lookup("trial")
	before := fresh.snapshot().Frame
	if before.Tick != 120*pitch.Hz {
		t.Fatal("restart clock", before.Tick)
	}
	reference, err := pitch.New(sample().Spec)
	if err != nil {
		t.Fatal(err)
	}
	reference.Advance(3 * pitch.Hz)
	if _, err = reference.Submit(0, order()); err != nil {
		t.Fatal(err)
	}
	// The clock does not guarantee a dead ball within 120 seconds.
	// Derive the first legal application from actual stoppage play,
	// independently of the persisted request or the retry handler.
	for reference.Restart == nil && reference.Tick < pitch.Half {
		reference.TickOnce()
	}
	if reference.Restart == nil {
		t.Fatal("fixture has no restart")
	}
	restart := reference.Tick
	t.Logf("first restart %s at tick %d", reference.Restart.Why, restart)
	if restart > before.Tick {
		still, err := fresh.submit("h", order())
		if err != nil || still.Revision != ack.Revision || still.State != "pending" || fresh.snapshot().Frame.Seq != before.Seq {
			t.Fatal("request applied or duplicated during live play", still, err)
		}
		clock.seconds.Store(int64((restart + pitch.Hz - 1) / pitch.Hz))
	}
	reference.Advance(int(clock.seconds.Load()) * pitch.Hz)
	retried, err := fresh.submit("h", order())
	if err != nil || retried.Revision != ack.Revision || retried.State != "applied" {
		t.Fatal("retry after restart", retried, err)
	}
	if reference.Frame().Seq != fresh.snapshot().Frame.Seq {
		t.Fatal("duplicated on retry")
	}
	tactics := 0
	for _, e := range reference.Events {
		if e.Kind == "tactics" {
			tactics++
			if e.Tick != restart {
				t.Fatal("order outside restart", e)
			}
		}
	}
	if tactics != 1 {
		t.Fatal("tactics event count", tactics)
	}
	compare := func() {
		fresh.mu.RLock()
		a, _ := fresh.match.Save()
		fresh.mu.RUnlock()
		b, _ := reference.Save()
		if !bytes.Equal(a, b) {
			t.Fatal("different reconstruction")
		}
	}
	compare()
	clock.seconds.Store(5000)
	reference.Advance(5000 * pitch.Hz)
	// No spectators, no reads or commands while the independent ticker runs.
	until := time.Now().Add(8 * time.Second)
	for {
		fresh.mu.RLock()
		done := fresh.match.Stage == pitch.Finished && fresh.saved == fresh.match.Tick
		fresh.mu.RUnlock()
		if done {
			break
		}
		if time.Now().After(until) {
			t.Fatal("no progression without spectators")
		}
		time.Sleep(time.Millisecond * 10)
	}
	compare()
	raw, err := os.ReadFile(filepath.Join(cold, "trial.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = recovered.Close(); err != nil {
		t.Fatal(err)
	}
	raw[len(raw)/2] ^= 2
	if err = os.WriteFile(filepath.Join(cold, "trial.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = openAt(cold, clock.now); err == nil {
		t.Fatal("accepted corrupt snapshot")
	}
}

func TestRejectedWriteStaleRequestAndConcurrentRetry(t *testing.T) {
	var clock stopwatch
	h := clock.host(t, t.TempDir())
	var fail atomic.Bool
	h.write = func(dir string, r record) (bool, error) {
		if fail.Load() {
			return false, errors.New("injected full disk")
		}
		return persist(dir, r)
	}
	g, e := h.create("edit", sample())
	if e != nil {
		t.Fatal(e)
	}
	fail.Store(true)
	if _, e = g.submit("h", order()); !errors.Is(e, errDisk) {
		t.Fatal("unexpected write ack", e)
	}
	state, e := g.manager("h")
	if e != nil || state.Revision != 0 || state.Tactics["attack_width"] != 2 || len(state.Receipts) != 0 {
		t.Fatal("partial write")
	}
	fail.Store(false)
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ack, e := g.submit("h", order())
			if e != nil || ack.State != "applied" {
				t.Errorf("retry: %v %v", ack, e)
			}
		}()
	}
	wg.Wait()
	state, _ = g.manager("h")
	if len(state.Receipts) != 1 || state.Tactics["attack_width"] != 3 {
		t.Fatal("duplicate edits")
	}
	r := order()
	r.Values["attack_width"] = 1
	if _, e = g.submit("h", r); e == nil {
		t.Fatal("key collision accepted")
	}
}

func TestPublicClockAndResume(t *testing.T) {
	var clock stopwatch
	h := clock.host(t, t.TempDir())
	server := httptest.NewServer(h.Handler())
	defer server.Close()
	launch := sample()
	launch.StartsAt = clock.now().Add(10 * time.Second).UnixMilli()
	body, _ := json.Marshal(launch)
	url := server.URL + "/games/cup"
	response, e := http.Post(url, "application/json", bytes.NewBuffer(body))
	if e != nil {
		t.Fatal(e)
	}
	if response.StatusCode != 201 {
		t.Fatal(response.StatusCode)
	}
	response.Body.Close()
	code := func(path string, want int) {
		res, err := http.Get(url + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != want {
			t.Fatal(path, res.StatusCode, want)
		}
	}
	code("", 425)
	code("/feed", 425)
	clock.seconds.Store(10)
	code("", 200)
	code("/managers/another", 403)
	code("/feed?after=99999", 409)
	code("/feed?after=-1", 409)
	g := h.lookup("cup")
	g.mu.Lock()
	if g.match.Tick != 0 || g.match.Stage == pitch.Finished {
		t.Fatal("future frame")
	}
	clock.seconds.Store(70)
	g.advance()
	g.mu.Unlock()
	req, _ := http.NewRequest("GET", url+"/feed?after=0", nil)
	req.Header.Set("Last-Event-ID", "1")
	stream, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()
	reader := bufio.NewReader(stream.Body)
	first, _ := reader.ReadString('\n')
	data, _ := reader.ReadString('\n')
	var view Update
	if err = json.Unmarshal([]byte(strings.TrimPrefix(data, "data: ")), &view); err != nil {
		t.Fatal(err)
	}
	if len(view.Events) == 0 || view.Events[0].Seq != 2 || view.Events[len(view.Events)-1].Seq != view.Frame.Seq || first != fmt.Sprintf("id: %d\n", view.Frame.Seq) {
		t.Fatal("event gap", first)
	}
	if view.Frame.Tick != 60*pitch.Hz {
		t.Fatal(view.Frame.Tick)
	}
	for _, secret := range []string{"fitness", "tactics", "random", "seed", "pending", "fingerprint", "attributes"} {
		if strings.Contains(strings.ToLower(data), secret) {
			t.Fatal("private data", secret)
		}
	}
	// Let the spectator fall behind. The already-serialized frame remains
	// valid while the service continues. Disconnect and resume after finish.
	stream.Body.Close()
	clock.seconds.Store(4200)
	g.mu.Lock()
	g.advance()
	g.mu.Unlock()
	stream, err = http.Get(fmt.Sprintf("%s/feed?after=%d", url, view.Frame.Seq))
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()
	packet, err := io.ReadAll(stream.Body)
	if err != nil {
		t.Fatal(err)
	}
	var end Update
	if err = json.Unmarshal(bytes.TrimPrefix(bytes.Split(packet, []byte("\n"))[1], []byte("data: ")), &end); err != nil {
		t.Fatal(err)
	}
	if end.Frame.Stage != pitch.Finished || end.Events[0].Seq != view.Frame.Seq+1 || end.Events[len(end.Events)-1].Kind != "end" {
		t.Fatal("tail missing")
	}
}
