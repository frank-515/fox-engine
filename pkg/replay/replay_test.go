package replay

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strings"
	"testing"
)

func sample(t *testing.T) *Replay {
	t.Helper()
	r := New("ember", 3, 60)
	for i := 0; i < 300; i++ {
		r.Frame(uint32(i / 50))
	}
	r.SetMeta("mods", "thin,swift")
	return r
}

func TestRoundTrip(t *testing.T) {
	r := sample(t)
	sums := []uint64{11, 22, 33}
	for i, s := range sums {
		r.Checks = append(r.Checks, Check{Tick: uint64((i + 1) * 50), Sum: s})
	}
	data, err := r.Encode()
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	got, err := Decode(data)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Seed != 3 || got.TPS != 60 || got.Game != "ember" {
		t.Fatalf("header round trip: %+v", got.Header)
	}
	if got.Ticks != 300 || got.Len() != 300 {
		t.Fatalf("ticks = %d, len = %d", got.Ticks, got.Len())
	}
	if len(got.Frames) != len(r.Frames) {
		t.Fatalf("frames %d != %d", len(got.Frames), len(r.Frames))
	}
	for i := range r.Frames {
		if got.Frames[i] != r.Frames[i] {
			t.Fatalf("frame %d: %d != %d", i, got.Frames[i], r.Frames[i])
		}
	}
	if got.Meta["mods"] != "thin,swift" {
		t.Fatalf("meta lost: %v", got.Meta)
	}
	if len(got.Checks) != 3 || got.Checks[2].Sum != 33 || got.Checks[1].Tick != 100 {
		t.Fatalf("checks lost: %+v", got.Checks)
	}
}

// The file has to be byte-stable: two peers compare files to know they agree, so
// encoding the same replay twice must not differ.
func TestEncodeIsStable(t *testing.T) {
	r := sample(t)
	a, err := r.Encode()
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("encode is not deterministic")
	}
}

// Run-length encoding is the only compression in the format; a held direction is
// the common case, so 600 identical frames must cost a handful of bytes.
func TestRLECompressesHeldInput(t *testing.T) {
	held := New("ember", 1, 60)
	steady := New("ember", 1, 60)
	for i := 0; i < 3600; i++ {
		held.Frame(2)
		steady.Frame(uint32(i % 7))
	}
	a, err := held.Encode()
	if err != nil {
		t.Fatal(err)
	}
	b, err := steady.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if len(a) >= len(b) {
		t.Fatalf("held input should be smaller: held %d, varying %d", len(a), len(b))
	}
}

func TestDecodeRejectsForeignFile(t *testing.T) {
	if _, err := Decode([]byte("PNG\x00\x01\x02")); !errors.Is(err, ErrNotAReplay) {
		t.Fatalf("err = %v, want ErrNotAReplay", err)
	}
	if _, err := Decode(nil); !errors.Is(err, ErrNotAReplay) {
		t.Fatalf("empty: %v", err)
	}
}

func TestDecodeRejectsVersion(t *testing.T) {
	r := sample(t)
	data, err := r.Encode()
	if err != nil {
		t.Fatal(err)
	}
	// Bump the version inside the JSON header, keeping the length intact.
	at := bytes.Index(data, []byte(`"version":1`))
	if at < 0 {
		t.Fatal("header has no version field")
	}
	data[at+len(`"version":`)] = '9'
	if _, err := Decode(data); !errors.Is(err, ErrVersion) {
		t.Fatalf("err = %v, want ErrVersion", err)
	}
}

func TestDecodeRejectsTruncated(t *testing.T) {
	r := sample(t)
	data, err := r.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decode(data[:len(data)-8]); err == nil {
		t.Fatal("truncated file decoded")
	}
	// A header length pointing past the end is a malformed file, not a crash.
	bad := append([]byte(Magic+"\n"), 0, 0, 0xff, 0xff)
	if _, err := Decode(bad); err == nil {
		t.Fatal("oversized header length accepted")
	}
}

