package assets

import (
	"bytes"
	"testing"
	"time"
)

// audioFixture is the shared fixture plus one wav-ish file. The loader does not
// parse audio, so the bytes can be anything; what matters is that they arrive
// intact and get replaced on reload.
func audioFixture(t *testing.T) *memSource {
	t.Helper()
	src := fixture(t)
	src.put("audio/shot.wav", []byte("RIFF....WAVEfmt "), time.Unix(100, 0))
	src.files[ManifestName] = manifestJSON(t, Manifest{
		Version: 1,
		Scenes: map[string]*Scene{
			"level": {
				Images: []string{"images/fox.png"},
				Audio:  []string{"audio/shot.wav"},
			},
		},
	})
	return src
}

func TestAudioIsLoadedAndHandedBackVerbatim(t *testing.T) {
	src := audioFixture(t)
	l, err := New(src, &fakeBackend{})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.LoadScene("level"); err != nil {
		t.Fatal(err)
	}
	if got := l.Count(); got != 2 {
		t.Fatalf("loaded %d assets, want 2 (image + audio): %v", got, l.Loaded())
	}
	data, err := l.Audio("audio/shot.wav")
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "RIFF....WAVEfmt " {
		t.Fatalf("audio bytes were altered: %q", data)
	}
	if _, err := l.Image("audio/shot.wav"); err == nil {
		t.Fatal("Image returned an audio file")
	}
	if _, err := l.Audio("images/fox.png"); err == nil {
		t.Fatal("Audio returned an image")
	}
}

func TestAudioReloadsOnPollAndBumpsVersion(t *testing.T) {
	src := audioFixture(t)
	l, err := New(src, &fakeBackend{})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.LoadScene("level"); err != nil {
		t.Fatal(err)
	}
	before := l.Version("audio/shot.wav")

	src.put("audio/shot.wav", []byte("RIFF....WAVEnew"), time.Unix(200, 0))
	changes := l.Poll()
	if len(changes) != 1 || changes[0].Path != "audio/shot.wav" {
		t.Fatalf("poll changes = %+v", changes)
	}
	if changes[0].Kind != KindAudio {
		t.Fatalf("change kind = %v, want audio", changes[0].Kind)
	}
	if got := l.Version("audio/shot.wav"); got <= before {
		t.Fatalf("version did not move: %d -> %d", before, got)
	}
	data, err := l.Audio("audio/shot.wav")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(data, []byte("new")) {
		t.Fatalf("reloaded audio still old: %q", data)
	}
}

func TestEmptyAudioFileIsRejected(t *testing.T) {
	src := audioFixture(t)
	src.put("audio/shot.wav", nil, time.Unix(100, 0))
	l, err := New(src, &fakeBackend{})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.LoadScene("level"); err == nil {
		t.Fatal("loaded an empty audio file")
	}
	if l.Count() != 0 {
		t.Fatalf("failed load left assets behind: %v", l.Loaded())
	}
}

func TestManifestValidatesAudioPaths(t *testing.T) {
	for _, raw := range []string{
		`{"version":1,"scenes":{"l":{"audio":["../a.wav"]}}}`,
		`{"version":1,"scenes":{"l":{"audio":["/a.wav"]}}}`,
		`{"version":1,"scenes":{"l":{"audio":[""]}}}`,
	} {
		if _, err := ParseManifest([]byte(raw)); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	if _, err := ParseManifest([]byte(`{"version":1,"scenes":{"l":{"audio":["a.wav"]}}}`)); err != nil {
		t.Fatalf("valid audio-only scene rejected: %v", err)
	}
}
