package game

// Every sound in Splinter is synthesised at startup: no audio files ride in
// the repository, and nothing needs a decoder. The mixer itself is the engine's
// pkg/audio (bus gains, voice limits, music ducking); this file only supplies
// the PCM and a small ebiten-backed Voice so the package has a device to play
// on. Set FOX_NO_AUDIO (the capture harness does) and the same code runs silent.

import (
	"bytes"
	"encoding/binary"
	"math"
	"math/rand"
	"os"

	foxaudio "github.com/frank-515/fox-engine/pkg/audio"
	ebaudio "github.com/hajimehoshi/ebiten/v2/audio"
)

const (
	sndRate = 44100

	sndThrow      = "throw"
	sndBounce     = "bounce"
	sndHit        = "hit"
	sndPower      = "power"
	sndCheck      = "checkpoint"
	sndStart      = "start"
	sndShield     = "shield"
	sndLevelClear = "levelclear"
	sndMenu       = "menu"
)

var (
	sndShatters    = []string{"shatter0", "shatter1", "shatter2"}
	sndCrystals    = []string{"crystal0", "crystal1", "crystal2", "crystal3", "crystal4"}
	sndMusicStyles = []string{"music0", "music1", "music2", "music3", "music4"}
)

// musicForStyle picks the chapter's loop: one per zone theme, in zoneStyles
// order, so the soundtrack changes when the marble does.
func musicForStyle(style int) string { return sndMusicStyles[styleOf(style)] }

// -- ebiten backend ----------------------------------------------------------

type ebBackend struct{ ctx *ebaudio.Context }

type ebVoice struct {
	ctx  *ebaudio.Context
	pcm  *foxaudio.PCM
	p    *ebaudio.Player
	loop bool
	vol  float64
}

func (b *ebBackend) NewVoice(pcm *foxaudio.PCM) (foxaudio.Voice, error) {
	return &ebVoice{ctx: b.ctx, pcm: pcm, vol: 1}, nil
}

func (v *ebVoice) ensure() {
	if v.p != nil || v.ctx == nil || v.pcm == nil {
		return
	}
	if v.loop {
		src := ebaudio.NewInfiniteLoop(bytes.NewReader(v.pcm.Data), int64(len(v.pcm.Data)))
		if p, err := ebaudio.NewPlayer(v.ctx, src); err == nil {
			v.p = p
		}
		return
	}
	v.p = ebaudio.NewPlayerFromBytes(v.ctx, v.pcm.Data)
}

func (v *ebVoice) Play() {
	v.ensure()
	if v.p != nil {
		v.p.SetVolume(v.vol)
		v.p.Play()
	}
}
func (v *ebVoice) Stop() {
	if v.p != nil {
		v.p.Pause()
	}
}
func (v *ebVoice) SetVolume(x float64) {
	v.vol = x
	if v.p != nil {
		v.p.SetVolume(x)
	}
}
func (v *ebVoice) SetLooping(on bool) { v.loop = on }
func (v *ebVoice) IsPlaying() bool    { return v.p != nil && v.p.IsPlaying() }
func (v *ebVoice) Close() error {
	if v.p != nil {
		err := v.p.Close()
		v.p = nil
		return err
	}
	return nil
}

// newAudio builds the mixer and registers every synthesised clip. It must run
// inside the ebiten loop (first Update), not in NewWorld.
func newAudio() *foxaudio.System {
	if os.Getenv("FOX_NO_AUDIO") != "" {
		sys := foxaudio.New(nil)
		return sys
	}
	ctx := ebaudio.CurrentContext()
	if ctx == nil {
		ctx = ebaudio.NewContext(sndRate)
	}
	sys := foxaudio.New(&ebBackend{ctx: ctx})
	sys.SetLimit(10) // glass shatters stack fast; ten is plenty before it turns to slush.
	sys.SetSfxVolume(0.75)
	sys.SetMusicVolume(0.42)
	loadClips(sys)
	return sys
}

