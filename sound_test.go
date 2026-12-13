package main

import (
	"encoding/binary"
	"testing"
)

func TestRenderWAVIsValidPCM(t *testing.T) {
	data := renderWAV(breakJingle)
	if len(data) <= 44 {
		t.Fatalf("wav is %d bytes, want header plus samples", len(data))
	}
	if got := string(data[0:4]); got != "RIFF" {
		t.Errorf("magic = %q, want RIFF", got)
	}
	if got := string(data[8:12]); got != "WAVE" {
		t.Errorf("format = %q, want WAVE", got)
	}
	if got := binary.LittleEndian.Uint16(data[22:24]); got != 1 {
		t.Errorf("channels = %d, want mono", got)
	}
	if got := binary.LittleEndian.Uint32(data[24:28]); got != sampleRate {
		t.Errorf("sample rate = %d, want %d", got, sampleRate)
	}
	if got := binary.LittleEndian.Uint16(data[34:36]); got != 16 {
		t.Errorf("bits per sample = %d, want 16", got)
	}
	if got := binary.LittleEndian.Uint32(data[40:44]); int(got) != len(data)-44 {
		t.Errorf("data size = %d, want %d", got, len(data)-44)
	}

	silent := true
	for i := 44; i+1 < len(data); i += 2 {
		if binary.LittleEndian.Uint16(data[i:i+2]) != 0 {
			silent = false
			break
		}
	}
	if silent {
		t.Fatal("wav contains no audio")
	}
}

func TestJinglesDifferByPhase(t *testing.T) {
	work := notesFor(phaseFocus)
	focusBreak := notesFor(phaseShortBreak)
	longBreak := notesFor(phaseLongBreak)

	if len(work) == 0 || len(focusBreak) == 0 || len(longBreak) == 0 {
		t.Fatal("jingles should have notes")
	}
	if sameNotes(work, focusBreak) {
		t.Fatal("focus and break jingles should differ")
	}
	if !sameNotes(focusBreak, longBreak) {
		t.Fatal("both breaks should share a jingle")
	}
}

func sameNotes(a, b []note) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
