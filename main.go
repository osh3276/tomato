// Command tomato is a small pomodoro timer for the terminal.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type phase int

const (
	phaseFocus phase = iota
	phaseShortBreak
	phaseLongBreak
)

func (p phase) String() string {
	switch p {
	case phaseShortBreak:
		return "short break"
	case phaseLongBreak:
		return "long break"
	default:
		return "focus"
	}
}

type config struct {
	work           time.Duration
	shortBreak     time.Duration
	longBreak      time.Duration
	sessions       int // focus sessions per set
	longBreakEvery int // focus sessions between long breaks
	sound          bool
	font           string
}

func (c config) duration(p phase) time.Duration {
	switch p {
	case phaseShortBreak:
		return c.shortBreak
	case phaseLongBreak:
		return c.longBreak
	default:
		return c.work
	}
}

const (
	minSettingDuration = time.Minute
	maxSettingDuration = 180 * time.Minute
	maxSessions        = 12
)

var settingLabels = []string{"focus", "short break", "long break", "long break every", "sessions", "sound", "font"}

const (
	soundSetting = 5
	fontSetting  = 6
)

var (
	accentFocus = lipgloss.AdaptiveColor{Light: "#D64545", Dark: "#FF7575"}
	accentShort = lipgloss.AdaptiveColor{Light: "#2F9E44", Dark: "#63E6BE"}
	accentLong  = lipgloss.AdaptiveColor{Light: "#1971C2", Dark: "#74C0FC"}
	mutedColor  = lipgloss.AdaptiveColor{Light: "#868E96", Dark: "#8C8C8C"}
)

// tickMsg fires several times per second so the clock stays smooth.
type tickMsg struct{}

// soundResultMsg reports whether the chime played successfully.
type soundResultMsg struct{ err error }

func tickCmd() tea.Cmd {
	return tea.Tick(200*time.Millisecond, func(time.Time) tea.Msg { return tickMsg{} })
}

// jingleCmd plays the chime for the phase we are entering. It returns nil when
// sound is disabled.
func (m model) jingleCmd(next phase) tea.Cmd {
	if !m.cfg.sound {
		return nil
	}
	notes := notesFor(next)
	return func() tea.Msg {
		return soundResultMsg{err: playJingle(notes)}
	}
}

type model struct {
	cfg config
	now func() time.Time

	phase     phase
	remaining time.Duration
	deadline  time.Time
	paused    bool

	// focusDone counts focus sessions reached since the last long break;
	// totalDone counts them across the current set.
	focusDone int
	totalDone int

	settingsOpen   bool
	settingsCursor int

	// savePath is empty when persistence is unavailable.
	savePath    string
	saveErr     bool
	soundNotice string

	width  int
	height int
}

func newModel(cfg config) model {
	return model{
		cfg:       cfg,
		now:       time.Now,
		phase:     phaseFocus,
		remaining: cfg.duration(phaseFocus),
		paused:    true,
	}
}

func (m model) Init() tea.Cmd {
	return tickCmd()
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil

	case tea.KeyMsg:
		if m.settingsOpen {
			return m.updateSettings(msg)
		}
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit
		case " ", "enter", "p":
			m.toggle()
			return m, nil
		case "s", "n":
			return m, m.advance()
		case "r":
			m.reset()
			return m, nil
		case "c", ",":
			m.openSettings()
			return m, nil
		}
		return m, nil

	case tickMsg:
		if !m.paused {
			remaining := m.deadline.Sub(m.now())
			if remaining <= 0 {
				return m, tea.Batch(m.advance(), tickCmd())
			}
			m.remaining = remaining
		}
		return m, tickCmd()

	case soundResultMsg:
		if msg.err != nil {
			m.soundNotice = "audio failed"
		} else {
			m.soundNotice = ""
		}
		return m, nil
	}
	return m, nil
}

func (m model) updateSettings(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "esc", "enter", "c", ",":
		m.settingsOpen = false
	case "up", "k":
		m.settingsCursor = (m.settingsCursor + len(settingLabels) - 1) % len(settingLabels)
	case "down", "j", "tab":
		m.settingsCursor = (m.settingsCursor + 1) % len(settingLabels)
	case "left", "h", "-", "_":
		if m.settingsCursor == soundSetting {
			m.cfg.sound = false
			m.soundNotice = ""
			m.persist()
			return m, nil
		}
		m.adjustSetting(-1)
	case "right", "l", "+", "=":
		if m.settingsCursor == soundSetting {
			m.cfg.sound = true
			m.soundNotice = ""
			m.persist()
			return m, m.jingleCmd(phaseShortBreak)
		}
		m.adjustSetting(1)
	}
	return m, nil
}

