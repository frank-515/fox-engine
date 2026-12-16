package audio

import "testing"

// The bus tree is the answer to "the music is too loud", and these tests pin the
// three things that make it a tree rather than five faders: they multiply, a duck
// is a move and not a jump, and a voice line ducks the music without anybody
// remembering to do it.

func TestBusGainMultipliesTheMaster(t *testing.T) {
	s := New(&fakeBackend{})
	s.SetMaster(1)
	s.SetBusGain(BusMusic, 0.5)
	if got := s.busVolume(BusMusic); got != 0.5 {
		t.Fatalf("music volume = %v, want 0.5", got)
	}
	s.SetMaster(0.5)
	s.Update(0.5) // the master fades to its target; give it the ramp
	if got := s.busVolume(BusMusic); got != 0.25 {
		t.Fatalf("music volume = %v, want 0.25 (fader × master)", got)
	}
	// The other buses are untouched by a music fader.
	if got := s.busVolume(BusSFX); got != 0.5*defaultSfx {
		t.Fatalf("sfx volume = %v, want %v", got, 0.5*defaultSfx)
	}
}

func TestDuckTakesTimeAndReleaseTakesLonger(t *testing.T) {
	s := New(&fakeBackend{})
	s.SetMaster(1)
	s.SetBusGain(BusMusic, 1)

	s.Duck(BusMusic, 0.4, 0.1, 0.5)
	// Halfway through the attack, not all the way down: a duck that snapped would
	// click on the music track.
	s.Update(0.05)
	if got := s.DuckLevel(BusMusic); got <= 0.4 || got >= 1 {
		t.Fatalf("after half the attack duck = %v, want between 0.4 and 1", got)
	}
	s.Update(0.1)
	if got := s.DuckLevel(BusMusic); got != 0.4 {
		t.Fatalf("after the attack duck = %v, want 0.4", got)
	}

	s.Unduck(BusMusic, 0.5)
	s.Update(0.25)
	if got := s.DuckLevel(BusMusic); got <= 0.4 || got >= 1 {
		t.Fatalf("halfway back duck = %v, want between 0.4 and 1", got)
	}
	s.Update(0.3)
	if got := s.DuckLevel(BusMusic); got != 1 {
		t.Fatalf("after the release duck = %v, want 1", got)
	}
}

func TestAVoiceLineDucksTheMusicByItself(t *testing.T) {
	be := &fakeBackend{}
	s := New(be)
	s.SetMaster(1)
	s.SetBusGain(BusMusic, 1)
	s.Load("line", tone())

	if err := s.PlayOn(BusVoice, "line"); err != nil {
		t.Fatalf("PlayOn: %v", err)
	}
	s.Update(0.2) // longer than autoDuckAttack
	if got := s.DuckLevel(BusMusic); got != autoDuckGain {
		t.Fatalf("music duck = %v while a line plays, want %v", got, autoDuckGain)
	}

	// The line ends. One frame to notice, then the music climbs back.
	be.last().playing = false
	s.Update(1.0 / 60)
	s.Update(0.2)
	if got := s.DuckLevel(BusMusic); got <= autoDuckGain {
		t.Fatalf("music still ducked at %v after the line ended", got)
	}
	s.Update(0.4)
	if got := s.DuckLevel(BusMusic); got != 1 {
		t.Fatalf("music duck = %v half a second after the line, want 1", got)
	}
}

func TestDuckingCanBeTurnedOff(t *testing.T) {
	be := &fakeBackend{}
	s := New(be)
	s.Load("line", tone())
	s.SetAutoDuck(false)
	if err := s.PlayOn(BusVoice, "line"); err != nil {
		t.Fatalf("PlayOn: %v", err)
	}
	s.Update(0.5)
	if got := s.DuckLevel(BusMusic); got != 1 {
		t.Fatalf("music duck = %v with auto-duck off, want 1", got)
	}
}

func TestLevelsNameEveryBusAndMasterCountsThemAll(t *testing.T) {
	s := New(&fakeBackend{})
	s.Load("hit", tone())
	s.Load("line", tone())
	if err := s.PlayOn(BusSFX, "hit"); err != nil {
		t.Fatalf("PlayOn: %v", err)
	}
	if err := s.PlayOn(BusVoice, "line"); err != nil {
		t.Fatalf("PlayOn: %v", err)
	}
	lv := s.Levels()
	if len(lv) != int(busCount) {
		t.Fatalf("Levels returned %d rows, want %d", len(lv), int(busCount))
	}
	if lv[0].Bus != BusMaster || lv[0].Voices != 2 {
		t.Fatalf("master row = %+v, want bus master with 2 voices", lv[0])
	}
	if lv[0].DB <= MeterFloor {
		t.Fatalf("master is silent at %v dB while two sounds play", lv[0].DB)
	}
	byBus := map[Bus]BusLevel{}
	for _, l := range lv {
		byBus[l.Bus] = l
	}
	if got := byBus[BusVoice].Voices; got != 1 {
		t.Fatalf("voice row has %d voices, want 1", got)
	}
	// A bus with nothing on it reads as silence rather than as a lie.
	if got := byBus[BusAmbient].Voices; got != 0 {
		t.Fatalf("ambient row has %d voices", got)
	}
}

func TestAOneShotOnAQuietBusStillReachesTheDevice(t *testing.T) {
	be := &fakeBackend{}
	s := New(be)
	s.Load("blip", tone())
	s.SetMaster(1)
	s.SetBusGain(BusUI, 0.5)
	if err := s.PlayOn(BusUI, "blip"); err != nil {
		t.Fatalf("PlayOn: %v", err)
	}
	s.Update(1.0 / 60)
	if got, want := be.last().volume, 0.5; got != want {
		t.Fatalf("ui voice volume = %v, want %v", got, want)
	}
}

func TestPlayingOnTheMasterBusFallsBackToSfx(t *testing.T) {
	be := &fakeBackend{}
	s := New(be)
	s.Load("hit", tone())
	// Master and music are not places a one-shot can live: master is a multiplier
	// and music is a single voice. Refusing them silently would lose the sound, so
	// they degrade to the bus a one-shot is supposed to use.
	for _, b := range []Bus{BusMaster, BusMusic} {
		if err := s.PlayOn(b, "hit"); err != nil {
			t.Fatalf("PlayOn(%v): %v", b, err)
		}
	}
	if got := len(s.sfx); got != 2 {
		t.Fatalf("%d slots, want 2", got)
	}
	for _, slot := range s.sfx {
		if slot.bus != BusSFX {
			t.Fatalf("slot on %v, want sfx", slot.bus)
		}
	}
}