// loadClips synthesises every effect. It is pure and cheap (<100 ms), so the
// tests call it too, with a silent mixer.
func loadClips(sys *foxaudio.System) {
	sys.Load(sndThrow, synth(0.16, func(t float64) float64 {
		e := math.Exp(-t * 34)
		n := noise(t, 3)
		return 0.55*math.Sin(2*math.Pi*(220-380*t)*t)*math.Exp(-t*24) + 0.30*n*e
	}))
	sys.Load(sndBounce, synth(0.09, func(t float64) float64 {
		return 0.5*math.Sin(2*math.Pi*1400*t)*math.Exp(-t*75) + 0.18*noise(t, 5)*math.Exp(-t*130)
	}))
	for i := range sndShatters {
		rng := rand.New(rand.NewSource(int64(71 + i*13)))
		parts := make([]float64, 14)
		phases := make([]float64, 14)
		decays := make([]float64, 14)
		for k := range parts {
			parts[k] = 1600 + rng.Float64()*5600
			phases[k] = rng.Float64() * 6.28
			decays[k] = 7 + rng.Float64()*16
		}
		seed := uint32(17 + i*29)
		sys.Load(sndShatters[i], synth(0.62, func(t float64) float64 {
			s := 0.0
			for k := range parts {
				s += math.Sin(2*math.Pi*parts[k]*t+phases[k]) * math.Exp(-t*decays[k]) * 0.085
			}
			// The crack: broadband, gone in a blink.
			s += lcgNoise(t, seed) * math.Exp(-t*55) * 0.75
			s += lcgNoise(t, seed+7) * math.Exp(-t*14) * 0.10
			return s
		}))
	}
	notes := []float64{1046.5, 1174.7, 1318.5, 1568.0, 2093.0}
	for i, f := range notes {
		ff := f
		sys.Load(sndCrystals[i], synth(0.55, func(t float64) float64 {
			s := math.Sin(2*math.Pi*ff*t) * math.Exp(-t*7.5) * 0.55
			s += math.Sin(2*math.Pi*ff*2.0*t) * math.Exp(-t*13) * 0.22
			s += math.Sin(2*math.Pi*ff*1.5*t) * math.Exp(-t*11) * 0.18
			if t > 0.045 {
				u := t - 0.045
				s += math.Sin(2*math.Pi*ff*1.5*u) * math.Exp(-u*9) * 0.22
			}
			return s
		}))
	}
	sys.Load(sndHit, synth(0.55, func(t float64) float64 {
		s := math.Sin(2*math.Pi*(96-42*t)*t) * math.Exp(-t*8) * 0.85
		s += math.Sin(2*math.Pi*150*t) * math.Exp(-t*14) * 0.30
		s += lcgNoise(t, 91) * math.Exp(-t*26) * 0.55
		return s
	}))
	sys.Load(sndPower, synth(0.7, func(t float64) float64 {
		f := 420 + 1900*t
		s := math.Sin(2*math.Pi*f*t) * math.Exp(-t*4.2) * 0.42
		s += math.Sin(2*math.Pi*f*1.5*t) * math.Exp(-t*5.5) * 0.22
		s += noise(t, 11) * math.Exp(-t*8) * 0.12
		return s
	}))
	sys.Load(sndCheck, synth(1.1, func(t float64) float64 {
		s := 0.0
		for k, f := range []float64{523.25, 659.25, 783.99, 1046.5} {
			u := t - float64(k)*0.11
			if u > 0 {
				s += math.Sin(2*math.Pi*f*u) * math.Exp(-u*4.5) * 0.36
				s += math.Sin(2*math.Pi*f*2*u) * math.Exp(-u*6) * 0.10
			}
		}
		return s
	}))
	sys.Load(sndStart, synth(0.9, func(t float64) float64 {
		s := 0.0
		for k, f := range []float64{392.0, 523.25, 659.25} {
			u := t - float64(k)*0.08
			if u > 0 {
				s += math.Sin(2*math.Pi*f*u) * math.Exp(-u*5) * 0.34
			}
		}
		return s
	}))
	// Shield: a bright inharmonic shimmer, half a second, nothing like the
	// low thud of a crash.
	sys.Load(sndShield, synth(0.6, func(t float64) float64 {
		s := 0.0
		for k, f := range []float64{1318.5, 1975.5, 2637.0} {
			s += math.Sin(2*math.Pi*f*t+float64(k)) * math.Exp(-t*(6+float64(k)*2)) * 0.24
		}
		s += noise(t, 23) * math.Exp(-t*18) * 0.10
		return s
	}))
	// Level clear: five rising notes over a warm fifth, long enough to feel
	// like a reward and short enough not to hold up the result card.
	sys.Load(sndLevelClear, synth(1.8, func(t float64) float64 {
		s := 0.0
		for k, f := range []float64{523.25, 659.25, 783.99, 1046.5, 1318.5} {
			u := t - float64(k)*0.10
			if u > 0 {
				s += math.Sin(2*math.Pi*f*u) * math.Exp(-u*3.6) * 0.30
				s += math.Sin(2*math.Pi*f*1.5*u) * math.Exp(-u*5.0) * 0.10
			}
		}
		s += math.Sin(2*math.Pi*261.63*t) * math.Exp(-t*2.2) * 0.10
		return s
	}))
	sys.Load(sndMenu, menuLoop())
	for i := range sndMusicStyles {
		sys.Load(sndMusicStyles[i], styleLoop(i))
	}
}

