package ecs

import (
	"testing"

	"github.com/yohamta/donburi"

	"github.com/frank-515/fox-engine/pkg/core"
)

func TestSpawnAttachesComponents(t *testing.T) {
	w := New()
	e := w.Spawn(CTPosition, CTName)
	SetPos(e, core.V(10, 20))
	donburi.Get[Name](e, CTName).Value = "fox"

	if got := Pos(w.Entry(e.Entity())); got != core.V(10, 20) {
		t.Fatalf("position = %v", got)
	}
	if got := NameOf(e); got != "fox" {
		t.Fatalf("name = %q", got)
	}
	if w.Len() != 1 {
		t.Fatalf("world has %d entities", w.Len())
	}
}

func TestDestroyIsDeferredUntilFlush(t *testing.T) {
	w := New()
	e := w.Spawn(CTPosition)
	w.Destroy(e)

	if !e.Valid() {
		t.Fatal("entity vanished before Flush")
	}
	if w.Pending() != 1 || w.Len() != 1 {
		t.Fatalf("pending %d, len %d", w.Pending(), w.Len())
	}

	w.Flush()
	if w.Len() != 0 || w.Pending() != 0 {
		t.Fatalf("after flush: len %d, pending %d", w.Len(), w.Pending())
	}
	if e.Valid() {
		t.Fatal("entity still valid after flush")
	}
}

func TestDestroyTwiceIsHarmless(t *testing.T) {
	w := New()
	e := w.Spawn(CTPosition)
	w.Destroy(e)
	w.Destroy(e)
	w.Flush()
	if w.Len() != 0 {
		t.Fatalf("len = %d", w.Len())
	}
}

func TestEachVisitsOnlyEntitiesWithEveryComponent(t *testing.T) {
	w := New()
	withBoth := w.Spawn(CTPosition, CTVelo)
	w.Spawn(CTPosition)
	w.Spawn(CTVelo)

	seen := 0
	Each(w.World, func(e *donburi.Entry) {
		seen++
		if e.Entity() != withBoth.Entity() {
			t.Errorf("visited an entity missing a component")
		}
	}, CTPosition, CTVelo)

	if seen != 1 {
		t.Fatalf("visited %d entities", seen)
	}
}

func TestNameOfIsEmptyWithoutComponent(t *testing.T) {
	w := New()
	if got := NameOf(w.Spawn(CTPosition)); got != "" {
		t.Fatalf("name = %q", got)
	}
}
