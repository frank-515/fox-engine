package audio

import (
	"os"
	"path/filepath"
	"testing"
)

// testdata holds 0.25s of the demo's BGM in the two compressed containers,
// encoded once with ffmpeg and committed. Synthesising a valid vorbis or mp3
// stream in a test would be more code than the decoder it is testing.
func testdata(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("testdata %s: %v", name, err)
	}
	return data
}

func TestSniffNamesTheContainer(t *testing.T) {
	wavBytes := wav(1, 1, 44100, 16, make([]byte, 440), false)
	cases := []struct {
		name string
		data []byte
		want Format
	}{
		{"wav", wavBytes, FormatWAV},
		{"ogg", testdata(t, "tone.ogg"), FormatOGG},
		{"mp3", testdata(t, "tone.mp3"), FormatMP3},
		{"id3", append([]byte("ID3\x04\x00\x00"), make([]byte, 64)...), FormatMP3},
		{"frame sync", []byte{0xFF, 0xFB, 0x90, 0x00}, FormatMP3},
		{"empty", nil, FormatUnknown},
		{"text", []byte("not audio at all"), FormatUnknown},
	}
	for _, c := range cases {
		if got := Sniff(c.data); got != c.want {
			t.Errorf("%s: Sniff = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestDecodeOGG(t *testing.T) {
	pcm, format, err := Decode(testdata(t, "tone.ogg"))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if format != FormatOGG {
		t.Fatalf("format = %q", format)
	}
	if pcm.Rate != 44100 {
		t.Errorf("rate = %d, want 44100", pcm.Rate)
	}
	if pcm.Channels != 2 {
		t.Errorf("channels = %d, want 2", pcm.Channels)
	}
	// 0.25s ± vorbis block padding (the encoder pads the last packet).
	if d := pcm.Seconds(); d < 0.2 || d > 0.45 {
		t.Errorf("seconds = %.3f, want about 0.25", d)
	}
	// Nothing may be silence: the source is a real tone, and a decoder that
	// returned zeros would still pass the length checks above.
	if !hasSignal(pcm.Data) {
		t.Error("decoded ogg is all zeroes")
	}
}

func TestDecodeMP3(t *testing.T) {
	pcm, format, err := Decode(testdata(t, "tone.mp3"))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if format != FormatMP3 {
		t.Fatalf("format = %q", format)
	}
	if pcm.Rate != 44100 {
		t.Errorf("rate = %d, want 44100", pcm.Rate)
	}
	if pcm.Channels != 2 {
		t.Errorf("channels = %d, want 2 (go-mp3 always reports stereo)", pcm.Channels)
	}
	if d := pcm.Seconds(); d < 0.2 || d > 0.45 {
		t.Errorf("seconds = %.3f, want about 0.25", d)
	}
	if len(pcm.Data)%4 != 0 {
		t.Errorf("mp3 data is %d bytes, not a whole number of stereo frames", len(pcm.Data))
	}
	if !hasSignal(pcm.Data) {
		t.Error("decoded mp3 is all zeroes")
	}
}

// hasSignal reports whether any sample is non-zero.
func hasSignal(data []byte) bool {
	for i := 0; i+1 < len(data); i += 2 {
		if data[i] != 0 || data[i+1] != 0 {
			return true
		}
	}
	return false
}

func TestDecodeRejectsUnknownBytes(t *testing.T) {
	if _, format, err := Decode([]byte("definitely not audio")); err == nil {
		t.Fatal("decoding text succeeded")
	} else if format != FormatUnknown {
		t.Errorf("format = %q", format)
	}
	if _, err := DecodeAs(FormatUnknown, nil); err == nil {
		t.Error("DecodeAs(unknown) succeeded")
	}
	if _, err := DecodeAs(FormatOGG, []byte("OggS but broken")); err == nil {
		t.Error("broken ogg decoded")
	}
	if _, err := DecodeAs(FormatMP3, []byte{0xFF, 0xFB, 0x00}); err == nil {
		t.Error("broken mp3 decoded")
	}
}

func TestLoadClipAcceptsEveryContainer(t *testing.T) {
	sys := New(nil)
	cases := []struct {
		name   string
		data   []byte
		format Format
	}{
		{"boom", wav(1, 1, 22050, 16, make([]byte, 441), false), FormatWAV},
		{"loop", testdata(t, "tone.ogg"), FormatOGG},
		{"voice", testdata(t, "tone.mp3"), FormatMP3},
	}
	for _, c := range cases {
		format, err := sys.LoadClip(c.name, c.data)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if format != c.format {
			t.Errorf("%s: format = %q, want %q", c.name, format, c.format)
		}
		if !sys.Has(c.name) {
			t.Errorf("%s: not registered", c.name)
		}
	}
	if _, err := sys.LoadClip("bad", []byte("nope")); err == nil {
		t.Error("bad bytes were accepted")
	}
	if sys.Has("bad") {
		t.Error("failed clip was registered anyway")
	}
}
