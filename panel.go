package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

type PanelModel struct {
	Path        string
	Entries     []FileEntry
	Cursor      int
	Selected    map[int]bool
	Offset      int // scroll viewport offset
	Width       int
	Height      int // available height for file rows
	Err         error
	SearchQuery string // incremental search prefix
	ShowHidden  bool   // show dot-prefixed files
	HiddenCount int    // number of hidden entries filtered out
	Archive     *ArchiveState // non-nil when browsing inside an archive
}

func (p *PanelModel) InArchive() bool {
	return p.Archive != nil
}

func (p *PanelModel) DisplayPath() string {
	if p.Archive != nil {
		display := p.Archive.FilePath
		if p.Archive.InnerPath != "." {
			display += "://" + p.Archive.InnerPath
		}
		return display
	}
	return p.Path
}

func NewPanel(path string) PanelModel {
	p := PanelModel{
		Path:     path,
		Selected: make(map[int]bool),
	}
	p.loadDir()
	return p
}

func (p *PanelModel) loadDir() {
	var entries []FileEntry
	var err error
	if p.Archive != nil {
		entries, err = listArchiveDir(p.Archive)
	} else {
		entries, err = listDir(p.Path)
	}
	if err != nil {
		p.Err = err
		return
	}
	if !p.ShowHidden {
		filtered := entries[:0]
		p.HiddenCount = 0
		for _, e := range entries {
			if e.Name != ".." && strings.HasPrefix(e.Name, ".") {
				p.HiddenCount++
			} else {
				filtered = append(filtered, e)
			}
		}
		entries = filtered
	} else {
		p.HiddenCount = 0
	}
	p.Entries = entries
	p.Err = nil
	// Clamp cursor to valid range after filtering
	if p.Cursor >= len(p.Entries) {
		p.Cursor = max(0, len(p.Entries)-1)
	}
	p.scrollToView()
}

func (p *PanelModel) NavigateTo(path string) {
	if p.Archive != nil {
		// Currently inside an archive
		if filepath.IsAbs(path) {
			// Absolute path = exit archive to real filesystem
			p.Archive = nil
			p.Path = path
		} else {
			// Relative path = navigate within archive
			p.Archive.InnerPath = path
		}
	} else {
		// Normal filesystem navigation
		p.Path = path
	}
	p.Cursor = 0
	p.Offset = 0
	p.Selected = make(map[int]bool)
	p.loadDir()
}

func (p *PanelModel) EnterArchive(path string) {
	state, err := openArchive(path)
	if err != nil {
		p.Err = err
		return
	}
	p.Archive = state
	p.Cursor = 0
	p.Offset = 0
	p.Selected = make(map[int]bool)
	p.loadDir()
}

func (p *PanelModel) GoToParent() {
	// Remember where we came from so the cursor lands on it
	var prevName string
	if p.Archive != nil {
		if p.Archive.InnerPath == "." {
			// Exiting archive — cursor should land on the archive file
			prevName = filepath.Base(p.Archive.FilePath)
		} else {
			// Going up within archive
			prevName = filepath.Base(p.Archive.InnerPath)
		}
	} else {
		prevName = filepath.Base(p.Path)
	}

	p.NavigateTo(p.Entries[0].Path)

	// Find and select the entry we came from
	for i, e := range p.Entries {
		if e.Name == prevName {
			p.Cursor = i
			p.scrollToView()
			break
		}
	}
}

func (p *PanelModel) CursorUp() {
	if p.Cursor > 0 {
		p.Cursor--
		p.scrollToView()
	}
}

func (p *PanelModel) CursorDown() {
	if p.Cursor < len(p.Entries)-1 {
		p.Cursor++
		p.scrollToView()
	}
}

func (p *PanelModel) CursorToStart() {
	p.Cursor = 0
	p.scrollToView()
}

func (p *PanelModel) CursorToEnd() {
	if len(p.Entries) > 0 {
		p.Cursor = len(p.Entries) - 1
		p.scrollToView()
	}
}

func (p *PanelModel) SearchActive() bool {
	return p.SearchQuery != ""
}