// Replay() must hand out a snapshot. The recorder is still appending to its own
// frames when a caller keeps the result, and a shared slice would make a saved
// replay grow every tick until its own playback never ended.
func TestRecorderReplayIsSnapshot(t *testing.T) {
	rc := NewRecorder("ember", 7, 60, 60)
	rc.SetMeta("mods", "thin")
	for i := 0; i < 60; i++ {
		rc.Frame(1, func() uint64 { return 99 })
	}
	snap := rc.Replay()
	before := snap.Len()
	if before != 60 {
		t.Fatalf("snapshot len = %d", before)
	}
	if snap.Meta["mods"] != "thin" {
		t.Fatalf("SetMeta did not reach the recording: %v", snap.Meta)
	}
	for i := 0; i < 120; i++ {
		rc.Frame(1, func() uint64 { return 99 })
	}
	if snap.Len() != before {
		t.Fatalf("snapshot grew with the recorder: %d -> %d", before, snap.Len())
	}
	if rc.Replay().Len() != 180 {
		t.Fatalf("recorder len = %d", rc.Replay().Len())
	}
	// And the snapshot's checks must not be appended to either.
	if len(snap.Checks) != 1 {
		t.Fatalf("snapshot checks = %d", len(snap.Checks))
	}
}

func TestRecorderCadence(t *testing.T) {
	rc := NewRecorder("ember", 1, 60, 60)
	sum := uint64(0)
	for i := 0; i < 180; i++ {
		i := i
		rc.Frame(0, func() uint64 { sum++; return uint64(i) })
	}
	r := rc.Replay()
	if len(r.Checks) != 3 {
		t.Fatalf("checks = %d, want 3 (one per second of 180 ticks)", len(r.Checks))
	}
	for i, c := range r.Checks {
		want := uint64((i + 1) * 60)
		if c.Tick != want {
			t.Fatalf("check %d at tick %d, want %d", i, c.Tick, want)
		}
	}
}

func TestPlayerEndsAndVerifies(t *testing.T) {
	r := New("ember", 1, 60)
	for i := 0; i < 120; i++ {
		r.Frame(uint32(i % 3))
	}
	r.Checks = []Check{{Tick: 60, Sum: 0xaaaa}, {Tick: 120, Sum: 0xbbbb}}
	p := NewPlayer(r)
	for i := 1; i <= 120; i++ {
		m, ok := p.Next()
		if !ok {
			t.Fatalf("ended early at tick %d", i)
		}
		if m != uint32((i-1)%3) {
			t.Fatalf("tick %d mask %d", i, m)
		}
		sum := uint64(0xaaaa)
		if i == 120 {
			sum = 0xbbbb
		}
		if err := p.Verify(i, sum); err != nil {
			t.Fatalf("tick %d: %v", i, err)
		}
		if p.Tick() != i {
			t.Fatalf("Tick() = %d, want %d", p.Tick(), i)
		}
	}
	if _, ok := p.Next(); ok {
		t.Fatal("player kept going past the end")
	}
	if len(p.Failures()) != 0 {
		t.Fatalf("unexpected failures: %v", p.Failures())
	}
}

func TestPlayerReportsDesyncOnce(t *testing.T) {
	r := New("ember", 1, 60)
	for i := 0; i < 60; i++ {
		r.Frame(0)
	}
	r.Checks = []Check{{Tick: 30, Sum: 0x1111}}
	p := NewPlayer(r)
	for i := 1; i <= 60; i++ {
		p.Next()
		err := p.Verify(i, 0x2222)
		if i == 30 {
			if err == nil || !strings.Contains(err.Error(), "desync at tick 30") {
				t.Fatalf("tick 30: %v", err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("tick %d: unexpected %v", i, err)
		}
	}
	if n := len(p.Failures()); n != 1 {
		t.Fatalf("failures = %d, want 1", n)
	}
}

// A check that was never reached (playback stopped early) must not fire later at
// an unrelated tick.
func TestVerifySkipsStaleChecks(t *testing.T) {
	r := New("ember", 1, 60)
	r.Checks = []Check{{Tick: 10, Sum: 5}}
	p := NewPlayer(r)
	if err := p.Verify(40, 999); err != nil {
		t.Fatalf("stale check fired: %v", err)
	}
}

// The header length is a u32 written before the JSON; a file whose length says
// zero is not a header.
func TestDecodeRejectsEmptyHeader(t *testing.T) {
	var buf bytes.Buffer
	buf.WriteString(Magic + "\n")
	var n [4]byte
	binary.BigEndian.PutUint32(n[:], 0)
	buf.Write(n[:])
	if _, err := Decode(buf.Bytes()); err == nil {
		t.Fatal("empty header accepted")
	}
}
