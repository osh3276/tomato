package main

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

//go:embed numbers.txt
var numbersData string

type fontGlyph struct {
	rows  []string
	width int
}

type clockFont struct {
	name   string
	height int
	gap    int
	glyphs map[rune]fontGlyph
}

// availableFonts is the classic built-in face followed by everything parsed
// from numbers.txt.
var availableFonts = loadFonts()

func loadFonts() []clockFont {
	fonts := []clockFont{classicClockFont()}
	fonts = append(fonts, parseFonts(string(fontSource()))...)
	return fonts
}

// fontSource prefers a live numbers.txt next to the binary or in the working
// directory, then falls back to the copy embedded at build time.
func fontSource() []byte {
	if data, err := os.ReadFile("numbers.txt"); err == nil {
		return data
	}
	if exe, err := os.Executable(); err == nil {
		if data, err := os.ReadFile(filepath.Join(filepath.Dir(exe), "numbers.txt")); err == nil {
			return data
		}
	}
	return []byte(numbersData)
}

func classicClockFont() clockFont {
	width := 0
	for _, rows := range bigGlyphs {
		for _, row := range rows {
			if w := utf8.RuneCountInString(row); w > width {
				width = w
			}
		}
	}

	glyphs := make(map[rune]fontGlyph, len(bigGlyphs))
	for r, rows := range bigGlyphs {
		glyphs[r] = fontGlyph{rows: append([]string(nil), rows...), width: width}
	}
	return clockFont{name: "classic", height: 5, gap: 2, glyphs: glyphs}
}

// parseFonts reads blocks of the form:
//
//	name
//	glyph art rows...
//
// A name row contains only letters, digits, and spaces, so it is easy to tell
// apart from the punctuation-heavy glyph rows.
func parseFonts(data string) []clockFont {
	var fonts []clockFont
	var name string
	var rows []string
	seen := map[string]int{}

	flush := func() {
		defer func() {
			name = ""
			rows = nil
		}()
		if name == "" || len(rows) == 0 {
			return
		}

		seen[name]++
		displayName := name
		if seen[name] > 1 {
			displayName = fmt.Sprintf("%s %d", name, seen[name])
		}
		if font, ok := buildFont(displayName, rows); ok {
			fonts = append(fonts, font)
		}
	}

	for _, line := range strings.Split(data, "\n") {
		if isFontName(line) {
			flush()
			name = strings.TrimSpace(line)
			continue
		}
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		rows = append(rows, strings.TrimRight(line, " \t"))
	}
	flush()

	return fonts
}

func isFontName(line string) bool {
	name := strings.TrimSpace(line)
	if name == "" {
		return false
	}
	for _, r := range name {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != ' ' {
			return false
		}
	}
	return true
}

type columnRun struct {
	start int
	end   int
}

func buildFont(name string, rawRows []string) (clockFont, bool) {
	height := len(rawRows)
	if height == 0 {
		return clockFont{}, false
	}

	maxWidth := 0
	for _, row := range rawRows {
		if w := utf8.RuneCountInString(row); w > maxWidth {
			maxWidth = w
		}
	}
	if maxWidth == 0 {
		return clockFont{}, false
	}

	padded := make([][]rune, height)
	for i, row := range rawRows {
		cells := make([]rune, maxWidth)
		for j := range cells {
			cells[j] = ' '
		}
		copy(cells, []rune(row))
		padded[i] = cells
	}

	// Columns that are blank in every row separate the glyphs.
	mask := make([]bool, maxWidth)
	for col := range mask {
		mask[col] = true
	}
	for _, row := range padded {
		for col, r := range row {
			if r != ' ' {
				mask[col] = false
			}
		}
	}

	var runs []columnRun
	start := -1
	for col, isSpace := range mask {
		if isSpace && start == -1 {
			start = col
		} else if !isSpace && start != -1 {
			runs = append(runs, columnRun{start, col - 1})
			start = -1
		}
	}
	if start != -1 {
		runs = append(runs, columnRun{start, maxWidth - 1})
	}

	// Ten runs separate "0123456789:"; nine separate "0123456789" with no colon.
	if len(runs) != 9 && len(runs) != 10 {
		return clockFont{}, false
	}

	gap := 0
	for _, run := range runs {
		w := run.end - run.start + 1
		if gap == 0 || w < gap {
			gap = w
		}
	}
	if gap < 1 {
		gap = 1
	}

	numGlyphs := len(runs) + 1
	glyphs := make(map[rune]fontGlyph, numGlyphs)
	// numbers.txt lists the glyphs as 1234567890:
	keys := []rune("1234567890")

	for i, key := range keys {
		if i >= numGlyphs {
			break
		}
		glyphs[key] = extractGlyph(padded, runs, i, maxWidth, height)
	}
	if numGlyphs >= 11 {
		glyphs[':'] = extractGlyph(padded, runs, 10, maxWidth, height)
	} else {
		glyphs[':'] = synthesizeColon(height)
	}

	return clockFont{name: name, height: height, gap: gap, glyphs: glyphs}, true
}

func extractGlyph(padded [][]rune, runs []columnRun, index, maxWidth, height int) fontGlyph {
	startCol := 0
	if index > 0 {
		startCol = runs[index-1].end + 1
	}
	endCol := maxWidth
	if index < len(runs) {
		endCol = runs[index].start
	}

	rows := make([]string, height)
	width := 0
	for i, cells := range padded {
		if startCol >= len(cells) || startCol >= endCol {
			rows[i] = ""
			continue
		}
		end := endCol
		if end > len(cells) {
			end = len(cells)
		}
		segment := strings.TrimRight(string(cells[startCol:end]), " ")
		rows[i] = segment
		if w := utf8.RuneCountInString(segment); w > width {
			width = w
		}
	}
	return fontGlyph{rows: rows, width: width}
}

// synthesizeColon builds a simple colon for fonts that only include digits.
func synthesizeColon(height int) fontGlyph {
	rows := make([]string, height)
	for i := range rows {
		rows[i] = " "
	}
	if height > 0 {
		first := height / 3
		second := (2*height + 1) / 3
		if first >= height {
			first = height - 1
		}
		if second >= height {
			second = height - 1
		}
		rows[first] = "•"
		rows[second] = "•"
	}
	return fontGlyph{rows: rows, width: 1}
}

func fontByName(name string) clockFont {
	for _, font := range availableFonts {
		if font.name == name {
			return font
		}
	}
	return availableFonts[0]
}

func fontExists(name string) bool {
	for _, font := range availableFonts {
		if font.name == name {
			return true
		}
	}
	return false
}

func nextFontName(name string, delta int) string {
	n := len(availableFonts)
	if n == 0 {
		return name
	}

	index := 0
	for i, font := range availableFonts {
		if font.name == name {
			index = i
			break
		}
	}
	index = ((index+delta)%n + n) % n
	return availableFonts[index].name
}

func renderClock(font clockFont, text string) []string {
	rows := make([]string, font.height)
	for i, r := range text {
		glyph, ok := font.glyphs[r]
		if !ok {
			glyph = font.glyphs[':']
		}
		if i > 0 {
			for row := range rows {
				rows[row] += strings.Repeat(" ", font.gap)
			}
		}
		for row := 0; row < font.height; row++ {
			cell := ""
			if row < len(glyph.rows) {
				cell = glyph.rows[row]
			}
			if w := utf8.RuneCountInString(cell); w < glyph.width {
				cell += strings.Repeat(" ", glyph.width-w)
			}
			rows[row] += cell
		}
	}
	return rows
}
