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

// renderClock lives in fonts.go.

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
