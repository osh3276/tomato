package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
)

func testConfig() config {
	return config{
		work:           25 * time.Minute,
		shortBreak:     5 * time.Minute,
		longBreak:      15 * time.Minute,
		sessions:       4,
		longBreakEvery: 4,
		sound:          true,
		font:           "classic",
	}
}

// newTestModel returns a model whose clock is driven by the pointer, letting
// tests jump forward in time without sleeping.
func newTestModel(now *time.Time) model {
	m := newModel(testConfig())
	m.now = func() time.Time { return *now }
	return m
}

func tick(m model) model {
	next, _ := m.Update(tickMsg{})
	return next.(model)
}

func TestFocusTransitionsToShortBreak(t *testing.T) {
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	m := newTestModel(&now)
	m.toggle()

	if m.paused {
		t.Fatal("timer should be running after toggle")
	}

	now = now.Add(25 * time.Minute)
	m = tick(m)

	if m.phase != phaseShortBreak {
		t.Fatalf("phase = %v, want short break", m.phase)
	}
	if m.paused {
		t.Fatal("break should start automatically")
	}
	if m.focusDone != 1 {
		t.Fatalf("focusDone = %d, want 1", m.focusDone)
	}
}

func TestLongBreakAfterFullSet(t *testing.T) {
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	m := newTestModel(&now)
	m.toggle()

	for i := 0; i < 4; i++ {
		now = now.Add(m.displayRemaining())
		m = tick(m)
		if m.phase == phaseLongBreak {
			break
		}
		// Finish the short break and return to focus.
		now = now.Add(m.displayRemaining())
		m = tick(m)
	}

	if m.phase != phaseLongBreak {
		t.Fatalf("phase = %v, want long break after 4 focus sessions", m.phase)
	}
	if m.focusDone != 4 {
		t.Fatalf("focusDone = %d, want 4", m.focusDone)
	}

	now = now.Add(15 * time.Minute)
	m = tick(m)

	if m.phase != phaseFocus {
		t.Fatalf("phase = %v, want focus after long break", m.phase)
	}
	if m.focusDone != 0 {
		t.Fatalf("focusDone = %d, want 0 after long break", m.focusDone)
	}
}

func TestPauseFreezesTime(t *testing.T) {
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	m := newTestModel(&now)
	m.toggle()

	now = now.Add(5 * time.Minute)
	m = tick(m)
	m.toggle()

	if !m.paused {
		t.Fatal("timer should be paused")
	}
	frozen := m.remaining
	if frozen != 20*time.Minute {
		t.Fatalf("remaining = %v, want 20m", frozen)
	}

	now = now.Add(time.Hour)
	m = tick(m)

	if m.remaining != frozen {
		t.Fatalf("remaining = %v, want frozen %v", m.remaining, frozen)
	}
	if m.phase != phaseFocus {
		t.Fatalf("phase = %v, want focus", m.phase)
	}
}

func TestSkipAdvancesSession(t *testing.T) {
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	m := newTestModel(&now)

	m.advance()

	if m.phase != phaseShortBreak {
		t.Fatalf("phase = %v, want short break", m.phase)
	}
	if m.focusDone != 1 {
		t.Fatalf("focusDone = %d, want 1 after skipping a focus", m.focusDone)
	}
	if m.paused {
		t.Fatal("skipped phase should start running")
	}

	m.advance()

	if m.phase != phaseFocus {
		t.Fatalf("phase = %v, want focus", m.phase)
	}
	if m.focusDone != 1 {
		t.Fatalf("focusDone = %d, want 1 after skipping a break", m.focusDone)
	}
	if got := m.sessionLabel(); got != "session 2/4" {
		t.Fatalf("sessionLabel = %q, want session 2/4", got)
	}
}

func TestSkippingWalksThroughSet(t *testing.T) {
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	m := newTestModel(&now)

	// focus, short, focus, short, focus, short, focus
	for i := 0; i < 7; i++ {
		m.advance()
	}

	if m.phase != phaseLongBreak {
		t.Fatalf("phase = %v, want long break after skipping through the set", m.phase)
	}
	if m.focusDone != 4 {
		t.Fatalf("focusDone = %d, want 4", m.focusDone)
	}
}

