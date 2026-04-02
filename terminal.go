package main

import (
	"os"
	"os/exec"

	tea "github.com/charmbracelet/bubbletea"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/vt"
	"github.com/creack/pty"
)

type TerminalModel struct {
	ptyFile *os.File
	cmd     *exec.Cmd
	vt      *vt.Emulator
	width   int
	height  int
	focused bool
	closed  bool
}

// Messages
type TermOutputMsg []byte
type TermClosedMsg struct{ Err error }

func NewTerminal(width, height int, workDir string) (*TerminalModel, tea.Cmd) {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}

	cmd := exec.Command(shell)
	cmd.Dir = workDir
	cmd.Env = append(os.Environ(), "TERM=xterm-256color")

	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{
		Rows: uint16(height),
		Cols: uint16(width),
	})
	if err != nil {
		// Return a closed terminal with error visible
		t := &TerminalModel{closed: true, width: width, height: height}
		return t, nil
	}

	emu := vt.NewEmulator(width, height)

	t := &TerminalModel{
		ptyFile: ptmx,
		cmd:     cmd,
		vt:      emu,
		width:   width,
		height:  height,
		focused: true,
	}

	return t, readPTY(ptmx)
}

func readPTY(f *os.File) tea.Cmd {
	return func() tea.Msg {
		buf := make([]byte, 4096)
		n, err := f.Read(buf)
		if err != nil {
			return TermClosedMsg{Err: err}
		}
		return TermOutputMsg(buf[:n])
	}
}

func (t *TerminalModel) Resize(width, height int) {
	if width < 1 || height < 1 {
		return
	}
	t.width = width
	t.height = height
	t.vt.Resize(width, height)
	if t.ptyFile != nil {
		pty.Setsize(t.ptyFile, &pty.Winsize{
			Rows: uint16(height),
			Cols: uint16(width),
		})
	}
}

func (t *TerminalModel) Render() string {
	return t.vt.Render()
}

func (t *TerminalModel) Close() {
	if t.cmd != nil && t.cmd.Process != nil {
		t.cmd.Process.Kill()
		t.cmd.Wait()
	}
	if t.ptyFile != nil {
		t.ptyFile.Close()
	}
	t.closed = true
}

// SendKey converts a bubbletea KeyMsg to a uv.KeyPressEvent and sends it
// through the emulator, which generates the correct escape sequences based
// on the current terminal mode (e.g., application cursor mode). The resulting
// bytes are then written to the PTY.
func (t *TerminalModel) SendKey(msg tea.KeyMsg) {
	key := teaKeyToUV(msg)
	t.vt.SendKey(key)
	// Drain emulator's input buffer and write to PTY
	buf := make([]byte, 256)
	for {
		n, err := t.vt.Read(buf)
		if n > 0 {
			t.ptyFile.Write(buf[:n])
		}
		if err != nil || n == 0 {
			break
		}
	}
}

