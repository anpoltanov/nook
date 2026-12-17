package live

import "testing"

func TestReplayGap(t *testing.T) {
	h := New()
	for i := int64(1); i <= ringSize+5; i++ {
		h.Publish(Event{Version: i, Type: "card.updated", BoardID: 1, CardID: i})
	}
	events, gap := h.Replay(1, 0)
	if gap || len(events) != ringSize {
		t.Fatalf("events %d gap %v", len(events), gap)
	}
	if events[0].Version != 6 {
		t.Fatalf("oldest %d", events[0].Version)
	}
	if _, gap := h.Replay(1, 1); !gap {
		t.Fatal("expected a gap behind the ring")
	}
	got, gap := h.Replay(1, events[0].Version)
	if gap || len(got) != ringSize-1 || got[0].Version != events[0].Version+1 {
		t.Fatalf("catch-up %d gap %v", len(got), gap)
	}
}

func TestSubscribe(t *testing.T) {
	h := New()
	ch, cancel := h.Subscribe(4)
	defer cancel()
	h.Publish(Event{Version: 1, Type: "card.moved", BoardID: 4, CardID: 9})
	ev := <-ch
	if ev.CardID != 9 || ev.Type != "card.moved" {
		t.Fatalf("%+v", ev)
	}
}
