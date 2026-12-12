package main

import (
	"fmt"
	"math"
	"time"
)

// bigGlyphs is a compact 4x5 block font used to draw the clock face.
// Every glyph is exactly 4 cells wide and 5 rows tall.
var bigGlyphs = map[rune][]string{
	'0': {"█▀▀█", "█  █", "█  █", "█  █", "█▄▄█"},
	'1': {"  █ ", " ██ ", "  █ ", "  █ ", "▄▄█▄"},
	'2': {"█▀▀█", "   █", "█▀▀█", "█   ", "█▄▄█"},
	'3': {"█▀▀█", "   █", " ▀▀█", "   █", "█▄▄█"},
	'4': {"█  █", "█  █", "█▄▄█", "   █", "   █"},
	'5': {"█▀▀█", "█   ", "█▀▀█", "   █", "█▄▄█"},
	'6': {"█▀▀█", "█   ", "█▀▀█", "█  █", "█▄▄█"},
	'7': {"█▀▀█", "   █", "   █", "   █", "   █"},
	'8': {"█▀▀█", "█  █", "█▀▀█", "█  █", "█▄▄█"},
	'9': {"█▀▀█", "█  █", "█▄▄█", "   █", "█▄▄█"},
	':': {"    ", " ██ ", "    ", " ██ ", "    "},
}

// renderClock turns a clock string such as "24:59" into five rows of block art.
// Unknown runes fall back to a colon so the layout never breaks.
func renderClock(text string) []string {
	const height = 5
	rows := make([]string, height)
	for i, r := range text {
		glyph, ok := bigGlyphs[r]
		if !ok {
			glyph = bigGlyphs[':']
		}
		for row := 0; row < height; row++ {
			if i > 0 {
				rows[row] += "  "
			}
			rows[row] += glyph[row]
		}
	}
	return rows
}

// formatClock renders a duration as mm:ss, or h:mm:ss when it runs past an hour.
// It rounds up so a fresh 25 minute timer reads 25:00, not 24:59.
func formatClock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int(math.Ceil(d.Seconds()))
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}
