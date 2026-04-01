package main

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type Model struct {
	Left        PanelModel
	Right       PanelModel
	ActivePanel int // 0 = left, 1 = right
	Width       int
	Height      int
	Message     string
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
		switch msg.String() {
		case "q":
			return m, tea.Quit
		case "j":
			panel.CursorDown()
		case "k":
			panel.CursorUp()
		case "h":
			if len(panel.Entries) > 0 && panel.Entries[0].Name == ".." {
				panel.GoToParent()
			}
		case "l":
			if panel.Cursor < len(panel.Entries) {
				entry := panel.Entries[panel.Cursor]
				if entry.IsDir {
					panel.NavigateTo(entry.Path)
				}
			}
		case "c":
			return m.handleCopy()
		case "m":
			return m.handleMove()
		case "d":
			return m.handleDelete()
		}
		return m, nil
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
	if err := copyEntries(src, destDir); err != nil {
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
	if err := moveEntries(src, destDir); err != nil {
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
	if err := deleteEntries(paths); err != nil {
		m.Message = fmt.Sprintf("Delete error: %v", err)
	} else {
		m.Message = fmt.Sprintf("Deleted %d item(s)", len(paths))
		m.activePanel().ClearSelection()
	}
	m.Left.Refresh()
	m.Right.Refresh()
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

	// Status bar
	statusBar := m.renderStatusBar()

	return lipgloss.JoinVertical(lipgloss.Left, panels, statusBar)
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
		statusKeyStyle.Render("q") + statusBarStyle.Render(":Quit ")

	// Calculate padding
	rightLen := 42 // approximate rendered length of shortcuts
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
