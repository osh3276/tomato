package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

const (
	sampleRate = 44100
	soundGain  = 0.28
)

type note struct {
	freq float64
	dur  time.Duration
}

var (
	// focusJingle rises as a work period begins.
	focusJingle = []note{
		{freq: 1046.50, dur: 130 * time.Millisecond}, // C6
		{freq: 1318.51, dur: 130 * time.Millisecond}, // E6
		{freq: 1567.98, dur: 280 * time.Millisecond}, // G6
	}

	// breakJingle settles back down as work period ends.
	breakJingle = []note{
		{freq: 783.99, dur: 130 * time.Millisecond}, // G5
		{freq: 659.25, dur: 130 * time.Millisecond}, // E5
		{freq: 523.25, dur: 280 * time.Millisecond}, // C5
	}
)

func notesFor(p phase) []note {
	if p == phaseFocus {
		return focusJingle
	}
	return breakJingle
}

// playJingle renders the notes to a temporary WAV and plays it with whatever
// system player is available. If no player exists, it falls back to the
// terminal bell.
func playJingle(notes []note) error {
	path, err := writeTempWAV(renderWAV(notes))
	if err != nil {
		ringBell()
		return err
	}
	defer os.Remove(path)

	cmd := soundPlayer(path)
	if cmd == nil {
		ringBell()
		return errors.New("no audio player found")
	}
	if err := cmd.Run(); err != nil {
		ringBell()
		return err
	}
	return nil
}

func ringBell() {
	fmt.Fprint(os.Stdout, "\a")
}

func writeTempWAV(data []byte) (string, error) {
	f, err := os.CreateTemp("", "tomato-*.wav")
	if err != nil {
		return "", err
	}
	name := f.Name()

	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(name)
		return "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(name)
		return "", err
	}
	return name, nil
}

func soundPlayer(path string) *exec.Cmd {
	switch runtime.GOOS {
	case "darwin":
		if p, err := exec.LookPath("afplay"); err == nil {
			return exec.Command(p, path)
		}
	case "windows":
		if p, err := exec.LookPath("powershell"); err == nil {
			escaped := strings.ReplaceAll(path, "'", "''")
			script := fmt.Sprintf("(New-Object Media.SoundPlayer '%s').PlaySync()", escaped)
			return exec.Command(p, "-NoProfile", "-NonInteractive", "-Command", script)
		}
	default:
		candidates := [][]string{
			{"paplay", path},
			{"aplay", "-q", path},
			{"ffplay", "-nodisp", "-autoexit", "-loglevel", "quiet", path},
			{"play", "-q", path},
		}
		for _, c := range candidates {
			if p, err := exec.LookPath(c[0]); err == nil {
				return exec.Command(p, c[1:]...)
			}
		}
	}
	return nil
}

// renderWAV synthesizes a mono 16-bit PCM WAV with a soft attack and short
// exponential decay, which keeps the chime from clicking.
func renderWAV(notes []note) []byte {
	gap := sampleRate / 50 // 20ms
	var samples []int16

	for _, n := range notes {
		count := int(n.dur.Seconds() * sampleRate)
		if count <= 0 {
			continue
		}
		attack := sampleRate / 250  // 4ms
		release := sampleRate / 100 // 10ms

		for i := 0; i < count; i++ {
			t := float64(i) / sampleRate

			amp := math.Exp(-3.0 * t / n.dur.Seconds())
			if i < attack {
				amp *= float64(i) / float64(attack)
			}
			if count-i < release {
				amp *= float64(count-i) / float64(release)
			}

			w := 2 * math.Pi * n.freq * t
			v := math.Sin(w) + 0.3*math.Sin(2*w) + 0.12*math.Sin(3*w)
			v /= 1.42
			v *= amp * soundGain

			samples = append(samples, int16(v*math.MaxInt16))
		}
		samples = append(samples, make([]int16, gap)...)
	}

	return encodeWAV(samples)
}

func encodeWAV(samples []int16) []byte {
	dataSize := len(samples) * 2
	b := make([]byte, 44+dataSize)

	copy(b[0:4], "RIFF")
	binary.LittleEndian.PutUint32(b[4:8], uint32(36+dataSize))
	copy(b[8:12], "WAVE")
	copy(b[12:16], "fmt ")
	binary.LittleEndian.PutUint32(b[16:20], 16)           // fmt chunk size
	binary.LittleEndian.PutUint16(b[20:22], 1)            // PCM
	binary.LittleEndian.PutUint16(b[22:24], 1)            // mono
	binary.LittleEndian.PutUint32(b[24:28], sampleRate)   // samples per second
	binary.LittleEndian.PutUint32(b[28:32], sampleRate*2) // bytes per second
	binary.LittleEndian.PutUint16(b[32:34], 2)            // block align
	binary.LittleEndian.PutUint16(b[34:36], 16)           // bits per sample
	copy(b[36:40], "data")
	binary.LittleEndian.PutUint32(b[40:44], uint32(dataSize))

	for i, s := range samples {
		binary.LittleEndian.PutUint16(b[44+i*2:], uint16(s))
	}
	return b
}
