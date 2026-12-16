// Package pak implements the engine's `.pak` container.
//
// A pak is a plain ZIP file with two extra files inside:
//
//	manifest.json    copied verbatim from the asset directory
//	checksums.json   {"version":1,"files":{"images/fox.png":"<sha256>", ...}}
//
// Assets keep their paths inside the archive, so a loader reads
// `images/fox.png` from a directory and from a pak with no code difference.
//
// Why a zip: every operating system can open one with a stock tool, so a build
// can be inspected without the engine. Why the checksums: a pak is what ships,
// and a truncated download looks exactly like a missing sprite otherwise. The
// reader verifies every entry when it opens, because assets are small and a
// failure at startup is worth more than a failure in the middle of a level.
package pak

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Size limits. A game pak is tens of megabytes; these caps are not a constraint
// on content, they are a stop for a truncated download, a zip bomb, or a file
// someone edited by hand. Without them a 2 KB entry can expand until the machine
// runs out of memory, and nothing gets a chance to complain first.
const (
	// MaxEntryBytes is the largest single asset.
	MaxEntryBytes uint64 = 256 << 20 // 256 MiB
	// MaxTotalBytes is the largest whole pak once decompressed.
	MaxTotalBytes uint64 = 1 << 30 // 1 GiB
)

// sizeString renders a byte count for the error messages.
func sizeString(n uint64) string {
	return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
}

// ManifestName and ChecksumName are reserved: they are written by Write and
// never come from the asset directory (a manifest is copied, a checksum list is
// generated).
const (
	ManifestName = "manifest.json"
	ChecksumName = "checksums.json"
)

// ChecksumVersion guards the checksum file's shape.
const ChecksumVersion = 1

type checksums struct {
	Version int               `json:"version"`
	Files   map[string]string `json:"files"`
}

// Stats describes what Write produced.
type Stats struct {
	Files int   `json:"files"`
	Bytes int64 `json:"bytes"` // uncompressed total
	Pak   int64 `json:"pak"`   // size of the file on disk
}

// Write packs every file under srcDir into dst.
//
// The manifest must already exist: the packer does not invent one, because the
// manifest is a decision (which scenes exist), not a build artefact. Store
// compression is used for files that are already compressed (png, jpg, ogg, mp3)
// and deflate for the rest, which keeps the pak close to the source size without
// spending seconds re-compressing noise.
func Write(dst, srcDir string) (Stats, error) {
	var st Stats

	abs, err := filepath.Abs(srcDir)
	if err != nil {
		return st, err
	}
	if _, err := os.Stat(filepath.Join(abs, ManifestName)); err != nil {
		return st, fmt.Errorf("pak: %s has no %s: %w", srcDir, ManifestName, err)
	}

	var names []string
	err = filepath.WalkDir(abs, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		rel, rerr := filepath.Rel(abs, p)
		if rerr != nil {
			return rerr
		}
		names = append(names, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return st, fmt.Errorf("pak: walk %s: %w", srcDir, err)
	}
	sort.Strings(names)

	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return st, err
	}
	f, err := os.Create(dst)
	if err != nil {
		return st, err
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	sums := checksums{Version: ChecksumVersion, Files: make(map[string]string, len(names))}

	for _, name := range names {
		if name == ChecksumName {
			continue // regenerated below; a stale copy would fail verification
		}
		data, rerr := os.ReadFile(filepath.Join(abs, filepath.FromSlash(name)))
		if rerr != nil {
			return st, rerr
		}
		sum := sha256.Sum256(data)
		sums.Files[name] = hex.EncodeToString(sum[:])

		method := zip.Deflate
		if alreadyCompressed(name) {
			method = zip.Store
		}
		w, werr := zw.CreateHeader(&zip.FileHeader{
			Name:     name,
			Method:   method,
			Modified: time.Now(),
		})
		if werr != nil {
			return st, werr
		}
		if _, werr := w.Write(data); werr != nil {
			return st, werr
		}
		st.Files++
		st.Bytes += int64(len(data))
	}

	// The checksum file is written last and covers manifest.json too: a build
	// with the wrong manifest is as broken as one with a missing sprite.
	blob, err := json.MarshalIndent(sums, "", "  ")
	if err != nil {
		return st, err
	}
	w, err := zw.CreateHeader(&zip.FileHeader{Name: ChecksumName, Method: zip.Deflate, Modified: time.Now()})
	if err != nil {
		return st, err
	}
	if _, err := w.Write(blob); err != nil {
		return st, err
	}

	if err := zw.Close(); err != nil {
		return st, err
	}
	if err := f.Close(); err != nil {
		return st, err
	}
	if info, err := os.Stat(dst); err == nil {
		st.Pak = info.Size()
	}
	return st, nil
}

// alreadyCompressed reports whether a file is worth storing instead of deflating.
func alreadyCompressed(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".ogg", ".mp3", ".wav", ".zip":
		return true
	}
	return false
}

