package demohost

import (
	"strings"
	"testing"

	"github.com/frank-515/fox-engine/pkg/audio"
)

// quietVoice is a voice that never ends and never makes a sound: enough for the
// mixer to count it and hand it a volume, which is all the meter reads.
type quietVoice struct{ vol float64 }

func (v *quietVoice) Play()               {}
func (v *quietVoice) Stop()               {}
func (v *quietVoice) SetVolume(x float64) { v.vol = x }
func (v *quietVoice) SetLooping(bool)     {}
func (v *quietVoice) IsPlaying() bool     { return true }

type quietBackend struct{ last *quietVoice }

func (b *quietBackend) NewVoice(*audio.PCM) (audio.Voice, error) {
	b.last = &quietVoice{vol: 1}
	return b.last, nil
}

func TestAudioLinesPrintsEveryBus(t *testing.T) {
	s := audio.New(&quietBackend{})
	lines := AudioLines(s)
	joined := strings.Join(lines, "\n")
	for _, bus := range []string{"master", "music", "sfx", "ui", "voice", "ambient"} {
		found := false
		for _, l := range lines {
			if strings.HasPrefix(l, bus) {
				found = true
				if !strings.Contains(l, "0 voice") {
					t.Fatalf("%s line does not count its voices: %q", bus, l)
				}
			}
		}
		if !found {
			t.Fatalf("no %s line in:\n%s", bus, joined)
		}
	}
	// A silent bus reads as silence, not as a number it cannot back up.
	if !strings.Contains(joined, "—") {
		t.Fatalf("an empty meter prints no dash:\n%s", joined)
	}
}

func TestAudioLinesReportsTheAppliedGain(t *testing.T) {
	be := &quietBackend{}
	s := audio.New(be)
	s.SetMaster(1)
	s.SetBusGain(audio.BusSFX, 1)
	s.Load("hit", &audio.PCM{Data: make([]byte, 4410*2), Rate: 44100, Channels: 1})
	if err := s.PlayOn(audio.BusSFX, "hit"); err != nil {
		t.Fatalf("PlayOn: %v", err)
	}
	s.Update(1.0 / 60)

	lines := AudioLines(s)
	var sfx, master string
	for _, l := range lines {
		switch {
		case strings.HasPrefix(l, "sfx"):
			sfx = l
		case strings.HasPrefix(l, "master"):
			master = l
		}
	}
	// Full fader, full master: unity gain is 0.0 dB, and master mirrors the loudest
	// bus underneath it.
	for name, l := range map[string]string{"sfx": sfx, "master": master} {
		if !strings.Contains(l, "0.0 dB") {
			t.Fatalf("%s line = %q, want 0.0 dB", name, l)
		}
		if !strings.Contains(l, "1 voice") {
			t.Fatalf("%s line = %q, want 1 voice", name, l)
		}
	}
	if !strings.Contains(lines[len(lines)-1], "live 1/") {
		t.Fatalf("the last line is not the voice budget summary: %q", lines[len(lines)-1])
	}
}

func TestAudioLinesHandlesAMissingMixer(t *testing.T) {
	lines := AudioLines(nil)
	if len(lines) != 1 || lines[0] != "no mixer" {
		t.Fatalf("AudioLines(nil) = %v", lines)
	}
}
