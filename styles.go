package main

import "github.com/charmbracelet/lipgloss"

// Theme holds all styles used by the application.
type Theme struct {
	Name    string
	BgColor lipgloss.Color // raw background color for fills

	// Panel borders
	ActiveBorder   lipgloss.Style
	InactiveBorder lipgloss.Style

	// File rows
	Cursor         lipgloss.Style
	Selected       lipgloss.Style
	CursorSelected lipgloss.Style
	Dir            lipgloss.Style
	File           lipgloss.Style
	FileExec       lipgloss.Style
	FileArchive    lipgloss.Style
	FileImage      lipgloss.Style
	FileSymlink    lipgloss.Style
	EmptyRow       lipgloss.Style

	// Status bar
	StatusBar    lipgloss.Style
	StatusKey    lipgloss.Style

	// Path title
	Path lipgloss.Style
	Dim  lipgloss.Style

	// Search overlay
	SearchBox lipgloss.Style

	// Prompt (confirmation dialogs)
	Prompt             lipgloss.Style
	PromptOption       lipgloss.Style
	PromptOptionActive lipgloss.Style

	// Terminal panel
	TermActiveBorder   lipgloss.Style
	TermInactiveBorder lipgloss.Style
	TermTitle          lipgloss.Style

	// Hidden files badge
	HiddenBadge lipgloss.Style

	// Archive browsing
	ArchiveBorder lipgloss.Style
	ArchivePath   lipgloss.Style

	// Context menu
	ContextMenuBar        lipgloss.Style
	ContextMenuItem       lipgloss.Style
	ContextMenuItemActive lipgloss.Style
}

// Current theme — all rendering code references this.
var theme = themes[0]

var themes = []Theme{nightOwlTheme(), retroTheme()}

func CycleTheme() {
	for i, t := range themes {
		if t.Name == theme.Name {
			theme = themes[(i+1)%len(themes)]
			return
		}
	}
	theme = themes[0]
}

// ---------- Night Owl Dark ----------

