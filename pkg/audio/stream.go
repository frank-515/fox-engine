package audio

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/hajimehoshi/go-mp3"
	"github.com/jfreymuth/oggvorbis"
)

// Streamer is the optional half of a Backend that can play a stream it did not
// have to decode first. The two halves are separate because they cost different
// things: NewVoice copies a whole clip into the device, NewStreamReader keeps
// reading, which is the only way a ten-minute track stays under a megabyte.
//
// A backend without it still works: OpenMusic reports ErrStreamUnsupported and
// the caller can decode the file whole and hand it to PlayMusic.
type Streamer interface {
	NewStreamReader(r io.Reader) (Voice, error)
}

// ErrStreamUnsupported is returned by OpenMusic when the container cannot be
// read in chunks (a WAV that is not 16-bit PCM, say). The message names the
// reason, because "它不能流式" without a reason is a bug report nobody can act on.
var ErrStreamUnsupported = errors.New("audio: container cannot be streamed")

// streamChunkSeconds is how much audio one decode step produces. It is the size
// of the pipe, not of the track: half a second is long enough that the device
// never starves on a busy frame, and short enough that the buffer stays 88 KB.
const streamChunkSeconds = 0.5

// sampleRate is the rate the device runs at. It is checked here as well as in
// the device adapter because a stream has to be refused before it is handed
// over, not after half of it has played at the wrong pitch.
const sampleRate = 44100

// OpenMusic starts a looping track from a seekable stream, decoding it a chunk
// at a time. Memory is bounded by streamChunkSeconds, not by the length of the
// track; MusicName and StopMusic behave exactly as they do for PlayMusic.
//
//	ok, _ := os.Open("bgm.ogg")
//	sys.OpenMusic(ok, audio.FormatOGG)
//
// The track is not in the clip table: it has no name to Play, and looping is
// decided by the reader (which rewinds the source at the end).
func (s *System) OpenMusic(rs io.ReadSeeker, format Format) error {
	if rs == nil {
		return errors.New("audio: OpenMusic needs a readable stream")
	}
	if s.be == nil {
		return ErrNoBackend
	}
	st, ok := s.be.(Streamer)
	if !ok {
		return ErrStreamUnsupported
	}
	src, err := newByteSource(rs, format)
	if err != nil {
		return err
	}
	if src.Rate() != sampleRate {
		return fmt.Errorf("%w: stream is %dHz, want %dHz", ErrStreamUnsupported, src.Rate(), sampleRate)
	}
	v, err := st.NewStreamReader(newStreamReader(src))
	if err != nil {
		return err
	}
	v.SetLooping(true)
	if s.music != nil {
		s.music.Stop()
		closeVoice(s.music)
	}
	s.music, s.musicName = v, "stream"
	s.mv, s.mt = 0, 1
	s.mrate = rateFor(0, 1, 0)
	v.SetVolume(0)
	v.Play()
	return nil
}

// byteSource is a container reader reduced to one shape: 16-bit little-endian
// interleaved stereo frames at Rate(). Reset rewinds for the loop.
type byteSource interface {
	Read(p []byte) (int, error)
	Reset() error
	Rate() int
	Channels() int
}

// newByteSource picks a reader for the container, and widens mono to stereo here
// so every reader above this line has exactly one frame layout to think about.
func newByteSource(rs io.ReadSeeker, f Format) (byteSource, error) {
	if _, err := rs.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	var src byteSource
	var err error
	switch f {
	case FormatWAV:
		src, err = newWAVSource(rs)
	case FormatOGG:
		src, err = newOGGSource(rs)
	case FormatMP3:
		src, err = newMP3Source(rs)
	default:
		return nil, ErrUnknownFormat
	}
	if err != nil {
		return nil, err
	}
	if src.Channels() == 1 {
		return &stereoSource{inner: src}, nil
	}
	return src, nil
}

// stereoSource duplicates each mono frame. It is the cheapest place to do the
// widening: once, on the way to the ring, instead of inside every read.
type stereoSource struct {
	inner byteSource
	buf   []byte
}

func (s *stereoSource) Read(p []byte) (int, error) {
	frames := len(p) / 4
	if frames == 0 {
		return 0, io.ErrShortBuffer
	}
	if cap(s.buf) < frames*2 {
		s.buf = make([]byte, frames*2)
	}
	m, err := s.inner.Read(s.buf[:frames*2])
	nf := m / 2
	for i := nf - 1; i >= 0; i-- {
		p[i*4+0] = s.buf[i*2+0]
		p[i*4+1] = s.buf[i*2+1]
		p[i*4+2] = s.buf[i*2+0]
		p[i*4+3] = s.buf[i*2+1]
	}
	return nf * 4, err
}

