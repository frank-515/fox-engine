package game

import (
	"bytes"
	"fmt"
	"io"

	ebaudio "github.com/hajimehoshi/ebiten/v2/audio"

	fxa "github.com/frank-515/fox-engine/pkg/audio"
)

// audioRate is the sample rate of the whole game. Ebiten's audio context is
// fixed at creation, so the rule is: every clip must be 16-bit PCM at this rate.
// Mono and stereo are both accepted; mono is widened once when the voice is made,
// because the context always plays stereo frames.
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
	if pcm.Rate != audioRate || (pcm.Channels != 1 && pcm.Channels != 2) {
		return nil, fmt.Errorf("audio: clip is %dHz/%dch, want %dHz mono or stereo", pcm.Rate, pcm.Channels, audioRate)
	}
	data := pcm.Data
	if pcm.Channels == 1 {
		data = widenToStereo(pcm.Data)
	}
	return &ebitenVoice{ctx: b.ctx, data: data, vol: 1}, nil
}

// widenToStereo duplicates each mono frame. The mixer never sees this: PCM keeps
// the file's channel count, and only the device adapter knows the context is
// stereo.
func widenToStereo(mono []byte) []byte {
	out := make([]byte, 0, len(mono)*2)
	for i := 0; i+1 < len(mono); i += 2 {
		out = append(out, mono[i], mono[i+1], mono[i], mono[i+1])
	}
	return out
}

// ebitenVoice defers player creation to Play: looping changes which reader the
// player is built from (a plain stream or an infinite loop), and the mixer sets
// the loop flag after NewVoice.
type ebitenVoice struct {
	ctx     *ebaudio.Context
	data    []byte // 16-bit stereo frames, ready for the context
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
		var src io.Reader = bytes.NewReader(v.data)
		if v.loop {
			// InfiniteLoop needs the byte length of one pass, not of the whole
			// stream: it rewinds the reader itself.
			src = ebaudio.NewInfiniteLoop(bytes.NewReader(v.data), int64(len(v.data)))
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

// Close releases the player and the buffer it decoded. Without it every one-shot
// keeps a player alive for the life of the process: at ten shots a second that is
// six hundred a minute, each holding its clip in memory.
func (v *ebitenVoice) Close() error {
	if v.p == nil {
		return nil
	}
	err := v.p.Close()
	v.p = nil
	v.playing = false
	v.data = nil
	return err
}

func (v *ebitenVoice) IsPlaying() bool {
	if v.p == nil {
		return false
	}
	return v.p.IsPlaying()
}