func TestResetRestoresFullDuration(t *testing.T) {
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	m := newTestModel(&now)
	m.toggle()

	now = now.Add(10 * time.Minute)
	m = tick(m)
	m.reset()

	if m.remaining != 25*time.Minute {
		t.Fatalf("remaining = %v, want 25m", m.remaining)
	}
	if m.paused {
		t.Fatal("reset while running should keep running")
	}
}

func TestSettingsOpenPausesTimer(t *testing.T) {
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	m := newTestModel(&now)
	m.toggle()

	now = now.Add(5 * time.Minute)
	m = tick(m)
	m.openSettings()

	if !m.settingsOpen {
		t.Fatal("settings should be open")
	}
	if !m.paused {
		t.Fatal("opening settings should pause the timer")
	}
	if m.remaining != 20*time.Minute {
		t.Fatalf("remaining = %v, want 20m", m.remaining)
	}
}

func TestSettingsAdjustFocusAtStart(t *testing.T) {
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	m := newTestModel(&now)
	m.openSettings()

	for i := 0; i < 5; i++ {
		m.adjustSetting(1)
	}

	if m.cfg.work != 30*time.Minute {
		t.Fatalf("work = %v, want 30m", m.cfg.work)
	}
	if m.remaining != 30*time.Minute {
		t.Fatalf("remaining = %v, want 30m at the start of the phase", m.remaining)
	}
	if got := formatClock(m.remaining); got != "30:00" {
		t.Fatalf("clock = %q, want 30:00", got)
	}
}

func TestSettingsAdjustOtherPhaseKeepsClock(t *testing.T) {
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	m := newTestModel(&now)
	m.openSettings()
	m.settingsCursor = 1

	m.adjustSetting(5)

	if m.cfg.shortBreak != 10*time.Minute {
		t.Fatalf("shortBreak = %v, want 10m", m.cfg.shortBreak)
	}
	if m.remaining != 25*time.Minute {
		t.Fatalf("remaining = %v, want the focus clock untouched", m.remaining)
	}
}

func TestSettingsClampValues(t *testing.T) {
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	m := newTestModel(&now)
	m.openSettings()

	for i := 0; i < 30; i++ {
		m.adjustSetting(-1)
	}
	if m.cfg.work != minSettingDuration {
		t.Fatalf("work = %v, want minimum %v", m.cfg.work, minSettingDuration)
	}

	m.settingsCursor = 3
	for i := 0; i < 20; i++ {
		m.adjustSetting(1)
	}
	if m.cfg.longBreakEvery != maxSessions {
		t.Fatalf("longBreakEvery = %d, want maximum %d", m.cfg.longBreakEvery, maxSessions)
	}
	for i := 0; i < 20; i++ {
		m.adjustSetting(-1)
	}
	if m.cfg.longBreakEvery != 1 {
		t.Fatalf("longBreakEvery = %d, want 1", m.cfg.longBreakEvery)
	}

	m.settingsCursor = 4
	for i := 0; i < 20; i++ {
		m.adjustSetting(1)
	}
	if m.cfg.sessions != maxSessions {
		t.Fatalf("sessions = %d, want maximum %d", m.cfg.sessions, maxSessions)
	}
	for i := 0; i < 20; i++ {
		m.adjustSetting(-1)
	}
	if m.cfg.sessions != 1 {
		t.Fatalf("sessions = %d, want 1", m.cfg.sessions)
	}
}

func TestSettingsKeyboard(t *testing.T) {
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	m := newTestModel(&now)
	m.width, m.height = 80, 24

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	m = next.(model)
	if !m.settingsOpen {
		t.Fatal("c should open settings")
	}

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRight})
	m = next.(model)
	if m.cfg.work != 26*time.Minute {
		t.Fatalf("work = %v, want 26m after right arrow", m.cfg.work)
	}

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = next.(model)
	if m.settingsCursor != 1 {
		t.Fatalf("cursor = %d, want 1", m.settingsCursor)
	}

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(model)
	if m.settingsOpen {
		t.Fatal("esc should close settings")
	}
}

