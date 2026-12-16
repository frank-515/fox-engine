package main

import (
	"bytes"
	"fmt"
	"io"

	ebaudio "github.com/hajimehoshi/ebiten/v2/audio"

	fxa "github.com/frank515/fox-engine/pkg/audio"
)

// audioRate is the sample rate of the whole game. Ebiten's audio context is
// fixed at creation, so the engine-side rule is simple: every clip must be 16-bit
// mono at this rate, and the loader says so by failing loudly.
const audioRate = 44100

// ebitenAudio is the device backend for pkg/audio. It is the only file in the
// project that knows a sound card exists, which is what keeps the mixer testable.
type ebitenAudio struct{ ctx *ebaudio.Context }

func newEbitenAudio() *ebitenAudio {
	return &ebitenAudio{ctx: ebaudio.NewContext(audioRate)}
}

// NewVoice checks the format once, here, instead of letting a wrong-rate clip
// play at the wrong pitch.
func (b *ebitenAudio) NewVoice(pcm *fxa.PCM) (fxa.Voice, error) {
	if pcm == nil || len(pcm.Data) == 0 {
		return nil, fmt.Errorf("audio: empty clip")
	}
	if pcm.Rate != audioRate || pcm.Channels != 1 {
		return nil, fmt.Errorf("audio: clip is %dHz/%dch, want %dHz mono", pcm.Rate, pcm.Channels, audioRate)
	}
	return &ebitenVoice{ctx: b.ctx, pcm: pcm, vol: 1}, nil
}

// ebitenVoice defers player creation to Play: looping changes which reader the
// player is built from (a plain stream or an infinite loop), and the mixer sets
// the loop flag after NewVoice.
type ebitenVoice struct {
	ctx     *ebaudio.Context
	pcm     *fxa.PCM
	p       *ebaudio.Player
	loop    bool
	vol     float64
	playing bool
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
		var src io.Reader = bytes.NewReader(v.pcm.Data)
		if v.loop {
			// InfiniteLoop needs the byte length of one pass, not of the whole
			// stream: it rewinds the reader itself.
			src = ebaudio.NewInfiniteLoop(bytes.NewReader(v.pcm.Data), int64(len(v.pcm.Data)))
		}
		p, err := v.ctx.NewPlayer(src)
		if err != nil {
			return // a missing device must not crash a game; it just goes quiet
		}
		p.SetVolume(v.vol)
		v.p = p
	}
	_ = v.p.Rewind()
	v.p.Play()
	v.playing = true
}

func (v *ebitenVoice) Stop() {
	if v.p == nil {
		return
	}
	v.p.Pause()
	_ = v.p.Rewind()
	v.playing = false
}

func (v *ebitenVoice) IsPlaying() bool {
	if v.p == nil {
		return false
	}
	return v.p.IsPlaying()
}