// teaKeyToUV converts a bubbletea v1 KeyMsg to an ultraviolet KeyPressEvent.
func teaKeyToUV(msg tea.KeyMsg) uv.KeyPressEvent {
	var mod uv.KeyMod
	if msg.Alt {
		mod |= uv.ModAlt
	}

	switch msg.Type {
	case tea.KeyRunes:
		r := msg.Runes[0]
		return uv.KeyPressEvent{Code: r, Text: string(msg.Runes), Mod: mod}
	case tea.KeySpace:
		return uv.KeyPressEvent{Code: uv.KeySpace, Text: " ", Mod: mod}
	case tea.KeyEnter:
		return uv.KeyPressEvent{Code: uv.KeyEnter, Mod: mod}
	case tea.KeyBackspace:
		return uv.KeyPressEvent{Code: uv.KeyBackspace, Mod: mod}
	case tea.KeyTab:
		return uv.KeyPressEvent{Code: uv.KeyTab, Mod: mod}
	case tea.KeyEscape:
		return uv.KeyPressEvent{Code: uv.KeyEscape, Mod: mod}
	case tea.KeyUp:
		return uv.KeyPressEvent{Code: uv.KeyUp, Mod: mod}
	case tea.KeyDown:
		return uv.KeyPressEvent{Code: uv.KeyDown, Mod: mod}
	case tea.KeyLeft:
		return uv.KeyPressEvent{Code: uv.KeyLeft, Mod: mod}
	case tea.KeyRight:
		return uv.KeyPressEvent{Code: uv.KeyRight, Mod: mod}
	case tea.KeyHome:
		return uv.KeyPressEvent{Code: uv.KeyHome, Mod: mod}
	case tea.KeyEnd:
		return uv.KeyPressEvent{Code: uv.KeyEnd, Mod: mod}
	case tea.KeyPgUp:
		return uv.KeyPressEvent{Code: uv.KeyPgUp, Mod: mod}
	case tea.KeyPgDown:
		return uv.KeyPressEvent{Code: uv.KeyPgDown, Mod: mod}
	case tea.KeyDelete:
		return uv.KeyPressEvent{Code: uv.KeyDelete, Mod: mod}
	case tea.KeyInsert:
		return uv.KeyPressEvent{Code: uv.KeyInsert, Mod: mod}
	case tea.KeyCtrlUp:
		return uv.KeyPressEvent{Code: uv.KeyUp, Mod: mod | uv.ModCtrl}
	case tea.KeyCtrlDown:
		return uv.KeyPressEvent{Code: uv.KeyDown, Mod: mod | uv.ModCtrl}
	case tea.KeyCtrlLeft:
		return uv.KeyPressEvent{Code: uv.KeyLeft, Mod: mod | uv.ModCtrl}
	case tea.KeyCtrlRight:
		return uv.KeyPressEvent{Code: uv.KeyRight, Mod: mod | uv.ModCtrl}
	case tea.KeyCtrlHome:
		return uv.KeyPressEvent{Code: uv.KeyHome, Mod: mod | uv.ModCtrl}
	case tea.KeyCtrlEnd:
		return uv.KeyPressEvent{Code: uv.KeyEnd, Mod: mod | uv.ModCtrl}
	case tea.KeyCtrlPgUp:
		return uv.KeyPressEvent{Code: uv.KeyPgUp, Mod: mod | uv.ModCtrl}
	case tea.KeyCtrlPgDown:
		return uv.KeyPressEvent{Code: uv.KeyPgDown, Mod: mod | uv.ModCtrl}
	case tea.KeyShiftUp:
		return uv.KeyPressEvent{Code: uv.KeyUp, Mod: mod | uv.ModShift}
	case tea.KeyShiftDown:
		return uv.KeyPressEvent{Code: uv.KeyDown, Mod: mod | uv.ModShift}
	case tea.KeyShiftLeft:
		return uv.KeyPressEvent{Code: uv.KeyLeft, Mod: mod | uv.ModShift}
	case tea.KeyShiftRight:
		return uv.KeyPressEvent{Code: uv.KeyRight, Mod: mod | uv.ModShift}
	case tea.KeyShiftHome:
		return uv.KeyPressEvent{Code: uv.KeyHome, Mod: mod | uv.ModShift}
	case tea.KeyShiftEnd:
		return uv.KeyPressEvent{Code: uv.KeyEnd, Mod: mod | uv.ModShift}
	case tea.KeyCtrlShiftUp:
		return uv.KeyPressEvent{Code: uv.KeyUp, Mod: mod | uv.ModCtrl | uv.ModShift}
	case tea.KeyCtrlShiftDown:
		return uv.KeyPressEvent{Code: uv.KeyDown, Mod: mod | uv.ModCtrl | uv.ModShift}
	case tea.KeyCtrlShiftLeft:
		return uv.KeyPressEvent{Code: uv.KeyLeft, Mod: mod | uv.ModCtrl | uv.ModShift}
	case tea.KeyCtrlShiftRight:
		return uv.KeyPressEvent{Code: uv.KeyRight, Mod: mod | uv.ModCtrl | uv.ModShift}
	case tea.KeyShiftTab:
		return uv.KeyPressEvent{Code: uv.KeyTab, Mod: mod | uv.ModShift}
	case tea.KeyF1:
		return uv.KeyPressEvent{Code: uv.KeyF1, Mod: mod}
	case tea.KeyF2:
		return uv.KeyPressEvent{Code: uv.KeyF2, Mod: mod}
	case tea.KeyF3:
		return uv.KeyPressEvent{Code: uv.KeyF3, Mod: mod}
	case tea.KeyF4:
		return uv.KeyPressEvent{Code: uv.KeyF4, Mod: mod}
	case tea.KeyF5:
		return uv.KeyPressEvent{Code: uv.KeyF5, Mod: mod}
	case tea.KeyF6:
		return uv.KeyPressEvent{Code: uv.KeyF6, Mod: mod}
	case tea.KeyF7:
		return uv.KeyPressEvent{Code: uv.KeyF7, Mod: mod}
	case tea.KeyF8:
		return uv.KeyPressEvent{Code: uv.KeyF8, Mod: mod}
	case tea.KeyF9:
		return uv.KeyPressEvent{Code: uv.KeyF9, Mod: mod}
	case tea.KeyF10:
		return uv.KeyPressEvent{Code: uv.KeyF10, Mod: mod}
	case tea.KeyF11:
		return uv.KeyPressEvent{Code: uv.KeyF11, Mod: mod}
	case tea.KeyF12:
		return uv.KeyPressEvent{Code: uv.KeyF12, Mod: mod}
	}

	// Ctrl keys
	ctrlMap := map[tea.KeyType]rune{
		tea.KeyCtrlA: 'a', tea.KeyCtrlB: 'b', tea.KeyCtrlC: 'c',
		tea.KeyCtrlD: 'd', tea.KeyCtrlE: 'e', tea.KeyCtrlF: 'f',
		tea.KeyCtrlG: 'g', tea.KeyCtrlH: 'h', tea.KeyCtrlK: 'k',
		tea.KeyCtrlL: 'l', tea.KeyCtrlN: 'n', tea.KeyCtrlO: 'o',
		tea.KeyCtrlP: 'p', tea.KeyCtrlQ: 'q', tea.KeyCtrlR: 'r',
		tea.KeyCtrlS: 's', tea.KeyCtrlT: 't', tea.KeyCtrlU: 'u',
		tea.KeyCtrlV: 'v', tea.KeyCtrlW: 'w', tea.KeyCtrlX: 'x',
		tea.KeyCtrlY: 'y', tea.KeyCtrlZ: 'z',
		tea.KeyCtrlBackslash: '\\', tea.KeyCtrlCloseBracket: ']',
		tea.KeyCtrlCaret: '^', tea.KeyCtrlUnderscore: '_',
	}
	if r, ok := ctrlMap[msg.Type]; ok {
		return uv.KeyPressEvent{Code: r, Mod: mod | uv.ModCtrl}
	}

	// Fallback
	s := msg.String()
	if len(s) > 0 {
		return uv.KeyPressEvent{Code: rune(s[0]), Text: s, Mod: mod}
	}
	return uv.KeyPressEvent{}
}
