package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestEmbeddedFontsParsed(t *testing.T) {
	if len(availableFonts) < 2 {
		t.Fatalf("availableFonts = %d, want the classic font plus numbers.txt fonts", len(availableFonts))
	}

	names := map[string]bool{}
	for _, font := range availableFonts {
		names[font.name] = true
		if font.height <= 0 {
			t.Errorf("font %q has height %d", font.name, font.height)
		}
		if font.gap < 1 {
			t.Errorf("font %q has gap %d", font.name, font.gap)
		}
		for _, r := range "0123456789:" {
			glyph, ok := font.glyphs[r]
			if !ok {
				t.Errorf("font %q is missing glyph %q", font.name, r)
				continue
			}
			if len(glyph.rows) != font.height {
				t.Errorf("font %q glyph %q has %d rows, want %d", font.name, r, len(glyph.rows), font.height)
			}
		}
	}

	for _, want := range []string{
		"classic", "mini", "star wars", "block 3d", "classy", "classy 2",
		"future", "future smooth", "future thin", "mono", "fender", "dreadlock", "ems",
	} {
		if !names[want] {
			t.Errorf("missing font %q", want)
		}
	}
}

func TestRenderClockAllFontsAligned(t *testing.T) {
	for _, font := range availableFonts {
		rows := renderClock(font, "12:34")
		if len(rows) != font.height {
			t.Fatalf("font %q rendered %d rows, want %d", font.name, len(rows), font.height)
		}
		want := utf8.RuneCountInString(rows[0])
		for i, row := range rows {
			if got := utf8.RuneCountInString(row); got != want {
				t.Errorf("font %q row %d width = %d, want %d", font.name, i, got, want)
			}
		}
	}
}

func TestNextFontNameWraps(t *testing.T) {
	if len(availableFonts) < 2 {
		t.Skip("need at least two fonts")
	}
	first := availableFonts[0].name
	if got := nextFontName(first, 1); got != availableFonts[1].name {
		t.Errorf("next font = %q, want %q", got, availableFonts[1].name)
	}
	last := availableFonts[len(availableFonts)-1].name
	if got := nextFontName(first, -1); got != last {
		t.Errorf("previous font = %q, want %q", got, last)
	}
	if got := nextFontName(first, len(availableFonts)); got != first {
		t.Errorf("wrapped font = %q, want %q", got, first)
	}
}

func TestFontFallback(t *testing.T) {
	if !fontExists("mini") {
		t.Error("fontExists(mini) = false")
	}
	if fontExists("definitely-not-a-font") {
		t.Error("fontExists should reject unknown names")
	}
	if got := fontByName("definitely-not-a-font"); got.name != availableFonts[0].name {
		t.Errorf("fontByName fallback = %q, want %q", got.name, availableFonts[0].name)
	}
}

func TestLoadConfigFontValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"font": "definitely-not-a-font"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := loadConfig(path, defaultConfig()); got.font != "classic" {
		t.Errorf("font = %q, want classic fallback", got.font)
	}
}

func TestParseFontsUsesPastedDigitOrder(t *testing.T) {
	data := "test\n!  @  #  $  %  ^  &  *  (  )  +\n"
	fonts := parseFonts(data)
	if len(fonts) != 1 {
		t.Fatalf("parsed %d fonts, want 1", len(fonts))
	}

	want := map[rune]string{
		'1': "!", '2': "@", '3': "#", '4': "$", '5': "%",
		'6': "^", '7': "&", '8': "*", '9': "(", '0': ")", ':': "+",
	}
	for r, cell := range want {
		glyph, ok := fonts[0].glyphs[r]
		if !ok {
			t.Errorf("missing glyph %q", r)
			continue
		}
		if len(glyph.rows) != 1 || glyph.rows[0] != cell {
			t.Errorf("glyph %q = %q, want %q", r, glyph.rows, cell)
		}
	}
}

func TestViewUsesSelectedFont(t *testing.T) {
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	m := newTestModel(&now)
	m.cfg.font = "mini"
	m.width, m.height = 80, 24

	view := m.View()
	if !strings.Contains(view, "▄▖") {
		t.Fatalf("view does not contain the mini font glyphs:\n%s", view)
	}
}

func TestTallFontFallsBackToCompact(t *testing.T) {
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	m := newTestModel(&now)
	m.cfg.font = "block 3d"
	m.width, m.height = 80, 20

	view := m.View()
	if !strings.Contains(view, "25:00") {
		t.Fatalf("tall font should fall back to the compact clock:\n%s", view)
	}
}