func (p *PanelModel) SearchAppend(ch string) {
	p.SearchQuery += ch
	p.searchJump()
}

func (p *PanelModel) SearchBackspace() {
	if len(p.SearchQuery) > 0 {
		p.SearchQuery = p.SearchQuery[:len(p.SearchQuery)-1]
	}
	if p.SearchQuery != "" {
		p.searchJump()
	}
}

func (p *PanelModel) SearchCancel() {
	p.SearchQuery = ""
}

func (p *PanelModel) searchJump() {
	query := strings.ToLower(p.SearchQuery)
	for i, e := range p.Entries {
		if strings.HasPrefix(strings.ToLower(e.Name), query) {
			p.Cursor = i
			p.centerCursor()
			return
		}
	}
}

// centerCursor adjusts the scroll offset to place the cursor near the middle of the viewport.
func (p *PanelModel) centerCursor() {
	if p.Height <= 0 {
		return
	}
	p.Offset = p.Cursor - p.Height/2
	if p.Offset < 0 {
		p.Offset = 0
	}
	maxOffset := len(p.Entries) - p.Height
	if maxOffset < 0 {
		maxOffset = 0
	}
	if p.Offset > maxOffset {
		p.Offset = maxOffset
	}
}

func (p *PanelModel) scrollToView() {
	if p.Cursor < p.Offset {
		p.Offset = p.Cursor
	}
	if p.Height > 0 && p.Cursor >= p.Offset+p.Height {
		p.Offset = p.Cursor - p.Height + 1
	}
}

func (p *PanelModel) ToggleSelect() {
	if p.Selected[p.Cursor] {
		delete(p.Selected, p.Cursor)
	} else {
		p.Selected[p.Cursor] = true
	}
	p.CursorDown()
}

func (p *PanelModel) SelectAll() {
	for i, e := range p.Entries {
		if e.Name != ".." {
			p.Selected[i] = true
		}
	}
}

func (p *PanelModel) ClearSelection() {
	p.Selected = make(map[int]bool)
}

func (p *PanelModel) SelectedPaths() []string {
	paths := make([]string, 0)
	for i := range p.Selected {
		if i < len(p.Entries) && p.Entries[i].Name != ".." {
			paths = append(paths, p.Entries[i].Path)
		}
	}
	// If nothing selected, use cursor item (unless it's "..")
	if len(paths) == 0 && p.Cursor < len(p.Entries) && p.Entries[p.Cursor].Name != ".." {
		paths = append(paths, p.Entries[p.Cursor].Path)
	}
	return paths
}

func (p *PanelModel) SelectedSize() int64 {
	var total int64
	for i := range p.Selected {
		if i < len(p.Entries) {
			total += p.Entries[i].Size
		}
	}
	return total
}

func (p *PanelModel) ToggleHidden() {
	p.ShowHidden = !p.ShowHidden
	p.Cursor = 0
	p.Offset = 0
	p.Selected = make(map[int]bool)
	p.loadDir()
}

func (p *PanelModel) Refresh() {
	oldCursor := p.Cursor
	p.loadDir()
	p.Selected = make(map[int]bool)
	if oldCursor >= len(p.Entries) {
		p.Cursor = max(0, len(p.Entries)-1)
	} else {
		p.Cursor = oldCursor
	}
	p.scrollToView()
}

