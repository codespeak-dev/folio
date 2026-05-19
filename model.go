package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type PromptKind int

const (
	PromptNone PromptKind = iota
	PromptDeleteConfirm // y / n
	PromptCopyClash     // s(kip) / o(verwrite) / c(ancel)
	PromptMoveClash     // s(kip) / o(verwrite) / c(ancel)
)

type ContextMenuAction int

const (
	ActionNone ContextMenuAction = iota
	ActionResolveSymlink          // Navigate to symlink target
	ActionExecute                 // Execute in terminal
	ActionUnpackArchive           // Unpack archive here
)

type ContextMenuItem struct {
	Label  string
	Action ContextMenuAction
}

type ContextMenu struct {
	Open       bool
	Items      []ContextMenuItem
	Cursor     int
	TargetFile FileEntry // The file entry this menu was opened for
}

type Prompt struct {
	Kind        PromptKind
	Message     string
	Sources     []string // source paths for the operation
	DestDir     string   // destination dir (copy/move)
	Clashes     []string // clashing source paths
	Cursor      int      // currently highlighted option index
	FromArchive bool     // source is an archive (use extractEntries)
	ArchiveFS   fs.FS    // archive FS for extraction during prompt resolution
}

// options returns the labels for the current prompt kind.
func (p Prompt) options() []string {
	switch p.Kind {
	case PromptDeleteConfirm:
		return []string{"Yes", "No"}
	case PromptCopyClash, PromptMoveClash:
		return []string{"Skip", "Overwrite", "Cancel"}
	}
	return nil
}

type Model struct {
	Left        PanelModel
	Right       PanelModel
	ActivePanel int // 0 = left, 1 = right
	Width       int
	Height      int
	Message     string
	Prompt      Prompt
	Settings    SettingsMenu
	ContextMenu ContextMenu

	// Terminal panel
	Terminal   *TerminalModel // nil until first Ctrl+T
	TermVisible bool
	TermHeight  int // rows for terminal content
}

func NewModel(homePath string) Model {
	return Model{
		Left:     NewPanel(homePath),
		Right:    NewPanel(homePath),
		Settings: NewSettingsMenu(),
	}
}

func (m *Model) activePanel() *PanelModel {
	if m.ActivePanel == 0 {
		return &m.Left
	}
	return &m.Right
}

func (m *Model) inactivePanel() *PanelModel {
	if m.ActivePanel == 0 {
		return &m.Right
	}
	return &m.Left
}

func (m Model) Init() tea.Cmd {
	return nil
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.Width = msg.Width
		m.Height = msg.Height
		m.updatePanelSizes()
		return m, nil

	case TermOutputMsg:
		if m.Terminal != nil && !m.Terminal.closed {
			m.Terminal.vt.Write([]byte(msg))
			return m, readPTY(m.Terminal.ptyFile)
		}
		return m, nil

	case TermClosedMsg:
		if m.Terminal != nil {
			m.Terminal.closed = true
			m.Terminal.focused = false
			m.Message = "Terminal exited"
		}
		return m, nil

	case tea.KeyMsg:
		// Prompt mode intercepts all keys
		if m.Prompt.Kind != PromptNone {
			return m.handlePromptKey(msg)
		}

		// Context menu intercepts all keys when open
		if m.ContextMenu.Open {
			return m.handleContextMenuKey(msg)
		}

		// Settings menu intercepts all keys when open
		if m.Settings.Open {
			return m.handleSettingsKey(msg)
		}

		m.Message = ""

		// Ctrl+T toggles terminal (checked globally)
		if msg.Type == tea.KeyCtrlT {
			return m.handleTerminalToggle()
		}

		// Ctrl+Up/Down resizes terminal when visible
		if m.TermVisible {
			switch msg.Type {
			case tea.KeyCtrlUp:
				return m.handleTerminalResize(2) // up = grow terminal
			case tea.KeyCtrlDown:
				return m.handleTerminalResize(-2) // down = shrink terminal
			}
		}

		// Terminal focused: all keys go to PTY (except intercepted shortcuts)
		if m.Terminal != nil && m.Terminal.focused && !m.Terminal.closed {
			switch msg.Type {
			case tea.KeyCtrlR:
				return m.handleTerminalSyncDir()
			case tea.KeyCtrlBackslash:
				return m.handleTerminalKill()
			}
			return m.handleTerminalKey(msg)
		}

		return m.handleKey(msg)
	}
	return m, nil
}