// Reader is an opened pak. It reads the whole archive into memory on Open: the
// assets of a small game are a few megabytes, and one read is simpler to reason
// about than a file handle per asset.
type Reader struct {
	path  string
	files map[string][]byte
	mods  map[string]time.Time
	order []string
	mod   time.Time // mtime of the pak itself
}

// Open reads and verifies a pak.
func Open(p string) (*Reader, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return nil, err
	}
	zr, err := zip.OpenReader(abs)
	if err != nil {
		return nil, fmt.Errorf("pak: open %s: %w", p, err)
	}
	defer zr.Close()

	r := &Reader{
		path:  abs,
		files: make(map[string][]byte, len(zr.File)),
		mods:  make(map[string]time.Time, len(zr.File)),
	}
	var total uint64
	for _, f := range zr.File {
		// The declared size is checked first, because it is free. It is also
		// only a claim, so the read itself is capped and the real length checked
		// after: a header that lies must not be trusted.
		if f.UncompressedSize64 > MaxEntryBytes {
			return nil, fmt.Errorf("pak: entry %s declares %s, over the %s limit",
				f.Name, sizeString(f.UncompressedSize64), sizeString(MaxEntryBytes))
		}
		total += f.UncompressedSize64
		if total > MaxTotalBytes {
			return nil, fmt.Errorf("pak: contents exceed the %s limit", sizeString(MaxTotalBytes))
		}
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("pak: entry %s: %w", f.Name, err)
		}
		data, err := io.ReadAll(io.LimitReader(rc, int64(MaxEntryBytes)+1))
		rc.Close()
		if err != nil {
			return nil, fmt.Errorf("pak: read %s: %w", f.Name, err)
		}
		if uint64(len(data)) > MaxEntryBytes {
			return nil, fmt.Errorf("pak: entry %s is larger than it declared, over the %s limit",
				f.Name, sizeString(MaxEntryBytes))
		}
		name := clean(f.Name)
		r.files[name] = data
		r.mods[name] = f.Modified
		r.order = append(r.order, name)
	}
	sort.Strings(r.order)

	raw, ok := r.files[ChecksumName]
	if !ok {
		return nil, fmt.Errorf("pak: %s is missing from %s", ChecksumName, p)
	}
	var sums checksums
	if err := json.Unmarshal(raw, &sums); err != nil {
		return nil, fmt.Errorf("pak: %s is not valid json: %w", ChecksumName, err)
	}
	if sums.Version != ChecksumVersion {
		return nil, fmt.Errorf("pak: checksum version %d, want %d", sums.Version, ChecksumVersion)
	}
	// Every file must be listed: an unlisted file is content nothing promised,
	// and a file whose hash differs is a corrupt or tampered download.
	for name, want := range sums.Files {
		data, ok := r.files[name]
		if !ok {
			return nil, fmt.Errorf("pak: %s is listed in %s but missing", name, ChecksumName)
		}
		sum := sha256.Sum256(data)
		if got := hex.EncodeToString(sum[:]); got != want {
			return nil, fmt.Errorf("pak: %s checksum mismatch (want %s, got %s)", name, want[:12], got[:12])
		}
	}
	for name := range r.files {
		if name == ChecksumName {
			continue
		}
		if _, ok := sums.Files[name]; !ok {
			return nil, fmt.Errorf("pak: %s is in the archive but not in %s", name, ChecksumName)
		}
	}

	if info, err := os.Stat(abs); err == nil {
		r.mod = info.ModTime()
	}
	return r, nil
}

// ReadFile returns one asset.
func (r *Reader) ReadFile(name string) ([]byte, error) {
	if data, ok := r.files[clean(name)]; ok {
		return data, nil
	}
	return nil, fmt.Errorf("pak: %s: %w", name, fs.ErrNotExist)
}

// Stat reports the modification time and size of one asset. Inside a pak the
// time is the build time, which is exactly what a hot reload needs to notice
// that the container changed.
func (r *Reader) Stat(name string) (time.Time, int64, error) {
	key := clean(name)
	data, ok := r.files[key]
	if !ok {
		return time.Time{}, 0, fmt.Errorf("pak: %s: %w", name, fs.ErrNotExist)
	}
	return r.mods[key], int64(len(data)), nil
}

// List returns every asset path in the archive, sorted.
func (r *Reader) List() []string { return append([]string(nil), r.order...) }

// ModTime returns the mtime of the pak file itself.
func (r *Reader) ModTime() time.Time { return r.mod }

// Path returns where the pak lives, for logs.
func (r *Reader) Path() string { return r.path }

// Close releases the archive. The bytes are already in memory, so reading still
// works; the method exists so a caller can treat it like any other handle.
func (r *Reader) Close() error {
	r.files = nil
	r.order = nil
	return nil
}

// clean normalises an archive path and refuses anything that escapes the root.
func clean(name string) string {
	n := path.Clean(strings.TrimPrefix(filepath.ToSlash(name), "/"))
	if n == ".." || strings.HasPrefix(n, "../") {
		return "" // unaddressable, which reads as "not found"
	}
	return n
}
