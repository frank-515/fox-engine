package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"
)

// Streaming exists so that a ten-minute track costs the same memory as a ten
// second one. The tests here measure that claim instead of trusting it: a source
// that has been read whole by the time the first chunk is out would be reporting
// the track length, not the pipe.

// fakeStreamBackend is a device that can take a reader, and remembers it so the
// test can drain the stream at its own pace instead of the audio thread's.
type fakeStreamBackend struct {
	fakeBackend
	r io.Reader
}

func (b *fakeStreamBackend) NewStreamReader(r io.Reader) (Voice, error) {
	b.r = r
	v := &fakeVoice{}
	b.voices = append(b.voices, v)
	return v, nil
}

// countReader counts the bytes the producer pulled out of the file.
type countReader struct {
	rs io.ReadSeeker
	n  int
}

func (c *countReader) Read(p []byte) (int, error) {
	n, err := c.rs.Read(p)
	c.n += n
	return n, err
}

func (c *countReader) Seek(off int64, whence int) (int64, error) {
	return c.rs.Seek(off, whence)
}

// chunkBytes is one pipe's worth of 16-bit stereo at 44.1 kHz.
func chunkBytes() int { return int(44100*streamChunkSeconds) * 4 }

// silenceWAV builds a silent 16-bit stereo WAV of the given length. A real file
// is what a caller passes, and it is the only way to exercise the RIFF walk.
func silenceWAV(rate, seconds int) []byte {
	dataLen := rate * seconds * 4
	var b []byte
	b = append(b, 'R', 'I', 'F', 'F')
	b = binary.LittleEndian.AppendUint32(b, uint32(36+dataLen))
	b = append(b, 'W', 'A', 'V', 'E')
	b = append(b, 'f', 'm', 't', ' ')
	b = binary.LittleEndian.AppendUint32(b, 16)
	b = binary.LittleEndian.AppendUint16(b, 1) // PCM
	b = binary.LittleEndian.AppendUint16(b, 2) // stereo
	b = binary.LittleEndian.AppendUint32(b, uint32(rate))
	b = binary.LittleEndian.AppendUint32(b, uint32(rate*4)) // byte rate
	b = binary.LittleEndian.AppendUint16(b, 4)              // block align
	b = binary.LittleEndian.AppendUint16(b, 16)             // bits
	b = append(b, 'd', 'a', 't', 'a')
	b = binary.LittleEndian.AppendUint32(b, uint32(dataLen))
	return append(b, make([]byte, dataLen)...)
}

func TestOpenMusicNeedsADevice(t *testing.T) {
	s := New(nil)
	src := &countReader{rs: bytes.NewReader(silenceWAV(44100, 1))}
	if err := s.OpenMusic(src, FormatWAV); !errors.Is(err, ErrNoBackend) {
		t.Fatalf("OpenMusic with no backend = %v, want ErrNoBackend", err)
	}
}

func TestOpenMusicRefusesADeviceThatCannotStream(t *testing.T) {
	s := New(&fakeBackend{}) // a device that only takes whole clips
	src := &countReader{rs: bytes.NewReader(silenceWAV(44100, 1))}
	if err := s.OpenMusic(src, FormatWAV); !errors.Is(err, ErrStreamUnsupported) {
		t.Fatalf("OpenMusic = %v, want ErrStreamUnsupported", err)
	}
}

func TestOpenMusicRefusesTheWrongSampleRate(t *testing.T) {
	be := &fakeStreamBackend{}
	s := New(be)
	src := &countReader{rs: bytes.NewReader(silenceWAV(22050, 1))}
	if err := s.OpenMusic(src, FormatWAV); !errors.Is(err, ErrStreamUnsupported) {
		t.Fatalf("OpenMusic at 22 kHz = %v, want ErrStreamUnsupported", err)
	}
	if be.r != nil {
		t.Fatal("a refused stream still reached the device")
	}
}

func TestOpenMusicReadsThePipeNotTheTrack(t *testing.T) {
	be := &fakeStreamBackend{}
	s := New(be)
	const seconds = 30 // 5.3 MB decoded: far more than the pipe, cheap in CI
	src := &countReader{rs: bytes.NewReader(silenceWAV(44100, seconds))}
	if err := s.OpenMusic(src, FormatWAV); err != nil {
		t.Fatalf("OpenMusic: %v", err)
	}
	defer s.StopMusic(0)
	if be.r == nil {
		t.Fatal("the device was never given a reader")
	}
	if got := s.MusicName(); got != "stream" {
		t.Fatalf("music name = %q, want \"stream\"", got)
	}

	// Drain one chunk. The producer is allowed to fill the ring plus one chunk
	// while it waits for room, and nothing beyond that — that ceiling is the
	// feature. A whole-track implementation would show 5.3 MB here.
	buf := make([]byte, 4096)
	for read := 0; read < chunkBytes()/len(buf); read++ {
		if _, err := be.r.Read(buf); err != nil {
			t.Fatalf("read %d: %v", read, err)
		}
	}
	ceiling := 3 * chunkBytes()
	if src.n > ceiling {
		t.Fatalf("producer read %d bytes for one chunk, want at most %d of %d",
			src.n, ceiling, 44100*seconds*4)
	}
	if src.n == 0 {
		t.Fatal("producer read nothing")
	}
}

func TestAStreamLoopsByRewindingItself(t *testing.T) {
	be := &fakeStreamBackend{}
	s := New(be)
	src := &countReader{rs: bytes.NewReader(silenceWAV(44100, 1))}
	if err := s.OpenMusic(src, FormatWAV); err != nil {
		t.Fatalf("OpenMusic: %v", err)
	}
	defer s.StopMusic(0)

	// Three seconds of audio out of a one second file: everything after the first
	// second can only come from the reader having rewound the source.
	buf := make([]byte, 4096)
	for read := 0; read < 3*chunkBytes()/len(buf); read++ {
		if _, err := be.r.Read(buf); err != nil {
			t.Fatalf("read %d: %v", read, err)
		}
	}
	if src.n < 44100*4 {
		t.Fatalf("source read %d bytes, want more than one file length (%d)", src.n, 44100*4)
	}
}
