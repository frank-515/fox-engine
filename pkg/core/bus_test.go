package core

import "testing"

type ping struct{ N int }
type pong struct{ N int }

func TestBusDeliversOnFlushOnly(t *testing.T) {
	bus := NewBus()
	got := 0
	Subscribe(bus, func(e ping) { got += e.N })

	Publish(bus, ping{N: 3})
	if got != 0 {
		t.Fatalf("event must not be delivered before Flush, got %d", got)
	}
	if bus.Len() != 1 {
		t.Fatalf("expected 1 queued event, got %d", bus.Len())
	}

	Flush(bus)
	if got != 3 {
		t.Fatalf("expected handler to run, got %d", got)
	}
	if bus.Len() != 0 {
		t.Fatalf("queue must be empty after Flush, got %d", bus.Len())
	}
}

func TestBusIgnoresUnsubscribedTypes(t *testing.T) {
	bus := NewBus()
	hits := 0
	Subscribe(bus, func(e pong) { hits++ })

	Publish(bus, ping{N: 1})
	Flush(bus)

	if hits != 0 {
		t.Fatalf("handler for another type must not run, got %d", hits)
	}
}

func TestBusKeepsPublicationOrder(t *testing.T) {
	bus := NewBus()
	var seen []int
	Subscribe(bus, func(e ping) { seen = append(seen, e.N) })

	for i := 1; i <= 3; i++ {
		Publish(bus, ping{N: i})
	}
	Flush(bus)

	if len(seen) != 3 || seen[0] != 1 || seen[1] != 2 || seen[2] != 3 {
		t.Fatalf("expected order [1 2 3], got %v", seen)
	}
}

func TestBusDefersCascadedEventsToOneFrame(t *testing.T) {
	bus := NewBus()
	depth := 0
	Subscribe(bus, func(e ping) {
		depth++
		if e.N > 1 {
			Publish(bus, ping{N: e.N - 1})
		}
	})

	Publish(bus, ping{N: 3})
	Flush(bus)

	if depth != 1 {
		t.Fatalf("cascaded event must wait for the next Flush, got %d deliveries", depth)
	}
	if bus.Len() != 1 {
		t.Fatalf("expected cascade to be queued, got %d", bus.Len())
	}
}

func TestBusClearDropsPendingEvents(t *testing.T) {
	bus := NewBus()
	hits := 0
	Subscribe(bus, func(e ping) { hits++ })

	Publish(bus, ping{N: 1})
	bus.Clear()
	Flush(bus)

	if hits != 0 {
		t.Fatalf("cleared events must not be delivered, got %d", hits)
	}
}
