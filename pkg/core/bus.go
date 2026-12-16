package core

import (
	"reflect"
	"sync"
)

// Bus is a typed publish/subscribe event bus.
//
// Publish never calls handlers directly: events are queued and delivered by
// Flush, which the engine runs once per frame after all fixed steps and
// updates. This keeps handlers from mutating the world in the middle of a
// physics step, and makes event order deterministic.
//
//	core.Subscribe(bus, func(e EnemyDied) { ... })
//	core.Publish(bus, EnemyDied{ID: 7})
//	core.Flush(bus) // usually done by the engine
type Bus struct {
	mu       sync.Mutex
	handlers map[reflect.Type][]any
	queue    []queuedEvent
}

type queuedEvent struct {
	typ reflect.Type
	val any
}

// NewBus returns an empty event bus.
func NewBus() *Bus {
	return &Bus{handlers: make(map[reflect.Type][]any)}
}

// Subscribe registers fn for every event of type T. It is not safe to call
// Subscribe while events are being flushed.
func Subscribe[T any](b *Bus, fn func(T)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	key := reflect.TypeOf((*T)(nil)).Elem()
	b.handlers[key] = append(b.handlers[key], fn)
}

// Publish queues an event of type T for delivery on the next Flush.
func Publish[T any](b *Bus, event T) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.queue = append(b.queue, queuedEvent{
		typ: reflect.TypeOf((*T)(nil)).Elem(),
		val: event,
	})
}

// Flush delivers every queued event in publication order.
//
// Events published by handlers are not delivered in the same Flush: they land
// in the next one. That is intentional, it prevents an infinite cascade inside
// a single frame.
func Flush(b *Bus) {
	b.mu.Lock()
	pending := b.queue
	b.queue = nil
	b.mu.Unlock()

	for _, ev := range pending {
		b.mu.Lock()
		list := make([]any, len(b.handlers[ev.typ]))
		copy(list, b.handlers[ev.typ])
		b.mu.Unlock()

		for _, h := range list {
			fn := reflect.ValueOf(h)
			fn.Call([]reflect.Value{reflect.ValueOf(ev.val)})
		}
	}
}

// Len reports how many events are waiting to be flushed.
func (b *Bus) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.queue)
}

// Reset drops every queued event and every handler. It is the bus half of a
// shutdown: after it, a stale closure can no longer be called by a late Flush,
// and the closed-over world can be collected.
func (b *Bus) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.handlers = make(map[reflect.Type][]any)
	b.queue = nil
}

// Clear drops queued events without delivering them.
func (b *Bus) Clear() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.queue = nil
}