func (m *Model) updatePanelSizes() {
	panelWidth := m.Width / 2

	// Subtract terminal height when visible (+2 for border top/bottom, +1 for title)
	termTotal := 0
	if m.TermVisible && m.Terminal != nil {
		termTotal = m.TermHeight + 3
	}

	// Subtract context menu height when open (1 line for the menu bar)
	contextMenuTotal := 0
	if m.ContextMenu.Open {
		contextMenuTotal = 1
	}

	panelHeight := m.Height - 5 - termTotal - contextMenuTotal // border top/bottom + title line + status bar + context menu
	if panelHeight < 3 {
		panelHeight = 3
	}

	m.Left.Width = panelWidth
	m.Left.Height = panelHeight
	m.Right.Width = m.Width - panelWidth
	m.Right.Height = panelHeight

	// Resize terminal emulator + PTY
	if m.Terminal != nil && m.TermVisible && !m.Terminal.closed {
		termWidth := m.Width - 2 // subtract border
		if termWidth < 1 {
			termWidth = 1
		}
		m.Terminal.Resize(termWidth, m.TermHeight)
	}
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	panel := m.activePanel()

	// When search is active, most keys go to the search handler
	if panel.SearchActive() {
		return m.handleSearchKey(msg)
	}

	switch msg.Type {
	case tea.KeyCtrlC:
		if m.Terminal != nil {
			m.Terminal.Close()
		}
		return m, tea.Quit

	case tea.KeyTab:
		m.ActivePanel = 1 - m.ActivePanel
		return m, nil

	case tea.KeyUp:
		panel.CursorUp()
		return m, nil

	case tea.KeyDown:
		panel.CursorDown()
		return m, nil

	case tea.KeyLeft:
		panel.CursorToStart()
		return m, nil

	case tea.KeyRight:
		panel.CursorToEnd()
		return m, nil

	case tea.KeyEnter:
		if panel.Cursor < len(panel.Entries) {
			entry := panel.Entries[panel.Cursor]
			if entry.Name == ".." {
				panel.GoToParent()
			} else if entry.IsDir {
				panel.NavigateTo(entry.Path)
			} else if !panel.InArchive() && isArchive(entry.Path) {
				panel.EnterArchive(entry.Path)
			}
		}
		return m, nil

	case tea.KeySpace:
		panel.ToggleSelect()
		return m, nil

	case tea.KeyEscape:
		panel.SearchCancel()
		return m, nil

	case tea.KeyDelete:
		return m.handleDelete()

	case tea.KeyF5:
		return m.handleCopy()

	case tea.KeyF6:
		return m.handleMove()

	case tea.KeyCtrlA:
		panel.SelectAll()
		return m, nil

	case tea.KeyCtrlH:
		m.Left.ToggleHidden()
		m.Right.ToggleHidden()
		return m, nil

	case tea.KeyF10:
		return m.handleContextMenuOpen()

	case tea.KeyRunes:
		// Any character starts prefix search
		panel.SearchAppend(msg.String())
		return m, nil
	}

	return m, nil
}

func (m Model) handleSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	panel := m.activePanel()

	switch msg.Type {
	case tea.KeyEscape:
		panel.SearchCancel()
	case tea.KeyBackspace:
		panel.SearchBackspace()
	case tea.KeyEnter:
		// Dismiss search and act on the current entry
		panel.SearchCancel()
		return m.handleKey(msg)
	case tea.KeyUp:
		panel.CursorUp()
	case tea.KeyDown:
		panel.CursorDown()
	case tea.KeyCtrlC:
		return m, tea.Quit
	case tea.KeyRunes:
		panel.SearchAppend(msg.String())
	}
	return m, nil
}