func (s *stereoSource) Reset() error  { return s.inner.Reset() }
func (s *stereoSource) Rate() int     { return s.inner.Rate() }
func (s *stereoSource) Channels() int { return 2 }

// wavSource streams the data chunk of a 16-bit PCM wav. Anything else (8-bit,
// 24-bit, float, ADPCM) is refused rather than played as noise.
type wavSource struct {
	r        io.ReadSeeker
	dataLen  int64
	rate     int
	channels int
	left     int64
}

func newWAVSource(rs io.ReadSeeker) (byteSource, error) {
	var hdr [12]byte
	if _, err := io.ReadFull(rs, hdr[:]); err != nil {
		return nil, err
	}
	if string(hdr[0:4]) != "RIFF" || string(hdr[8:12]) != "WAVE" {
		return nil, ErrUnknownFormat
	}
	src := &wavSource{r: rs}
	var fmtOK bool
	for {
		var ch [8]byte
		if _, err := io.ReadFull(rs, ch[:]); err != nil {
			return nil, fmt.Errorf("%w: no data chunk", ErrStreamUnsupported)
		}
		id := string(ch[0:4])
		size := int64(binary.LittleEndian.Uint32(ch[4:8]))
		switch id {
		case "fmt ":
			buf := make([]byte, size)
			if _, err := io.ReadFull(rs, buf); err != nil {
				return nil, err
			}
			if size < 16 {
				return nil, ErrStreamUnsupported
			}
			format := binary.LittleEndian.Uint16(buf[0:2])
			src.channels = int(binary.LittleEndian.Uint16(buf[2:4]))
			src.rate = int(binary.LittleEndian.Uint32(buf[4:8]))
			bits := binary.LittleEndian.Uint16(buf[14:16])
			if format != 1 || bits != 16 {
				return nil, fmt.Errorf("%w: wav is format %d / %d bit, want 1 / 16", ErrStreamUnsupported, format, bits)
			}
			fmtOK = true
		case "data":
			if !fmtOK {
				return nil, ErrStreamUnsupported
			}
			src.dataLen, src.left = size, size
			return src, nil
		default:
			// Skip unknown chunks (LIST, fact, …) without reading them into memory.
			if _, err := rs.Seek(size, io.SeekCurrent); err != nil {
				return nil, err
			}
		}
	}
}

func (w *wavSource) Read(p []byte) (int, error) {
	if w.left <= 0 {
		return 0, io.EOF
	}
	if int64(len(p)) > w.left {
		p = p[:w.left]
	}
	n, err := w.r.Read(p)
	w.left -= int64(n)
	if err == io.EOF && w.left > 0 {
		// A truncated file: report what was read, then EOF next time.
		err = nil
	}
	return n, err
}

func (w *wavSource) Reset() error {
	if _, err := w.r.Seek(-(w.dataLen - w.left), io.SeekCurrent); err != nil {
		return err
	}
	w.left = w.dataLen
	return nil
}

func (w *wavSource) Rate() int     { return w.rate }
func (w *wavSource) Channels() int { return w.channels }

// oggSource converts vorbis float32 samples to the 16-bit frames the device
// wants. The vorbis reader already streams: it decodes on demand.
type oggSource struct {
	rs   io.ReadSeeker
	r    *oggvorbis.Reader
	rate int
	buf  []float32
	off  int
}

func newOGGSource(rs io.ReadSeeker) (byteSource, error) {
	r, err := oggvorbis.NewReader(rs)
	if err != nil {
		return nil, err
	}
	return &oggSource{rs: rs, r: r, rate: r.SampleRate()}, nil
}

func (o *oggSource) Read(p []byte) (int, error) {
	ch := o.r.Channels()
	if len(p) < 2*ch {
		return 0, io.ErrShortBuffer
	}
	n := 0
	for n+2*ch <= len(p) {
		if o.off >= len(o.buf) {
			o.buf = make([]float32, 4096*ch)
			m, err := o.r.Read(o.buf)
			o.buf, o.off = o.buf[:m], 0
			if m == 0 {
				if err == nil {
					err = io.EOF
				}
				if n > 0 {
					return n, nil
				}
				return 0, err
			}
		}
		for o.off < len(o.buf) && n+2*ch <= len(p) {
			f := o.buf[o.off]
			if f > 1 {
				f = 1
			} else if f < -1 {
				f = -1
			}
			binary.LittleEndian.PutUint16(p[n:], uint16(int16(f*32767)))
			n += 2
			o.off++
		}
	}
	return n, nil
}

func (o *oggSource) Reset() error {
	if _, err := o.rs.Seek(0, io.SeekStart); err != nil {
		return err
	}
	r, err := oggvorbis.NewReader(o.rs)
	if err != nil {
		return err
	}
	o.r, o.buf, o.off = r, nil, 0
	return nil
}

