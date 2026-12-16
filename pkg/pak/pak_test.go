package pak

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// srcDir builds a tiny asset directory with a manifest and two files.
func srcDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write := func(name string, data []byte) {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(ManifestName, []byte(`{"version":1,"scenes":{}}`))
	write("images/fox.png", []byte("not really a png"))
	write("data/level.json", []byte(`{"tiles":[]}`))
	return dir
}

func TestWriteThenOpenRoundTrip(t *testing.T) {
	dir := srcDir(t)
	dst := filepath.Join(t.TempDir(), "game.pak")

	st, err := Write(dst, dir)
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	if st.Files != 3 {
		t.Fatalf("packed %d files, want 3 (manifest + 2 assets)", st.Files)
	}
	if st.Pak <= 0 {
		t.Fatalf("pak size = %d", st.Pak)
	}

	r, err := Open(dst)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer r.Close()

	got, err := r.ReadFile("images/fox.png")
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(got) != "not really a png" {
		t.Fatalf("content = %q", got)
	}
	if _, _, err := r.Stat("data/level.json"); err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if _, err := r.ReadFile("images/missing.png"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing file error = %v, want fs.ErrNotExist", err)
	}
}

func TestPathsCannotEscapeTheArchive(t *testing.T) {
	dir := srcDir(t)
	dst := filepath.Join(t.TempDir(), "game.pak")
	if _, err := Write(dst, dir); err != nil {
		t.Fatal(err)
	}
	r, err := Open(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	for _, name := range []string{"../secret", "images/../../secret", "/etc/passwd"} {
		if _, err := r.ReadFile(name); err == nil {
			t.Fatalf("%q resolved inside the pak", name)
		}
	}
}

func TestOpenRejectsTamperedContent(t *testing.T) {
	dir := srcDir(t)
	good := filepath.Join(t.TempDir(), "good.pak")
	if _, err := Write(good, dir); err != nil {
		t.Fatal(err)
	}

	// Repack with one byte changed: the checksum list still describes the
	// original, which is exactly what a corrupt download looks like.
	bad := filepath.Join(t.TempDir(), "bad.pak")
	if err := repack(good, bad, "images/fox.png", []byte("tampered")); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(bad); err == nil {
		t.Fatal("Open accepted a pak whose content does not match its checksums")
	}
}

func TestOpenRejectsMissingChecksumFile(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "nochecksum.pak")
	f, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.CreateHeader(&zip.FileHeader{Name: ManifestName})
	if err != nil {
		t.Fatal(err)
	}
	io.WriteString(w, `{"version":1}`)
	zw.Close()
	f.Close()

	if _, err := Open(dst); err == nil {
		t.Fatal("Open accepted a pak with no checksums.json")
	}
}

func TestManifestIsRequired(t *testing.T) {
	dir := t.TempDir()
	if _, err := Write(filepath.Join(t.TempDir(), "x.pak"), dir); err == nil {
		t.Fatal("Write packed a directory with no manifest.json")
	}
}

func TestChecksumFileIsRegenerated(t *testing.T) {
	dir := srcDir(t)
	// A stale checksum file in the source tree must not survive into the pak.
	if err := os.WriteFile(filepath.Join(dir, ChecksumName), []byte(`{"version":1,"files":{"x":"deadbeef"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "game.pak")
	st, err := Write(dst, dir)
	if err != nil {
		t.Fatal(err)
	}
	if st.Files != 3 {
		t.Fatalf("packed %d files, want 3: the stale checksum file must be skipped", st.Files)
	}
	r, err := Open(dst)
	if err != nil {
		t.Fatalf("Open after regeneration: %v", err)
	}
	defer r.Close()
	var sums checksums
	if err := json.Unmarshal(mustRead(t, r, ChecksumName), &sums); err != nil {
		t.Fatal(err)
	}
	if len(sums.Files) != 3 {
		t.Fatalf("checksums cover %d files, want 3", len(sums.Files))
	}
	sum := sha256.Sum256([]byte(`{"version":1,"scenes":{}}`))
	if sums.Files[ManifestName] != hex.EncodeToString(sum[:]) {
		t.Fatal("manifest.json is not covered by the checksum list")
	}
}

func mustRead(t *testing.T, r *Reader, name string) []byte {
	t.Helper()
	b, err := r.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// repack copies a pak, replacing one entry's bytes.
func repack(from, to, entry string, data []byte) error {
	zr, err := zip.OpenReader(from)
	if err != nil {
		return err
	}
	defer zr.Close()

	out, err := os.Create(to)
	if err != nil {
		return err
	}
	defer out.Close()

	zw := zip.NewWriter(out)
	for _, f := range zr.File {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: f.Name, Method: f.Method})
		if err != nil {
			return err
		}
		if f.Name == entry {
			if _, err := w.Write(data); err != nil {
				return err
			}
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		if _, err := io.Copy(w, rc); err != nil {
			rc.Close()
			return err
		}
		rc.Close()
	}
	return zw.Close()
}

// A pak is content, and content can be wrong. An entry that claims to be huge is
// refused before it is read, so a zip bomb cannot eat the machine's memory
// before anything gets a chance to complain.
func TestOpenRefusesAnOversizedEntry(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bomb.pak")
	f, err := os.Create(p)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.CreateHeader(&zip.FileHeader{Name: "huge.bin", Method: zip.Deflate})
	if err != nil {
		t.Fatalf("entry: %v", err)
	}
	// 300 MiB of zeros compresses to almost nothing: the point is the declared
	// size, not the bytes on disk.
	chunk := make([]byte, 1<<20)
	for i := 0; i < 300; i++ {
		if _, err := w.Write(chunk); err != nil {
			t.Fatalf("write chunk %d: %v", i, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close file: %v", err)
	}

	_, err = Open(p)
	if err == nil {
		t.Fatal("a 300 MiB entry must be refused")
	}
	if !strings.Contains(err.Error(), "limit") {
		t.Fatalf("the error must explain the limit: %v", err)
	}
}
