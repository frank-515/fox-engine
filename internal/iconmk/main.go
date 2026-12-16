// Command iconmk turns one square PNG into a macOS .icns.
//
// It shells out to `sips` and `iconutil` instead of writing ICNS by hand: both
// ship with macOS, both are what Apple's own documentation tells you to use, and
// the file format (a container of PNGs at fixed sizes) is not something this
// repository should own. The one thing this tool adds is the list of sizes and
// the temp directory handling, so "make icon" is one command.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// iconSizes are the slots macOS asks for. 16/32 for menus, 512/1024 for Finder's
// gallery and the App Store. @2x variants are separate files, not a scale hint.
var iconSizes = []struct {
	name string
	px   int
}{
	{"icon_16x16", 16},
	{"icon_16x16@2x", 32},
	{"icon_32x32", 32},
	{"icon_32x32@2x", 64},
	{"icon_128x128", 128},
	{"icon_128x128@2x", 256},
	{"icon_256x256", 256},
	{"icon_256x256@2x", 512},
	{"icon_512x512", 512},
	{"icon_512x512@2x", 1024},
}

func main() {
	var (
		in  = flag.String("in", "docs/img/icon.png", "square source PNG, 1024x1024 recommended")
		out = flag.String("out", "dist/icon.icns", "output .icns")
	)
	flag.Parse()

	if err := makeIcon(*in, *out); err != nil {
		fmt.Fprintf(os.Stderr, "iconmk: %v\n", err)
		os.Exit(1)
	}
	st, _ := os.Stat(*out)
	fmt.Printf("iconmk: %s (%d bytes, %d slots)\n", *out, st.Size(), len(iconSizes))
}

func makeIcon(in, out string) error {
	if _, err := os.Stat(in); err != nil {
		return fmt.Errorf("source: %w", err)
	}
	for _, tool := range []string{"sips", "iconutil"} {
		if _, err := exec.LookPath(tool); err != nil {
			return fmt.Errorf("%s not found: the .icns pipeline is macOS-only", tool)
		}
	}
	tmp, err := os.MkdirTemp("", "fox-iconset-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	set := filepath.Join(tmp, "icon.iconset")
	if err := os.MkdirAll(set, 0o755); err != nil {
		return err
	}
	for _, s := range iconSizes {
		dst := filepath.Join(set, s.name+".png")
		// -z height width: resample to a square. A non-square source is squashed
		// rather than cropped, because cropping silently removes the thing the
		// picture is about.
		cmd := exec.Command("sips", "-z", fmt.Sprint(s.px), fmt.Sprint(s.px), in, "--out", dst)
		cmd.Stdout, cmd.Stderr = nil, nil
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("sips %d: %w", s.px, err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	cmd := exec.Command("iconutil", "-c", "icns", set, "-o", out)
	if msg, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("iconutil: %v: %s", err, msg)
	}
	return nil
}
