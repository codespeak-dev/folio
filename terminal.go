package main

import (
	"io"
	"os"
	"os/exec"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/vt"
	"github.com/creack/pty"
)

type TerminalModel struct {
	ptyFile *os.File
	cmd     *exec.Cmd
	vt      *vt.SafeEmulator
	width   int
	height  int
	focused bool
	closed  bool

	// Terminal mode state — tracked via emulator callbacks.
	// Callbacks fire synchronously inside emu.Write() on the event loop,
	// so no concurrency issues with keyToBytes reading them.
	appCursorKeys bool // DECCKM: arrows send \x1bOA vs \x1b[A
	appKeypad     bool // DECNKM: keypad sends application sequences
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
		t := &TerminalModel{closed: true, width: width, height: height}
		return t, nil
	}

	emu := vt.NewSafeEmulator(width, height)

	t := &TerminalModel{
		ptyFile: ptmx,
		cmd:     cmd,
		vt:      emu,
		width:   width,
		height:  height,
		focused: true,
	}

	// Track terminal mode changes so keyToBytes generates correct sequences.
	emu.Emulator.SetCallbacks(vt.Callbacks{
		EnableMode: func(mode ansi.Mode) {
			switch mode {
			case ansi.ModeCursorKeys:
				t.appCursorKeys = true
			case ansi.ModeNumericKeypad:
				t.appKeypad = true
			}
		},
		DisableMode: func(mode ansi.Mode) {
			switch mode {
			case ansi.ModeCursorKeys:
				t.appCursorKeys = false
			case ansi.ModeNumericKeypad:
				t.appKeypad = false
			}
		},
	})

	// Drain the emulator's response pipe in a background goroutine.
	// When apps (like claude, vim) send terminal queries (DA1, DA2, etc.),
	// the emulator generates responses during emu.Write(). Those responses
	// go to an internal io.Pipe. If nobody reads them, the pipe fills up
	// and emu.Write() blocks, freezing the event loop.
	// This goroutine reads those responses and forwards them to the PTY.
	go func() {
		buf := make([]byte, 1024)
		for {
			n, err := emu.Read(buf)
			if n > 0 {
				ptmx.Write(buf[:n])
			}
			if err != nil {
				return // pipe closed (emulator closed)
			}
		}
	}()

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
	if t.vt != nil {
		t.vt.Close() // closes the internal pipe, unblocks the drain goroutine
	}
	if t.cmd != nil && t.cmd.Process != nil {
		t.cmd.Process.Kill()
		t.cmd.Wait()
	}
	if t.ptyFile != nil {
		t.ptyFile.Close()
	}
	t.closed = true
}

// WriteKey converts a bubbletea KeyMsg to mode-aware terminal bytes and
// writes them directly to the PTY. Non-blocking.
func (t *TerminalModel) WriteKey(msg tea.KeyMsg) {
	b := t.keyToBytes(msg)
	if b != nil && t.ptyFile != nil {
		t.ptyFile.Write(b)
	}
}

// keyToBytes converts a bubbletea KeyMsg to raw terminal escape sequences,
// respecting the current terminal mode (e.g., application cursor keys).
func (t *TerminalModel) keyToBytes(msg tea.KeyMsg) []byte {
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

	// Arrow keys — mode-aware (DECCKM)
	case tea.KeyUp:
		return append(prefix, t.arrowSeq('A')...)
	case tea.KeyDown:
		return append(prefix, t.arrowSeq('B')...)
	case tea.KeyRight:
		return append(prefix, t.arrowSeq('C')...)
	case tea.KeyLeft:
		return append(prefix, t.arrowSeq('D')...)

	// Home/End — also affected by application mode
	case tea.KeyHome:
		if t.appCursorKeys {
			return append(prefix, []byte("\x1bOH")...)
		}
		return append(prefix, []byte("\x1b[H")...)
	case tea.KeyEnd:
		if t.appCursorKeys {
			return append(prefix, []byte("\x1bOF")...)
		}
		return append(prefix, []byte("\x1b[F")...)

	// Navigation (not affected by DECCKM)
	case tea.KeyDelete:
		return append(prefix, []byte("\x1b[3~")...)
	case tea.KeyPgUp:
		return append(prefix, []byte("\x1b[5~")...)
	case tea.KeyPgDown:
		return append(prefix, []byte("\x1b[6~")...)
	case tea.KeyInsert:
		return append(prefix, []byte("\x1b[2~")...)

	// Modified arrows (always CSI with modifier param)
	case tea.KeyCtrlUp:
		return append(prefix, []byte("\x1b[1;5A")...)
	case tea.KeyCtrlDown:
		return append(prefix, []byte("\x1b[1;5B")...)
	case tea.KeyCtrlRight:
		return append(prefix, []byte("\x1b[1;5C")...)
	case tea.KeyCtrlLeft:
		return append(prefix, []byte("\x1b[1;5D")...)
	case tea.KeyShiftUp:
		return append(prefix, []byte("\x1b[1;2A")...)
	case tea.KeyShiftDown:
		return append(prefix, []byte("\x1b[1;2B")...)
	case tea.KeyShiftRight:
		return append(prefix, []byte("\x1b[1;2C")...)
	case tea.KeyShiftLeft:
		return append(prefix, []byte("\x1b[1;2D")...)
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

// arrowSeq returns the correct escape sequence for an arrow key,
// depending on whether application cursor mode (DECCKM) is active.
func (t *TerminalModel) arrowSeq(dir byte) []byte {
	if t.appCursorKeys {
		return []byte{0x1b, 'O', dir} // SS3 format: \x1bOA
	}
	return []byte{0x1b, '[', dir} // CSI format: \x1b[A
}

// Ensure io.Closer is satisfied (used by drain goroutine check)
var _ io.Closer = (*vt.SafeEmulator)(nil)
