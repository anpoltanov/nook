// Package live is the in-memory board event hub.
// Events are small. A client that falls behind the ring refetches the board.
package live

import "sync"

const ringSize = 64

// Event is one committed board change. Version is the board version.
type Event struct {
	Version int64  `json:"version"`
	Type    string `json:"type"`
	BoardID int64  `json:"board_id"`
	ListID  int64  `json:"list_id,omitempty"`
	CardID  int64  `json:"card_id,omitempty"`
}

// Hub fans out events for the boards that have changed since the process started.
type Hub struct {
	mu    sync.Mutex
	rings map[int64]*ring
	subs  map[int64]map[chan Event]struct{}
}

func New() *Hub {
	return &Hub{
		rings: map[int64]*ring{},
		subs:  map[int64]map[chan Event]struct{}{},
	}
}

// Publish stores the event and wakes subscribers. A subscriber that is not
// reading is dropped so a slow client cannot hold the process.
func (h *Hub) Publish(ev Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.rings[ev.BoardID]
	if r == nil {
		r = &ring{}
		h.rings[ev.BoardID] = r
	}
	r.push(ev)
	for ch := range h.subs[ev.BoardID] {
		select {
		case ch <- ev:
		default:
			delete(h.subs[ev.BoardID], ch)
			close(ch)
		}
	}
}

// Subscribe returns new events for the board. Cancel removes the subscription.
// Events already in the ring are not delivered here; use Replay for those.
func (h *Hub) Subscribe(boardID int64) (<-chan Event, func()) {
	ch := make(chan Event, 16)
	h.mu.Lock()
	if h.subs[boardID] == nil {
		h.subs[boardID] = map[chan Event]struct{}{}
	}
	h.subs[boardID][ch] = struct{}{}
	h.mu.Unlock()
	var once sync.Once
	cancel := func() {
		once.Do(func() {
			h.mu.Lock()
			if _, ok := h.subs[boardID][ch]; ok {
				delete(h.subs[boardID], ch)
				close(ch)
			}
			h.mu.Unlock()
		})
	}
	return ch, cancel
}

// Replay returns events whose version is greater than last.
// gap is true when the ring no longer holds the event the client asked for.
func (h *Hub) Replay(boardID, last int64) (events []Event, gap bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r := h.rings[boardID]
	if r == nil || r.n == 0 {
		return nil, false
	}
	oldest := r.oldest()
	if last > 0 && oldest.Version > last+1 {
		return nil, true
	}
	out := make([]Event, 0, r.n)
	r.each(func(ev Event) {
		if ev.Version > last {
			out = append(out, ev)
		}
	})
	return out, false
}

type ring struct {
	items [ringSize]Event
	pos   int
	n     int
}

func (r *ring) push(ev Event) {
	r.items[r.pos] = ev
	r.pos = (r.pos + 1) % ringSize
	if r.n < ringSize {
		r.n++
	}
}

func (r *ring) oldest() Event {
	if r.n < ringSize {
		return r.items[0]
	}
	return r.items[r.pos]
}

func (r *ring) each(fn func(Event)) {
	start := 0
	if r.n == ringSize {
		start = r.pos
	}
	for i := 0; i < r.n; i++ {
		fn(r.items[(start+i)%ringSize])
	}
}