func (m Model) handleCopy() (tea.Model, tea.Cmd) {
	srcPanel := m.activePanel()
	destPanel := m.inactivePanel()

	if destPanel.InArchive() {
		m.Message = "Cannot copy into archive (read-only)"
		return m, nil
	}

	src := srcPanel.SelectedPaths()
	if len(src) == 0 {
		m.Message = "Nothing to copy"
		return m, nil
	}

	destDir := destPanel.Path

	if srcPanel.InArchive() {
		// Extract from archive
		clashes := findArchiveClashes(src, destDir)
		if len(clashes) > 0 {
			m.Prompt = Prompt{
				Kind:        PromptCopyClash,
				Message:     fmt.Sprintf("Extract: %d file(s) already exist.", len(clashes)),
				Sources:     src,
				DestDir:     destDir,
				Clashes:     clashes,
				FromArchive: true,
				ArchiveFS:   srcPanel.Archive.FS,
			}
			return m, nil
		}
		if err := extractEntries(srcPanel.Archive.FS, src, destDir, nil); err != nil {
			m.Message = fmt.Sprintf("Extract error: %v", err)
		} else {
			m.Message = fmt.Sprintf("Extracted %d item(s)", len(src))
			srcPanel.ClearSelection()
		}
		destPanel.Refresh()
		return m, nil
	}

	// Normal filesystem copy
	clashes := findClashes(src, destDir)
	if len(clashes) > 0 {
		m.Prompt = Prompt{
			Kind:    PromptCopyClash,
			Message: fmt.Sprintf("Copy: %d file(s) already exist.", len(clashes)),
			Sources: src,
			DestDir: destDir,
			Clashes: clashes,
		}
		return m, nil
	}
	if err := copyEntries(src, destDir, nil); err != nil {
		m.Message = fmt.Sprintf("Copy error: %v", err)
	} else {
		m.Message = fmt.Sprintf("Copied %d item(s)", len(src))
		srcPanel.ClearSelection()
	}
	m.Left.Refresh()
	m.Right.Refresh()
	return m, nil
}

func (m Model) handleMove() (tea.Model, tea.Cmd) {
	if m.activePanel().InArchive() || m.inactivePanel().InArchive() {
		m.Message = "Cannot move: archive is read-only"
		return m, nil
	}
	src := m.activePanel().SelectedPaths()
	if len(src) == 0 {
		m.Message = "Nothing to move"
		return m, nil
	}
	destDir := m.inactivePanel().Path
	clashes := findClashes(src, destDir)
	if len(clashes) > 0 {
		m.Prompt = Prompt{
			Kind:    PromptMoveClash,
			Message: fmt.Sprintf("Move: %d file(s) already exist.", len(clashes)),
			Sources: src,
			DestDir: destDir,
			Clashes: clashes,
		}
		return m, nil
	}
	if err := moveEntries(src, destDir, nil); err != nil {
		m.Message = fmt.Sprintf("Move error: %v", err)
	} else {
		m.Message = fmt.Sprintf("Moved %d item(s)", len(src))
		m.activePanel().ClearSelection()
	}
	m.Left.Refresh()
	m.Right.Refresh()
	return m, nil
}

func (m Model) handleDelete() (tea.Model, tea.Cmd) {
	if m.activePanel().InArchive() {
		m.Message = "Cannot delete: archive is read-only"
		return m, nil
	}
	paths := m.activePanel().SelectedPaths()
	if len(paths) == 0 {
		m.Message = "Nothing to delete"
		return m, nil
	}
	m.Prompt = Prompt{
		Kind:    PromptDeleteConfirm,
		Message: fmt.Sprintf("Delete %d item(s)?", len(paths)),
		Sources: paths,
	}
	return m, nil
}

func (m Model) handlePromptKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	opts := m.Prompt.options()

	// Navigation: arrow keys move the cursor
	switch msg.Type {
	case tea.KeyLeft:
		if m.Prompt.Cursor > 0 {
			m.Prompt.Cursor--
		}
		return m, nil
	case tea.KeyRight:
		if m.Prompt.Cursor < len(opts)-1 {
			m.Prompt.Cursor++
		}
		return m, nil
	case tea.KeyEscape:
		return m.executePromptChoice(len(opts) - 1) // last option is always cancel/no
	case tea.KeyEnter:
		return m.executePromptChoice(m.Prompt.Cursor)
	}

	// Letter shortcuts: resolve to an option index
	key := msg.String()
	choice := -1
	switch m.Prompt.Kind {
	case PromptDeleteConfirm:
		switch key {
		case "y", "Y":
			choice = 0 // Yes
		case "n", "N":
			choice = 1 // No
		}
	case PromptCopyClash, PromptMoveClash:
		switch key {
		case "s", "S":
			choice = 0 // Skip
		case "o", "O":
			choice = 1 // Overwrite
		case "c", "C":
			choice = 2 // Cancel
		}
	}

	if choice >= 0 {
		return m.executePromptChoice(choice)
	}
	return m, nil
}

