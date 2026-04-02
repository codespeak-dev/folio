package main

import (
	"fmt"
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

type Prompt struct {
	Kind    PromptKind
	Message string
	Sources []string // source paths for the operation
	DestDir string   // destination dir (copy/move)
	Clashes []string // clashing source paths
	Cursor  int      // currently highlighted option index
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
}

func NewModel(homePath string) Model {
	return Model{
		Left:  NewPanel(homePath),
		Right: NewPanel(homePath),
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

	case tea.KeyMsg:
		// Prompt mode intercepts all keys
		if m.Prompt.Kind != PromptNone {
			return m.handlePromptKey(msg)
		}
		m.Message = "" // clear message on any key
		return m.handleKey(msg)
	}
	return m, nil
}

func (m *Model) updatePanelSizes() {
	// Each panel gets half the width minus the divider
	panelWidth := m.Width / 2
	// Height minus status bar (1 line) and some padding
	panelHeight := m.Height - 5 // border top/bottom + title line + status bar
	if panelHeight < 3 {
		panelHeight = 3
	}

	m.Left.Width = panelWidth
	m.Left.Height = panelHeight
	m.Right.Width = m.Width - panelWidth
	m.Right.Height = panelHeight
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	panel := m.activePanel()

	// When search is active, most keys go to the search handler
	if panel.SearchActive() {
		return m.handleSearchKey(msg)
	}

	switch msg.Type {
	case tea.KeyCtrlC:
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
			if entry.IsDir {
				panel.NavigateTo(entry.Path)
			}
		}
		return m, nil

	case tea.KeyBackspace:
		if len(panel.Entries) > 0 && panel.Entries[0].Name == ".." {
			panel.GoToParent()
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
		// Confirm search and exit search mode
		panel.SearchCancel()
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
	src := m.activePanel().SelectedPaths()
	if len(src) == 0 {
		m.Message = "Nothing to copy"
		return m, nil
	}
	destDir := m.inactivePanel().Path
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
		m.activePanel().ClearSelection()
	}
	m.Left.Refresh()
	m.Right.Refresh()
	return m, nil
}

func (m Model) handleMove() (tea.Model, tea.Cmd) {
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
			if err := copyEntries(m.Prompt.Sources, m.Prompt.DestDir, skipSet); err != nil {
				m.Message = fmt.Sprintf("Copy error: %v", err)
			} else {
				m.Message = fmt.Sprintf("Copied %d item(s), skipped %d", copied, len(m.Prompt.Clashes))
				m.activePanel().ClearSelection()
			}
			m.Left.Refresh()
			m.Right.Refresh()
		case 1: // Overwrite
			if err := copyEntries(m.Prompt.Sources, m.Prompt.DestDir, nil); err != nil {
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

func (m Model) View() string {
	if m.Width == 0 {
		return "Loading..."
	}

	// Render panels
	leftView := m.Left.Render(m.ActivePanel == 0)
	rightView := m.Right.Render(m.ActivePanel == 1)

	// Join panels horizontally
	panels := lipgloss.JoinHorizontal(lipgloss.Top, leftView, rightView)

	// Status bar or prompt
	var bottom string
	if m.Prompt.Kind != PromptNone {
		bottom = m.renderPrompt()
	} else {
		bottom = m.renderStatusBar()
	}

	return lipgloss.JoinVertical(lipgloss.Left, panels, bottom)
}

func (m Model) renderPrompt() string {
	// Render the message text
	msg := " " + m.Prompt.Message + "  "

	// Render selectable options
	opts := m.Prompt.options()
	sep := promptStyle.Render(" ")
	var optParts []string
	for i, opt := range opts {
		label := fmt.Sprintf(" (%c)%s ", opt[0], opt[1:])
		if i == m.Prompt.Cursor {
			optParts = append(optParts, promptOptionActiveStyle.Render(label))
		} else {
			optParts = append(optParts, promptOptionStyle.Render(label))
		}
	}
	optStr := strings.Join(optParts, sep)

	content := msg + optStr
	// Pad the rest with the prompt background
	return promptStyle.Width(m.Width).Render(content)
}

func (m Model) renderStatusBar() string {
	panel := m.activePanel()

	// Left side: selection info or message
	left := m.Message
	if left == "" {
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
	} else {
		left = " " + left
	}

	// Right side: shortcuts hint
	right := statusKeyStyle.Render("F5") + statusBarStyle.Render(":Cp ") +
		statusKeyStyle.Render("F6") + statusBarStyle.Render(":Mv ") +
		statusKeyStyle.Render("Del") + statusBarStyle.Render(":Rm ") +
		statusKeyStyle.Render("Tab") + statusBarStyle.Render(":Switch ") +
		statusKeyStyle.Render("^C") + statusBarStyle.Render(":Quit ")

	// Calculate padding
	rightLen := 43 // approximate rendered length of shortcuts
	leftAvail := m.Width - rightLen
	if leftAvail < 0 {
		leftAvail = 0
	}
	if len(left) > leftAvail {
		left = left[:leftAvail]
	}
	padding := strings.Repeat(" ", max(0, m.Width-len(left)-rightLen))

	bar := left + padding + right
	return statusBarStyle.Width(m.Width).Render(bar)
}
