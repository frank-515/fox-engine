# Splinter (碎光) — asset credits

Every texture in `tex/` is a CC0 1.0 Universal (public domain) marble surface
from **ambientCG**, downscaled to 512×512 and renamed for the game. CC0 means
no attribution is legally required; this file credits the source anyway so the
provenance is not lost.

| file | source | licence |
| --- | --- | --- |
| `marble.png`, `marble_n.png` | Ivory / white marble surface (in-repo baseline) | CC0 1.0 |
| `slate.png`, `slate_n.png` | [ambientCG Marble016](https://ambientcg.com/view?id=Marble016) — dark marble | CC0 1.0 |
| `sand.png`, `sand_n.png` | [ambientCG Marble020](https://ambientcg.com/view?id=Marble020) — beige / rose marble | CC0 1.0 |

Download URLs:

- https://ambientcg.com/get?file=Marble016_1K-JPG.zip
- https://ambientcg.com/get?file=Marble020_1K-JPG.zip

The font is the repository-wide `assets/fonts/fusion-pixel-12px-sc.ttf`
(Fusion Pixel 12px, SIL Open Font License 1.1) — not copied into this folder.

Everything else the game draws is generated in code at startup (`game/art.go`):
glass sheets, crystal facets, the steel ball, shards, glows, the light strip,
the power-up orb, and the logo/UI text. The sound effects and the looping pad
music are synthesised at startup too (`game/audio.go`); no audio files are
shipped.

## Open-source licences (shipped binary)

The Splinter executable links the following Go modules (found with
`go list -deps -f '{{if .Module}}{{.Module.Path}} {{.Module.Version}}{{end}}' ./examples/smash`).
The same list, with the licence of each module, is in the in-game credits page
(Menu → Credits) under "Open-source licences / 开源许可" and in
`docs/COMPLIANCE.md`.

| module | licence |
| --- | --- |
| Go standard library | BSD-3-Clause (The Go Authors) |
| `github.com/hajimehoshi/ebiten/v2` | Apache-2.0 (with NOTICE.md) |
| `github.com/ebitengine/purego` | Apache-2.0 |
| `github.com/ebitengine/oto/v3` | Apache-2.0 |
| `github.com/ebitengine/hideconsole` | Apache-2.0 |
| `github.com/hajimehoshi/go-mp3` | Apache-2.0 |
| `github.com/go-text/typesetting` | Unlicense OR BSD-3-Clause |
| `github.com/jfreymuth/oggvorbis` | MIT |
| `github.com/srwiley/rasterx` | BSD-3-Clause |
| `golang.org/x/image` | BSD-3-Clause |
| `golang.org/x/sync` | BSD-3-Clause |
| `golang.org/x/text` | BSD-3-Clause |

The Steamworks SDK (`steam_api64.dll` / `libsteam_api.so` / `libsteam_api.dylib`)
is Valve Corporation property and is **not** redistributed in this repository;
when shipping on Steam it is copied from the Steamworks partner download
alongside the executable (`STEAM_WIN_DLL=` / `STEAM_LINUX_SO=` in the Makefile).
