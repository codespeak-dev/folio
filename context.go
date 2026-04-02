package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ContextMenu is a popup with actions for the currently focused file.
type ContextMenu struct {
	Open    bool
	Cursor  int
	Actions []ContextAction
}

type ContextAction struct {
	Label  string
	Action func(m *Model) // executed when selected
}

// BuildContextActions returns available actions for the given entry.
func BuildContextActions(entry FileEntry, panel *PanelModel) []ContextAction {
	var actions []ContextAction

	if entry.Name == ".." {
		return nil
	}

	// Symlink: navigate to target
	if entry.IsSymlink {
		actions = append(actions, ContextAction{
			Label: "Follow symlink",
			Action: func(m *Model) {
				target, err := os.Readlink(entry.Path)
				if err != nil {
					m.Message = fmt.Sprintf("Cannot read symlink: %v", err)
					return
				}
				if !filepath.IsAbs(target) {
					target = filepath.Join(filepath.Dir(entry.Path), target)
				}
				target, _ = filepath.Abs(target)
				info, err := os.Stat(target)
				if err != nil {
					m.Message = fmt.Sprintf("Symlink target not found: %v", err)
					return
				}
				p := m.activePanel()
				if info.IsDir() {
					p.NavigateTo(target)
				} else {
					// Navigate to the directory containing the target
					p.NavigateTo(filepath.Dir(target))
				}
			},
		})
	}

	// Executable: run in terminal
	// Check actual executability — for symlinks, check the target
	if isExecutable(entry) {
		actions = append(actions, ContextAction{
			Label: "Run in terminal",
			Action: func(m *Model) {
				m.ensureTerminal()
				// Send the command to the terminal
				cmd := fmt.Sprintf("%s\n", entry.Path)
				m.Terminal.ptyFile.Write([]byte(cmd))
			},
		})
	}

	// Archive: unpack here
	if !panel.InArchive() && isArchive(entry.Path) {
		actions = append(actions, ContextAction{
			Label: "Unpack here",
			Action: func(m *Model) {
				destDir := filepath.Dir(entry.Path)
				destName := archiveBaseName(entry.Name)
				destPath := uniquePath(filepath.Join(destDir, destName))

				state, err := openArchive(entry.Path)
				if err != nil {
					m.Message = fmt.Sprintf("Cannot open archive: %v", err)
					return
				}

				if err := os.MkdirAll(destPath, 0o755); err != nil {
					m.Message = fmt.Sprintf("Cannot create directory: %v", err)
					return
				}

				// List root entries and extract all
				entries, err := listArchiveDir(state)
				if err != nil {
					m.Message = fmt.Sprintf("Cannot read archive: %v", err)
					return
				}

				var innerPaths []string
				for _, e := range entries {
					if e.Name != ".." {
						innerPaths = append(innerPaths, e.Path)
					}
				}

				if err := extractEntries(state.FS, innerPaths, destPath, nil); err != nil {
					m.Message = fmt.Sprintf("Unpack error: %v", err)
				} else {
					m.Message = fmt.Sprintf("Unpacked to %s", filepath.Base(destPath))
				}
				m.activePanel().Refresh()
			},
		})
	}

	return actions
}

// isExecutable checks if a file is executable, following symlinks.
func isExecutable(entry FileEntry) bool {
	path := entry.Path
	if entry.IsSymlink {
		target, err := filepath.EvalSymlinks(path)
		if err != nil {
			return false
		}
		path = target
	}
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return !info.IsDir() && info.Mode()&0o111 != 0
}

// archiveBaseName strips archive extensions to get the folder name.
func archiveBaseName(name string) string {
	lower := strings.ToLower(name)
	for _, ext := range archiveExtensions {
		if strings.HasSuffix(lower, ext) {
			return name[:len(name)-len(ext)]
		}
	}
	return name
}

// uniquePath returns path if it doesn't exist, otherwise path-1, path-2, etc.
func uniquePath(path string) string {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return path
	}
	for i := 1; ; i++ {
		candidate := fmt.Sprintf("%s-%d", path, i)
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}
	}
}

func (c *ContextMenu) CursorUp() {
	if c.Cursor > 0 {
		c.Cursor--
	}
}

func (c *ContextMenu) CursorDown() {
	if c.Cursor < len(c.Actions)-1 {
		c.Cursor++
	}
}

// RenderBar renders the context menu as a horizontal bar at full width.
func (c *ContextMenu) RenderBar(width int) string {
	if len(c.Actions) == 0 {
		return ""
	}

	innerWidth := width - 2 // border

	var lines []string
	for i, action := range c.Actions {
		label := "  " + action.Label
		if i == c.Cursor {
			lines = append(lines, theme.Cursor.Width(innerWidth).Render(label))
		} else {
			lines = append(lines, theme.File.Width(innerWidth).Render(label))
		}
	}

	content := strings.Join(lines, "\n")

	return theme.ActiveBorder.
		Width(innerWidth).
		Render(content)
}
