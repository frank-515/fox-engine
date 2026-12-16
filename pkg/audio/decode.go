package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"

	"github.com/hajimehoshi/go-mp3"
	"github.com/jfreymuth/oggvorbis"
)

// Format is the container a clip arrived in. The decoder sniffs the bytes
// instead of trusting the file extension: a pak entry called "bgm.wav" that is
// really an ogg should play, and a wrong extension should not decide anything.
type Format string

const (
	FormatWAV     Format = "wav"
	FormatOGG     Format = "ogg"
	FormatMP3     Format = "mp3"
	FormatUnknown Format = ""
)

// String keeps log lines readable ("bgm: ogg 8.00s").
func (f Format) String() string {
	if f == FormatUnknown {
		return "unknown"
	}
	return string(f)
}

// ErrUnknownFormat is returned for bytes that are none of the three containers.
var ErrUnknownFormat = errors.New("audio: unrecognised container (want wav, ogg or mp3)")

// Sniff names the container from its first bytes.
//
//	RIFF....WAVE  -> wav
//	OggS          -> ogg
//	ID3 / 0xFFEx  -> mp3 (an ID3 tag may or may not precede the first frame)
func Sniff(data []byte) Format {
	switch {
	case len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WAVE":
		return FormatWAV
	case len(data) >= 4 && string(data[0:4]) == "OggS":
		return FormatOGG
	case len(data) >= 3 && string(data[0:3]) == "ID3":
		return FormatMP3
	case len(data) >= 2 && data[0] == 0xFF && data[1]&0xE0 == 0xE0:
		return FormatMP3
	}
	return FormatUnknown
}

// Decode sniffs and decodes in one call, reporting which container it found.
func Decode(data []byte) (*PCM, Format, error) {
	f := Sniff(data)
	pcm, err := DecodeAs(f, data)
	if err != nil {
		return nil, f, err
	}
	return pcm, f, nil
}

// DecodeAs decodes bytes that are already known to be in format f.
func DecodeAs(f Format, data []byte) (*PCM, error) {
	switch f {
	case FormatWAV:
		return DecodeWAV(data)
	case FormatOGG:
		return DecodeOGG(data)
	case FormatMP3:
		return DecodeMP3(data)
	}
	return nil, ErrUnknownFormat
}

// LoadClip decodes and registers a clip, whatever the container. The format is
// returned so a caller can log "bgm.ogg -> ogg, 8.00s, 44100Hz".
func (s *System) LoadClip(name string, data []byte) (Format, error) {
	pcm, f, err := Decode(data)
	if err != nil {
		return f, fmt.Errorf("%s: %w", name, err)
	}
	s.Load(name, pcm)
	return f, nil
}

// maxDecodedSeconds caps a decode. A 40-minute podcast dropped into the asset
// folder would otherwise be expanded into ~400MB of PCM before anyone notices.
const maxDecodedSeconds = 600

// DecodeOGG decodes Ogg/Vorbis into 16-bit PCM.
//
// The vorbis decoder hands out float32 samples in [-1,1]; the mixer wants the
// same 16-bit little-endian layout as a WAV, so this converts once on load and
// nothing downstream needs to know which container it came from.
func DecodeOGG(data []byte) (*PCM, error) {
	r, err := oggvorbis.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("audio: ogg: %w", err)
	}
	rate, channels := r.SampleRate(), r.Channels()
	if rate <= 0 || channels < 1 || channels > 2 {
		return nil, fmt.Errorf("audio: ogg: %dHz %d channels unsupported", rate, channels)
	}

	limit := rate * channels * maxDecodedSeconds
	out := make([]byte, 0, minInt(len(data)*8, limit*2))
	buf := make([]float32, 4096*(1+channels))
	var tmp [2]byte
	for {
		n, err := r.Read(buf)
		for _, f := range buf[:n] {
			s := math.Max(-1, math.Min(1, float64(f)))
			v := int16(s * 32767)
			binary.LittleEndian.PutUint16(tmp[:], uint16(v))
			out = append(out, tmp[0], tmp[1])
		}
		if len(out)/2 > limit {
			return nil, fmt.Errorf("audio: ogg longer than %ds", maxDecodedSeconds)
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("audio: ogg: %w", err)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("audio: ogg has no samples")
	}
	return &PCM{Data: out, Rate: rate, Channels: channels}, nil
}

// DecodeMP3 decodes MPEG audio into 16-bit PCM.
//
// go-mp3 always reports stereo frames; a mono file arrives duplicated, which is
// harmless (the mixer plays both channels at the same level).
func DecodeMP3(data []byte) (*PCM, error) {
	d, err := mp3.NewDecoder(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("audio: mp3: %w", err)
	}
	rate := d.SampleRate()
	if rate <= 0 {
		return nil, errors.New("audio: mp3: no sample rate")
	}
	limit := rate * 2 * maxDecodedSeconds
	out := make([]byte, 0, minInt(len(data)*12, limit))
	buf := make([]byte, 4096)
	for {
		n, err := d.Read(buf)
		if n > 0 {
			out = append(out, buf[:n]...)
		}
		if len(out) > limit {
			return nil, fmt.Errorf("audio: mp3 longer than %ds", maxDecodedSeconds)
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("audio: mp3: %w", err)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("audio: mp3 has no samples")
	}
	// A truncated frame would make the mixer read half a sample.
	out = out[:len(out)/4*4]
	return &PCM{Data: out, Rate: rate, Channels: 2}, nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
