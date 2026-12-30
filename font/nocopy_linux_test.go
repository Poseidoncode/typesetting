package font_test

import (
	"bytes"
	"io/fs"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"github.com/Poseidoncode/typesetting/di"
	"github.com/Poseidoncode/typesetting/font"
	ot "github.com/Poseidoncode/typesetting/font/opentype"
	"github.com/Poseidoncode/typesetting/language"
	"github.com/Poseidoncode/typesetting/shaping"
	td "github.com/go-text/typesetting-utils/opentype"
	"golang.org/x/image/math/fixed"
)

// readOnly returns a copy of data in memory that can't be written: a
// write to it ends the test with a fault.
func readOnly(t *testing.T, data []byte) []byte {
	t.Helper()
	n := (len(data) + 4095) &^ 4095
	m, err := syscall.Mmap(-1, 0, n, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_ANON|syscall.MAP_PRIVATE)
	if err != nil {
		t.Fatal(err)
	}
	copy(m, data)
	if err := syscall.Mprotect(m, syscall.PROT_READ); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { syscall.Munmap(m) })
	return m[:len(data):len(data)]
}

// TestLoaderBytesMatchesCopies checks that fonts loaded from memory
// without copying their tables parse, shape and give glyphs as fonts
// whose tables are copied, and never write to the memory.
func TestLoaderBytesMatchesCopies(t *testing.T) {
	text := []rune("Hello, world! ﬁ fl 0123 Ωμέγα Привет مرحبا שלום")
	n := 0
	err := fs.WalkDir(td.Files, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		ext := strings.ToLower(path[strings.LastIndex(path, ".")+1:])
		if ext != "ttf" && ext != "otf" && ext != "ttc" && ext != "otc" && ext != "woff" && ext != "dfont" {
			return nil
		}
		data, err := td.Files.ReadFile(path)
		if err != nil {
			return err
		}
		copies, err := ot.NewLoaders(bytes.NewReader(data))
		if err != nil {
			return nil
		}
		ro := readOnly(t, data)
		shared, err := ot.NewLoadersBytes(ro)
		if err != nil {
			t.Errorf("%s: %v from memory, but loads copied", path, err)
			return nil
		}
		if len(shared) != len(copies) {
			t.Errorf("%s: %d fonts from memory, %d copied", path, len(shared), len(copies))
			return nil
		}
		for i := range copies {
			if raw, err := shared[i].RawTable(ot.MustNewTag("head")); err == nil && len(raw) > 0 && ext != "woff" {
				if p := uintptr(unsafe.Pointer(&raw[0])); p < uintptr(unsafe.Pointer(&ro[0])) || p >= uintptr(unsafe.Pointer(&ro[0]))+uintptr(len(ro)) {
					t.Errorf("%s font %d: a table was copied", path, i)
				}
			}
			fc, errc := font.NewFont(copies[i])
			fs, errs := font.NewFont(shared[i])
			if (errc == nil) != (errs == nil) {
				t.Errorf("%s font %d: %v from memory, %v copied", path, i, errs, errc)
				continue
			}
			if errc != nil {
				continue
			}
			n++
			faceC, faceS := font.NewFace(fc), font.NewFace(fs)
			if fc.Describe() != fs.Describe() {
				t.Errorf("%s font %d: described differently", path, i)
			}
			for gid := 0; gid < 400; gid++ {
				g := font.GID(gid)
				if faceC.HorizontalAdvance(g) != faceS.HorizontalAdvance(g) {
					t.Errorf("%s font %d: glyph %d advances differently", path, i, gid)
					break
				}
				if !reflect.DeepEqual(faceC.GlyphData(g), faceS.GlyphData(g)) {
					t.Errorf("%s font %d: glyph %d differs", path, i, gid)
					break
				}
			}
			shape := func(f *font.Face) []shaping.Glyph {
				var s shaping.HarfbuzzShaper
				out := s.Shape(shaping.Input{
					Text: text, RunStart: 0, RunEnd: len(text),
					Direction: di.DirectionLTR, Face: f, Size: fixed.I(16),
					Script: language.Latin, Language: language.NewLanguage("en"),
				})
				return out.Glyphs
			}
			if gc, gs := shape(faceC), shape(faceS); !reflect.DeepEqual(gc, gs) {
				t.Errorf("%s font %d: shapes differently", path, i)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n < 100 {
		t.Errorf("only %d fonts checked", n)
	}
	t.Logf("%d fonts checked", n)
}