func (o *oggSource) Rate() int     { return o.rate }
func (o *oggSource) Channels() int { return o.r.Channels() }

// mp3Source reads the decoder's 16-bit output straight through: go-mp3 already
// produces the byte layout the device plays.
type mp3Source struct {
	r    *mp3.Decoder
	rs   io.ReadSeeker
	rate int
}

func newMP3Source(rs io.ReadSeeker) (byteSource, error) {
	d, err := mp3.NewDecoder(rs)
	if err != nil {
		return nil, err
	}
	if d.SampleRate() <= 0 {
		return nil, ErrStreamUnsupported
	}
	return &mp3Source{r: d, rs: rs, rate: d.SampleRate()}, nil
}

func (m *mp3Source) Read(p []byte) (int, error) { return m.r.Read(p) }

func (m *mp3Source) Reset() error {
	if _, err := m.rs.Seek(0, io.SeekStart); err != nil {
		return err
	}
	d, err := mp3.NewDecoder(m.rs)
	if err != nil {
		return err
	}
	m.r = d
	return nil
}

func (m *mp3Source) Rate() int { return m.rate }

// go-mp3 always decodes to stereo, which is also what the device wants.
func (m *mp3Source) Channels() int { return 2 }

// streamReader is the ring buffer between a decoder and the device: a producer
// goroutine fills it half a second at a time and the consumer blocks until bytes
// are there. At EOF it rewinds the source, which is how a stream loops without
// knowing its length up front.
type streamReader struct {
	src byteSource

	mu     sync.Mutex
	cond   *sync.Cond
	ring   []byte
	r, w   int
	n      int
	closed bool
	err    error
	once   sync.Once
}

func newStreamReader(src byteSource) *streamReader {
	sr := &streamReader{src: src}
	// Half a second of 16-bit stereo: a constant, not a function of the track.
	sr.ring = make([]byte, int(float64(src.Rate())*streamChunkSeconds)*4)
	sr.cond = sync.NewCond(&sr.mu)
	go sr.fill()
	return sr
}

// fill is the producer: decode a chunk, put it in the ring, wait for room. It is
// the only reader of the source, so the decoder needs no locking of its own.
func (sr *streamReader) fill() {
	chunk := len(sr.ring) / 2
	if chunk < 4096 {
		chunk = 4096
	}
	tmp := make([]byte, chunk)
	for {
		sr.mu.Lock()
		for sr.n == len(sr.ring) && !sr.closed {
			sr.cond.Wait()
		}
		if sr.closed {
			sr.mu.Unlock()
			return
		}
		room := len(sr.ring) - sr.n
		sr.mu.Unlock()

		if room > len(tmp) {
			room = len(tmp)
		}
		n, err := sr.src.Read(tmp[:room])
		if n > 0 {
			sr.mu.Lock()
			for i := 0; i < n; i++ {
				sr.ring[sr.w] = tmp[i]
				sr.w = (sr.w + 1) % len(sr.ring)
				sr.n++
			}
			sr.cond.Broadcast()
			sr.mu.Unlock()
		}
		if err == io.EOF {
			// Loop: rewind and keep going. A stream that cannot be rewound ends.
			if rerr := sr.src.Reset(); rerr != nil {
				sr.fail(rerr)
				return
			}
			continue
		}
		if err != nil {
			sr.fail(err)
			return
		}
	}
}

func (sr *streamReader) fail(err error) {
	sr.mu.Lock()
	sr.err = err
	sr.mu.Unlock()
	sr.cond.Broadcast()
}

// Read blocks until it has something to hand over.
func (sr *streamReader) Read(p []byte) (int, error) {
	sr.mu.Lock()
	for sr.n == 0 && sr.err == nil && !sr.closed {
		sr.cond.Wait()
	}
	if sr.n == 0 {
		if sr.err != nil {
			err := sr.err
			sr.mu.Unlock()
			return 0, err
		}
		sr.mu.Unlock()
		return 0, io.EOF
	}
	n := len(p)
	if n > sr.n {
		n = sr.n
	}
	for i := 0; i < n; i++ {
		p[i] = sr.ring[sr.r]
		sr.r = (sr.r + 1) % len(sr.ring)
		sr.n--
	}
	sr.cond.Broadcast()
	sr.mu.Unlock()
	return n, nil
}

// Close stops the producer. The device calls it through the voice's Close.
func (sr *streamReader) Close() error {
	sr.once.Do(func() {
		sr.mu.Lock()
		sr.closed = true
		sr.mu.Unlock()
		sr.cond.Broadcast()
	})
	return nil
}
