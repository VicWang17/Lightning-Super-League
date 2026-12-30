package broadcast

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"match-engine/internal/pitch"
	"net/http"
	"strconv"
	"time"
)

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
func fail(w http.ResponseWriter, status int, err error) {
	switch {
	case errors.Is(err, errTeam):
		status = 403
	case errors.Is(err, errDisk), errors.Is(err, errClosed):
		status = 503
	case errors.Is(err, errBusy):
		status = 409
	}
	writeJSON(w, status, map[string]string{"detail": err.Error()})
}
func read(w http.ResponseWriter, r *http.Request, data any, limit int64) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	dec.DisallowUnknownFields()
	if dec.Decode(data) != nil || dec.Decode(&struct{}{}) != io.EOF {
		fail(w, 400, errors.New("指令格式错误"))
		return false
	}
	return true
}
func (h *Host) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"version": pitch.Version, "unavailable": len(h.unavailable)})
	})
	mux.HandleFunc("POST /games/{id}", func(w http.ResponseWriter, r *http.Request) {
		var body Launch
		if !read(w, r, &body, 512<<10) {
			return
		}
		g, err := h.create(r.PathValue("id"), body)
		if err != nil {
			fail(w, 422, err)
			return
		}
		writeJSON(w, 201, map[string]any{"trial": g.trial, "start_ms": g.started / int64(time.Millisecond), "speed": g.speed})
	})
	mux.HandleFunc("GET /fixtures/{fixture}/active", func(w http.ResponseWriter, r *http.Request) {
		h.mu.RLock()
		var active *game
		now := h.now().UnixNano()
		for _, g := range h.games {
			if g.started > now || active != nil && active.started >= g.started {
				continue
			}
			g.mu.RLock()
			if g.match.ID == r.PathValue("fixture") && g.match.Stage != pitch.Finished {
				active = g
			}
			g.mu.RUnlock()
		}
		h.mu.RUnlock()
		if active == nil {
			writeJSON(w, 200, nil)
			return
		}
		writeJSON(w, 200, map[string]any{"trial": active.trial, "speed": active.speed})
	})
	register := func(method string, f func(*game, http.ResponseWriter, *http.Request)) {
		mux.HandleFunc(method, func(w http.ResponseWriter, r *http.Request) {
			g := h.lookup(r.PathValue("id"))
			if h.unavailable[r.PathValue("id")] != nil {
				fail(w, 503, errors.New("该场比赛的存档暂时不可用，等待恢复"))
				return
			}
			if g == nil {
				fail(w, 404, errors.New("未找到该场试赛"))
				return
			}
			if h.now().UnixNano() < g.started {
				fail(w, 425, errors.New("试赛尚未开球"))
				return
			}
			f(g, w, r)
		})
	}
	register("GET /games/{id}", func(g *game, w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, g.snapshot())
	})
	register("GET /games/{id}/feed", (*game).stream)
	register("GET /games/{id}/managers/{team}", func(g *game, w http.ResponseWriter, r *http.Request) {
		m, err := g.manager(r.PathValue("team"))
		if err != nil {
			fail(w, 403, err)
			return
		}
		writeJSON(w, 200, m)
	})
	register("POST /games/{id}/managers/{team}", func(g *game, w http.ResponseWriter, r *http.Request) {
		var request pitch.Request
		if !read(w, r, &request, 8192) {
			return
		}
		ack, err := g.submit(r.PathValue("team"), request)
		if err != nil {
			fail(w, 409, err)
			return
		}
		writeJSON(w, 200, ack)
	})
	return mux
}

// Frame loss is safe; event loss isn't. Each cursor is the last event
// included in this packet. A slow subscriber skips frames, then catches up
// from its own cursor without ever back-pressuring the simulator.
func (g *game) stream(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("Last-Event-ID")
	if key == "" {
		key = r.URL.Query().Get("after")
	}
	after := 0
	if key != "" {
		var err error
		if after, err = strconv.Atoi(key); err != nil {
			fail(w, 400, errors.New("无效的事件游标"))
			return
		}
	}
	data, err := g.update(after)
	if err != nil {
		fail(w, 409, err)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	rc := http.NewResponseController(w)
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		payload, err := json.Marshal(data)
		if err != nil {
			return
		}
		_ = rc.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if _, err = fmt.Fprintf(w, "id: %d\ndata: %s\n\n", data.Frame.Seq, payload); err != nil {
			return
		}
		if rc.Flush() != nil || data.Frame.Stage == pitch.Finished {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-g.host.done:
			return
		case <-ticker.C:
		}
		data, err = g.update(data.Frame.Seq)
		if err != nil {
			return
		}
	}
}
