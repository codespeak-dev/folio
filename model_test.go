package main

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// Helper function to create a test model
func createTestModel(t *testing.T, tempDir string) Model {
	t.Helper()
	m := NewModel(tempDir)
	m.Width = 100
	m.Height = 30
	m.updatePanelSizes()
	return m
}

// Helper function to simulate key press
func pressKey(m Model, key tea.KeyType) (Model, tea.Cmd) {
	msg := tea.KeyMsg{Type: key}
	model, cmd := m.Update(msg)
	return model.(Model), cmd
}

// Helper function to create a test file
func createFile(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("Failed to create file %s: %v", path, err)
	}
	f.Close()
	if err := os.Chmod(path, mode); err != nil {
		t.Fatalf("Failed to chmod file %s: %v", path, err)
	}
}

// Helper function to create a symlink
func createSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("Failed to create symlink %s -> %s: %v", link, target, err)
	}
}

// writeLoggerScript writes a shell script that logs $0 (the path it was
// invoked as) and $(pwd) (its working directory) to logPath, then exits.
// Returns the script path. Use this to observe what the production code
// actually executed and from where.
func writeLoggerScript(t *testing.T, scriptPath, logPath string) {
	t.Helper()
	content := fmt.Sprintf(`#!/bin/sh
{
  echo "argv0=$0"
  echo "pwd=$(pwd)"
} > %q
`, logPath)
	if err := os.WriteFile(scriptPath, []byte(content), 0755); err != nil {
		t.Fatalf("Failed to write logger script: %v", err)
	}
}

// drainTerminalPTY starts a goroutine that discards PTY output until the
// terminal is closed. Without this, the shell's stdout buffer fills up and
// the shell can't process input — the executed script never runs.
//
// Tests are in package main, so we can read the unexported ptyFile.
func drainTerminalPTY(t *testing.T, m Model) {
	t.Helper()
	if m.Terminal == nil || m.Terminal.ptyFile == nil {
		return
	}
	f := m.Terminal.ptyFile
	go func() {
		buf := make([]byte, 4096)
		for {
			if _, err := f.Read(buf); err != nil {
				return
			}
		}
	}()
}

// useShellSh forces SHELL=/bin/sh for the duration of a test so that PTY
// behavior is deterministic across machines (avoids zsh's verbose startup).
func useShellSh(t *testing.T) {
	t.Helper()
	t.Setenv("SHELL", "/bin/sh")
}

// waitForFile polls until path exists or timeout elapses.
// Returns the file contents on success, or fails the test on timeout.
func waitForFile(t *testing.T, path string, timeout time.Duration) []byte {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
			return data
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("Timed out after %v waiting for %s", timeout, path)
	return nil
}

// Helper function to create a test archive
func createTestArchive(t *testing.T, path string) {
	t.Helper()
	// Create a minimal zip file
	data := []byte{
		0x50, 0x4B, 0x05, 0x06, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatalf("Failed to create archive %s: %v", path, err)
	}
}

