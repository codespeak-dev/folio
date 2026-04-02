package main

import "github.com/charmbracelet/lipgloss"

var (
	// Panel borders
	activeBorderStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color("6")) // cyan

	inactiveBorderStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color("8")) // gray

	// File rows
	cursorStyle = lipgloss.NewStyle().
			Background(lipgloss.Color("4")).  // blue
			Foreground(lipgloss.Color("15")). // white
			Bold(true)

	selectedStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("3")). // yellow
			Bold(true)

	cursorSelectedStyle = lipgloss.NewStyle().
				Background(lipgloss.Color("4")).
				Foreground(lipgloss.Color("3")).
				Bold(true)

	dirStyle = lipgloss.NewStyle().
			Bold(true)

	// Status bar
	statusBarStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("7")).
			Background(lipgloss.Color("0"))

	statusKeyStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("11")). // bright yellow
			Background(lipgloss.Color("0")).
			Bold(true)

	// Path in border title
	pathStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("15")).
			Bold(true)

	dimStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("8"))

	// Search box overlay
	searchBoxStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("15")).
			Background(lipgloss.Color("8")).
			Bold(true)

	// Prompt bar (confirmation dialogs)
	promptStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("15")).
			Background(lipgloss.Color("1")). // red background for attention
			Bold(true)

	// Prompt option: normal
	promptOptionStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("15")).
				Background(lipgloss.Color("1"))

	// Prompt option: highlighted (arrow-selected)
	promptOptionActiveStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("0")).
				Background(lipgloss.Color("15")).
				Bold(true)
)
