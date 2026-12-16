package lockstep

import (
	"errors"
	"net"
	"sync"
	"testing"
	"time"
)

// The in-process transport is a stand-in. This is the real thing: one socket on
// loopback, two goroutines, a wall clock. If TryRecv's framing were wrong the two
// sides would eat half a frame and the worlds would split right here.
func TestRealSocketKeepsTwoWorldsTogether(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	client, err := Dial(ln.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer client.Close()
	conn, err := ln.Accept()
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	server := NewTCP(conn)
	defer server.Close()

	ends := [2]*TCP{client, server}

	// Wall clock, not a tick count: the two goroutines share a socket, so neither
	// can dictate how far the other got. Agreement is checked on the newest tick
	// both sides have fully confirmed, which is the strongest honest claim.
	var wg sync.WaitGroup
	sessions := make([]*Session, 2)
	errs := make([]error, 2)
	var mu sync.Mutex
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			fail := func(err error) {
				mu.Lock()
				errs[i] = err
				mu.Unlock()
			}
			cfg := Config{Players: 2, Local: uint8(i), Delay: 2, Horizon: 10}
			s, err := New(cfg, &tally{}, ends[i])
			if err != nil {
				fail(err)
				return
			}
			mu.Lock()
			sessions[i] = s
			mu.Unlock()
			// Pace like a game, not like a benchmark: 60 ticks a second leaves the
			// socket idle most of the time, which is the only regime where a real
			// session lives. Running flat out would only measure how fast the queues
			// overflow.
			for s.Tick() < 300 {
				err := s.Submit(inputFor(uint8(i), s.Tick()+uint64(cfg.Delay)))
				if errors.Is(err, ErrBacklog) {
					time.Sleep(500 * time.Microsecond)
					continue
				}
				if err != nil {
					fail(err)
					return
				}
				if _, err := s.Step(); err != nil {
					fail(err)
					return
				}
				time.Sleep(1500 * time.Microsecond)
			}
			// Let the pipe empty without adding input, so the last frames land.
			for j := 0; j < 40; j++ {
				if _, err := s.Step(); err != nil {
					fail(err)
					return
				}
				time.Sleep(2 * time.Millisecond)
			}
			if d := s.Desync(); d != nil {
				fail(d)
				return
			}
		}(i)
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("player %d: %v", i, err)
		}
	}
	a, b := sessions[0], sessions[1]
	if a == nil || b == nil {
		t.Fatal("a session never started")
	}
	if a.Tick() < 30 || b.Tick() < 30 {
		t.Fatalf("too few ticks over a socket: %d and %d", a.Tick(), b.Tick())
	}
	// Walk back from the newest tick both ran until both have it confirmed.
	for tick := minTick(a.Tick(), b.Tick()); tick > 0; tick-- {
		if !a.confirmed(tick-1) || !b.confirmed(tick-1) {
			continue
		}
		h0, ok0 := a.HashAt(tick - 1)
		h1, ok1 := b.HashAt(tick - 1)
		if !ok0 || !ok1 {
			continue
		}
		if h0 != h1 {
			t.Fatalf("tick %d differs over a socket: %016x vs %016x", tick-1, h0, h1)
		}
		return
	}
	t.Fatal("no confirmed tick in common")
}

func minTick(a, b uint64) uint64 {
	if a < b {
		return a
	}
	return b
}
