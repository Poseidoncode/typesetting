// SPDX-License-Identifier: MIT

package fontscan

import (
	"testing"

	"github.com/Poseidoncode/typesetting/font"
	"github.com/Poseidoncode/typesetting/language"
)

// A rune that no family or script step reaches (an emoji, whose script is
// Common) is still found in any font of the database that has it, instead
// of coming back as the arbitrary first face, which draws a missing-glyph
// box.
func TestResolveFaceFindsAnyFontWithTheRune(t *testing.T) {
	fm := NewFontMap(nil)
	fm.UseSystemFonts("")
	// A rune very likely only some system fonts have; skip where none does.
	r := '\U0001F600'
	var holder bool
	for _, fp := range fm.database {
		if fp.Runes.Contains(r) {
			holder = true
			break
		}
	}
	if !holder {
		t.Skip("no system font has U+1F600")
	}
	fm.SetQuery(Query{Families: []string{"sans-serif"}})
	fm.SetScript(language.Latin)
	face := fm.ResolveFace(r)
	if face == nil {
		t.Fatal("nil face")
	}
	if _, ok := face.NominalGlyph(r); !ok {
		t.Errorf("the face for U+1F600 has no glyph for it")
	}
	var _ *font.Face = face
}
