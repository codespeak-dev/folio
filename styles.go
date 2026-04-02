package main

import "github.com/charmbracelet/lipgloss"

// Night Owl Dark palette
const (
	colBg         = "#011627" // background
	colFg         = "#D6DEEB" // foreground text
	colBgLight    = "#1D3B53" // selection / subtle highlight
	colBgStatus   = "#0B2942" // status bar bg (between bg and selection)
	colMuted      = "#5F7E97" // muted text, inactive borders
	colBlue       = "#82AAFF" // blue accent
	colGreen      = "#22DA6E" // green
	colYellow     = "#C5E478" // yellow
	colBrYellow   = "#FFEB95" // bright yellow
	colRed        = "#EF5350" // red
	colMagenta    = "#C792EA" // magenta
	colCyan       = "#21C7A8" // cyan
	colBrCyan     = "#7FDBCA" // bright cyan
	colWhite      = "#FFFFFF" // white
	colBrightBlk  = "#575656" // bright black / dim gray
)

var (
	// Panel borders
	activeBorderStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color(colBlue)).
				BorderBackground(lipgloss.Color(colBg))

	inactiveBorderStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color(colMuted)).
				BorderBackground(lipgloss.Color(colBg))

	// File rows
	cursorStyle = lipgloss.NewStyle().
			Background(lipgloss.Color(colBgLight)).
			Foreground(lipgloss.Color(colWhite)).
			Bold(true)

	selectedStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(colBrYellow)).
			Background(lipgloss.Color(colBg)).
			Bold(true)

	cursorSelectedStyle = lipgloss.NewStyle().
				Background(lipgloss.Color(colBgLight)).
				Foreground(lipgloss.Color(colBrYellow)).
				Bold(true)

	dirStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(colBlue)).
			Background(lipgloss.Color(colBg)).
			Bold(true)

	fileStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(colFg)).
			Background(lipgloss.Color(colBg))

	emptyRowStyle = lipgloss.NewStyle().
			Background(lipgloss.Color(colBg))

	// Status bar
	statusBarStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(colFg)).
			Background(lipgloss.Color(colBgStatus))

	statusKeyStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(colYellow)).
			Background(lipgloss.Color(colBgStatus)).
			Bold(true)

	// Path in border title
	pathStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(colCyan)).
			Bold(true)

	dimStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(colMuted))

	// Search box overlay
	searchBoxStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(colWhite)).
			Background(lipgloss.Color(colBgLight)).
			Bold(true)

	// Prompt bar (confirmation dialogs)
	promptStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(colWhite)).
			Background(lipgloss.Color(colRed)).
			Bold(true)

	// Prompt option: normal
	promptOptionStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color(colWhite)).
				Background(lipgloss.Color(colRed))

	// Prompt option: highlighted (arrow-selected)
	promptOptionActiveStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color(colBg)).
				Background(lipgloss.Color(colWhite)).
				Bold(true)

	// Terminal panel borders
	termActiveBorderStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color(colGreen)).
				BorderBackground(lipgloss.Color(colBg))

	termInactiveBorderStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color(colMuted)).
				BorderBackground(lipgloss.Color(colBg))

	termTitleStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color(colGreen)).
			Bold(true)

	// Hidden files badge
	hiddenBadgeStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color(colBg)).
				Background(lipgloss.Color(colMuted))

	// Archive browsing (read-only indicator)
	archiveBorderStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color(colMagenta)).
				BorderBackground(lipgloss.Color(colBg))

	archivePathStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color(colMagenta)).
				Bold(true)
)
