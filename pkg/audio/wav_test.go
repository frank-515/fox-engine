package audio

import (
	"encoding/binary"
	"errors"
	"testing"
)

// wav builds a minimal RIFF/WAVE file for tests.
func wav(format, channels uint16, rate uint32, bits uint16, samples []byte, extraChunk bool) []byte {
	var fmtBody []byte
	fmtBody = binary.LittleEndian.AppendUint16(fmtBody, format)
	fmtBody = binary.LittleEndian.AppendUint16(fmtBody, channels)
	fmtBody = binary.LittleEndian.AppendUint32(fmtBody, rate)
	fmtBody = binary.LittleEndian.AppendUint32(fmtBody, rate*uint32(channels)*uint32(bits)/8) // byte rate
	fmtBody = binary.LittleEndian.AppendUint16(fmtBody, channels*bits/8)                      // block align
	fmtBody = binary.LittleEndian.AppendUint16(fmtBody, bits)

	var body []byte
	body = append(body, "WAVE"...)
	body = appendChunk(body, "fmt ", fmtBody)
	if extraChunk {
		body = appendChunk(body, "LIST", []byte("INFOsomemetadata"))
	}
	body = appendChunk(body, "data", samples)

	out := append([]byte("RIFF"), 0, 0, 0, 0)
	out = append(out, body...)
	binary.LittleEndian.PutUint32(out[4:8], uint32(len(out)-8))
	return out
}

func appendChunk(dst []byte, id string, body []byte) []byte {
	dst = append(dst, id...)
	dst = binary.LittleEndian.AppendUint32(dst, uint32(len(body)))
	dst = append(dst, body...)
	if len(body)%2 == 1 {
		dst = append(dst, 0)
	}
	return dst
}

func TestDecodeWAVMono(t *testing.T) {
	samples := make([]byte, 440) // 220 frames of silence
	pcm, err := DecodeWAV(wav(1, 1, 44100, 16, samples, false))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if pcm.Rate != 44100 || pcm.Channels != 1 {
		t.Fatalf("header: %+v", pcm)
	}
	if len(pcm.Data) != len(samples) {
		t.Fatalf("data length = %d, want %d", len(pcm.Data), len(samples))
	}
	if got := pcm.Seconds(); got < 0.0049 || got > 0.0051 {
		t.Fatalf("Seconds = %v, want 0.005", got)
	}
}

func TestDecodeWAVSkipsForeignChunks(t *testing.T) {
	samples := make([]byte, 400)
	if _, err := DecodeWAV(wav(1, 2, 48000, 16, samples, true)); err != nil {
		t.Fatalf("decode with a LIST chunk: %v", err)
	}
}

func TestDecodeWAVDropsATruncatedFrame(t *testing.T) {
	// 3 channels would be rejected, so use stereo with a dangling half frame.
	samples := make([]byte, 7)
	pcm, err := DecodeWAV(wav(1, 2, 44100, 16, samples, false))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(pcm.Data)%4 != 0 {
		t.Fatalf("data not frame aligned: %d bytes", len(pcm.Data))
	}
}

func TestDecodeWAVRejectsBadFiles(t *testing.T) {
	good := wav(1, 1, 44100, 16, make([]byte, 100), false)
	cases := map[string][]byte{
		"empty":      nil,
		"short":      good[:10],
		"not riff":   append([]byte("RIFX"), good[4:]...),
		"not wave":   append(append([]byte("RIFF"), good[4:8]...), append([]byte("AVI "), good[12:]...)...),
		"float fmt":  wav(3, 1, 44100, 32, make([]byte, 100), false),
		"8 bit":      wav(1, 1, 44100, 8, make([]byte, 100), false),
		"no data":    wavNoData(),
		"empty data": wav(1, 1, 44100, 16, nil, false),
		"weird rate": wav(1, 1, 4000, 16, make([]byte, 100), false),
		"3 channels": wav(1, 3, 44100, 16, make([]byte, 100), false),
	}
	for name, data := range cases {
		if _, err := DecodeWAV(data); !errors.Is(err, ErrBadWAV) {
			t.Errorf("%s: err = %v, want ErrBadWAV", name, err)
		}
	}
}

func wavNoData() []byte {
	fmtBody := make([]byte, 16)
	binary.LittleEndian.PutUint16(fmtBody[0:], 1)
	binary.LittleEndian.PutUint16(fmtBody[2:], 1)
	binary.LittleEndian.PutUint32(fmtBody[4:], 44100)
	binary.LittleEndian.PutUint16(fmtBody[14:], 16)
	body := append([]byte("WAVE"), appendChunk(nil, "fmt ", fmtBody)...)
	out := append([]byte("RIFF"), 0, 0, 0, 0)
	out = append(out, body...)
	binary.LittleEndian.PutUint32(out[4:8], uint32(len(out)-8))
	return out
}

func TestClamp01(t *testing.T) {
	cases := map[float64]float64{-1: 0, 0: 0, 0.5: 0.5, 1: 1, 2: 1}
	for in, want := range cases {
		if got := clamp01(in); got != want {
			t.Errorf("clamp01(%v) = %v, want %v", in, got, want)
		}
	}
}
