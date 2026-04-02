package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// SettingKind identifies a setting type.
type SettingKind int

const (
	SettingChoice SettingKind = iota // cycle through options
)

// Setting represents a single configurable option.
type Setting struct {
	Label   string
	Kind    SettingKind
	Options []string // available choices
	Value   int      // index into Options
	Apply   func(value int)
}

// SettingsMenu is the state for the settings modal.
type SettingsMenu struct {
	Open     bool
	Cursor   int
	Settings []Setting
}

func NewSettingsMenu() SettingsMenu {
	return SettingsMenu{
		Settings: []Setting{
			{
				Label:   "Theme",
				Kind:    SettingChoice,
				Options: themeNames(),
				Value:   0,
				Apply: func(value int) {
					theme = themes[value]
				},
			},
		},
	}
}

func themeNames() []string {
	names := make([]string, len(themes))
	for i, t := range themes {
		names[i] = t.Name
	}
	return names
}

func (s *SettingsMenu) Toggle() {
	s.Open = !s.Open
	if s.Open {
		// Sync current values
		for i := range s.Settings {
			if s.Settings[i].Label == "Theme" {
				for j, name := range s.Settings[i].Options {
					if name == theme.Name {
						s.Settings[i].Value = j
						break
					}
				}
			}
		}
	}
}

func (s *SettingsMenu) CursorUp() {
	if s.Cursor > 0 {
		s.Cursor--
	}
}

func (s *SettingsMenu) CursorDown() {
	if s.Cursor < len(s.Settings)-1 {
		s.Cursor++
	}
}

func (s *SettingsMenu) CycleValue(delta int) {
	setting := &s.Settings[s.Cursor]
	n := len(setting.Options)
	if n == 0 {
		return
	}
	setting.Value = (setting.Value + delta + n) % n
	if setting.Apply != nil {
		setting.Apply(setting.Value)
	}
}

func (s *SettingsMenu) Render(width, height int) string {
	// Use half the screen width, min 50
	boxWidth := width / 2
	if boxWidth < 50 {
		boxWidth = 50
	}
	if boxWidth > width-2 {
		boxWidth = width - 2
	}
	innerWidth := boxWidth - 2 // subtract border left+right only

	// Every line rendered at full innerWidth with explicit background —
	// same pattern the file panels use (no unstyled gaps, no flicker).
	row := func(text string, style lipgloss.Style) string {
		return style.Width(innerWidth).Render(text)
	}
	blank := func() string { return row("", theme.File) }

	var lines []string

	lines = append(lines, row("  Settings", theme.File.Bold(true)))
	lines = append(lines, blank())

	for i, setting := range s.Settings {
		label := "  " + setting.Label
		value := setting.Options[setting.Value]
		arrow := fmt.Sprintf("◀ %s ▶  ", value)
		pad := innerWidth - len(label) - len(arrow)
		if pad < 1 {
			pad = 1
		}
		text := label + strings.Repeat(" ", pad) + arrow

		if i == s.Cursor {
			lines = append(lines, row(text, theme.Cursor))
		} else {
			lines = append(lines, row(text, theme.File))
		}
	}

	lines = append(lines, blank())
	lines = append(lines, row("  ←/→ change  ↑/↓ navigate  Esc close", theme.File))

	content := strings.Join(lines, "\n")

	box := theme.ActiveBorder.
		Width(innerWidth).
		Render(content)

	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box,
		lipgloss.WithWhitespaceBackground(theme.BgColor))
}
