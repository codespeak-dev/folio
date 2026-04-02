package main

import (
	"os"
	"os/exec"

	tea "github.com/charmbracelet/bubbletea"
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

// WriteKey converts a bubbletea KeyMsg to raw terminal bytes and writes
// them directly to the PTY. This is non-blocking — no emulator involvement
// for input, only for rendering output.
func (t *TerminalModel) WriteKey(msg tea.KeyMsg) {
	b := keyToBytes(msg)
	if b != nil && t.ptyFile != nil {
		t.ptyFile.Write(b)
	}
}

// keyToBytes converts a bubbletea KeyMsg to raw terminal escape sequences.
func keyToBytes(msg tea.KeyMsg) []byte {
	var prefix []byte
	if msg.Alt {
		prefix = []byte{0x1b}
	}

	switch msg.Type {
	case tea.KeyRunes:
		return append(prefix, []byte(string(msg.Runes))...)
	case tea.KeyEnter:
		return append(prefix, '\r')
	case tea.KeyBackspace:
		return append(prefix, 0x7f)
	case tea.KeyTab:
		return append(prefix, '\t')
	case tea.KeySpace:
		return append(prefix, ' ')
	case tea.KeyEscape:
		return append(prefix, 0x1b)

	// Arrow keys
	case tea.KeyUp:
		return append(prefix, []byte("\x1b[A")...)
	case tea.KeyDown:
		return append(prefix, []byte("\x1b[B")...)
	case tea.KeyRight:
		return append(prefix, []byte("\x1b[C")...)
	case tea.KeyLeft:
		return append(prefix, []byte("\x1b[D")...)

	// Navigation
	case tea.KeyHome:
		return append(prefix, []byte("\x1b[H")...)
	case tea.KeyEnd:
		return append(prefix, []byte("\x1b[F")...)
	case tea.KeyDelete:
		return append(prefix, []byte("\x1b[3~")...)
	case tea.KeyPgUp:
		return append(prefix, []byte("\x1b[5~")...)
	case tea.KeyPgDown:
		return append(prefix, []byte("\x1b[6~")...)
	case tea.KeyInsert:
		return append(prefix, []byte("\x1b[2~")...)

	// Ctrl+Arrow
	case tea.KeyCtrlUp:
		return append(prefix, []byte("\x1b[1;5A")...)
	case tea.KeyCtrlDown:
		return append(prefix, []byte("\x1b[1;5B")...)
	case tea.KeyCtrlRight:
		return append(prefix, []byte("\x1b[1;5C")...)
	case tea.KeyCtrlLeft:
		return append(prefix, []byte("\x1b[1;5D")...)

	// Shift+Arrow
	case tea.KeyShiftUp:
		return append(prefix, []byte("\x1b[1;2A")...)
	case tea.KeyShiftDown:
		return append(prefix, []byte("\x1b[1;2B")...)
	case tea.KeyShiftRight:
		return append(prefix, []byte("\x1b[1;2C")...)
	case tea.KeyShiftLeft:
		return append(prefix, []byte("\x1b[1;2D")...)

	// Ctrl+Shift+Arrow
	case tea.KeyCtrlShiftUp:
		return append(prefix, []byte("\x1b[1;6A")...)
	case tea.KeyCtrlShiftDown:
		return append(prefix, []byte("\x1b[1;6B")...)
	case tea.KeyCtrlShiftRight:
		return append(prefix, []byte("\x1b[1;6C")...)
	case tea.KeyCtrlShiftLeft:
		return append(prefix, []byte("\x1b[1;6D")...)

	case tea.KeyShiftTab:
		return append(prefix, []byte("\x1b[Z")...)

	// Function keys
	case tea.KeyF1:
		return append(prefix, []byte("\x1bOP")...)
	case tea.KeyF2:
		return append(prefix, []byte("\x1bOQ")...)
	case tea.KeyF3:
		return append(prefix, []byte("\x1bOR")...)
	case tea.KeyF4:
		return append(prefix, []byte("\x1bOS")...)
	case tea.KeyF5:
		return append(prefix, []byte("\x1b[15~")...)
	case tea.KeyF6:
		return append(prefix, []byte("\x1b[17~")...)
	case tea.KeyF7:
		return append(prefix, []byte("\x1b[18~")...)
	case tea.KeyF8:
		return append(prefix, []byte("\x1b[19~")...)
	case tea.KeyF9:
		return append(prefix, []byte("\x1b[20~")...)
	case tea.KeyF10:
		return append(prefix, []byte("\x1b[21~")...)
	case tea.KeyF11:
		return append(prefix, []byte("\x1b[23~")...)
	case tea.KeyF12:
		return append(prefix, []byte("\x1b[24~")...)
	}

	// Ctrl keys → ASCII control codes
	ctrlKeys := map[tea.KeyType]byte{
		tea.KeyCtrlA: 0x01, tea.KeyCtrlB: 0x02, tea.KeyCtrlC: 0x03,
		tea.KeyCtrlD: 0x04, tea.KeyCtrlE: 0x05, tea.KeyCtrlF: 0x06,
		tea.KeyCtrlG: 0x07, tea.KeyCtrlH: 0x08, tea.KeyCtrlK: 0x0b,
		tea.KeyCtrlL: 0x0c, tea.KeyCtrlN: 0x0e, tea.KeyCtrlO: 0x0f,
		tea.KeyCtrlP: 0x10, tea.KeyCtrlQ: 0x11, tea.KeyCtrlR: 0x12,
		tea.KeyCtrlS: 0x13, tea.KeyCtrlT: 0x14, tea.KeyCtrlU: 0x15,
		tea.KeyCtrlV: 0x16, tea.KeyCtrlW: 0x17, tea.KeyCtrlX: 0x18,
		tea.KeyCtrlY: 0x19, tea.KeyCtrlZ: 0x1a,
		tea.KeyCtrlBackslash: 0x1c,
	}
	if b, ok := ctrlKeys[msg.Type]; ok {
		return append(prefix, b)
	}

	return nil
}
