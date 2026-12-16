// Package audio plays sound effects and one looping music track, with volumes
// that ramp instead of jumping.
//
// The split is deliberate: this package owns the policy (what fades, how loud,
// what a mute means) and a Backend owns the platform. The policy is pure Go and
// fully tested against a fake backend; the Ebiten implementation is twenty lines
// in the example. That is also why the package never imports Ebiten: a backend
// that needs a sound card cannot be a unit test.
//
// Decoding is limited on purpose. WAV is parsed here (forty lines, no
// dependency) because that is enough to ship placeholder sounds; OGG and MP3
// decoders come from Ebiten subpackages when a project wants them, in its own
// backend.
//
// Layering rule (enforced by internal/archtest): this package may import
// pkg/core and nothing else from the module.
package audio

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

// PCM is decoded, interleaved 16-bit little-endian sample data.
type PCM struct {
	Data     []byte
	Rate     int
	Channels int
}

// Seconds is the clip length. Handy for a debug overlay and for tests.
func (p *PCM) Seconds() float64 {
	if p == nil || p.Rate <= 0 || p.Channels <= 0 {
		return 0
	}
	frames := len(p.Data) / (2 * p.Channels)
	return float64(frames) / float64(p.Rate)
}

// ErrBadWAV is returned for anything that is not 16-bit PCM in a RIFF container.
var ErrBadWAV = errors.New("audio: not a 16-bit PCM WAV")

// DecodeWAV parses a RIFF/WAVE file into PCM.
//
// Only uncompressed 16-bit PCM is accepted. That is not laziness: 16-bit PCM is
// what every backend wants, and anything else (ADPCM, float, 24-bit) would have
// to be converted, which is a resampling library's job, not an engine's.
func DecodeWAV(data []byte) (*PCM, error) {
	if len(data) < 12 {
		return nil, fmt.Errorf("%w: file is %d bytes", ErrBadWAV, len(data))
	}
	if string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return nil, fmt.Errorf("%w: missing RIFF/WAVE header", ErrBadWAV)
	}

	var (
		pcm       PCM
		haveFmt   bool
		haveData  bool
		format    uint16
		bits      uint16
		dataBytes []byte
	)

	// Walk the chunk list. Real files carry LIST/fact chunks before the audio,
	// so the reader must not assume "fmt then data, nothing else".
	for off := 12; off+8 <= len(data); {
		id := string(data[off : off+4])
		size := int(binary.LittleEndian.Uint32(data[off+4 : off+8]))
		body := off + 8
		if size < 0 || body+size > len(data) {
			return nil, fmt.Errorf("%w: chunk %q overruns the file", ErrBadWAV, id)
		}
		switch id {
		case "fmt ":
			if size < 16 {
				return nil, fmt.Errorf("%w: fmt chunk is %d bytes", ErrBadWAV, size)
			}
			format = binary.LittleEndian.Uint16(data[body : body+2])
			pcm.Channels = int(binary.LittleEndian.Uint16(data[body+2 : body+4]))
			pcm.Rate = int(binary.LittleEndian.Uint32(data[body+4 : body+8]))
			bits = binary.LittleEndian.Uint16(data[body+14 : body+16])
			haveFmt = true
		case "data":
			dataBytes = data[body : body+size]
			haveData = true
		}
		off = body + size
		if size%2 == 1 { // chunks are word aligned
			off++
		}
	}

	switch {
	case !haveFmt:
		return nil, fmt.Errorf("%w: no fmt chunk", ErrBadWAV)
	case !haveData:
		return nil, fmt.Errorf("%w: no data chunk", ErrBadWAV)
	case format != 1:
		return nil, fmt.Errorf("%w: format %d, want PCM (1)", ErrBadWAV, format)
	case bits != 16:
		return nil, fmt.Errorf("%w: %d bits per sample, want 16", ErrBadWAV, bits)
	case pcm.Channels < 1 || pcm.Channels > 2:
		return nil, fmt.Errorf("%w: %d channels, want 1 or 2", ErrBadWAV, pcm.Channels)
	case pcm.Rate < 8000 || pcm.Rate > 192000:
		return nil, fmt.Errorf("%w: rate %dHz out of range", ErrBadWAV, pcm.Rate)
	}

	// A truncated final frame would make the backend read past the buffer on the
	// last sample, so drop it.
	align := 2 * pcm.Channels
	if rem := len(dataBytes) % align; rem != 0 {
		dataBytes = dataBytes[:len(dataBytes)-rem]
	}
	pcm.Data = dataBytes
	if len(pcm.Data) == 0 {
		return nil, fmt.Errorf("%w: data chunk is empty", ErrBadWAV)
	}
	return &pcm, nil
}

// clamp01 keeps a volume in range without surprising the caller with an error:
// a volume is a preference, not a contract.
func clamp01(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
