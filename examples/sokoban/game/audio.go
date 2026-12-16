package game

// Sound for 狐狸推箱子, synthesised in memory.
//
// The game ship no audio files either: every clip is a handful of decaying sine
// waves built at boot (a wooden tick for a step, a low thump for a push, a soft
// two-note ding when a crate finds its rug). The ebiten backend lives in
// audio_ebiten.go and is the only file here that knows a sound card exists.

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"

	ebaudio "github.com/hajimehoshi/ebiten/v2/audio"

	fxa "github.com/frank-515/fox-engine/pkg/audio"
)

// audioRate is the sample rate of every clip; Ebiten's audio context is fixed
// when it is created, so all PCM shares this rate.
const audioRate = 44100

// note is one sine blip inside a clip.
type note struct {
	at     float64 // start time in seconds
	f0, f1 float64 // start and end frequency in Hz (a sweep when they differ)
	dur    float64 // seconds
	vol    float64 // peak amplitude 0..1
	decay  float64 // exponential decay rate per second
}

// tone is a single fading blip.
func tone(dur, f0, f1, vol, decay float64) *fxa.PCM {
	return tones([]note{{0, f0, f1, dur, vol, decay}})
}

// tones mixes a list of notes into one 16-bit mono PCM clip.
func tones(notes []note) *fxa.PCM {
	total := 0.0
	for _, n := range notes {
		if end := n.at + n.dur; end > total {
			total = end
		}
	}
	frames := int(total*audioRate) + 1
	samples := make([]float64, frames)
	for _, n := range notes {
		start := int(n.at * audioRate)
		count := int(n.dur * audioRate)
		phase := 0.0
		for i := 0; i < count && start+i < frames; i++ {
			t := float64(i) / audioRate
			freq := n.f0 + (n.f1-n.f0)*(float64(i)/float64(count))
			phase += 2 * math.Pi * freq / audioRate
			// A 4 ms fade-in keeps the attack click-free; the tail fades out
			// over the last 12 ms so a clip never ends on a step.
			env := (1 - math.Exp(-t/0.004)) * math.Exp(-n.decay*t)
			if left := n.dur - t; left < 0.012 {
				env *= left / 0.012
			}
			samples[start+i] += math.Sin(phase) * env * n.vol
		}
	}
	data := make([]byte, frames*2)
	for i, s := range samples {
		if s > 1 {
			s = 1
		} else if s < -1 {
			s = -1
		}
		binary.LittleEndian.PutUint16(data[i*2:], uint16(int16(s*32767)))
	}
	return &fxa.PCM{Data: data, Rate: audioRate, Channels: 1}
}

var (
	errEmptyClip   = errors.New("sokoban audio: empty clip")
	errBadClipRate = errors.New("sokoban audio: clip rate or channels not supported")
)

// ebitenAudio is the device backend: one Ebiten audio context shared by every
// voice. A missing audio device must never crash a cozy puzzle, so every error
// on the device side is swallowed and the game simply plays on in silence.
type ebitenAudio struct {
	ctx *ebaudio.Context
}

func newEbitenAudio() *ebitenAudio {
	return &ebitenAudio{ctx: ebaudio.NewContext(audioRate)}
}

// NewVoice checks the clip's format and widens mono to the stereo frames the
// context expects.
func (b *ebitenAudio) NewVoice(pcm *fxa.PCM) (fxa.Voice, error) {
	if pcm == nil || len(pcm.Data) == 0 {
		return nil, errEmptyClip
	}
	if pcm.Rate != audioRate || (pcm.Channels != 1 && pcm.Channels != 2) {
		return nil, errBadClipRate
	}
	data := pcm.Data
	if pcm.Channels == 1 {
		data = widenToStereo(data)
	}
	return &ebitenVoice{ctx: b.ctx, data: data, vol: 1}, nil
}

// widenToStereo duplicates each mono frame into two channels.
func widenToStereo(mono []byte) []byte {
	out := make([]byte, 0, len(mono)*2)
	for i := 0; i+1 < len(mono); i += 2 {
		out = append(out, mono[i], mono[i+1], mono[i], mono[i+1])
	}
	return out
}

type ebitenVoice struct {
	ctx  *ebaudio.Context
	data []byte
	p    *ebaudio.Player
	loop bool
	vol  float64
}

func (v *ebitenVoice) SetLooping(on bool) { v.loop = on }

func (v *ebitenVoice) SetVolume(x float64) {
	v.vol = x
	if v.p != nil {
		v.p.SetVolume(x)
	}
}

func (v *ebitenVoice) Play() {
	if v.p == nil {
		p, err := v.ctx.NewPlayer(bytes.NewReader(v.data))
		if err != nil {
			return // no device: the game goes quiet, it does not crash
		}
		p.SetVolume(v.vol)
		v.p = p
	}
	_ = v.p.Rewind()
	v.p.Play()
}

func (v *ebitenVoice) Stop() {
	if v.p == nil {
		return
	}
	v.p.Pause()
	_ = v.p.Rewind()
}

func (v *ebitenVoice) IsPlaying() bool {
	return v.p != nil && v.p.IsPlaying()
}

// Close releases the player's decoded buffer; pkg/audio calls it when a voice
// is dropped if the backend implements the optional Closer half of the Voice
// contract.
func (v *ebitenVoice) Close() error {
	if v.p == nil {
		return nil
	}
	err := v.p.Close()
	v.p = nil
	return err
}