func Test_td_001_OpenContextMenuOnNonDirectoryWithF10(t *testing.T) {
	tempDir := t.TempDir()
	// Create an executable file so it has a context action
	testFile := filepath.Join(tempDir, "test.sh")
	createFile(t, testFile, 0755)

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	// Move cursor to the test file (skip "..")
	found := false
	for i, entry := range m.activePanel().Entries {
		if entry.Name == "test.sh" {
			m.activePanel().Cursor = i
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Could not find test file")
	}

	originalHeight := m.activePanel().Height
	cursorBefore := m.activePanel().Cursor

	// Press F10 to open context menu
	m, _ = pressKey(m, tea.KeyF10)

	// Check if context actions bar appeared
	if !m.ContextMenu.Open {
		t.Error("Context actions bar should be visible after pressing F10 on a non-directory file")
	}

	// Check if panel height was reduced
	if m.activePanel().Height >= originalHeight {
		t.Errorf("Panel height should be reduced. Original: %d, Current: %d", originalHeight, m.activePanel().Height)
	}

	// The selected file must remain within the visible viewport [Offset, Offset+Height).
	panel := m.activePanel()
	if panel.Cursor < panel.Offset || panel.Cursor >= panel.Offset+panel.Height {
		t.Errorf("Selected file should remain visible. Cursor=%d, Offset=%d, Height=%d",
			panel.Cursor, panel.Offset, panel.Height)
	}

	// The selected file should be centered: cursor position within the viewport should be
	// near Height/2 (allow ±1 tolerance for odd/even heights and clamping near edges).
	if cursorBefore >= panel.Height/2 && cursorBefore < len(panel.Entries)-panel.Height/2 {
		// Only assert centering when the cursor isn't clamped against the top/bottom.
		positionInViewport := panel.Cursor - panel.Offset
		mid := panel.Height / 2
		if positionInViewport < mid-1 || positionInViewport > mid+1 {
			t.Errorf("Selected file should be centered in the reduced panel. "+
				"Position in viewport=%d, expected near %d (Height=%d)",
				positionInViewport, mid, panel.Height)
		}
	}
}

func Test_td_002_F10HasNoEffectOnDirectory(t *testing.T) {
	tempDir := t.TempDir()
	subDir := filepath.Join(tempDir, "subdir")
	if err := os.Mkdir(subDir, 0755); err != nil {
		t.Fatalf("Failed to create directory: %v", err)
	}

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	// Move cursor to the subdirectory
	found := false
	for i, entry := range m.activePanel().Entries {
		if entry.Name == "subdir" {
			m.activePanel().Cursor = i
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Could not find subdirectory in panel")
	}

	// Snapshot layout state before F10
	preHeight := m.activePanel().Height
	preOffset := m.activePanel().Offset
	preCursor := m.activePanel().Cursor

	// Press F10
	m, _ = pressKey(m, tea.KeyF10)

	// Context menu should NOT be open for directories
	if m.ContextMenu.Open {
		t.Error("Context menu should not open for directory entries")
	}

	// Panel layout must be unchanged.
	if got := m.activePanel().Height; got != preHeight {
		t.Errorf("Panel height should be unchanged on F10-over-directory. Was %d, now %d", preHeight, got)
	}
	if got := m.activePanel().Offset; got != preOffset {
		t.Errorf("Panel offset should be unchanged. Was %d, now %d", preOffset, got)
	}
	if got := m.activePanel().Cursor; got != preCursor {
		t.Errorf("Panel cursor should be unchanged. Was %d, now %d", preCursor, got)
	}
}

func Test_td_003_EscapeDismissesContextMenu(t *testing.T) {
	tempDir := t.TempDir()
	// Create an executable so it has a context action
	testFile := filepath.Join(tempDir, "test.sh")
	createFile(t, testFile, 0755)

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	// Find and select the test file
	found := false
	for i, entry := range m.activePanel().Entries {
		if entry.Name == "test.sh" {
			m.activePanel().Cursor = i
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Could not find test file")
	}

	preOpenHeight := m.activePanel().Height

	// Open context menu with F10
	m, _ = pressKey(m, tea.KeyF10)

	if !m.ContextMenu.Open {
		t.Fatal("Context menu should be open")
	}

	heightWhileOpen := m.activePanel().Height
	cursorPosition := m.activePanel().Cursor

	// Press Escape
	m, _ = pressKey(m, tea.KeyEscape)

	// Context menu should be closed
	if m.ContextMenu.Open {
		t.Error("Context menu should be closed after pressing Escape")
	}

	// Panel height should be restored to the *original* (pre-open) value — not just larger.
	if m.activePanel().Height != preOpenHeight {
		t.Errorf("Panel height should be restored to its previous size. Pre-open=%d, While open=%d, After close=%d",
			preOpenHeight, heightWhileOpen, m.activePanel().Height)
	}

	// Cursor should remain on same file
	if m.activePanel().Cursor != cursorPosition {
		t.Errorf("Cursor should remain on same file. Was: %d, Now: %d", cursorPosition, m.activePanel().Cursor)
	}
}

func Test_td_004_F10TogglesContextMenuClosed(t *testing.T) {
	tempDir := t.TempDir()
	// Create an executable so it has a context action
	testFile := filepath.Join(tempDir, "test.sh")
	createFile(t, testFile, 0755)

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	// Find and select the test file
	found := false
	for i, entry := range m.activePanel().Entries {
		if entry.Name == "test.sh" {
			m.activePanel().Cursor = i
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Could not find test file")
	}

	preOpenHeight := m.activePanel().Height

	// Open context menu with F10
	m, _ = pressKey(m, tea.KeyF10)

	if !m.ContextMenu.Open {
		t.Fatal("Context menu should be open")
	}

	// Press F10 again to close
	m, _ = pressKey(m, tea.KeyF10)

	// Context menu should be closed
	if m.ContextMenu.Open {
		t.Error("Context menu should be dismissed after pressing F10 again")
	}

	// Panel height should be restored exactly to its pre-open value.
	if m.activePanel().Height != preOpenHeight {
		t.Errorf("Panel height should be restored. Pre-open=%d, After toggle close=%d",
			preOpenHeight, m.activePanel().Height)
	}
}

func Test_td_005_ArrowKeysCycleContextMenuOptions(t *testing.T) {
	// Use a symlink to an executable so the menu has TWO actions
	// (ActionResolveSymlink + ActionExecute). A zip would only have one
	// (Unpack) and the cycling code path would never execute.
	tempDir := t.TempDir()
	targetExec := filepath.Join(tempDir, "target.sh")
	symlinkExec := filepath.Join(tempDir, "link.sh")
	createFile(t, targetExec, 0755)
	createSymlink(t, targetExec, symlinkExec)

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	// Find and select the symlink
	found := false
	for i, entry := range m.activePanel().Entries {
		if entry.Name == "link.sh" {
			m.activePanel().Cursor = i
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Could not find symlink in panel")
	}

	// Open context menu
	m, _ = pressKey(m, tea.KeyF10)

	if !m.ContextMenu.Open {
		t.Fatal("Context menu should be open")
	}

	if len(m.ContextMenu.Items) < 2 {
		t.Fatalf("Test fixture invariant violated: expected >=2 menu items, got %d", len(m.ContextMenu.Items))
	}

	panelCursor := m.activePanel().Cursor

	// Initial menu cursor is at 0.
	if m.ContextMenu.Cursor != 0 {
		t.Fatalf("Menu cursor should start at 0, got %d", m.ContextMenu.Cursor)
	}

	// Right arrow advances.
	m, _ = pressKey(m, tea.KeyRight)
	if m.ContextMenu.Cursor != 1 {
		t.Errorf("Right arrow should advance menu cursor to 1, got %d", m.ContextMenu.Cursor)
	}

	// Right arrow at the end clamps (does not wrap).
	atEnd := len(m.ContextMenu.Items) - 1
	for i := 0; i < len(m.ContextMenu.Items)+2 && m.ContextMenu.Cursor < atEnd; i++ {
		m, _ = pressKey(m, tea.KeyRight)
	}
	if m.ContextMenu.Cursor != atEnd {
		t.Fatalf("Right arrow should reach the end (%d) within bounded presses, got %d",
			atEnd, m.ContextMenu.Cursor)
	}
	m, _ = pressKey(m, tea.KeyRight)
	if m.ContextMenu.Cursor != atEnd {
		t.Errorf("Right arrow should clamp at end, expected %d, got %d", atEnd, m.ContextMenu.Cursor)
	}

	// Left arrow moves back.
	m, _ = pressKey(m, tea.KeyLeft)
	if m.ContextMenu.Cursor != atEnd-1 {
		t.Errorf("Left arrow should move cursor back to %d, got %d", atEnd-1, m.ContextMenu.Cursor)
	}

	// Left arrow at 0 clamps (does not wrap to end).
	for i := 0; i < len(m.ContextMenu.Items)+2 && m.ContextMenu.Cursor > 0; i++ {
		m, _ = pressKey(m, tea.KeyLeft)
	}
	if m.ContextMenu.Cursor != 0 {
		t.Fatalf("Left arrow should reach 0 within bounded presses, got %d", m.ContextMenu.Cursor)
	}
	m, _ = pressKey(m, tea.KeyLeft)
	if m.ContextMenu.Cursor != 0 {
		t.Errorf("Left arrow should clamp at 0, got %d", m.ContextMenu.Cursor)
	}

	// Panel cursor should never have moved.
	if m.activePanel().Cursor != panelCursor {
		t.Errorf("File panel cursor should not move when navigating context menu. Was %d, now %d",
			panelCursor, m.activePanel().Cursor)
	}
}

func Test_td_006_EnterActivatesHighlightedAction(t *testing.T) {
	tempDir := t.TempDir()
	// Create an archive so it has a context action
	archiveFile := filepath.Join(tempDir, "test.zip")
	createTestArchive(t, archiveFile)

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	// Find and select the archive file
	found := false
	for i, entry := range m.activePanel().Entries {
		if entry.Name == "test.zip" {
			m.activePanel().Cursor = i
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Could not find archive file")
	}

	preOpenHeight := m.activePanel().Height

	// Open context menu
	m, _ = pressKey(m, tea.KeyF10)

	if !m.ContextMenu.Open {
		t.Fatal("Context menu should be open")
	}

	// Press Enter to activate the highlighted action.
	// For an archive, the only action is Unpack — verify it actually ran
	// by checking the destination directory was created on disk.
	m, _ = pressKey(m, tea.KeyEnter)

	// Context menu should be dismissed
	if m.ContextMenu.Open {
		t.Error("Context menu should be dismissed after executing action")
	}

	// Panel height should be restored exactly to its pre-open value.
	if m.activePanel().Height != preOpenHeight {
		t.Errorf("Panel height should be restored. Pre-open=%d, After execute=%d",
			preOpenHeight, m.activePanel().Height)
	}

	// The action must have actually executed: for "test.zip" the unpack target is "test/".
	if _, err := os.Stat(filepath.Join(tempDir, "test")); os.IsNotExist(err) {
		t.Error("Enter should have triggered the highlighted action (unpack). 'test/' directory was not created.")
	}
}

func Test_td_007_SymlinkOffersNavigateToTargetAction(t *testing.T) {
	tempDir := t.TempDir()
	targetFile := filepath.Join(tempDir, "target.txt")
	symlinkFile := filepath.Join(tempDir, "link.txt")

	createFile(t, targetFile, 0644)
	createSymlink(t, targetFile, symlinkFile)

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	// Find and select the symlink
	found := false
	for i, entry := range m.activePanel().Entries {
		if entry.Name == "link.txt" {
			m.activePanel().Cursor = i
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Could not find symlink in panel")
	}

	// Open context menu
	m, _ = pressKey(m, tea.KeyF10)

	if !m.ContextMenu.Open {
		t.Fatal("Context menu should be open for symlink")
	}

	// Check if navigate-to-target action is present
	hasResolveAction := false
	for _, item := range m.ContextMenu.Items {
		if item.Action == ActionResolveSymlink {
			hasResolveAction = true
			break
		}
	}

	if !hasResolveAction {
		t.Error("Context menu should offer navigate-to-target action for symlink")
	}
}

func Test_td_008_NavigateToSymlinkTargetDirectory(t *testing.T) {
	tempDir := t.TempDir()
	targetDir := filepath.Join(tempDir, "targetdir")
	symlinkDir := filepath.Join(tempDir, "linkdir")

	if err := os.Mkdir(targetDir, 0755); err != nil {
		t.Fatalf("Failed to create target directory: %v", err)
	}
	createSymlink(t, targetDir, symlinkDir)

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	// Find and select the symlink
	found := false
	for i, entry := range m.activePanel().Entries {
		if entry.Name == "linkdir" {
			m.activePanel().Cursor = i
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Could not find symlink in panel")
	}

	preOpenHeight := m.activePanel().Height

	// Open context menu
	m, _ = pressKey(m, tea.KeyF10)

	if !m.ContextMenu.Open {
		t.Fatal("Context menu should be open")
	}

	// Find and activate the resolve action
	for i, item := range m.ContextMenu.Items {
		if item.Action == ActionResolveSymlink {
			m.ContextMenu.Cursor = i
			break
		}
	}

	// Press Enter to navigate to target
	m, _ = pressKey(m, tea.KeyEnter)

	// Context menu should be dismissed
	if m.ContextMenu.Open {
		t.Error("Context menu should be dismissed")
	}

	// Panel height should be restored to its pre-open value.
	if m.activePanel().Height != preOpenHeight {
		t.Errorf("Panel height should be restored. Pre-open=%d, After=%d",
			preOpenHeight, m.activePanel().Height)
	}

	// Panel should have navigated to target directory
	// Use EvalSymlinks to compare paths (handles /tmp vs /private/tmp on macOS)
	expectedPath, _ := filepath.EvalSymlinks(targetDir)
	actualPath, _ := filepath.EvalSymlinks(m.activePanel().Path)
	if actualPath != expectedPath {
		t.Errorf("Should navigate to target directory. Expected: %s, Got: %s", expectedPath, actualPath)
	}
}

func Test_td_009_NavigateToSymlinkTargetFile(t *testing.T) {
	tempDir := t.TempDir()
	subDir := filepath.Join(tempDir, "subdir")
	if err := os.Mkdir(subDir, 0755); err != nil {
		t.Fatalf("Failed to create subdirectory: %v", err)
	}

	targetFile := filepath.Join(subDir, "target.txt")
	symlinkFile := filepath.Join(tempDir, "link.txt")

	createFile(t, targetFile, 0644)
	createSymlink(t, targetFile, symlinkFile)

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	// Find and select the symlink
	found := false
	for i, entry := range m.activePanel().Entries {
		if entry.Name == "link.txt" {
			m.activePanel().Cursor = i
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Could not find symlink in panel")
	}

	// Open context menu
	m, _ = pressKey(m, tea.KeyF10)

	if !m.ContextMenu.Open {
		t.Fatal("Context menu should be open")
	}

	// Find and activate the resolve action
	for i, item := range m.ContextMenu.Items {
		if item.Action == ActionResolveSymlink {
			m.ContextMenu.Cursor = i
			break
		}
	}

	// Press Enter to navigate to target
	m, _ = pressKey(m, tea.KeyEnter)

	// Context menu should be dismissed
	if m.ContextMenu.Open {
		t.Error("Context menu should be dismissed")
	}

	// Panel should have navigated to containing directory
	// Use EvalSymlinks to compare paths (handles /tmp vs /private/tmp on macOS)
	expectedPath, _ := filepath.EvalSymlinks(subDir)
	actualPath, _ := filepath.EvalSymlinks(m.activePanel().Path)
	if actualPath != expectedPath {
		t.Errorf("Should navigate to containing directory. Expected: %s, Got: %s", expectedPath, actualPath)
	}

	// Cursor should be on target file
	if m.activePanel().Cursor >= len(m.activePanel().Entries) {
		t.Fatal("Cursor is out of bounds")
	}
	currentEntry := m.activePanel().Entries[m.activePanel().Cursor]
	if currentEntry.Name != "target.txt" {
		t.Errorf("Cursor should be on target file. Expected: target.txt, Got: %s", currentEntry.Name)
	}
}

func Test_td_010_ExecutableOffersExecuteInTerminalAction(t *testing.T) {
	tempDir := t.TempDir()
	execFile := filepath.Join(tempDir, "test.sh")
	createFile(t, execFile, 0755)

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	// Find and select the executable
	found := false
	for i, entry := range m.activePanel().Entries {
		if entry.Name == "test.sh" {
			m.activePanel().Cursor = i
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Could not find executable in panel")
	}

	// Open context menu
	m, _ = pressKey(m, tea.KeyF10)

	if !m.ContextMenu.Open {
		t.Fatal("Context menu should be open for executable")
	}

	// Check if execute-in-terminal action is present
	hasExecuteAction := false
	for _, item := range m.ContextMenu.Items {
		if item.Action == ActionExecute {
			hasExecuteAction = true
			break
		}
	}

	if !hasExecuteAction {
		t.Error("Context menu should offer execute-in-terminal action for executable")
	}
}

func Test_td_011_SymlinkToExecutableOffersBothActions(t *testing.T) {
	tempDir := t.TempDir()
	targetExec := filepath.Join(tempDir, "target.sh")
	symlinkExec := filepath.Join(tempDir, "link.sh")

	createFile(t, targetExec, 0755)
	createSymlink(t, targetExec, symlinkExec)

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	// Find and select the symlink to executable
	found := false
	for i, entry := range m.activePanel().Entries {
		if entry.Name == "link.sh" {
			m.activePanel().Cursor = i
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Could not find symlink to executable in panel")
	}

	// Open context menu
	m, _ = pressKey(m, tea.KeyF10)

	if !m.ContextMenu.Open {
		t.Fatal("Context menu should be open")
	}

	// Check for both actions
	hasResolveAction := false
	hasExecuteAction := false
	for _, item := range m.ContextMenu.Items {
		if item.Action == ActionResolveSymlink {
			hasResolveAction = true
		}
		if item.Action == ActionExecute {
			hasExecuteAction = true
		}
	}

	if !hasResolveAction {
		t.Error("Context menu should offer navigate-to-target action")
	}
	if !hasExecuteAction {
		t.Error("Context menu should offer execute-in-terminal action")
	}
}

func Test_td_012_ExecuteInTerminalOpensTerminal(t *testing.T) {
	tempDir := t.TempDir()
	execFile := filepath.Join(tempDir, "test.sh")
	createFile(t, execFile, 0755)

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	// Find and select the executable
	found := false
	for i, entry := range m.activePanel().Entries {
		if entry.Name == "test.sh" {
			m.activePanel().Cursor = i
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Could not find executable in panel")
	}

	// Open context menu
	m, _ = pressKey(m, tea.KeyF10)

	if !m.ContextMenu.Open {
		t.Fatal("Context menu should be open")
	}

	// Find and select execute action
	for i, item := range m.ContextMenu.Items {
		if item.Action == ActionExecute {
			m.ContextMenu.Cursor = i
			break
		}
	}

	// Press Enter to execute
	m, _ = pressKey(m, tea.KeyEnter)

	// Context menu should be dismissed
	if m.ContextMenu.Open {
		t.Error("Context menu should be dismissed")
	}

	// Terminal should be visible
	if !m.TermVisible {
		t.Error("Terminal should be visible after executing file")
	}

	// Terminal should be focused
	if m.Terminal == nil {
		t.Fatal("Terminal should be initialized")
	}
	if !m.Terminal.focused {
		t.Error("Terminal should be focused after executing file")
	}
}

func Test_td_013_ExecuteSymlinkedExecutableRunsTarget(t *testing.T) {
	tempDir := t.TempDir()
	targetExec := filepath.Join(tempDir, "target.sh")
	symlinkExec := filepath.Join(tempDir, "link.sh")

	createFile(t, targetExec, 0755)
	createSymlink(t, targetExec, symlinkExec)

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	// Find and select the symlink to executable
	found := false
	for i, entry := range m.activePanel().Entries {
		if entry.Name == "link.sh" {
			m.activePanel().Cursor = i
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Could not find symlink in panel")
	}

	// Open context menu
	m, _ = pressKey(m, tea.KeyF10)

	// Find and select execute action
	for i, item := range m.ContextMenu.Items {
		if item.Action == ActionExecute {
			m.ContextMenu.Cursor = i
			break
		}
	}

	// Press Enter to execute
	m, _ = pressKey(m, tea.KeyEnter)

	// Terminal should be visible and focused
	if !m.TermVisible {
		t.Error("Terminal should be visible")
	}
	if m.Terminal == nil || !m.Terminal.focused {
		t.Error("Terminal should be focused")
	}
}

func Test_td_014_ArchiveOffersUnpackHereAction(t *testing.T) {
	tempDir := t.TempDir()
	archiveFile := filepath.Join(tempDir, "test.zip")
	createTestArchive(t, archiveFile)

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	// Find and select the archive
	found := false
	for i, entry := range m.activePanel().Entries {
		if entry.Name == "test.zip" {
			m.activePanel().Cursor = i
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Could not find archive in panel")
	}

	// Open context menu
	m, _ = pressKey(m, tea.KeyF10)

	if !m.ContextMenu.Open {
		t.Fatal("Context menu should be open for archive")
	}

	// Check if unpack-here action is present
	hasUnpackAction := false
	for _, item := range m.ContextMenu.Items {
		if item.Action == ActionUnpackArchive {
			hasUnpackAction = true
			break
		}
	}

	if !hasUnpackAction {
		t.Error("Context menu should offer unpack-here action for archive")
	}
}

func Test_td_015_UnpackArchiveCreatesNewDirectory(t *testing.T) {
	tempDir := t.TempDir()
	archiveFile := filepath.Join(tempDir, "baz.zip")
	createTestArchive(t, archiveFile)

	expectedDir := filepath.Join(tempDir, "baz")

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	// Find and select the archive
	found := false
	for i, entry := range m.activePanel().Entries {
		if entry.Name == "baz.zip" {
			m.activePanel().Cursor = i
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Could not find archive in panel")
	}

	// Open context menu
	m, _ = pressKey(m, tea.KeyF10)

	// Find and select unpack action
	for i, item := range m.ContextMenu.Items {
		if item.Action == ActionUnpackArchive {
			m.ContextMenu.Cursor = i
			break
		}
	}

	// Press Enter to unpack
	m, _ = pressKey(m, tea.KeyEnter)

	// Check if directory was created
	if _, err := os.Stat(expectedDir); os.IsNotExist(err) {
		t.Error("Archive should be unpacked to baz/ directory")
	}
}

func Test_td_016_UnpackWithNumericSuffixWhenDestExists(t *testing.T) {
	tempDir := t.TempDir()
	archiveFile := filepath.Join(tempDir, "baz.zip")
	createTestArchive(t, archiveFile)

	// Create existing directory
	existingDir := filepath.Join(tempDir, "baz")
	if err := os.Mkdir(existingDir, 0755); err != nil {
		t.Fatalf("Failed to create existing directory: %v", err)
	}

	expectedDir := filepath.Join(tempDir, "baz-1")

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	// Find and select the archive
	found := false
	for i, entry := range m.activePanel().Entries {
		if entry.Name == "baz.zip" {
			m.activePanel().Cursor = i
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Could not find archive in panel")
	}

	// Open context menu
	m, _ = pressKey(m, tea.KeyF10)

	// Find and select unpack action
	for i, item := range m.ContextMenu.Items {
		if item.Action == ActionUnpackArchive {
			m.ContextMenu.Cursor = i
			break
		}
	}

	// Press Enter to unpack
	m, _ = pressKey(m, tea.KeyEnter)

	// Check if directory with suffix was created
	if _, err := os.Stat(expectedDir); os.IsNotExist(err) {
		t.Error("Archive should be unpacked to baz-1/ directory when baz/ exists")
	}
}

func Test_td_017_NumericSuffixIncrementsCorrectly(t *testing.T) {
	tempDir := t.TempDir()
	archiveFile := filepath.Join(tempDir, "baz.zip")
	createTestArchive(t, archiveFile)

	// Create existing directories
	for _, dir := range []string{"baz", "baz-1", "baz-2"} {
		if err := os.Mkdir(filepath.Join(tempDir, dir), 0755); err != nil {
			t.Fatalf("Failed to create directory %s: %v", dir, err)
		}
	}

	expectedDir := filepath.Join(tempDir, "baz-3")

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	// Find and select the archive
	found := false
	for i, entry := range m.activePanel().Entries {
		if entry.Name == "baz.zip" {
			m.activePanel().Cursor = i
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Could not find archive in panel")
	}

	// Open context menu
	m, _ = pressKey(m, tea.KeyF10)

	// Find and select unpack action
	for i, item := range m.ContextMenu.Items {
		if item.Action == ActionUnpackArchive {
			m.ContextMenu.Cursor = i
			break
		}
	}

	// Press Enter to unpack
	m, _ = pressKey(m, tea.KeyEnter)

	// Check if directory with correct suffix was created
	if _, err := os.Stat(expectedDir); os.IsNotExist(err) {
		t.Error("Archive should be unpacked to baz-3/ directory when baz/, baz-1/, baz-2/ exist")
	}
}

func Test_td_018_UnpackStripsMultiPartExtensions(t *testing.T) {
	tempDir := t.TempDir()
	archiveFile := filepath.Join(tempDir, "baz.tar.gz")
	createTestArchive(t, archiveFile)

	expectedDir := filepath.Join(tempDir, "baz")

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	// Find and select the archive
	found := false
	for i, entry := range m.activePanel().Entries {
		if entry.Name == "baz.tar.gz" {
			m.activePanel().Cursor = i
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Could not find archive in panel")
	}

	// Open context menu
	m, _ = pressKey(m, tea.KeyF10)

	// Find and select unpack action
	for i, item := range m.ContextMenu.Items {
		if item.Action == ActionUnpackArchive {
			m.ContextMenu.Cursor = i
			break
		}
	}

	// Press Enter to unpack
	m, _ = pressKey(m, tea.KeyEnter)

	// Check if directory was created with both extensions stripped
	if _, err := os.Stat(expectedDir); os.IsNotExist(err) {
		t.Error("Archive baz.tar.gz should be unpacked to baz/ directory (both .tar and .gz stripped)")
	}
}

// ----------------------------------------------------------------------------
// Tests covering scenarios that were under-specified by the original suite.
// ----------------------------------------------------------------------------

// td_002 explicitly says "directory entry (including the .. entry)" — the
// original test only covers a regular subdirectory. This sibling test exercises
// the ".." pseudo-entry to make sure F10 is a no-op on it too.
func Test_td_002b_F10HasNoEffectOnDotDotEntry(t *testing.T) {
	parentDir := t.TempDir()
	startDir := filepath.Join(parentDir, "start")
	if err := os.Mkdir(startDir, 0755); err != nil {
		t.Fatalf("Failed to create start dir: %v", err)
	}

	m := createTestModel(t, startDir)
	m.activePanel().Refresh()

	// ".." should be entry 0 in a non-root directory.
	found := false
	for i, entry := range m.activePanel().Entries {
		if entry.Name == ".." {
			m.activePanel().Cursor = i
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Could not find '..' entry — fixture is wrong")
	}

	preHeight := m.activePanel().Height
	preOffset := m.activePanel().Offset
	preCursor := m.activePanel().Cursor

	m, _ = pressKey(m, tea.KeyF10)

	if m.ContextMenu.Open {
		t.Error("Context menu must not open when F10 is pressed on the '..' entry")
	}
	if m.activePanel().Height != preHeight {
		t.Errorf("Panel height should be unchanged. Was %d, now %d", preHeight, m.activePanel().Height)
	}
	if m.activePanel().Offset != preOffset || m.activePanel().Cursor != preCursor {
		t.Error("Panel layout (Offset/Cursor) must be unchanged when F10 is a no-op")
	}
}

// F10 on a plain file with no applicable actions (not symlink, not executable,
// not archive) must not open an empty context bar — none of the original
// scenarios covered this case explicitly, but opening an empty bar would
// violate "no actions available" code path in handleContextMenuOpen.
func Test_td_extra_F10OnPlainFileWithNoActionsDoesNothing(t *testing.T) {
	tempDir := t.TempDir()
	plainFile := filepath.Join(tempDir, "notes.txt")
	createFile(t, plainFile, 0644) // not executable, not symlink, not archive

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	found := false
	for i, entry := range m.activePanel().Entries {
		if entry.Name == "notes.txt" {
			m.activePanel().Cursor = i
			found = true
			break
		}
	}
	if !found {
		t.Fatal("Could not find plain file in panel")
	}

	preHeight := m.activePanel().Height

	m, _ = pressKey(m, tea.KeyF10)

	if m.ContextMenu.Open {
		t.Error("Context menu must not open when no actions are available for the file")
	}
	if m.activePanel().Height != preHeight {
		t.Errorf("Panel height must not change. Was %d, now %d", preHeight, m.activePanel().Height)
	}
}

// td_018 says "suffixed numerically if needed" but the original test only
// checks the no-conflict case. This sibling forces the numeric-suffix branch
// for a multi-part extension to ensure both .tar and .gz are stripped *before*
// the suffix is applied (i.e., destination becomes baz-1/, not baz.tar-1/).
func Test_td_018b_UnpackTarGzWithConflictAddsSuffix(t *testing.T) {
	tempDir := t.TempDir()
	archiveFile := filepath.Join(tempDir, "baz.tar.gz")
	createTestArchive(t, archiveFile)

	// Pre-create the bare-name directory so we force the suffix path.
	if err := os.Mkdir(filepath.Join(tempDir, "baz"), 0755); err != nil {
		t.Fatalf("Failed to pre-create baz/: %v", err)
	}

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	for i, entry := range m.activePanel().Entries {
		if entry.Name == "baz.tar.gz" {
			m.activePanel().Cursor = i
			break
		}
	}

	m, _ = pressKey(m, tea.KeyF10)
	for i, item := range m.ContextMenu.Items {
		if item.Action == ActionUnpackArchive {
			m.ContextMenu.Cursor = i
			break
		}
	}
	m, _ = pressKey(m, tea.KeyEnter)

	expectedDir := filepath.Join(tempDir, "baz-1")
	if _, err := os.Stat(expectedDir); os.IsNotExist(err) {
		t.Errorf("baz.tar.gz with existing baz/ should unpack to baz-1/, not baz/ or baz.tar-1/")
	}

	// Anti-test: must NOT have created baz.tar-1/ or anything with .tar in the name.
	bad := []string{"baz.tar", "baz.tar-1", "baz.tar.gz-1"}
	for _, name := range bad {
		if _, err := os.Stat(filepath.Join(tempDir, name)); err == nil {
			t.Errorf("Unexpected directory created: %s — multi-part extension was not fully stripped before suffixing", name)
		}
	}
}

// Dedicated centering test: with many entries and a cursor in the middle of
// the list, opening the context menu must center the cursor in the reduced
// viewport. td_001 cannot assert this because it uses only 2 entries.
func Test_td_001b_CenteringInReducedPanel(t *testing.T) {
	tempDir := t.TempDir()
	// Create enough files to allow centering (need len(entries) > Height).
	// Use executables so the menu has actions to show.
	const n = 30
	for i := 0; i < n; i++ {
		createFile(t, filepath.Join(tempDir, fmt.Sprintf("file_%02d.sh", i)), 0755)
	}

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	// Pick a cursor well into the middle so centering isn't clamped.
	target := "file_15.sh"
	found := false
	for i, entry := range m.activePanel().Entries {
		if entry.Name == target {
			m.activePanel().Cursor = i
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("Could not find %s", target)
	}

	m, _ = pressKey(m, tea.KeyF10)
	if !m.ContextMenu.Open {
		t.Fatal("Context menu should be open")
	}

	panel := m.activePanel()
	if len(panel.Entries) <= panel.Height {
		t.Fatalf("Test invariant: need more entries than viewport (entries=%d, height=%d)",
			len(panel.Entries), panel.Height)
	}

	// Cursor must be inside [Offset, Offset+Height).
	if panel.Cursor < panel.Offset || panel.Cursor >= panel.Offset+panel.Height {
		t.Fatalf("Cursor not visible. Cursor=%d, Offset=%d, Height=%d",
			panel.Cursor, panel.Offset, panel.Height)
	}

	// Cursor should sit near the middle of the visible viewport.
	positionInViewport := panel.Cursor - panel.Offset
	mid := panel.Height / 2
	if positionInViewport < mid-1 || positionInViewport > mid+1 {
		t.Errorf("Cursor should be centered in reduced panel viewport. "+
			"PositionInViewport=%d, expected near %d (Height=%d, Offset=%d, Cursor=%d)",
			positionInViewport, mid, panel.Height, panel.Offset, panel.Cursor)
	}
}

// td_012 says: "the executable is run inside the terminal in the active
// panel's current directory". The original test only checks TermVisible/
// focused. This version verifies the *observable* effects: the script
// actually ran, and it ran with pwd == active panel's directory.
func Test_td_012b_ExecuteRunsScriptWithPanelCwd(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("No /bin/sh available")
	}
	useShellSh(t)

	tempDir := t.TempDir()
	logPath := filepath.Join(tempDir, "exec.log")
	scriptPath := filepath.Join(tempDir, "logger.sh")
	writeLoggerScript(t, scriptPath, logPath)

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	for i, entry := range m.activePanel().Entries {
		if entry.Name == "logger.sh" {
			m.activePanel().Cursor = i
			break
		}
	}

	m, _ = pressKey(m, tea.KeyF10)
	for i, item := range m.ContextMenu.Items {
		if item.Action == ActionExecute {
			m.ContextMenu.Cursor = i
			break
		}
	}
	m, _ = pressKey(m, tea.KeyEnter)

	if !m.TermVisible {
		t.Fatal("Terminal should be visible after executing file")
	}
	if m.Terminal == nil || !m.Terminal.focused {
		t.Fatal("Terminal should be focused")
	}

	// Drain PTY output so the shell isn't stuck on a full output buffer.
	drainTerminalPTY(t, m)

	// Wait for the script's log file to appear.
	data := waitForFile(t, logPath, 5*time.Second)

	// Verify pwd == tempDir (the active panel's path).
	// On macOS, /tmp is a symlink to /private/tmp — resolve both sides.
	expectedCwd, _ := filepath.EvalSymlinks(tempDir)
	contents := string(data)
	t.Logf("Script log:\n%s", contents)

	if !containsLine(contents, "pwd="+expectedCwd) && !containsLine(contents, "pwd="+tempDir) {
		t.Errorf("Script should have run with pwd=%s (or %s). Got log:\n%s",
			tempDir, expectedCwd, contents)
	}

	// Sanity: argv0 should reference the script we created.
	if !containsLine(contents, "argv0="+scriptPath) &&
		!containsLine(contents, "argv0="+filepath.Join(expectedCwd, "logger.sh")) {
		t.Errorf("Script's $0 should be the executed script path. Got log:\n%s", contents)
	}
}

// td_013 says: "the resolved target executable is run inside the terminal"
// when executing a symlink. We can't easily distinguish "the symlink path
// was passed and the OS resolved it" from "the resolved path was passed"
// in terms of what got executed (both produce the same script output), but
// we *can* verify that:
//   1. The script body actually ran (i.e., the symlink wasn't ignored), and
//   2. The execution happened — terminal opened, focus moved.
// This is the strongest observable we can make without invasively
// instrumenting the production code.
func Test_td_013b_ExecuteSymlinkActuallyRunsTarget(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("No /bin/sh available")
	}
	useShellSh(t)

	tempDir := t.TempDir()
	logPath := filepath.Join(tempDir, "exec.log")
	targetScript := filepath.Join(tempDir, "target.sh")
	linkScript := filepath.Join(tempDir, "link.sh")

	writeLoggerScript(t, targetScript, logPath)
	createSymlink(t, targetScript, linkScript)

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	for i, entry := range m.activePanel().Entries {
		if entry.Name == "link.sh" {
			m.activePanel().Cursor = i
			break
		}
	}

	m, _ = pressKey(m, tea.KeyF10)
	for i, item := range m.ContextMenu.Items {
		if item.Action == ActionExecute {
			m.ContextMenu.Cursor = i
			break
		}
	}
	m, _ = pressKey(m, tea.KeyEnter)

	if !m.TermVisible || m.Terminal == nil || !m.Terminal.focused {
		t.Fatal("Terminal should be visible and focused")
	}

	drainTerminalPTY(t, m)

	// The script's body must have actually run via the symlink.
	data := waitForFile(t, logPath, 5*time.Second)
	contents := string(data)
	t.Logf("Symlink-exec log (argv0 reveals whether symlink or target path was used):\n%s",
		contents)

	// At minimum the script body executed (a pwd= line was written).
	if !hasLineWithPrefix(contents, "pwd=") {
		t.Errorf("Script body did not execute via symlink. Log:\n%s", contents)
	}

	// Surface what path the implementation used to invoke the script.
	// The spec ("the resolved target executable is run") is ambiguous about
	// whether $0 should be the symlink or the resolved target. Currently the
	// production code passes entry.Path (the symlink). We document the
	// observed behavior here so that future changes are noticed.
	resolvedTarget, _ := filepath.EvalSymlinks(linkScript)
	switch {
	case hasLineWithPrefix(contents, "argv0="+linkScript):
		t.Logf("Behavior: shell received the SYMLINK path (%s). "+
			"If the spec requires the resolved target, this is a bug.", linkScript)
	case hasLineWithPrefix(contents, "argv0="+resolvedTarget):
		t.Logf("Behavior: shell received the RESOLVED target path (%s).", resolvedTarget)
	default:
		t.Errorf("argv0 was neither the symlink nor the resolved target. Log:\n%s", contents)
	}
}

func hasLineWithPrefix(s, prefix string) bool {
	for _, l := range splitLines(s) {
		if len(l) >= len(prefix) && l[:len(prefix)] == prefix {
			return true
		}
	}
	return false
}

// td_001 says: "a horizontal context actions bar appears between the file
// panels and the status bar". The original test only checks ContextMenu.Open,
// never the rendered layout. This test renders View() and verifies row order:
// panels row N, context bar row M > N, status bar row K > M.
func Test_td_001c_ContextBarRendersBetweenPanelsAndStatusBar(t *testing.T) {
	tempDir := t.TempDir()
	execFile := filepath.Join(tempDir, "test.sh")
	createFile(t, execFile, 0755)

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	for i, entry := range m.activePanel().Entries {
		if entry.Name == "test.sh" {
			m.activePanel().Cursor = i
			break
		}
	}

	m, _ = pressKey(m, tea.KeyF10)
	if !m.ContextMenu.Open {
		t.Fatal("Context menu should be open")
	}

	// Render the view and strip ANSI escape codes so we can index by row.
	view := ansi.Strip(m.View())
	lines := strings.Split(view, "\n")

	// Find row indices of three landmarks:
	//   - a panel row (contains "test.sh" — the filename rendered inside the panel)
	//   - the context bar row (contains the per-file label "test.sh:" prefix
	//     and the menu action label "Execute in terminal")
	//   - the status bar row (contains "F10:Actions" — a status-bar-only label)
	panelRow, contextRow, statusRow := -1, -1, -1
	for i, line := range lines {
		// Look for the menu action label, which only appears in the context bar.
		if contextRow == -1 && strings.Contains(line, "Execute in terminal") {
			contextRow = i
		}
		// "F10:Actions" only appears in the status bar.
		if statusRow == -1 && strings.Contains(line, "F10") && strings.Contains(line, "Actions") {
			statusRow = i
		}
	}
	// Find the LAST occurrence of the filename in panel rows (above the
	// context bar). The filename also appears in the context bar label
	// ("test.sh:"), so we restrict the search to rows above contextRow.
	for i := 0; i < contextRow; i++ {
		if strings.Contains(lines[i], "test.sh") {
			panelRow = i
		}
	}

	t.Logf("Rendered view (%d rows):\n%s", len(lines), view)

	if panelRow == -1 {
		t.Fatal("Could not locate panel row containing 'test.sh' above the context bar")
	}
	if contextRow == -1 {
		t.Fatal("Could not locate context bar row containing 'Execute in terminal'")
	}
	if statusRow == -1 {
		t.Fatal("Could not locate status bar row containing 'F10' and 'Actions'")
	}

	if !(panelRow < contextRow && contextRow < statusRow) {
		t.Errorf("Context bar must render BETWEEN panels and status bar. "+
			"Got panelRow=%d, contextRow=%d, statusRow=%d", panelRow, contextRow, statusRow)
	}
}

// containsLine reports whether s contains line as a complete line.
func containsLine(s, line string) bool {
	for _, l := range splitLines(s) {
		if l == line {
			return true
		}
	}
	return false
}

func splitLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

// createTestArchiveWithFile writes a valid non-empty zip containing one file
// with the given name and content. Used by tests that need to verify the
// archive contents are actually extracted to disk, not just that the
// destination directory is created.
func createTestArchiveWithFile(t *testing.T, path, fileInside, content string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("Failed to create archive file %s: %v", path, err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	fw, err := zw.Create(fileInside)
	if err != nil {
		t.Fatalf("Failed to create entry %s in zip: %v", fileInside, err)
	}
	if _, err := fw.Write([]byte(content)); err != nil {
		t.Fatalf("Failed to write entry content: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("Failed to finalize zip: %v", err)
	}
}

// td_015 only verifies that the destination directory exists, not that the
// archive's contents were actually copied into it (its fixture is an empty
// zip, so there is nothing to extract). This test uses a real zip containing
// a known file and asserts the file ends up at the expected path with the
// expected bytes — catching a regression where Unpack creates the destination
// directory but skips the extraction step.
func Test_td_015b_UnpackArchiveActuallyExtractsContent(t *testing.T) {
	tempDir := t.TempDir()
	archiveFile := filepath.Join(tempDir, "baz.zip")
	const innerName = "hello.txt"
	const innerContent = "hello world"
	createTestArchiveWithFile(t, archiveFile, innerName, innerContent)

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	for i, entry := range m.activePanel().Entries {
		if entry.Name == "baz.zip" {
			m.activePanel().Cursor = i
			break
		}
	}

	m, _ = pressKey(m, tea.KeyF10)
	for i, item := range m.ContextMenu.Items {
		if item.Action == ActionUnpackArchive {
			m.ContextMenu.Cursor = i
			break
		}
	}
	m, _ = pressKey(m, tea.KeyEnter)

	extractedFile := filepath.Join(tempDir, "baz", innerName)
	data, err := os.ReadFile(extractedFile)
	if err != nil {
		t.Fatalf("Expected extracted file %s. Archive contents were not written. err=%v",
			extractedFile, err)
	}
	if string(data) != innerContent {
		t.Errorf("Extracted content mismatch. Got %q, want %q", string(data), innerContent)
	}
}

// td_006 cannot tell "Enter ran the highlighted item" from "Enter always ran
// items[0]" because its fixture has only one menu item. Two probes on a
// 2-item menu (symlink to executable) defeat every realistic constant /
// off-by-one / mirror index bug for the Enter selection logic.
//
// Fixture: a symlink in tempDir pointing to an executable inside tempDir/sub.
// The two menu items have mutually exclusive observable effects:
//   - items[0] = Resolve symlink   → panel.Path navigates to tempDir/sub
//   - items[1] = Execute terminal  → terminal spawns and gets focused;
//     panel.Path is unchanged
func Test_td_006c_EnterRunsItemAtCursorPosition(t *testing.T) {
	setup := func(t *testing.T) (Model, string) {
		t.Helper()
		tempDir := t.TempDir()
		subDir := filepath.Join(tempDir, "sub")
		if err := os.Mkdir(subDir, 0755); err != nil {
			t.Fatalf("Failed to create subdir: %v", err)
		}
		target := filepath.Join(subDir, "target.sh")
		link := filepath.Join(tempDir, "link.sh")
		createFile(t, target, 0755)
		createSymlink(t, target, link)

		m := createTestModel(t, tempDir)
		m.activePanel().Refresh()

		for i, e := range m.activePanel().Entries {
			if e.Name == "link.sh" {
				m.activePanel().Cursor = i
				break
			}
		}
		m, _ = pressKey(m, tea.KeyF10)
		if !m.ContextMenu.Open {
			t.Fatal("Context menu should be open for symlink-to-executable")
		}
		if len(m.ContextMenu.Items) != 2 {
			t.Fatalf("Fixture invariant: need exactly 2 menu items, got %d", len(m.ContextMenu.Items))
		}
		if m.ContextMenu.Items[0].Action != ActionResolveSymlink {
			t.Fatalf("Fixture invariant: items[0] must be ResolveSymlink, got %v",
				m.ContextMenu.Items[0].Action)
		}
		if m.ContextMenu.Items[1].Action != ActionExecute {
			t.Fatalf("Fixture invariant: items[1] must be Execute, got %v",
				m.ContextMenu.Items[1].Action)
		}
		return m, subDir
	}

	t.Run("cursor_0_runs_Resolve_not_Execute", func(t *testing.T) {
		m, subDir := setup(t)
		m.ContextMenu.Cursor = 0
		originalPath := m.activePanel().Path

		m, _ = pressKey(m, tea.KeyEnter)

		// Resolve fired: panel navigated to the symlink's target directory.
		expected, _ := filepath.EvalSymlinks(subDir)
		actual, _ := filepath.EvalSymlinks(m.activePanel().Path)
		if actual != expected {
			t.Errorf("Cursor at 0 should run ResolveSymlink (panel navigates). "+
				"Original=%s, Expected=%s, Got=%s", originalPath, expected, actual)
		}

		// Execute did NOT fire: terminal was never spawned.
		if m.TermVisible {
			t.Error("Cursor at 0 must not run Execute (terminal must not be visible)")
		}
		if m.Terminal != nil {
			t.Error("Cursor at 0 must not run Execute (no terminal should be spawned)")
		}
	})

	t.Run("cursor_1_runs_Execute_not_Resolve", func(t *testing.T) {
		m, _ := setup(t)
		m.ContextMenu.Cursor = 1
		originalPath := m.activePanel().Path

		m, _ = pressKey(m, tea.KeyEnter)

		// Execute fired: terminal is visible and focused.
		if !m.TermVisible {
			t.Error("Cursor at 1 should run Execute (terminal should be visible)")
		}
		if m.Terminal == nil || !m.Terminal.focused {
			t.Error("Cursor at 1 should run Execute (terminal should be focused)")
		}

		// Resolve did NOT fire: panel path is unchanged.
		if m.activePanel().Path != originalPath {
			t.Errorf("Cursor at 1 must not run ResolveSymlink (panel path must not change). "+
				"Was %s, Now %s", originalPath, m.activePanel().Path)
		}
	})
}

// td_009 places "target.txt" as the only file in the target directory, so its
// assertion "cursor entry is target.txt" cannot distinguish "found by name"
// from "happened to land at index 1". This sibling places target.txt among
// several other files at a non-trivial sorted position so any constant-index
// bug in the cursor-placement loop is caught.
func Test_td_009b_CursorLandsOnTargetInMultiFileDir(t *testing.T) {
	tempDir := t.TempDir()
	subDir := filepath.Join(tempDir, "subdir")
	if err := os.Mkdir(subDir, 0755); err != nil {
		t.Fatalf("Failed to create subdirectory: %v", err)
	}

	// Names chosen so target.txt sorts last among files. Combined with ".."
	// the entries become ["..", "alpha.txt", "beta.txt", "gamma.txt",
	// "omega.txt", "target.txt"] — target at index 5. Any "fixed index"
	// bug for indices 0..4 will land on a non-target entry.
	for _, name := range []string{"alpha.txt", "beta.txt", "gamma.txt", "omega.txt", "target.txt"} {
		createFile(t, filepath.Join(subDir, name), 0644)
	}

	symlinkFile := filepath.Join(tempDir, "link.txt")
	createSymlink(t, filepath.Join(subDir, "target.txt"), symlinkFile)

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	for i, e := range m.activePanel().Entries {
		if e.Name == "link.txt" {
			m.activePanel().Cursor = i
			break
		}
	}

	m, _ = pressKey(m, tea.KeyF10)
	for i, item := range m.ContextMenu.Items {
		if item.Action == ActionResolveSymlink {
			m.ContextMenu.Cursor = i
			break
		}
	}
	m, _ = pressKey(m, tea.KeyEnter)

	expectedPath, _ := filepath.EvalSymlinks(subDir)
	actualPath, _ := filepath.EvalSymlinks(m.activePanel().Path)
	if actualPath != expectedPath {
		t.Fatalf("Should navigate to containing directory. Expected: %s, Got: %s",
			expectedPath, actualPath)
	}

	panel := m.activePanel()
	if panel.Cursor >= len(panel.Entries) {
		t.Fatal("Cursor out of bounds")
	}
	landed := panel.Entries[panel.Cursor]
	if landed.Name != "target.txt" {
		names := make([]string, len(panel.Entries))
		for i, e := range panel.Entries {
			names[i] = e.Name
		}
		t.Errorf("Cursor should land on target.txt (by name), not at a fixed index. "+
			"Landed on %q at index %d. Entries: %v", landed.Name, panel.Cursor, names)
	}
}

// td_017 only exercises the contiguous-from-zero case: [baz, baz-1, baz-2] →
// baz-3. The spec ("Numeric suffix increments past existing suffixed
// directories") does not address gaps in the sequence. The current
// implementation fills the first available slot (baz exists, baz-1 missing →
// unpack to baz-1). This test pins that behavior so a future refactor that
// changes the policy (e.g., to "highest existing suffix + 1") fails loudly
// and forces a deliberate spec decision instead of silently changing
// user-visible output paths.
func Test_td_017b_NumericSuffixFillsGapInSequence(t *testing.T) {
	tempDir := t.TempDir()
	archiveFile := filepath.Join(tempDir, "baz.zip")
	createTestArchive(t, archiveFile)

	// Pre-create baz/ and baz-2/, leaving baz-1/ as a gap.
	for _, dir := range []string{"baz", "baz-2"} {
		if err := os.Mkdir(filepath.Join(tempDir, dir), 0755); err != nil {
			t.Fatalf("Failed to create %s: %v", dir, err)
		}
	}

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	for i, entry := range m.activePanel().Entries {
		if entry.Name == "baz.zip" {
			m.activePanel().Cursor = i
			break
		}
	}

	m, _ = pressKey(m, tea.KeyF10)
	for i, item := range m.ContextMenu.Items {
		if item.Action == ActionUnpackArchive {
			m.ContextMenu.Cursor = i
			break
		}
	}
	m, _ = pressKey(m, tea.KeyEnter)

	// Current behavior: gap is filled, so baz-1/ should be created.
	if _, err := os.Stat(filepath.Join(tempDir, "baz-1")); os.IsNotExist(err) {
		t.Errorf("Expected baz-1/ to be created (current impl fills the first gap). " +
			"If this is intentional, update the spec to clarify suffix policy.")
	}
	// And baz-3/ must NOT have been created (would indicate "max existing + 1").
	if _, err := os.Stat(filepath.Join(tempDir, "baz-3")); err == nil {
		t.Errorf("baz-3/ was created — implementation appears to use 'max existing + 1' " +
			"policy, contradicting the gap-filling behavior pinned by this test.")
	}
}

// td_012 only covers the *first* call to Execute, where the terminal is nil
// and gets spawned. The reuse branch in handleExecuteFile (terminal already
// exists → just re-focus and send the command) has no coverage. This test
// runs Execute twice against two different scripts and verifies that the
// second invocation:
//   - reuses the same *TerminalModel (no new terminal spawned),
//   - leaves the terminal visible and focused, and
//   - actually sends the second command (observable: a second log file is
//     written by the second script).
func Test_td_012c_ExecuteReusesExistingTerminal(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("No /bin/sh available")
	}
	useShellSh(t)

	tempDir := t.TempDir()
	scriptA := filepath.Join(tempDir, "logger_a.sh")
	scriptB := filepath.Join(tempDir, "logger_b.sh")
	logA := filepath.Join(tempDir, "log_a")
	logB := filepath.Join(tempDir, "log_b")
	writeLoggerScript(t, scriptA, logA)
	writeLoggerScript(t, scriptB, logB)

	m := createTestModel(t, tempDir)
	m.activePanel().Refresh()

	runExecute := func(t *testing.T, m Model, scriptName string) Model {
		t.Helper()
		for i, e := range m.activePanel().Entries {
			if e.Name == scriptName {
				m.activePanel().Cursor = i
				break
			}
		}
		m, _ = pressKey(m, tea.KeyF10)
		if !m.ContextMenu.Open {
			t.Fatalf("Context menu did not open for %s", scriptName)
		}
		for i, item := range m.ContextMenu.Items {
			if item.Action == ActionExecute {
				m.ContextMenu.Cursor = i
				break
			}
		}
		m, _ = pressKey(m, tea.KeyEnter)
		return m
	}

	// First execute: must spawn the terminal.
	m = runExecute(t, m, "logger_a.sh")
	if m.Terminal == nil {
		t.Fatal("First Execute should have spawned a terminal")
	}
	firstTerm := m.Terminal
	drainTerminalPTY(t, m)
	waitForFile(t, logA, 5*time.Second)

	// Simulate the user un-focusing the terminal so F10 routes to the model.
	// When terminal.focused is true, key events go straight to the PTY and
	// F10 would never reach handleContextMenuOpen.
	m.Terminal.focused = false

	// Second execute: must reuse the existing terminal.
	m = runExecute(t, m, "logger_b.sh")

	if m.Terminal == nil {
		t.Fatal("Second Execute must not nil-out the terminal")
	}
	if m.Terminal != firstTerm {
		t.Error("Second Execute should REUSE the existing terminal, not spawn a new one")
	}
	if !m.TermVisible {
		t.Error("Second Execute should make the terminal visible")
	}
	if !m.Terminal.focused {
		t.Error("Second Execute should re-focus the terminal")
	}

	// Observable proof that the second command was actually sent to the
	// reused terminal and executed by the shell.
	waitForFile(t, logB, 5*time.Second)
}