// -- synthesis helpers -------------------------------------------------------

// renderPCM turns a mono float64 sample function into stereo 16-bit PCM.
func renderPCM(dur float64, gen func(t float64) float64) *foxaudio.PCM {
	n := int(dur * sndRate)
	data := make([]byte, n*4)
	for i := 0; i < n; i++ {
		t := float64(i) / sndRate
		s := gen(t)
		// Short fade in and out: a clip that starts on a sample edge clicks.
		if t < 0.003 {
			s *= t / 0.003
		}
		if rem := dur - t; rem < 0.012 {
			s *= rem / 0.012
		}
		if s > 1 {
			s = 1
		} else if s < -1 {
			s = -1
		}
		v := uint16(int16(s * 32000))
		binary.LittleEndian.PutUint16(data[i*4:], v)
		binary.LittleEndian.PutUint16(data[i*4+2:], v)
	}
	return &foxaudio.PCM{Data: data, Rate: sndRate, Channels: 2}
}

var synth = renderPCM

// noise is a hash of (t, salt): deterministic white noise shared by the
// closed-form generators, where carrying a *rand.Rand would be awkward.
func noise(t float64, salt uint32) float64 {
	i := uint32(t*sndRate) + salt*7919
	return lcgNoise(float64(i)/sndRate, salt)
}

func lcgNoise(t float64, seed uint32) float64 {
	i := uint32(t * sndRate)
	x := i*1664525 + 1013904223 + seed*2654435761
	x ^= x >> 15
	x *= 2246822519
	x ^= x >> 13
	return float64(x)/2147483647.5 - 1
}

// musicGen is the shared generator for every loop in the game: a slow pad
// over a four-chord cycle, a sub pulse on the beat, an optional arpeggio, and
// a bell melody one note per bar. Duration must be a multiple of 4*beat seconds
// so the infinite loop wraps without a click.
func musicGen(dur float64, chords [][]float64, melody []float64, bellAmp, subAmp, arpAmp, beat float64) *foxaudio.PCM {
	bar := beat * 4
	chordDur := bar
	return synth(dur, func(t float64) float64 {
		ci := int(t/chordDur) % len(chords)
		u := t - float64(int(t/chordDur))*chordDur
		// Pad: slow swell in, slow fall out, so chord changes do not click.
		env := clamp01(math.Min(1, u/0.9) * math.Min(1, (chordDur-u)/0.9))
		s := 0.0
		for k, f := range chords[ci] {
			amp := 0.085 - float64(k)*0.010
			s += math.Sin(2*math.Pi*f*t+float64(k)*0.7) * env * amp
			s += math.Sin(2*math.Pi*f*1.004*t) * env * amp * 0.6
		}
		// Sub pulse every beat, like a slow heartbeat under the floor.
		if b := math.Mod(t, beat); b < beat*0.7 {
			s += math.Sin(2*math.Pi*48.0*t) * math.Exp(-b*14) * subAmp
		}
		// Bell melody: one note per bar, long decay.
		mi := int(t/bar) % len(melody)
		if bt := math.Mod(t, bar); bt < bar*0.8 {
			f := melody[mi]
			s += math.Sin(2*math.Pi*f*bt) * math.Exp(-bt*3.6) * bellAmp
			s += math.Sin(2*math.Pi*f*2.0*bt) * math.Exp(-bt*6.5) * bellAmp * 0.45
		}
		// Arpeggio: one chord tone per beat, plucked and gone.
		if arpAmp > 0 {
			tones := chords[ci]
			ti := int(t/beat) % 3
			f := tones[1+ti] * 2
			bt := math.Mod(t, beat)
			s += math.Sin(2*math.Pi*f*bt) * math.Exp(-bt*9) * arpAmp
		}
		return s
	})
}