func (m *model) pause() {
	if m.paused {
		return
	}
	m.remaining = m.deadline.Sub(m.now())
	if m.remaining < 0 {
		m.remaining = 0
	}
	m.paused = true
}

func (m *model) resume() {
	if !m.paused || m.remaining <= 0 {
		return
	}
	m.deadline = m.now().Add(m.remaining)
	m.paused = false
}

func (m *model) toggle() {
	if m.paused {
		m.resume()
		return
	}
	m.pause()
}

func (m *model) reset() {
	m.remaining = m.cfg.duration(m.phase)
	if !m.paused {
		m.deadline = m.now().Add(m.remaining)
	}
}

func (m *model) openSettings() {
	m.pause()
	m.settingsOpen = true
	m.settingsCursor = 0
}

// adjustSetting nudges the highlighted setting by delta minutes (or sessions).
// If the current phase's length changes while the clock is at its start, the
// clock is updated so the new duration is visible immediately.
func (m *model) adjustSetting(delta int) {
	wasAtStart := m.atStart()
	step := time.Duration(delta) * time.Minute

	switch m.settingsCursor {
	case 0:
		m.cfg.work = clampDuration(m.cfg.work+step, minSettingDuration, maxSettingDuration)
	case 1:
		m.cfg.shortBreak = clampDuration(m.cfg.shortBreak+step, minSettingDuration, maxSettingDuration)
	case 2:
		m.cfg.longBreak = clampDuration(m.cfg.longBreak+step, minSettingDuration, maxSettingDuration)
	case 3:
		m.cfg.longBreakEvery = clampInt(m.cfg.longBreakEvery+delta, 1, maxSessions)
	case 4:
		m.cfg.sessions = clampInt(m.cfg.sessions+delta, 1, maxSessions)
	case 5:
		m.cfg.sound = delta > 0
	case 6:
		m.cfg.font = nextFontName(m.cfg.font, delta)
	}

	if m.settingsCursor < 3 {
		changedPhase := []phase{phaseFocus, phaseShortBreak, phaseLongBreak}[m.settingsCursor]
		if changedPhase == m.phase {
			d := m.cfg.duration(m.phase)
			if wasAtStart || m.remaining > d {
				m.remaining = d
			}
		}
	}

	m.persist()
}

func (m *model) persist() {
	if m.savePath == "" {
		return
	}
	m.saveErr = saveConfig(m.savePath, m.cfg) != nil
}

func clampDuration(d, min, max time.Duration) time.Duration {
	if d < min {
		return min
	}
	if d > max {
		return max
	}
	return d
}

func clampInt(n, min, max int) int {
	if n < min {
		return min
	}
	if n > max {
		return max
	}
	return n
}

func (m *model) advance() tea.Cmd {
	switch m.phase {
	case phaseFocus:
		m.focusDone++
		m.totalDone++
		if m.focusDone >= m.cfg.longBreakEvery || m.totalDone >= m.cfg.sessions {
			m.phase = phaseLongBreak
		} else {
			m.phase = phaseShortBreak
		}
	case phaseShortBreak:
		m.phase = phaseFocus
	case phaseLongBreak:
		m.phase = phaseFocus
		m.focusDone = 0
		if m.totalDone >= m.cfg.sessions {
			m.totalDone = 0
		}
	}

	m.remaining = m.cfg.duration(m.phase)
	m.paused = false
	m.deadline = m.now().Add(m.remaining)

	return m.jingleCmd(m.phase)
}

func (m model) displayRemaining() time.Duration {
	if m.paused {
		return m.remaining
	}
	d := m.deadline.Sub(m.now())
	if d < 0 {
		return 0
	}
	return d
}

func (m model) atStart() bool {
	return m.paused && m.remaining >= m.cfg.duration(m.phase)
}

func (m model) accent() lipgloss.AdaptiveColor {
	switch m.phase {
	case phaseShortBreak:
		return accentShort
	case phaseLongBreak:
		return accentLong
	default:
		return accentFocus
	}
}

func (m model) sessionLabel() string {
	n := m.totalDone + 1
	if n > m.cfg.sessions {
		n = m.cfg.sessions
	}

	switch m.phase {
	case phaseFocus:
		return fmt.Sprintf("session %d/%d", n, m.cfg.sessions)
	case phaseShortBreak:
		return fmt.Sprintf("next %d/%d", n, m.cfg.sessions)
	default:
		if m.totalDone >= m.cfg.sessions {
			return "set complete"
		}
		return fmt.Sprintf("next %d/%d", n, m.cfg.sessions)
	}
}