func nightOwlTheme() Theme {
	const (
		bg       = "#011627"
		fg       = "#D6DEEB"
		bgLight  = "#1D3B53"
		bgStatus = "#0B2942"
		muted    = "#5F7E97"
		blue     = "#82AAFF"
		green    = "#22DA6E"
		yellow   = "#C5E478"
		brYellow = "#FFEB95"
		red      = "#EF5350"
		magenta  = "#C792EA"
		cyan     = "#21C7A8"
		white    = "#FFFFFF"
	)

	return Theme{
		Name:    "Night Owl",
		BgColor: lipgloss.Color(bg),

		ActiveBorder: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(blue)).
			BorderBackground(lipgloss.Color(bg)),
		InactiveBorder: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(muted)).
			BorderBackground(lipgloss.Color(bg)),

		Cursor: lipgloss.NewStyle().
			Background(lipgloss.Color(bgLight)).
			Foreground(lipgloss.Color(white)).
			Bold(true),
		Selected: lipgloss.NewStyle().
			Foreground(lipgloss.Color(brYellow)).
			Background(lipgloss.Color(bg)).
			Bold(true),
		CursorSelected: lipgloss.NewStyle().
			Background(lipgloss.Color(bgLight)).
			Foreground(lipgloss.Color(brYellow)).
			Bold(true),
		Dir: lipgloss.NewStyle().
			Foreground(lipgloss.Color(blue)).
			Background(lipgloss.Color(bg)).
			Bold(true),
		File: lipgloss.NewStyle().
			Foreground(lipgloss.Color(fg)).
			Background(lipgloss.Color(bg)),
		FileExec: lipgloss.NewStyle().
			Foreground(lipgloss.Color(green)).
			Background(lipgloss.Color(bg)).
			Bold(true),
		FileArchive: lipgloss.NewStyle().
			Foreground(lipgloss.Color(magenta)).
			Background(lipgloss.Color(bg)),
		FileImage: lipgloss.NewStyle().
			Foreground(lipgloss.Color(cyan)).
			Background(lipgloss.Color(bg)),
		FileSymlink: lipgloss.NewStyle().
			Foreground(lipgloss.Color(brYellow)).
			Background(lipgloss.Color(bg)),
		EmptyRow: lipgloss.NewStyle().
			Background(lipgloss.Color(bg)),

		StatusBar: lipgloss.NewStyle().
			Foreground(lipgloss.Color(fg)).
			Background(lipgloss.Color(bgStatus)),
		StatusKey: lipgloss.NewStyle().
			Foreground(lipgloss.Color(yellow)).
			Background(lipgloss.Color(bgStatus)).
			Bold(true),

		Path: lipgloss.NewStyle().
			Foreground(lipgloss.Color(cyan)).
			Bold(true),
		Dim: lipgloss.NewStyle().
			Foreground(lipgloss.Color(muted)),

		SearchBox: lipgloss.NewStyle().
			Foreground(lipgloss.Color(white)).
			Background(lipgloss.Color(bgLight)).
			Bold(true),

		Prompt: lipgloss.NewStyle().
			Foreground(lipgloss.Color(white)).
			Background(lipgloss.Color(red)).
			Bold(true),
		PromptOption: lipgloss.NewStyle().
			Foreground(lipgloss.Color(white)).
			Background(lipgloss.Color(red)),
		PromptOptionActive: lipgloss.NewStyle().
			Foreground(lipgloss.Color(bg)).
			Background(lipgloss.Color(white)).
			Bold(true),

		TermActiveBorder: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(green)).
			BorderBackground(lipgloss.Color(bg)),
		TermInactiveBorder: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(muted)).
			BorderBackground(lipgloss.Color(bg)),
		TermTitle: lipgloss.NewStyle().
			Foreground(lipgloss.Color(green)).
			Bold(true),

		HiddenBadge: lipgloss.NewStyle().
			Foreground(lipgloss.Color(bg)).
			Background(lipgloss.Color(muted)),

		ArchiveBorder: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(magenta)).
			BorderBackground(lipgloss.Color(bg)),
		ArchivePath: lipgloss.NewStyle().
			Foreground(lipgloss.Color(magenta)).
			Bold(true),

		ContextMenuBar: lipgloss.NewStyle().
			Foreground(lipgloss.Color(fg)).
			Background(lipgloss.Color(bgLight)),
		ContextMenuItem: lipgloss.NewStyle().
			Foreground(lipgloss.Color(cyan)).
			Background(lipgloss.Color(bgLight)),
		ContextMenuItemActive: lipgloss.NewStyle().
			Foreground(lipgloss.Color(bg)).
			Background(lipgloss.Color(cyan)).
			Bold(true),
	}
}

// ---------- Retro (FAR Manager) ----------