// menuLoop is the title music: the original eight-bar pad with a slow bell.
func menuLoop() *foxaudio.PCM {
	chords := [][]float64{
		{110.0, 164.81, 261.63, 329.63, 493.88},
		{87.31, 130.81, 220.0, 329.63, 392.0},
		{130.81, 196.0, 329.63, 392.0, 493.88},
		{98.0, 146.83, 246.94, 329.63, 440.0},
	}
	melody := []float64{659.25, 783.99, 880.0, 987.77, 880.0, 783.99, 659.25, 587.33}
	return musicGen(16.0, chords, melody, 0.075, 0.16, 0, 0.5)
}

// styleLoop is the 16-second loop for one chapter: same skeleton, different
// key, tempo, bell register and amount of arpeggio, so each hall has its own
// colour without needing a single audio file in the repository.
func styleLoop(style int) *foxaudio.PCM {
	type spec struct {
		chords [][]float64
		melody []float64
		bell   float64
		sub    float64
		arp    float64
		beat   float64
	}
	specs := []spec{
		{ // 象牙前厅: bright C major, gentle arpeggio
			chords: [][]float64{
				{130.81, 196.0, 329.63, 392.0, 523.25},
				{87.31, 130.81, 220.0, 329.63, 440.0},
				{110.0, 164.81, 261.63, 329.63, 493.88},
				{98.0, 146.83, 246.94, 293.66, 392.0},
			},
			melody: []float64{659.25, 783.99, 880.0, 988.0, 880.0, 783.99, 659.25, 587.33},
			bell:   0.080, sub: 0.12, arp: 0.05, beat: 0.5,
		},
		{ // 金沙长廊: warm D dorian, slower pulse, strong sub
			chords: [][]float64{
				{146.83, 220.0, 261.63, 329.63, 392.0},
				{116.54, 174.61, 233.08, 293.66, 349.23},
				{130.81, 196.0, 261.63, 329.63, 440.0},
				{110.0, 164.81, 220.0, 329.63, 392.0},
			},
			melody: []float64{587.33, 698.46, 783.99, 880.0, 783.99, 698.46, 587.33, 523.25},
			bell:   0.075, sub: 0.18, arp: 0.035, beat: 0.5,
		},
		{ // 青玉温室: high and airy E minor, bell in the upper register
			chords: [][]float64{
				{164.81, 246.94, 329.63, 392.0, 493.88},
				{130.81, 196.0, 293.66, 329.63, 392.0},
				{146.83, 220.0, 293.66, 369.99, 440.0},
				{123.47, 185.0, 246.94, 293.66, 369.99},
			},
			melody: []float64{987.77, 880.0, 783.99, 659.25, 783.99, 880.0, 987.77, 1174.66},
			bell:   0.060, sub: 0.11, arp: 0.06, beat: 0.5,
		},
		{ // 暮光紫晶: low A minor, sparse bell, heavy sub
			chords: [][]float64{
				{82.41, 123.47, 164.81, 196.0, 246.94},
				{87.31, 130.81, 174.61, 220.0, 261.63},
				{73.42, 110.0, 146.83, 174.61, 220.0},
				{82.41, 123.47, 164.81, 207.65, 246.94},
			},
			melody: []float64{440.0, 523.25, 493.88, 392.0, 440.0, 349.23, 329.63, 392.0},
			bell:   0.070, sub: 0.20, arp: 0.0, beat: 0.5,
		},
		{ // 熔金回廊: brisk G minor march, arpeggio driving
			chords: [][]float64{
				{98.0, 146.83, 196.0, 233.08, 293.66},
				{77.78, 116.54, 155.56, 196.0, 233.08},
				{65.41, 98.0, 130.81, 164.81, 196.0},
				{73.42, 110.0, 146.83, 185.0, 220.0},
			},
			melody: []float64{783.99, 698.46, 587.33, 622.25, 587.33, 466.16, 523.25, 587.33},
			bell:   0.075, sub: 0.16, arp: 0.065, beat: 0.4,
		},
	}
	sp := specs[styleOf(style)]
	// 16 s is a whole number of 4-beat bars for beat 0.5 and 0.4 alike (8 and 10 bars).
	return musicGen(16.0, sp.chords, sp.melody, sp.bell, sp.sub, sp.arp, sp.beat)
}
