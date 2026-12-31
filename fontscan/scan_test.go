package fontscan

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"testing"
	"time"

	tu "github.com/Poseidoncode/typesetting/testutils"
)

func TestDefaultDirs(t *testing.T) {
	logger := log.New(io.Discard, "", 0)
	dirs, err := DefaultFontDirectories(logger)
	tu.AssertNoErr(t, err)
	fmt.Printf("Valid font directories:\n%v\n", dirs)
}

func TestScanFontFootprints(t *testing.T) {
	ti := time.Now()

	logger := log.New(io.Discard, "", 0)
	directories, err := DefaultFontDirectories(logger)
	tu.AssertNoErr(t, err)

	fontset, err := scanFontFootprints(logger, nil, directories...)
	tu.AssertNoErr(t, err)

	// Show some basic stats
	families := map[string]bool{}
	for _, font := range fontset.flatten() {
		if font.Runes.Len() == 0 {
			t.Fatalf("unexpected empty rune coverage for %s", font.Location.File)
		}
		families[font.Family] = true
	}

	fmt.Printf("Found %d fonts (%d families) in %s\n",
		len(fontset), len(families), time.Since(ti))
}

func BenchmarkScanFonts(b *testing.B) {
	logger := log.New(io.Discard, "", 0)
	directories, err := DefaultFontDirectories(logger)
	tu.AssertNoErr(b, err)

	for i := 0; i < b.N; i++ {
		_, _ = scanFontFootprints(logger, nil, directories...)
	}
}

func TestScanIncrementalNoOp(t *testing.T) {
	ti := time.Now()

	logger := log.New(io.Discard, "", 0)
	directories, err := DefaultFontDirectories(logger)
	tu.AssertNoErr(t, err)

	// first scan
	fontset, err := scanFontFootprints(logger, nil, directories...)
	tu.AssertNoErr(t, err)
	fmt.Printf("Initial scan time: %s\n", time.Since(ti))

	ti = time.Now()
	incremental, err := scanFontFootprints(logger, fontset, directories...)
	tu.AssertNoErr(t, err)
	fmt.Printf("Second scan time: %s\n", time.Since(ti))

	if err = assertFontsetEquals(fontset.flatten(), incremental.flatten()); err != nil {
		t.Fatalf("incremental scan not consistent with initial scan: %s", err)
	}
}

func copyFile(t *testing.T, srcName, dstName string) {
	t.Helper()

	dst, err := os.Create(dstName)
	tu.AssertNoErr(t, err)

	src, err := os.Open(srcName)
	tu.AssertNoErr(t, err)
	defer src.Close()

	_, err = io.Copy(dst, src)
	tu.AssertNoErr(t, err)
	if err = dst.Sync(); err != nil {
		t.Fatal(err)
	}

	if err = dst.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestScanIncrementalUpdate(t *testing.T) {
	dir := t.TempDir()
	copyFile(t, filepath.Join("..", "font", "testdata", "Amiri-Regular.ttf"), filepath.Join(dir, "font1.ttf"))

	// first scan
	logger := log.New(io.Discard, "", 0)
	fontset, err := scanFontFootprints(logger, nil, dir)
	tu.AssertNoErr(t, err)
	if len(fontset) != 1 {
		t.Fatalf("unexpected font set: %v", fontset)
	}

	time.Sleep(time.Millisecond * 10)

	// test adding a new file
	copyFile(t, filepath.Join("..", "font", "testdata", "Roboto-Regular.ttf"), filepath.Join(dir, "font2.ttf"))

	fontset2, err := scanFontFootprints(logger, fontset, dir)
	tu.AssertNoErr(t, err)
	if len(fontset2) != 2 {
		t.Fatalf("unexpected font set: %v", fontset)
	}

	time.Sleep(time.Millisecond * 10)

	// test updating an existing file
	copyFile(t, filepath.Join("..", "font", "testdata", "Roboto-Regular.ttf"), filepath.Join(dir, "font1.ttf"))

	fontset3, err := scanFontFootprints(logger, nil, dir)
	tu.AssertNoErr(t, err)
	if len(fontset3) != 2 {
		t.Fatalf("unexpected font set: %v", fontset)
	}
	if family := fontset3.flatten()[0].Family; family != "roboto" {
		t.Fatalf("unexpected family %s", family)
	}

	time.Sleep(time.Millisecond * 10)

	incremental, err := scanFontFootprints(logger, fontset2, dir)
	tu.AssertNoErr(t, err)
	if err = assertFontsetEquals(fontset3.flatten(), incremental.flatten()); err != nil {
		t.Fatalf("incremental scan not consistent with initial scan: %s", err)
	}

	// test removing a file
	if err = os.Remove(filepath.Join(dir, "font1.ttf")); err != nil {
		t.Fatal(err)
	}
	fontset4, err := scanFontFootprints(logger, fontset3, dir)
	tu.AssertNoErr(t, err)
	if len(fontset4) != 1 {
		t.Fatalf("unexpected font set: %v", fontset)
	}
}

// copyTestFonts puts two small fonts in a fresh directory and returns it.
func copyTestFonts(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"Amiri-Regular.ttf", "Roboto-Regular.ttf"} {
		data, err := os.ReadFile(filepath.Join("..", "font", "testdata", name))
		tu.AssertNoErr(t, err)
		tu.AssertNoErr(t, os.WriteFile(filepath.Join(dir, name), data, 0o644))
	}
	return dir
}

// A second scan of an unchanged directory must report no change, so that
// the cache file is not written again on every start.
func TestScanFontFootprintsChanged(t *testing.T) {
	logger := log.New(io.Discard, "", 0)
	dir := copyTestFonts(t)

	first, changed, err := scanFontFootprintsChanged(logger, nil, dir)
	tu.AssertNoErr(t, err)
	if !changed {
		t.Fatal("first scan of new fonts: want changed")
	}
	if len(first) != 2 {
		t.Fatalf("want 2 font files, got %d", len(first))
	}

	second, changed, err := scanFontFootprintsChanged(logger, first, dir)
	tu.AssertNoErr(t, err)
	if changed {
		t.Fatal("rescan of an unchanged directory: want not changed")
	}
	if len(second) != len(first) {
		t.Fatalf("want %d font files, got %d", len(first), len(second))
	}

	// a removed file changes the index even though nothing was scanned again
	tu.AssertNoErr(t, os.Remove(filepath.Join(dir, "Roboto-Regular.ttf")))
	third, changed, err := scanFontFootprintsChanged(logger, second, dir)
	tu.AssertNoErr(t, err)
	if !changed || len(third) != 1 {
		t.Fatalf("after removing a file: changed=%v files=%d, want true and 1", changed, len(third))
	}
}

// assertValid must find a working font among small files, and must still
// fail when no file loads.
func TestAssertValid(t *testing.T) {
	logger := log.New(io.Discard, "", 0)
	dir := copyTestFonts(t)

	idx, _, err := scanFontFootprintsChanged(logger, nil, dir)
	tu.AssertNoErr(t, err)
	tu.AssertNoErr(t, idx.assertValid())

	// the files are gone: no font loads any more
	tu.AssertNoErr(t, os.RemoveAll(dir))
	if err := idx.assertValid(); err == nil {
		t.Fatal("want an error when no font file can be loaded")
	}
}