func (m model) tagline() string {
	if m.paused {
		if m.atStart() {
			return "space to start"
		}
		return "paused — space to resume"
	}
	switch m.phase {
	case phaseShortBreak:
		return "take a breather"
	case phaseLongBreak:
		return "step away for a while"
	default:
		return "time to focus"
	}
}

// expectedDone estimates the wall-clock time the current set finishes (after
// its final long break), assuming every remaining phase runs back to back.
func (m model) expectedDone() time.Time {
	t := m.now().Add(m.displayRemaining())
	p := m.phase
	focusDone := m.focusDone
	totalDone := m.totalDone

	for {
		switch p {
		case phaseFocus:
			focusDone++
			totalDone++
		case phaseLongBreak:
			if totalDone >= m.cfg.sessions {
				return t
			}
			focusDone = 0
		}

		switch p {
		case phaseFocus:
			if focusDone >= m.cfg.longBreakEvery || totalDone >= m.cfg.sessions {
				p = phaseLongBreak
			} else {
				p = phaseShortBreak
			}
		case phaseShortBreak, phaseLongBreak:
			p = phaseFocus
		}
		t = t.Add(m.cfg.duration(p))
	}
}

func (m model) completionLabel() string {
	return "done by " + m.expectedDone().Format("3:04 PM")
}

func (m model) helpLines() []string {
	pause := "space pause"
	if m.paused {
		pause = "space start"
	}
	return []string{
		pause + " · s skip · c settings",
		"r reset · q quit",
	}
}

func (m model) settingValue(i int) string {
	switch i {
	case 0:
		return formatDuration(m.cfg.work)
	case 1:
		return formatDuration(m.cfg.shortBreak)
	case 2:
		return formatDuration(m.cfg.longBreak)
	case 3:
		return fmt.Sprintf("%d", m.cfg.longBreakEvery)
	case 4:
		return fmt.Sprintf("%d", m.cfg.sessions)
	case 5:
		if m.cfg.sound {
			return "on"
		}
		return "off"
	default:
		if m.cfg.font == "" {
			return "classic"
		}
		return m.cfg.font
	}
}

func formatDuration(d time.Duration) string {
	if d%time.Minute == 0 {
		return fmt.Sprintf("%dm", int(d/time.Minute))
	}
	return d.String()
}

const cardWidth = 40

func (m model) clockRows() []string {
	return renderClock(fontByName(m.cfg.font), formatClock(m.displayRemaining()))
}

func (m model) View() string {
	if m.settingsOpen {
		return m.settingsView()
	}

	rows := m.clockRows()
	contentWidth := cardWidth
	for _, row := range rows {
		if w := lipgloss.Width(row); w > contentWidth {
			contentWidth = w
		}
	}

	// Keep a small margin around the card so wide fonts fall back cleanly.
	if m.width > 0 && (m.width < contentWidth+8 || m.height < len(rows)+16) {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.compactView())
	}

	view := m.cardView(rows, contentWidth)
	if m.width == 0 {
		return view
	}
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, view)
}

func (m model) cardView(clockRows []string, width int) string {
	accent := m.accent()
	bold := lipgloss.NewStyle().Bold(true)
	muted := lipgloss.NewStyle().Foreground(mutedColor)
	center := lipgloss.NewStyle().Width(width).Align(lipgloss.Center)

	left := bold.Foreground(accent).Render(strings.ToUpper(m.phase.String()))
	if m.paused && !m.atStart() {
		left += muted.Render("  paused")
	}
	header := spread(left, muted.Render(m.sessionLabel()), width)

	clockStyle := bold.Foreground(accent)
	var clock strings.Builder
	for i, row := range clockRows {
		if i > 0 {
			clock.WriteByte('\n')
		}
		clock.WriteString(clockStyle.Render(row))
	}

	help := m.helpLines()
	body := lipgloss.JoinVertical(lipgloss.Left,
		header,
		"",
		center.Render(clock.String()),
		"",
		center.Render(muted.Italic(true).Render(m.tagline())),
		"",
		center.Render(muted.Render(m.completionLabel())),
		center.Render(m.sessionDots()),
		center.Render(m.progressBar(width)),
		"",
		center.Render(muted.Render(help[0])),
		center.Render(muted.Render(help[1])),
	)

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(accent).
		Padding(1, 2).
		Render(body)
}