func (m Model) executePromptChoice(choice int) (tea.Model, tea.Cmd) {
	switch m.Prompt.Kind {
	case PromptDeleteConfirm:
		if choice == 0 { // Yes
			if err := deleteEntries(m.Prompt.Sources); err != nil {
				m.Message = fmt.Sprintf("Delete error: %v", err)
			} else {
				m.Message = fmt.Sprintf("Deleted %d item(s)", len(m.Prompt.Sources))
				m.activePanel().ClearSelection()
			}
			m.Left.Refresh()
			m.Right.Refresh()
		} else {
			m.Message = "Delete cancelled"
		}

	case PromptCopyClash:
		switch choice {
		case 0: // Skip
			skipSet := make(map[string]bool)
			for _, c := range m.Prompt.Clashes {
				skipSet[c] = true
			}
			copied := len(m.Prompt.Sources) - len(m.Prompt.Clashes)
			var err error
			if m.Prompt.FromArchive {
				err = extractEntries(m.Prompt.ArchiveFS, m.Prompt.Sources, m.Prompt.DestDir, skipSet)
			} else {
				err = copyEntries(m.Prompt.Sources, m.Prompt.DestDir, skipSet)
			}
			if err != nil {
				m.Message = fmt.Sprintf("Copy error: %v", err)
			} else {
				m.Message = fmt.Sprintf("Copied %d item(s), skipped %d", copied, len(m.Prompt.Clashes))
				m.activePanel().ClearSelection()
			}
			m.Left.Refresh()
			m.Right.Refresh()
		case 1: // Overwrite
			var err error
			if m.Prompt.FromArchive {
				err = extractEntries(m.Prompt.ArchiveFS, m.Prompt.Sources, m.Prompt.DestDir, nil)
			} else {
				err = copyEntries(m.Prompt.Sources, m.Prompt.DestDir, nil)
			}
			if err != nil {
				m.Message = fmt.Sprintf("Copy error: %v", err)
			} else {
				m.Message = fmt.Sprintf("Copied %d item(s)", len(m.Prompt.Sources))
				m.activePanel().ClearSelection()
			}
			m.Left.Refresh()
			m.Right.Refresh()
		default: // Cancel
			m.Message = "Copy cancelled"
		}

	case PromptMoveClash:
		switch choice {
		case 0: // Skip
			skipSet := make(map[string]bool)
			for _, c := range m.Prompt.Clashes {
				skipSet[c] = true
			}
			moved := len(m.Prompt.Sources) - len(m.Prompt.Clashes)
			if err := moveEntries(m.Prompt.Sources, m.Prompt.DestDir, skipSet); err != nil {
				m.Message = fmt.Sprintf("Move error: %v", err)
			} else {
				m.Message = fmt.Sprintf("Moved %d item(s), skipped %d", moved, len(m.Prompt.Clashes))
				m.activePanel().ClearSelection()
			}
			m.Left.Refresh()
			m.Right.Refresh()
		case 1: // Overwrite
			if err := moveEntries(m.Prompt.Sources, m.Prompt.DestDir, nil); err != nil {
				m.Message = fmt.Sprintf("Move error: %v", err)
			} else {
				m.Message = fmt.Sprintf("Moved %d item(s)", len(m.Prompt.Sources))
				m.activePanel().ClearSelection()
			}
			m.Left.Refresh()
			m.Right.Refresh()
		default: // Cancel
			m.Message = "Move cancelled"
		}
	}

	m.Prompt = Prompt{} // clear prompt
	return m, nil
}

func (m Model) handleSettingsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEscape, tea.KeyF10:
		m.Settings.Toggle()
	case tea.KeyUp:
		m.Settings.CursorUp()
	case tea.KeyDown:
		m.Settings.CursorDown()
	case tea.KeyLeft:
		m.Settings.CycleValue(-1)
	case tea.KeyRight, tea.KeyEnter:
		m.Settings.CycleValue(1)
	}
	return m, nil
}