func TestSettingsViewRendersMenu(t *testing.T) {
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	m := newTestModel(&now)
	m.width, m.height = 80, 24
	m.openSettings()

	view := m.View()
	for _, want := range []string{"SETTINGS", "focus", "short break", "long break every", "sessions", "sound", "font", "classic", "25m", "esc close"} {
		if !strings.Contains(view, want) {
			t.Errorf("settings view is missing %q:\n%s", want, view)
		}
	}
}

func TestSettingsSaveToDisk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tomato", "config.json")
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	m := newTestModel(&now)
	m.savePath = path
	m.openSettings()

	for i := 0; i < 5; i++ {
		m.adjustSetting(1)
	}
	m.settingsCursor = 4
	m.adjustSetting(-1)
	m.settingsCursor = 5
	m.adjustSetting(-1)
	m.settingsCursor = 6
	m.adjustSetting(1)

	if m.saveErr {
		t.Fatal("settings failed to save")
	}

	got := loadConfig(path, defaultConfig())
	if got.work != 30*time.Minute {
		t.Errorf("work = %v, want 30m", got.work)
	}
	if got.sessions != 3 {
		t.Errorf("sessions = %d, want 3", got.sessions)
	}
	if got.longBreakEvery != 4 {
		t.Errorf("longBreakEvery = %d, want 4", got.longBreakEvery)
	}
	if got.sound {
		t.Error("sound = true, want false after toggling it off")
	}
	if got.font != "mini" {
		t.Errorf("font = %q, want mini", got.font)
	}
}

func TestSaveAndLoadConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "config.json")
	want := config{
		work:           50 * time.Minute,
		shortBreak:     10 * time.Minute,
		longBreak:      20 * time.Minute,
		sessions:       6,
		longBreakEvery: 3,
		sound:          true,
		font:           "mini",
	}
	if err := saveConfig(path, want); err != nil {
		t.Fatalf("saveConfig: %v", err)
	}
	if got := loadConfig(path, defaultConfig()); got != want {
		t.Fatalf("loadConfig = %+v, want %+v", got, want)
	}
}

func TestLoadConfigIgnoresBadJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := loadConfig(path, defaultConfig()); got != defaultConfig() {
		t.Fatalf("loadConfig = %+v, want defaults", got)
	}
}

