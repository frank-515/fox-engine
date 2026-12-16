// Command fox-arena is the smallest honest proof that the engine can host a
// networked game: two processes, one room code, one arena, no pixels of art.
//
// Host, in one terminal:
//
//	go run ./cmd/fox-arena -host
//	# prints: room 1A2B3C at 127.0.0.1:51234 — waiting for 1 guest
//
// Guest, in another:
//
//	go run ./cmd/fox-arena -join 127.0.0.1:51234 -code 1A2B3C
//
// Fly with WASD or the arrows, shoot with space. Both windows draw the same
// world because both peers run the same commands through the same 60 Hz clock;
// the HUD shows the tick and any desync the session reports.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"

	"github.com/frank-515/fox-engine/internal/demohost"
	"github.com/frank-515/fox-engine/pkg/lockstep"
	"github.com/frank-515/fox-engine/pkg/netgame"
)

func main() {
	var (
		host    = flag.Bool("host", false, "open a room and wait for guests")
		players = flag.Int("players", 2, "seats in the room, host included")
		addr    = flag.String("addr", "127.0.0.1:0", "listen address for -host")
		join    = flag.String("join", "", "host address to join, e.g. 127.0.0.1:51234")
		code    = flag.String("code", "", "room code printed by the host")
		seconds = flag.Float64("seconds", 0, "run this many seconds without a window, then print the world hash and exit")
	)
	flag.Parse()

	var (
		match *netgame.Match
		err   error
		role  string
	)
	switch {
	case *host:
		room, herr := netgame.Host(*addr, *players)
		if herr != nil {
			log.Fatalf("host: %v", herr)
		}
		defer room.Close()
		fmt.Printf("room %s at %s — waiting for %d guest(s)\n", room.Code(), room.Addr(), *players-1)
		if err := room.Accept(5 * time.Minute); err != nil {
			log.Fatalf("host: %v", err)
		}
		fmt.Printf("everyone is here; starting\n")
		if err := room.WaitReady(5 * time.Minute); err != nil {
			log.Fatalf("host: %v", err)
		}
		match, err = room.Session(lockstep.Config{})
		role = "host"
	case *join != "":
		if *code == "" {
			fmt.Fprintln(os.Stderr, "-join needs -code (the host prints it)")
			os.Exit(2)
		}
		c, jerr := netgame.Join(*join, *code, 15*time.Second)
		if jerr != nil {
			log.Fatalf("join: %v", jerr)
		}
		defer c.Close()
		fmt.Printf("seated at slot %d of %d; press Enter when the others are ready\n", c.Slot(), c.Players())
		_, _ = fmt.Fscanln(os.Stdin)
		if err := c.Ready(5 * time.Minute); err != nil {
			log.Fatalf("ready: %v", err)
		}
		match, err = c.Session(lockstep.Config{})
		role = fmt.Sprintf("guest %d", c.Slot())
	default:
		fmt.Fprintln(os.Stderr, "usage: fox-arena -host | -join ADDR -code CODE")
		flag.PrintDefaults()
		os.Exit(2)
	}
	if err != nil {
		log.Fatalf("session: %v", err)
	}
	defer match.Close()

	if *seconds > 0 {
		if d := runHeadless(match, *seconds); d != nil {
			fmt.Fprintf(os.Stderr, "DESYNC: %v\n", d)
			os.Exit(1)
		}
		fmt.Printf("%s: %d ticks, hash %016x\n", role, match.Tick(), lastHash(match))
		return
	}

	ebiten.SetWindowSize(960, 540)
	ebiten.SetWindowTitle("fox-arena — " + role)
	demohost.ApplySettings(demohost.LoadSettings())
	if err := ebiten.RunGame(&game{match: match, role: role}); err != nil {
		log.Fatal(err)
	}
	if d := match.Desync(); d != nil {
		// Leaving the window is not a reason to hide a desync: a script that runs
		// this demo should fail loudly.
		fmt.Fprintf(os.Stderr, "DESYNC: %v\n", d)
		os.Exit(1)
	}
}