func (m Model) handleTerminalToggle() (tea.Model, tea.Cmd) {
	// No terminal or terminal closed → spawn new one
	if m.Terminal == nil || m.Terminal.closed {
		if m.Terminal != nil {
			m.Terminal.Close()
		}
		workDir := m.activePanel().Path
		if m.TermHeight == 0 {
			m.TermHeight = max(5, m.Height/3)
		}
		termWidth := m.Width - 2
		if termWidth < 1 {
			termWidth = 1
		}
		term, cmd := NewTerminal(termWidth, m.TermHeight, workDir)
		m.Terminal = term
		m.TermVisible = true
		m.updatePanelSizes()
		return m, cmd
	}

	// Visible → hide and unfocus
	if m.TermVisible {
		m.TermVisible = false
		m.Terminal.focused = false
		m.updatePanelSizes()
		return m, nil
	}

	// Hidden → show and focus
	m.TermVisible = true
	m.Terminal.focused = true
	m.updatePanelSizes()
	return m, nil
}

func (m Model) handleTerminalResize(delta int) (tea.Model, tea.Cmd) {
	m.TermHeight += delta
	minH := 5
	maxH := m.Height - 10
	if m.TermHeight < minH {
		m.TermHeight = minH
	}
	if m.TermHeight > maxH {
		m.TermHeight = maxH
	}
	m.updatePanelSizes()
	return m, nil
}

func (m Model) handleTerminalSyncDir() (tea.Model, tea.Cmd) {
	panel := m.activePanel()
	var dir string
	if panel.InArchive() {
		dir = filepath.Dir(panel.Archive.FilePath)
	} else {
		dir = panel.Path
	}
	cmd := fmt.Sprintf("cd %q\n", dir)
	m.Terminal.ptyFile.Write([]byte(cmd))
	m.Message = fmt.Sprintf("Terminal synced to %s", dir)
	return m, nil
}

func (m Model) handleTerminalKill() (tea.Model, tea.Cmd) {
	m.Terminal.Close()
	m.TermVisible = false
	m.Message = "Terminal killed"
	m.updatePanelSizes()
	return m, nil
}

func (m Model) handleTerminalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.Terminal.SendKey(msg)
	return m, nil
}

func (m Model) handleContextMenuOpen() (tea.Model, tea.Cmd) {
	panel := m.activePanel()

	// Don't open context menu for ".." or when no entries exist
	if len(panel.Entries) == 0 || panel.Cursor >= len(panel.Entries) {
		return m, nil
	}

	entry := panel.Entries[panel.Cursor]
	if entry.Name == ".." {
		return m, nil
	}

	// Don't open context menu for directories (only files)
	if entry.IsDir {
		return m, nil
	}

	// Build menu items based on file type
	var items []ContextMenuItem

	// For symlinks: resolve target
	if entry.IsSymlink {
		items = append(items, ContextMenuItem{
			Label:  "Resolve symlink",
			Action: ActionResolveSymlink,
		})

		// Check if symlink points to an executable
		if target, err := filepath.EvalSymlinks(entry.Path); err == nil {
			if info, err := os.Stat(target); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
				items = append(items, ContextMenuItem{
					Label:  "Execute in terminal",
					Action: ActionExecute,
				})
			}
		}
	} else if entry.IsExec {
		// For executables (non-symlinks)
		items = append(items, ContextMenuItem{
			Label:  "Execute in terminal",
			Action: ActionExecute,
		})
	}

	// For archives: unpack here
	if isArchive(entry.Path) {
		items = append(items, ContextMenuItem{
			Label:  "Unpack here",
			Action: ActionUnpackArchive,
		})
	}

	// If no actions available, don't open menu
	if len(items) == 0 {
		m.Message = "No actions available for this file"
		return m, nil
	}

	m.ContextMenu = ContextMenu{
		Open:       true,
		Items:      items,
		Cursor:     0,
		TargetFile: entry,
	}

	// Reduce panel height to accommodate context menu
	m.updatePanelSizes()

	// Center the cursor to keep the selected file visible
	panel.centerCursor()

	return m, nil
}