func TestLoadConfigSound(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"sound": false}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := loadConfig(path, defaultConfig()); got.sound {
		t.Error("sound = true, want false from config")
	}

	// Configs written before the sound setting existed keep sound on.
	if err := os.WriteFile(path, []byte(`{"work": "25m"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := loadConfig(path, defaultConfig()); !got.sound {
		t.Error("sound = false, want default true for legacy config")
	}
}

func TestSettingsSoundToggle(t *testing.T) {
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	m := newTestModel(&now)
	m.width, m.height = 80, 24
	m.openSettings()
	m.settingsCursor = soundSetting

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyLeft})
	m = next.(model)
	if m.cfg.sound {
		t.Fatal("left should turn sound off")
	}

	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRight})
	m = next.(model)
	if !m.cfg.sound {
		t.Fatal("right should turn sound on")
	}
	if cmd == nil {
		t.Fatal("turning sound on should return a preview command")
	}
}

func TestJingleDisabledWhenSoundOff(t *testing.T) {
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	m := newTestModel(&now)

	m.cfg.sound = false
	if cmd := m.jingleCmd(phaseShortBreak); cmd != nil {
		t.Fatal("jingleCmd should be nil when sound is off")
	}

	m.cfg.sound = true
	if cmd := m.jingleCmd(phaseShortBreak); cmd == nil {
		t.Fatal("jingleCmd should be set when sound is on")
	}
}

func TestSoundResultUpdatesNotice(t *testing.T) {
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	m := newTestModel(&now)

	next, _ := m.Update(soundResultMsg{err: errors.New("no audio device")})
	m = next.(model)
	if m.soundNotice == "" {
		t.Fatal("a failed playback should set the audio notice")
	}

	next, _ = m.Update(soundResultMsg{})
	m = next.(model)
	if m.soundNotice != "" {
		t.Fatalf("notice = %q, want it cleared after success", m.soundNotice)
	}
}

func TestLoadConfigClampsAndSkipsInvalidValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	data := []byte(`{
		"work": "5h",
		"short_break": "nope",
		"long_break": "20m",
		"long_break_every": 50
	}`)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}

	got := loadConfig(path, defaultConfig())
	if got.work != maxSettingDuration {
		t.Errorf("work = %v, want clamped %v", got.work, maxSettingDuration)
	}
	if got.shortBreak != 5*time.Minute {
		t.Errorf("shortBreak = %v, want default 5m", got.shortBreak)
	}
	if got.longBreak != 20*time.Minute {
		t.Errorf("longBreak = %v, want 20m", got.longBreak)
	}
	if got.longBreakEvery != maxSessions {
		t.Errorf("longBreakEvery = %d, want clamped %d", got.longBreakEvery, maxSessions)
	}
	if got.sessions != maxSessions {
		t.Errorf("sessions = %d, want legacy fallback clamped to %d", got.sessions, maxSessions)
	}
}

func TestLoadConfigLegacyIntervalBecomesSetSize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	data := []byte(`{"long_break_every": 6}`)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}

	got := loadConfig(path, defaultConfig())
	if got.longBreakEvery != 6 {
		t.Errorf("longBreakEvery = %d, want 6", got.longBreakEvery)
	}
	if got.sessions != 6 {
		t.Errorf("sessions = %d, want 6 from legacy config", got.sessions)
	}
}

func TestExpectedDoneAtStart(t *testing.T) {
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	m := newTestModel(&now)

	// 4 focus (100m) + 3 short breaks (15m) + 1 long break (15m).
	want := now.Add(130 * time.Minute)
	if got := m.expectedDone(); !got.Equal(want) {
		t.Fatalf("expectedDone = %v, want %v", got, want)
	}
	if got, want := m.completionLabel(), "done by 11:10 AM"; got != want {
		t.Fatalf("completionLabel = %q, want %q", got, want)
	}
}

func TestExpectedDoneDuringShortBreak(t *testing.T) {
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	m := newTestModel(&now)
	m.advance()

	want := now.Add(105 * time.Minute)
	if got := m.expectedDone(); !got.Equal(want) {
		t.Fatalf("expectedDone = %v, want %v", got, want)
	}
}

func TestExpectedDoneWithLargerSet(t *testing.T) {
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	m := newModel(config{
		work:           25 * time.Minute,
		shortBreak:     5 * time.Minute,
		longBreak:      15 * time.Minute,
		sessions:       6,
		longBreakEvery: 4,
	})
	m.now = func() time.Time { return now }

	// 6 focus (150m) + 4 short breaks (20m) + 2 long breaks (30m).
	want := now.Add(200 * time.Minute)
	if got := m.expectedDone(); !got.Equal(want) {
		t.Fatalf("expectedDone = %v, want %v", got, want)
	}
}

func TestLongBreakIntervalWithinLargerSet(t *testing.T) {
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	m := newModel(config{
		work:           25 * time.Minute,
		shortBreak:     5 * time.Minute,
		longBreak:      15 * time.Minute,
		sessions:       6,
		longBreakEvery: 4,
	})
	m.now = func() time.Time { return now }
	m.toggle()

	// Complete focus sessions until the mid-set long break.
	for i := 0; i < 4; i++ {
		now = now.Add(m.displayRemaining())
		m = tick(m)
		if m.phase == phaseLongBreak {
			break
		}
		now = now.Add(m.displayRemaining())
		m = tick(m)
	}

	if m.phase != phaseLongBreak {
		t.Fatalf("phase = %v, want mid-set long break", m.phase)
	}
	if m.totalDone != 4 {
		t.Fatalf("totalDone = %d, want 4", m.totalDone)
	}

	// The mid-set long break returns to focus without ending the set.
	now = now.Add(m.displayRemaining())
	m = tick(m)
	if m.phase != phaseFocus {
		t.Fatalf("phase = %v, want focus after mid-set break", m.phase)
	}
	if m.focusDone != 0 || m.totalDone != 4 {
		t.Fatalf("focusDone = %d, totalDone = %d, want 0 and 4", m.focusDone, m.totalDone)
	}

	// Two more focus sessions finish the set.
	for i := 0; i < 2; i++ {
		now = now.Add(m.displayRemaining())
		m = tick(m)
		if m.phase == phaseLongBreak {
			break
		}
		now = now.Add(m.displayRemaining())
		m = tick(m)
	}
	if m.phase != phaseLongBreak {
		t.Fatalf("phase = %v, want final long break", m.phase)
	}
	if m.totalDone != 6 {
		t.Fatalf("totalDone = %d, want 6", m.totalDone)
	}

	// Completing the final long break starts a new set.
	now = now.Add(m.displayRemaining())
	m = tick(m)
	if m.phase != phaseFocus || m.focusDone != 0 || m.totalDone != 0 {
		t.Fatalf("phase = %v, focusDone = %d, totalDone = %d, want a fresh set", m.phase, m.focusDone, m.totalDone)
	}
}

func TestSettingsAdjustSessionsAndInterval(t *testing.T) {
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	m := newTestModel(&now)
	m.openSettings()

	m.settingsCursor = 3
	m.adjustSetting(2)
	if m.cfg.longBreakEvery != 6 {
		t.Fatalf("longBreakEvery = %d, want 6", m.cfg.longBreakEvery)
	}
	if m.cfg.sessions != 4 {
		t.Fatalf("sessions = %d, want 4 (unchanged)", m.cfg.sessions)
	}

	m.settingsCursor = 4
	m.adjustSetting(2)
	if m.cfg.sessions != 6 {
		t.Fatalf("sessions = %d, want 6", m.cfg.sessions)
	}
	if m.cfg.longBreakEvery != 6 {
		t.Fatalf("longBreakEvery = %d, want 6 (unchanged)", m.cfg.longBreakEvery)
	}
}

func TestExpectedDoneDuringLongBreak(t *testing.T) {
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	m := newTestModel(&now)
	for i := 0; i < 7; i++ {
		m.advance()
	}

	want := now.Add(15 * time.Minute)
	if got := m.expectedDone(); !got.Equal(want) {
		t.Fatalf("expectedDone = %v, want %v", got, want)
	}
}

func TestFormatClock(t *testing.T) {
	tests := []struct {
		in   time.Duration
		want string
	}{
		{25 * time.Minute, "25:00"},
		{90 * time.Second, "01:30"},
		{0, "00:00"},
		{-5 * time.Second, "00:00"},
		{100 * time.Minute, "1:40:00"},
		{25*time.Minute - time.Millisecond, "25:00"},
	}
	for _, tt := range tests {
		if got := formatClock(tt.in); got != tt.want {
			t.Errorf("formatClock(%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestViewRendersFullLayout(t *testing.T) {
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	m := newTestModel(&now)
	m.width, m.height = 80, 24

	view := m.View()
	for _, want := range []string{"FOCUS", "session 1/4", "space to start", "done by", "c settings", "█▀▀█"} {
		if !strings.Contains(view, want) {
			t.Errorf("view is missing %q:\n%s", want, view)
		}
	}
}

func TestViewFallsBackToCompactLayout(t *testing.T) {
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC)
	m := newTestModel(&now)
	m.width, m.height = 30, 10

	view := m.View()
	if !strings.Contains(view, "25:00") {
		t.Errorf("compact view is missing clock:\n%s", view)
	}
	if strings.Contains(view, "█▀▀█") {
		t.Errorf("compact view should not use the big font:\n%s", view)
	}
}

func TestRenderClockKeepsRowsAligned(t *testing.T) {
	rows := renderClock(fontByName("classic"), "25:00")
	if len(rows) != 5 {
		t.Fatalf("rows = %d, want 5", len(rows))
	}
	want := 4*5 + 2*4 // five 4-wide glyphs plus four two-cell gaps
	for i, row := range rows {
		if got := utf8.RuneCountInString(row); got != want {
			t.Errorf("row %d width = %d, want %d", i, got, want)
		}
	}
}