func (m model) settingsView() string {
	card := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(m.accent()).
		Padding(1, 2).
		Render(m.settingsBody(cardWidth))

	if m.width == 0 {
		return card
	}
	if m.width >= 48 && m.height >= 16 {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, card)
	}

	width := m.width - 2
	if width < 20 {
		width = 20
	}
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, m.settingsBody(width))
}

func (m model) settingsBody(width int) string {
	accent := m.accent()
	muted := lipgloss.NewStyle().Foreground(mutedColor)
	center := lipgloss.NewStyle().Width(width).Align(lipgloss.Center)

	title := lipgloss.NewStyle().Bold(true).Foreground(accent).Render("SETTINGS")
	status := muted.Render("timer paused")
	if m.saveErr {
		status = lipgloss.NewStyle().Foreground(accentFocus).Render("not saved")
	} else if m.soundNotice != "" {
		status = lipgloss.NewStyle().Foreground(accentFocus).Render(m.soundNotice)
	}
	if width >= 28 {
		title = spread(title, status, width)
	} else {
		title = center.Render(title)
	}

	lines := []string{
		title,
		muted.Render(strings.Repeat("─", width)),
		"",
	}

	compact := width < 32
	for i, label := range settingLabels {
		marker := "  "
		labelStyle := lipgloss.NewStyle()
		valueStyle := muted
		if i == m.settingsCursor {
			marker = "› "
			labelStyle = lipgloss.NewStyle().Bold(true).Foreground(accent)
			valueStyle = lipgloss.NewStyle().Foreground(accent)
		}
		left := marker + labelStyle.Render(label)
		right := valueStyle.Render(m.settingValue(i))
		lines = append(lines, spread(left, right, width))
	}

	footer := "↑↓ select · ←→ adjust · esc close"
	if compact {
		footer = "↑↓ · ←→ · esc"
	}
	lines = append(lines, "", center.Render(muted.Render(footer)))

	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func (m model) compactView() string {
	accent := m.accent()
	muted := lipgloss.NewStyle().Foreground(mutedColor)

	barWidth := m.width - 4
	if barWidth > 28 {
		barWidth = 28
	}
	if barWidth < 8 {
		barWidth = 8
	}

	return lipgloss.JoinVertical(lipgloss.Center,
		muted.Render(strings.ToUpper(m.phase.String())),
		lipgloss.NewStyle().Bold(true).Foreground(accent).Render(formatClock(m.displayRemaining())),
		m.progressBar(barWidth),
		muted.Render(m.tagline()),
		muted.Render(m.completionLabel()),
		muted.Render("space · s · r · c · q"),
	)
}

func (m model) sessionDots() string {
	total := m.cfg.sessions
	filled := m.totalDone
	if filled > total {
		filled = total
	}

	if total > 12 {
		return lipgloss.NewStyle().
			Foreground(mutedColor).
			Render(fmt.Sprintf("%d / %d sessions", filled, total))
	}

	on := lipgloss.NewStyle().Foreground(m.accent()).Render("●")
	off := lipgloss.NewStyle().Foreground(mutedColor).Render("○")
	dots := make([]string, total)
	for i := range dots {
		if i < filled {
			dots[i] = on
		} else {
			dots[i] = off
		}
	}
	return strings.Join(dots, " ")
}

func (m model) progressBar(width int) string {
	total := m.cfg.duration(m.phase)
	ratio := 1 - float64(m.displayRemaining())/float64(total)
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}

	filled := int(math.Round(ratio * float64(width)))
	if filled > width {
		filled = width
	}

	full := lipgloss.NewStyle().Foreground(m.accent()).Render(strings.Repeat("█", filled))
	empty := lipgloss.NewStyle().Foreground(mutedColor).Render(strings.Repeat("░", width-filled))
	return full + empty
}

// spread pins left and right to the edges of a width-wide line.
func spread(left, right string, width int) string {
	gap := width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	return left + strings.Repeat(" ", gap) + right
}

func defaultConfig() config {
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

// storedConfig is the on-disk representation. Durations are strings so the file
// stays readable and hand-editable.
type storedConfig struct {
	Work           string `json:"work"`
	ShortBreak     string `json:"short_break"`
	LongBreak      string `json:"long_break"`
	LongBreakEvery int    `json:"long_break_every"`
	Sessions       int    `json:"sessions"`
	Sound          *bool  `json:"sound,omitempty"`
	Font           string `json:"font,omitempty"`
}

func configFilePath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "tomato", "config.json"), nil
}

