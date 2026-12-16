package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/anpoltanov/nook/internal/live"
	"github.com/anpoltanov/nook/internal/store"
)

func (s *server) boardEvents(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r, false)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	_, version, err := s.st.BoardAccess(r.Context(), id, p.User.ID)
	if s.writeStoreErr(w, r, err) {
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	events, cancel := s.hub.Subscribe(id)
	defer cancel()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	fmt.Fprintf(w, ": open\n\n")
	flusher.Flush()

	if last, ok := lastEventID(r); ok {
		replayed, gap := s.hub.Replay(id, last)
		if gap || (len(replayed) == 0 && version > last) {
			writeSSE(w, live.Event{Version: version, Type: "resync", BoardID: id})
		} else {
			for _, ev := range replayed {
				writeSSE(w, ev)
			}
		}
		flusher.Flush()
	}

	interval := s.opt.eventInterval
	if interval <= 0 {
		interval = 25 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev, open := <-events:
			if !open || !s.streamAllowed(r.Context(), id, p) {
				return
			}
			writeSSE(w, ev)
			flusher.Flush()
		case <-ticker.C:
			if !s.streamAllowed(r.Context(), id, p) {
				return
			}
			fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

func (s *server) streamAllowed(ctx context.Context, boardID int64, p principal) bool {
	var user store.User
	var err error
	if p.TokenHash != "" {
		_, user, err = s.st.LookupAPIToken(ctx, p.TokenHash)
	} else {
		_, user, err = s.st.LookupSession(ctx, p.Session.TokenHash)
	}
	if err != nil || user.ID != p.User.ID {
		return false
	}
	_, _, err = s.st.BoardAccess(ctx, boardID, p.User.ID)
	return err == nil
}

func lastEventID(r *http.Request) (int64, bool) {
	raw := r.Header.Get("Last-Event-ID")
	if raw == "" {
		return 0, false
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 0 {
		return 0, false
	}
	return id, true
}

func writeSSE(w http.ResponseWriter, ev live.Event) {
	data, err := json.Marshal(ev)
	if err != nil {
		return
	}
	fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", ev.Version, ev.Type, data)
}