// runHeadless is the same match without a window: useful on a machine with no
// display, and the only way to smoke-test two processes from a script.
func runHeadless(m *netgame.Match, seconds float64) *lockstep.Desync {
	frames := int(seconds * 60)
	for i := 0; i < frames; i++ {
		if _, err := m.Update(1.0 / 60.0); err != nil {
			fmt.Fprintf(os.Stderr, "tick error: %v\n", err)
			return m.Desync()
		}
		time.Sleep(time.Second / 60)
	}
	return m.Desync()
}

// lastHash is the checksum of the newest tick this peer has run, for a script to
// compare between two processes.
func lastHash(m *netgame.Match) uint64 {
	if h, ok := m.HashAt(m.Tick() - 1); ok {
		return h
	}
	return 0
}

type game struct {
	match *netgame.Match
	role  string
}

// Update samples the keyboard once per frame and hands the intent to the match,
// which decides how many ticks that frame earns. Sampling per frame and not per
// tick is deliberate: a key that is held is a state, and the match latches it for
// every tick it runs.
func (g *game) Update() error {
	var in netgame.Input
	if held(ebiten.KeyA, ebiten.KeyLeft) {
		in.X -= 1
	}
	if held(ebiten.KeyD, ebiten.KeyRight) {
		in.X += 1
	}
	if held(ebiten.KeyW, ebiten.KeyUp) {
		in.Y -= 1
	}
	if held(ebiten.KeyS, ebiten.KeyDown) {
		in.Y += 1
	}
	if held(ebiten.KeySpace, ebiten.KeyJ) {
		in.Buttons |= netgame.BtnFire
	}
	g.match.Input(in)
	_, err := g.match.Update(1.0 / 60.0)
	return err
}

func held(keys ...ebiten.Key) bool {
	for _, k := range keys {
		if ebiten.IsKeyPressed(k) {
			return true
		}
	}
	return false
}

// Layout maps the arena (320x180 world units) to the window with letterboxing.
func (g *game) Layout(w, h int) (int, int) { return w, h }

func (g *game) Draw(screen *ebiten.Image) {
	screen.Fill(colBG)
	w, h := screen.Bounds().Dx(), screen.Bounds().Dy()
	scale := float64(w) / netgame.ArenaW
	if s := float64(h) / netgame.ArenaH; s < scale {
		scale = s
	}
	ox := (float64(w) - netgame.ArenaW*scale) / 2
	oy := (float64(h) - netgame.ArenaH*scale) / 2

	drawBorder(screen, ox, oy, netgame.ArenaW*scale, netgame.ArenaH*scale)

	a := g.match.Arena()
	for i := 0; i < len(a.Bullets); i++ {
		b := a.Bullets[i]
		if b.Life <= 0 {
			continue
		}
		fillCircle(screen, ox+b.Pos.X*scale, oy+b.Pos.Y*scale, 2*scale, colBullet)
	}
	for p := 0; p < a.Players; p++ {
		s := a.Ships[p]
		if !s.Alive {
			continue
		}
		fillCircle(screen, ox+s.Pos.X*scale, oy+s.Pos.Y*scale, 6*scale, shipColour(p))
	}

	line := fmt.Sprintf("%s  tick %d  owed %d", g.role, g.match.Tick(), g.match.Owed())
	for p := 0; p < a.Players; p++ {
		line += fmt.Sprintf("   P%d %d", p+1, a.Score[p])
	}
	ebitenutil.DebugPrintAt(screen, line, 8, 8)
	if d := g.match.Desync(); d != nil {
		ebitenutil.DebugPrintAt(screen, "DESYNC: "+d.Error(), 8, 24)
	}
}

var (
	colBG     = rgba(0x10, 0x12, 0x18)
	colWall   = rgba(0x38, 0x40, 0x52)
	colBullet = rgba(0xff, 0xe0, 0x8a)
)
