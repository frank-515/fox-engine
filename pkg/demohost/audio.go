// The wire from the player's settings file to the mixer.
//
// Existed as a hole for three releases: pkg/settings carried MasterVolume and
// Muted, pkg/audio carried Master and Mute, and nothing connected them — the one
// visible symptom being a volume slider that changes a number and no sound. This
// file is the missing wire, and it is deliberately three functions long: the seam
// has no business growing.
package demohost

import (
	"sync"

	"github.com/frank-515/fox-engine/pkg/audio"
	"github.com/frank-515/fox-engine/pkg/settings"
)

var (
	audioMu      sync.Mutex
	audioTargets []*audio.System
)

// BindAudio makes au follow the player's settings: the current values are applied
// now, and every committed change re-applies them.
//
// Every demo mixer goes through here, which is why "the volume slider works" is one
// fact in the repo instead of five.
func BindAudio(au *audio.System) {
	if au == nil {
		return
	}
	audioMu.Lock()
	audioTargets = append(audioTargets, au)
	audioMu.Unlock()
	ApplyAudio(current)
}

// UnbindAudio forgets a mixer, for a demo that closes and rebuilds one. A world
// that resets itself calls this before replacing its audio system; otherwise the
// dead mixer stays in the list and reads a volume nobody can hear.
func UnbindAudio(au *audio.System) {
	audioMu.Lock()
	defer audioMu.Unlock()
	for i, t := range audioTargets {
		if t == au {
			audioTargets = append(audioTargets[:i], audioTargets[i+1:]...)
			return
		}
	}
}

// ApplyAudio pushes s onto every bound mixer.
//
// The volume is squared on the way in. A slider is linear in pixels and hearing is
// logarithmic, so a linear mapping makes the bottom half of the travel barely
// audible and the top quarter a cliff; squaring it is the cheapest honest
// approximation and every game does some version of it. The value stored in the
// file stays the slider's own 0..1, so the number a player set is the number the
// file says.
func ApplyAudio(s settings.Settings) {
	sq := func(v float64) float64 { return v * v }
	audioMu.Lock()
	targets := append([]*audio.System(nil), audioTargets...)
	audioMu.Unlock()
	for _, au := range targets {
		au.SetMaster(sq(s.MasterVolume))
		// The three faders are squared for the same reason the master is, and they
		// are separate faders because "the music is too loud" is a complaint a
		// master slider cannot answer without also quieting the gunfire.
		au.SetBusGain(audio.BusMusic, sq(s.MusicVolume))
		au.SetBusGain(audio.BusSFX, sq(s.SfxVolume))
		au.SetBusGain(audio.BusVoice, sq(s.VoiceVolume))
		au.Mute(s.Muted)
	}
}