func (m Model) handleContextMenuKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEscape, tea.KeyF10:
		m.ContextMenu = ContextMenu{}
		m.updatePanelSizes()
		return m, nil

	case tea.KeyLeft:
		if m.ContextMenu.Cursor > 0 {
			m.ContextMenu.Cursor--
		}
		return m, nil

	case tea.KeyRight:
		if m.ContextMenu.Cursor < len(m.ContextMenu.Items)-1 {
			m.ContextMenu.Cursor++
		}
		return m, nil

	case tea.KeyEnter:
		return m.executeContextMenuAction()
	}

	return m, nil
}

func (m Model) executeContextMenuAction() (tea.Model, tea.Cmd) {
	if m.ContextMenu.Cursor >= len(m.ContextMenu.Items) {
		m.ContextMenu = ContextMenu{}
		m.updatePanelSizes()
		return m, nil
	}

	item := m.ContextMenu.Items[m.ContextMenu.Cursor]
	entry := m.ContextMenu.TargetFile
	panel := m.activePanel()

	// Close menu first
	m.ContextMenu = ContextMenu{}
	m.updatePanelSizes()

	switch item.Action {
	case ActionResolveSymlink:
		return m.handleResolveSymlink(entry)

	case ActionExecute:
		return m.handleExecuteFile(entry)

	case ActionUnpackArchive:
		return m.handleUnpackArchive(entry, panel)
	}

	return m, nil
}

func (m Model) handleResolveSymlink(entry FileEntry) (tea.Model, tea.Cmd) {
	// Resolve the symlink target
	target, err := filepath.EvalSymlinks(entry.Path)
	if err != nil {
		m.Message = fmt.Sprintf("Failed to resolve symlink: %v", err)
		return m, nil
	}

	// Check if target exists
	info, err := os.Stat(target)
	if err != nil {
		m.Message = fmt.Sprintf("Symlink target not found: %v", err)
		return m, nil
	}

	panel := m.activePanel()

	if info.IsDir() {
		// Navigate to target directory
		panel.NavigateTo(target)
		m.Message = fmt.Sprintf("Navigated to symlink target: %s", target)
	} else {
		// Navigate to containing directory and position cursor on the file
		targetDir := filepath.Dir(target)
		targetName := filepath.Base(target)
		panel.NavigateTo(targetDir)

		// Find and select the target file
		for i, e := range panel.Entries {
			if e.Name == targetName {
				panel.Cursor = i
				panel.scrollToView()
				break
			}
		}
		m.Message = fmt.Sprintf("Navigated to symlink target: %s", target)
	}

	return m, nil
}

func (m Model) handleExecuteFile(entry FileEntry) (tea.Model, tea.Cmd) {
	// Ensure terminal exists
	if m.Terminal == nil || m.Terminal.closed {
		if m.Terminal != nil {
			m.Terminal.Close()
		}
		workDir := m.activePanel().Path
		if m.TermHeight == 0 {
			m.TermHeight = max(5, m.Height/3)
		}
		termWidth := m.Width - 2
		if termWidth < 1 {
			termWidth = 1
		}
		term, cmd := NewTerminal(termWidth, m.TermHeight, workDir)
		m.Terminal = term
		m.TermVisible = true
		m.Terminal.focused = true
		m.updatePanelSizes()

		// Execute the file in the terminal
		execCmd := fmt.Sprintf("%q\n", entry.Path)
		m.Terminal.ptyFile.Write([]byte(execCmd))
		m.Message = fmt.Sprintf("Executing: %s", entry.Name)

		return m, cmd
	}

	// Terminal exists - just execute the command
	m.TermVisible = true
	m.Terminal.focused = true
	m.updatePanelSizes()

	execCmd := fmt.Sprintf("%q\n", entry.Path)
	m.Terminal.ptyFile.Write([]byte(execCmd))
	m.Message = fmt.Sprintf("Executing: %s", entry.Name)

	return m, nil
}