func (p *PanelModel) Render(active bool) string {
	// Choose border style
	var border lipgloss.Style
	if p.Archive != nil {
		border = theme.ArchiveBorder
	} else if active {
		border = theme.ActiveBorder
	} else {
		border = theme.InactiveBorder
	}

	// Account for border (2 chars each side)
	innerWidth := p.Width - 2
	if innerWidth < 10 {
		innerWidth = 10
	}

	// Render file rows
	visibleHeight := p.Height
	if visibleHeight <= 0 {
		visibleHeight = 20
	}

	var rows []string
	end := p.Offset + visibleHeight
	if end > len(p.Entries) {
		end = len(p.Entries)
	}

	for i := p.Offset; i < end; i++ {
		entry := p.Entries[i]
		row := p.renderRow(entry, i, innerWidth, active)
		rows = append(rows, row)
	}

	// Pad remaining lines
	for len(rows) < visibleHeight {
		rows = append(rows, theme.EmptyRow.Width(innerWidth).Render(strings.Repeat(" ", innerWidth)))
	}

	// Overlay hidden count badge on top-right of first row
	if !p.ShowHidden && p.HiddenCount > 0 && len(rows) > 0 {
		badge := fmt.Sprintf(" %d hidden ", p.HiddenCount)
		styled := theme.HiddenBadge.Render(badge)
		badgeWidth := lipgloss.Width(styled)
		rowWidth := lipgloss.Width(rows[0])
		if badgeWidth < rowWidth {
			// Re-render the first row truncated, then append the badge
			entry := p.Entries[p.Offset]
			truncWidth := innerWidth - badgeWidth
			truncRow := p.renderRow(entry, p.Offset, truncWidth, active)
			rows[0] = truncRow + styled
		}
	}

	// Overlay search box on last row if search is active
	if active && p.SearchActive() {
		label := " search: " + p.SearchQuery + "_ "
		if len(label) > innerWidth {
			label = label[:innerWidth]
		}
		styled := theme.SearchBox.Render(label)
		rows[len(rows)-1] = styled + strings.Repeat(" ", max(0, innerWidth-len(label)))
	}

	content := strings.Join(rows, "\n")

	// Truncate path for title
	title := p.DisplayPath()
	maxTitleLen := innerWidth - 4
	if maxTitleLen > 0 && len(title) > maxTitleLen {
		title = "…" + title[len(title)-maxTitleLen+1:]
	}

	titleStyle := theme.Path
	if p.Archive != nil {
		titleStyle = theme.ArchivePath
	}
	styledTitle := " " + titleStyle.Render(title) + " "

	return border.
		Width(innerWidth).
		BorderTop(true).
		BorderBottom(true).
		BorderLeft(true).
		BorderRight(true).
		Render(styledTitle + "\n" + content)
}

func (p *PanelModel) renderRow(entry FileEntry, index, width int, active bool) string {
	isCursor := active && index == p.Cursor
	isSelected := p.Selected[index]

	// Selection marker
	marker := "  "
	if isSelected {
		marker = "█ "
	}

	// Name
	name := entry.Name
	if entry.IsDir && entry.Name != ".." {
		name += "/"
	} else if entry.IsSymlink {
		name += "@"
	}

	// Size column (8 chars)
	size := ""
	if !entry.IsDir {
		size = formatSize(entry.Size)
	}

	// Calculate available width for name
	sizeColWidth := 10
	markerWidth := 2
	nameWidth := width - sizeColWidth - markerWidth
	if nameWidth < 5 {
		nameWidth = 5
	}

	// Truncate or pad name
	displayName := name
	if len(displayName) > nameWidth {
		displayName = displayName[:nameWidth-1] + "…"
	}

	// Build the row
	row := fmt.Sprintf("%s%-*s%*s", marker, nameWidth, displayName, sizeColWidth, size)

	// Ensure exact width
	if len(row) > width {
		row = row[:width]
	} else if len(row) < width {
		row += strings.Repeat(" ", width-len(row))
	}

	// Apply styles
	switch {
	case isCursor && isSelected:
		return theme.CursorSelected.Width(width).Render(row)
	case isCursor:
		return theme.Cursor.Width(width).Render(row)
	case isSelected:
		return theme.Selected.Render(row)
	case entry.IsDir:
		return theme.Dir.Render(row)
	case entry.IsSymlink:
		return theme.FileSymlink.Render(row)
	default:
		// Pick base color style, then layer source italic on top
		cat := fileCategory(entry)
		style := theme.File
		switch cat {
		case CatExec:
			style = theme.FileExec
		case CatArchive:
			style = theme.FileArchive
		case CatImage:
			style = theme.FileImage
		}
		if isSourceFile(entry.Name) {
			style = style.Italic(true)
		}
		return style.Render(row)
	}
}