func loadConfig(path string, base config) config {
	data, err := os.ReadFile(path)
	if err != nil {
		return base
	}
	var stored storedConfig
	if err := json.Unmarshal(data, &stored); err != nil {
		return base
	}

	if d, ok := parseStoredDuration(stored.Work); ok {
		base.work = d
	}
	if d, ok := parseStoredDuration(stored.ShortBreak); ok {
		base.shortBreak = d
	}
	if d, ok := parseStoredDuration(stored.LongBreak); ok {
		base.longBreak = d
	}
	if stored.LongBreakEvery >= 1 {
		base.longBreakEvery = clampInt(stored.LongBreakEvery, 1, maxSessions)
	}
	if stored.Sessions >= 1 {
		base.sessions = clampInt(stored.Sessions, 1, maxSessions)
	} else if stored.LongBreakEvery >= 1 {
		// Configs written before the settings were split stored only the
		// interval; treat it as the whole set to preserve their behavior.
		base.sessions = base.longBreakEvery
	}
	if stored.Sound != nil {
		base.sound = *stored.Sound
	}
	if stored.Font != "" && fontExists(stored.Font) {
		base.font = stored.Font
	}
	return base
}

func parseStoredDuration(s string) (time.Duration, bool) {
	d, err := time.ParseDuration(s)
	if err != nil || d < minSettingDuration {
		return 0, false
	}
	return clampDuration(d, minSettingDuration, maxSettingDuration), true
}

func saveConfig(path string, cfg config) error {
	sound := cfg.sound
	data, err := json.MarshalIndent(storedConfig{
		Work:           cfg.work.String(),
		ShortBreak:     cfg.shortBreak.String(),
		LongBreak:      cfg.longBreak.String(),
		LongBreakEvery: cfg.longBreakEvery,
		Sessions:       cfg.sessions,
		Sound:          &sound,
		Font:           cfg.font,
	}, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	// Write to a temporary file first so a crash cannot leave a broken config.
	tmp, err := os.CreateTemp(dir, ".config-*.json")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

func parseFlags(defaults config) config {
	work := flag.Duration("work", defaults.work, "length of a focus session")
	short := flag.Duration("short", defaults.shortBreak, "length of a short break")
	long := flag.Duration("long", defaults.longBreak, "length of a long break")
	sessions := flag.Int("sessions", defaults.sessions, "focus sessions per set")
	longBreakEvery := flag.Int("long-break-every", defaults.longBreakEvery, "focus sessions between long breaks")

	flag.Usage = func() {
		out := flag.CommandLine.Output()
		fmt.Fprintln(out, "tomato — a pomodoro timer for your terminal")
		fmt.Fprintln(out)
		fmt.Fprintln(out, "usage:")
		fmt.Fprintln(out, "  tomato [flags]")
		fmt.Fprintln(out)
		fmt.Fprintln(out, "flags:")
		flag.PrintDefaults()
	}
	flag.Parse()

	cfg := defaults
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "work":
			cfg.work = *work
		case "short":
			cfg.shortBreak = *short
		case "long":
			cfg.longBreak = *long
		case "sessions":
			cfg.sessions = *sessions
		case "long-break-every":
			cfg.longBreakEvery = *longBreakEvery
		}
	})

	validateDuration("work", cfg.work)
	validateDuration("short", cfg.shortBreak)
	validateDuration("long", cfg.longBreak)
	if cfg.sessions < 1 || cfg.sessions > maxSessions {
		fmt.Fprintf(os.Stderr, "tomato: -sessions must be between 1 and %d\n", maxSessions)
		os.Exit(2)
	}
	if cfg.longBreakEvery < 1 || cfg.longBreakEvery > maxSessions {
		fmt.Fprintf(os.Stderr, "tomato: -long-break-every must be between 1 and %d\n", maxSessions)
		os.Exit(2)
	}

	return cfg
}

func validateDuration(name string, d time.Duration) {
	if d < minSettingDuration || d > maxSettingDuration {
		fmt.Fprintf(os.Stderr, "tomato: -%s must be between %v and %v\n", name, minSettingDuration, maxSettingDuration)
		os.Exit(2)
	}
}

func main() {
	cfg := defaultConfig()
	path, err := configFilePath()
	if err != nil {
		path = ""
	} else {
		cfg = loadConfig(path, cfg)
	}

	m := newModel(parseFlags(cfg))
	m.savePath = path

	p := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "tomato: %v\n", err)
		os.Exit(1)
	}
}