func (m Model) handleUnpackArchive(entry FileEntry, panel *PanelModel) (tea.Model, tea.Cmd) {
	// Determine output directory name (archive name without extension)
	baseName := filepath.Base(entry.Path)
	var outputName string

	// Remove known archive extensions
	lower := strings.ToLower(baseName)
	foundExt := false
	for _, ext := range archiveExtensions {
		if strings.HasSuffix(lower, ext) {
			outputName = baseName[:len(baseName)-len(ext)]
			foundExt = true
			break
		}
	}

	if !foundExt {
		outputName = baseName
	}

	// Determine output path with numeric suffix if needed
	parentDir := filepath.Dir(entry.Path)
	outputPath := filepath.Join(parentDir, outputName)

	// Check if directory already exists and add numeric suffix
	suffix := 0
	finalOutputPath := outputPath
	for {
		if _, err := os.Stat(finalOutputPath); os.IsNotExist(err) {
			break
		}
		suffix++
		finalOutputPath = fmt.Sprintf("%s-%d", outputPath, suffix)
	}

	// Create output directory
	if err := os.MkdirAll(finalOutputPath, 0o755); err != nil {
		m.Message = fmt.Sprintf("Failed to create directory: %v", err)
		return m, nil
	}

	// Open and extract the archive
	state, err := openArchive(entry.Path)
	if err != nil {
		m.Message = fmt.Sprintf("Failed to open archive: %v", err)
		return m, nil
	}

	// Extract all entries to the output directory
	entries, err := listArchiveDir(state)
	if err != nil {
		m.Message = fmt.Sprintf("Failed to read archive: %v", err)
		return m, nil
	}

	// Collect all paths to extract (excluding "..")
	var paths []string
	for _, e := range entries {
		if e.Name != ".." {
			paths = append(paths, e.Path)
		}
	}

	if err := extractEntries(state.FS, paths, finalOutputPath, nil); err != nil {
		m.Message = fmt.Sprintf("Extraction error: %v", err)
		return m, nil
	}

	m.Message = fmt.Sprintf("Unpacked to: %s", filepath.Base(finalOutputPath))
	panel.Refresh()

	return m, nil
}

func (m Model) renderTerminal() string {
	innerWidth := m.Width - 2

	border := theme.TermInactiveBorder
	if m.Terminal.focused {
		border = theme.TermActiveBorder
	}

	var content string
	if m.Terminal.closed {
		content = "[ Shell exited. Press Ctrl+T to restart. ]"
	} else {
		content = m.Terminal.Render()
	}

	title := " " + theme.TermTitle.Render("terminal") + " "

	return border.
		Width(innerWidth).
		Render(title + "\n" + content)
}

func (m Model) View() string {
	if m.Width == 0 {
		return "Loading..."
	}

	// Panels are "active" only when terminal is not focused
	termFocused := m.Terminal != nil && m.Terminal.focused
	leftView := m.Left.Render(m.ActivePanel == 0 && !termFocused)
	rightView := m.Right.Render(m.ActivePanel == 1 && !termFocused)

	// Join panels horizontally
	panels := lipgloss.JoinHorizontal(lipgloss.Top, leftView, rightView)

	// Terminal panel (between file panels and context menu/status bar)
	if m.TermVisible && m.Terminal != nil {
		termView := m.renderTerminal()
		panels = lipgloss.JoinVertical(lipgloss.Left, panels, termView)
	}

	// Context menu (between panels/terminal and status bar)
	if m.ContextMenu.Open {
		contextMenuView := m.renderContextMenu()
		panels = lipgloss.JoinVertical(lipgloss.Left, panels, contextMenuView)
	}

	// Status bar or prompt
	var bottom string
	if m.Prompt.Kind != PromptNone {
		bottom = m.renderPrompt()
	} else {
		bottom = m.renderStatusBar()
	}

	view := lipgloss.JoinVertical(lipgloss.Left, panels, bottom)

	// Settings overlay
	if m.Settings.Open {
		view = m.Settings.Render(m.Width, m.Height)
	}

	return view
}

func (m Model) renderPrompt() string {
	// Render the message text
	msg := " " + m.Prompt.Message + "  "

	// Render selectable options
	opts := m.Prompt.options()
	sep := theme.Prompt.Render(" ")
	var optParts []string
	for i, opt := range opts {
		label := fmt.Sprintf(" (%c)%s ", opt[0], opt[1:])
		if i == m.Prompt.Cursor {
			optParts = append(optParts, theme.PromptOptionActive.Render(label))
		} else {
			optParts = append(optParts, theme.PromptOption.Render(label))
		}
	}
	optStr := strings.Join(optParts, sep)

	content := msg + optStr
	// Pad the rest with the prompt background
	return theme.Prompt.Width(m.Width).Render(content)
}

