package broadcast

import (
	"bytes"
	"errors"
	"fmt"
	"time"

	"match-engine/internal/pitch"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestOneDamagedArchiveDoesNotStopUnaffectedFixtures(t *testing.T) {
	dir := t.TempDir()
	var c stopwatch
	h := c.host(t, dir)
	if _, err := h.create("good", sample()); err != nil {
		t.Fatal(err)
	}
	if err := h.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "bad.json")
	data := []byte("truncated record")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	c.seconds.Store(120)
	restored := c.host(t, dir)
	if g := restored.lookup("good"); g == nil || g.snapshot().Frame.Tick != 2400 {
		t.Fatal("unaffected game unavailable")
	}
	if _, err := restored.create("bad", sample()); !errors.Is(err, errBusy) {
		t.Fatalf("overwrote reserved ID: %v", err)
	}
	buf, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(data, buf) {
		t.Fatal("damaged archive was modified")
	}
	w := httptest.NewRecorder()
	restored.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/games/bad", nil))
	if w.Code != 503 {
		t.Fatal(w.Code)
	}
	w = httptest.NewRecorder()
	restored.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/health", nil))
	if !bytes.Contains(w.Body.Bytes(), []byte(`"unavailable":1`)) {
		t.Fatal("failure invisible in health")
	}
}

func TestRoundClockCorrectionDoesNotRewindOrOverwrite(t *testing.T) {
	dir := t.TempDir()
	started := time.Unix(1773333300, 0)
	m, err := pitch.New(sample().Spec)
	if err != nil {
		t.Fatal(err)
	}
	m.Advance(10 * pitch.Hz)
	data, err := m.Save()
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 128; i++ {
		if ok, err := persist(dir, record{format, fmt.Sprintf("g-%03d", i), started.UnixNano(), 1, data}); !ok || err != nil {
			t.Fatal(i, err)
		}
	}
	path := filepath.Join(dir, "g-001.json")
	if err := os.WriteFile(path, []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	now := func() time.Time { return started.Add(9500 * time.Millisecond) }
	h, err := openAt(dir, now)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	if len(h.games) != 127 || len(h.unavailable) != 1 {
		t.Fatalf("recovery: %d available %d quarantined", len(h.games), len(h.unavailable))
	}
	for _, game := range h.games {
		if game.snapshot().Frame.Tick != 10*pitch.Hz {
			t.Fatal("rewound after clock correction")
		}
	}
	if _, _, err := readRecord(filepath.Join(dir, "g-002.json"), started.Add(time.Second)); err == nil {
		t.Fatal("accepted gross clock skew")
	}
}
