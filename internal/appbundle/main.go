// Command appbundle turns a built binary into a macOS application bundle:
//
//	dist/Fox.app/Contents/Info.plist
//	dist/Fox.app/Contents/MacOS/fox
//	dist/Fox.app/Contents/Resources/icon.icns
//	dist/Fox.app/Contents/Resources/game.pak      (optional)
//	dist/Fox.app/Contents/Resources/modules/…     (optional)
//
// It exists because "make build" producing a bare `dist/fox-topdown` is a program
// only its author can start: a double-clicked binary has cwd "/" and no bundle
// identity, so every relative asset path breaks and Gatekeeper has nothing to
// reason about. The bundle is the shape macOS expects, written by a tool so the
// Info.plist cannot drift from the binary it describes.
//
// It does not sign: signing is a `codesign` invocation the Makefile owns, because
// the right flags depend on whether the person has a developer account
// (D-387).
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/frank-515/fox-engine/pkg/buildinfo"
)

func main() {
	var (
		bin      = flag.String("bin", "dist/fox-topdown", "binary to put inside the bundle")
		out      = flag.String("out", "dist/Fox.app", "bundle to write")
		pak      = flag.String("pak", "dist/game.pak", "asset pak to copy; missing is not an error")
		icon     = flag.String("icon", "dist/icon.icns", "icon to copy; missing is not an error")
		modules  = flag.String("modules", "examples/topdown/modules", "Lua modules to copy; missing is not an error")
		version  = flag.String("version", buildinfo.Version, "CFBundleShortVersionString")
		build    = flag.String("build", "", "CFBundleVersion; default is the commit, else 1")
		minMacOS = flag.String("min", "11.0", "LSMinimumSystemVersion")
		bundleID = flag.String("id", "com.frank515.fox", "CFBundleIdentifier")
		name     = flag.String("name", buildinfo.App, "CFBundleName/DisplayName, the name Finder shows")
	)
	flag.Parse()

	if *build == "" {
		*build = buildinfo.Commit
		if *build == "" {
			*build = "1"
		}
	}
	if *version == "" {
		*version = "0.0.0"
	}

	if err := buildBundle(bundle{
		Bin: *bin, Out: *out, Pak: *pak, Icon: *icon, Modules: *modules,
		Version: *version, BuildVersion: *build, MinMacOS: *minMacOS, ID: *bundleID, Name: *name,
	}); err != nil {
		fmt.Fprintf(os.Stderr, "appbundle: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("appbundle: %s (%s build %s)\n", *out, *version, *build)
}

type bundle struct {
	Bin          string
	Out          string
	Pak          string
	Icon         string
	Modules      string
	Version      string
	BuildVersion string
	MinMacOS     string
	ID           string
	Name         string
}

func buildBundle(b bundle) error {
	if runtime.GOOS != "darwin" {
		return fmt.Errorf("a .app is a macOS artifact; this is %s (build it on macOS, or set GOOS=darwin only for cross-checks)", runtime.GOOS)
	}
	if _, err := os.Stat(b.Bin); err != nil {
		return fmt.Errorf("binary: %w (run `make build` first)", err)
	}
	contents := filepath.Join(b.Out, "Contents")
	macOS := filepath.Join(contents, "MacOS")
	res := filepath.Join(contents, "Resources")
	if err := os.MkdirAll(macOS, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(res, 0o755); err != nil {
		return err
	}

	// The executable is named after the binary it was given: Finder shows the
	// .app name, but `ps`, the crash reporter and a shell all show this, and two
	// products shipping a process called "fox" is a confusing afternoon.
	exe := filepath.Base(b.Bin)
	if err := copyFile(b.Bin, filepath.Join(macOS, exe), 0o755); err != nil {
		return fmt.Errorf("copy binary: %w", err)
	}
	// The plist is written, not templated from a file on disk: one source of
	// truth for the keys, and no second copy to forget to update.
	plist := plistFor(plistOptions{
		ID: b.ID, Version: b.Version, Build: b.BuildVersion,
		MinMacOS: b.MinMacOS, Exe: exe, Name: appName(b.Name),
		Commit: buildinfo.Commit, Date: buildinfo.Date,
	})
	if err := os.WriteFile(filepath.Join(contents, "Info.plist"), []byte(plist), 0o644); err != nil {
		return err
	}

	// Optional parts are optional on purpose: `make app` must work before anyone
	// has made a pak or an icon, or the first run of the pipeline fails for a
	// reason that has nothing to do with the bundle.
	copied := []string{}
	if b.Pak != "" {
		if _, err := os.Stat(b.Pak); err == nil {
			if err := copyFile(b.Pak, filepath.Join(res, "game.pak"), 0o644); err != nil {
				return fmt.Errorf("copy pak: %w", err)
			}
			copied = append(copied, "game.pak")
		}
	}
	if b.Icon != "" {
		if _, err := os.Stat(b.Icon); err == nil {
			if err := copyFile(b.Icon, filepath.Join(res, "icon.icns"), 0o644); err != nil {
				return fmt.Errorf("copy icon: %w", err)
			}
			copied = append(copied, "icon.icns")
		}
	}
	if b.Modules != "" {
		if st, err := os.Stat(b.Modules); err == nil && st.IsDir() {
			if err := copyTree(b.Modules, filepath.Join(res, "modules")); err != nil {
				return fmt.Errorf("copy modules: %w", err)
			}
			copied = append(copied, "modules/")
		}
	}
	if len(copied) > 0 {
		fmt.Printf("appbundle: resources: %s\n", strings.Join(copied, " "))
	}

	// A bundle without the executable bit is a folder with a plist in it. Touch
	// the directory so Finder sees the new icon instead of a cached one.
	if err := exec.Command("touch", b.Out).Run(); err != nil {
		return err
	}
	return nil
}

// appName is the display name, with the App constant as the fallback: a caller
// that ships a game under its own name passes -name, and one that does not gets
// the engine's name instead of an empty CFBundleName.
func appName(name string) string {
	if strings.TrimSpace(name) == "" {
		return buildinfo.App
	}
	return name
}

type plistOptions struct {
	ID, Version, Build, MinMacOS, Exe, Name, Commit, Date string
}

// plistFor renders the Info.plist. Every key here is one Gatekeeper, Finder or
// the window server actually reads; a key nobody reads is a key that will be
// wrong one day for no reason.
func plistFor(o plistOptions) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
`)
	key := func(k, v string) {
		fmt.Fprintf(&b, "\t<key>%s</key>\n\t<string>%s</string>\n", k, xmlEscape(v))
	}
	key("CFBundleName", o.Name)
	key("CFBundleDisplayName", o.Name)
	key("CFBundleExecutable", o.Exe)
	key("CFBundleIdentifier", o.ID)
	key("CFBundlePackageType", "APPL")
	key("CFBundleSignature", "????")
	key("CFBundleShortVersionString", o.Version)
	key("CFBundleVersion", o.Build)
	key("CFBundleIconFile", "icon")
	key("LSMinimumSystemVersion", o.MinMacOS)
	key("LSApplicationCategoryType", "public.app-category.games")
	fmt.Fprintf(&b, "\t<key>NSHighResolutionCapable</key>\n\t<true/>\n")
	// The build stamps are for "which binary is this", the question a crash
	// report always asks. They are not read by the OS.
	if o.Commit != "" {
		key("FoxCommit", o.Commit)
	}
	if o.Date != "" {
		key("FoxBuildDate", o.Date)
	}
	b.WriteString("</dict>\n</plist>\n")
	return b.String()
}

func xmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}

func copyFile(src, dst string, mode os.FileMode) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, mode)
}

func copyTree(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(path, target, info.Mode().Perm())
	})
}