func (m Model) renderContextMenu() string {
	// Render label for the target file
	label := " " + m.ContextMenu.TargetFile.Name + ":  "

	// Render menu items horizontally
	var itemParts []string
	sep := theme.ContextMenuBar.Render(" ")
	for i, item := range m.ContextMenu.Items {
		itemLabel := fmt.Sprintf(" %s ", item.Label)
		if i == m.ContextMenu.Cursor {
			itemParts = append(itemParts, theme.ContextMenuItemActive.Render(itemLabel))
		} else {
			itemParts = append(itemParts, theme.ContextMenuItem.Render(itemLabel))
		}
	}
	itemStr := strings.Join(itemParts, sep)

	content := label + itemStr
	// Pad the rest with the context menu background
	return theme.ContextMenuBar.Width(m.Width).Render(content)
}

func (m Model) renderStatusBar() string {
	termFocused := m.Terminal != nil && m.Terminal.focused && !m.Terminal.closed

	// Left side: context info or message
	left := m.Message
	if left == "" {
		if termFocused {
			left = " terminal"
		} else {
			panel := m.activePanel()
			selCount := len(panel.Selected)
			if selCount > 0 {
				left = fmt.Sprintf(" %d selected (%s)", selCount, formatSize(panel.SelectedSize()))
			} else if panel.Cursor < len(panel.Entries) {
				entry := panel.Entries[panel.Cursor]
				if entry.IsDir {
					left = fmt.Sprintf(" %s/", entry.Name)
				} else {
					left = fmt.Sprintf(" %s  %s", entry.Name, formatSize(entry.Size))
				}
			}
		}
	} else {
		left = " " + left
	}

	// Right side: context-sensitive shortcuts
	var right string
	if termFocused {
		right = theme.StatusKey.Render("^T") + theme.StatusBar.Render(":Hide ") +
			theme.StatusKey.Render("^R") + theme.StatusBar.Render(":Sync dir ") +
			theme.StatusKey.Render("^\\") + theme.StatusBar.Render(":Kill ") +
			theme.StatusKey.Render("^↑") + theme.StatusBar.Render(":Grow ") +
			theme.StatusKey.Render("^↓") + theme.StatusBar.Render(":Shrink ")
	} else if m.activePanel().InArchive() {
		right = theme.StatusKey.Render("F5") + theme.StatusBar.Render(":Extract ") +
			theme.StatusKey.Render("^H") + theme.StatusBar.Render(":Hidden ") +
			theme.StatusKey.Render("F10") + theme.StatusBar.Render(":Actions ") +
			theme.StatusKey.Render("^T") + theme.StatusBar.Render(":Term ") +
			theme.StatusKey.Render("^C") + theme.StatusBar.Render(":Quit ")
	} else {
		right = theme.StatusKey.Render("F5") + theme.StatusBar.Render(":Cp ") +
			theme.StatusKey.Render("F6") + theme.StatusBar.Render(":Mv ") +
			theme.StatusKey.Render("Del") + theme.StatusBar.Render(":Rm ") +
			theme.StatusKey.Render("^H") + theme.StatusBar.Render(":Hidden ") +
			theme.StatusKey.Render("F10") + theme.StatusBar.Render(":Actions ") +
			theme.StatusKey.Render("^T") + theme.StatusBar.Render(":Term ") +
			theme.StatusKey.Render("^C") + theme.StatusBar.Render(":Quit ")
	}

	// Calculate padding — estimate visible length of right side
	rightLen := lipgloss.Width(right)
	leftAvail := m.Width - rightLen
	if leftAvail < 0 {
		leftAvail = 0
	}
	if len(left) > leftAvail {
		left = left[:leftAvail]
	}
	padding := strings.Repeat(" ", max(0, m.Width-lipgloss.Width(left)-rightLen))

	bar := left + padding + right
	return theme.StatusBar.Width(m.Width).Render(bar)
}