func retroTheme() Theme {
	// Classic FAR Manager colors: dark blue background, cyan/white/yellow text
	const (
		bg       = "#000080" // navy blue
		fg       = "#00FFFF" // cyan
		bgLight  = "#000050" // darker blue for cursor
		bgStatus = "#00FFFF" // cyan status bar (inverted)
		muted    = "#0000AA" // medium blue
		blue     = "#FFFFFF" // white for active border
		yellow   = "#FFFF00" // yellow
		green    = "#00FF00" // bright green
		red      = "#FF0000" // red
		magenta  = "#FF00FF" // magenta
		cyan     = "#00FFFF" // cyan
		white    = "#FFFFFF" // white
		black    = "#000000" // black
	)

	return Theme{
		Name:    "FAR Away Youth",
		BgColor: lipgloss.Color(bg),

		ActiveBorder: lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderForeground(lipgloss.Color(white)).
			BorderBackground(lipgloss.Color(bg)),
		InactiveBorder: lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderForeground(lipgloss.Color(cyan)).
			BorderBackground(lipgloss.Color(bg)),

		Cursor: lipgloss.NewStyle().
			Background(lipgloss.Color(bgLight)).
			Foreground(lipgloss.Color(yellow)).
			Bold(true),
		Selected: lipgloss.NewStyle().
			Foreground(lipgloss.Color(yellow)).
			Background(lipgloss.Color(bg)).
			Bold(true),
		CursorSelected: lipgloss.NewStyle().
			Background(lipgloss.Color(bgLight)).
			Foreground(lipgloss.Color(yellow)).
			Bold(true),
		Dir: lipgloss.NewStyle().
			Foreground(lipgloss.Color(white)).
			Background(lipgloss.Color(bg)).
			Bold(true),
		File: lipgloss.NewStyle().
			Foreground(lipgloss.Color(cyan)).
			Background(lipgloss.Color(bg)),
		FileExec: lipgloss.NewStyle().
			Foreground(lipgloss.Color(green)).
			Background(lipgloss.Color(bg)).
			Bold(true),
		FileArchive: lipgloss.NewStyle().
			Foreground(lipgloss.Color(magenta)).
			Background(lipgloss.Color(bg)),
		FileImage: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FF8080")). // soft red-pink
			Background(lipgloss.Color(bg)),
		FileSymlink: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#C0C000")). // dark yellow — distinct from green exec and cyan files
			Background(lipgloss.Color(bg)),
		EmptyRow: lipgloss.NewStyle().
			Background(lipgloss.Color(bg)),

		StatusBar: lipgloss.NewStyle().
			Foreground(lipgloss.Color(black)).
			Background(lipgloss.Color(bgStatus)),
		StatusKey: lipgloss.NewStyle().
			Foreground(lipgloss.Color(black)).
			Background(lipgloss.Color(bgStatus)).
			Bold(true),

		Path: lipgloss.NewStyle().
			Foreground(lipgloss.Color(white)).
			Bold(true),
		Dim: lipgloss.NewStyle().
			Foreground(lipgloss.Color(muted)),

		SearchBox: lipgloss.NewStyle().
			Foreground(lipgloss.Color(yellow)).
			Background(lipgloss.Color(black)).
			Bold(true),

		Prompt: lipgloss.NewStyle().
			Foreground(lipgloss.Color(white)).
			Background(lipgloss.Color(red)).
			Bold(true),
		PromptOption: lipgloss.NewStyle().
			Foreground(lipgloss.Color(white)).
			Background(lipgloss.Color(red)),
		PromptOptionActive: lipgloss.NewStyle().
			Foreground(lipgloss.Color(red)).
			Background(lipgloss.Color(white)).
			Bold(true),

		TermActiveBorder: lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderForeground(lipgloss.Color(green)).
			BorderBackground(lipgloss.Color(bg)),
		TermInactiveBorder: lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderForeground(lipgloss.Color(muted)).
			BorderBackground(lipgloss.Color(bg)),
		TermTitle: lipgloss.NewStyle().
			Foreground(lipgloss.Color(green)).
			Bold(true),

		HiddenBadge: lipgloss.NewStyle().
			Foreground(lipgloss.Color(yellow)).
			Background(lipgloss.Color(muted)),

		ArchiveBorder: lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderForeground(lipgloss.Color(magenta)).
			BorderBackground(lipgloss.Color(bg)),
		ArchivePath: lipgloss.NewStyle().
			Foreground(lipgloss.Color(magenta)).
			Bold(true),

		ContextMenuBar: lipgloss.NewStyle().
			Foreground(lipgloss.Color(cyan)).
			Background(lipgloss.Color(black)),
		ContextMenuItem: lipgloss.NewStyle().
			Foreground(lipgloss.Color(white)).
			Background(lipgloss.Color(black)),
		ContextMenuItemActive: lipgloss.NewStyle().
			Foreground(lipgloss.Color(black)).
			Background(lipgloss.Color(cyan)).
			Bold(true),
	}
}
