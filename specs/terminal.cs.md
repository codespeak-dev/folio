# Terminal Panel

The application includes an embedded terminal panel that runs a real shell inside the file manager UI.

## Overview

- The terminal is a toggleable panel, shown at the bottom of the screen (toggled via Ctrl+T).
- When opened, the terminal's working directory syncs to the active file panel's directory.
- The terminal auto-focuses when opened.
- The panel is resizable (Ctrl+Up / Ctrl+Down to grow/shrink).
- Ctrl+T hides the terminal.
- Ctrl+R syncs the terminal's working directory to the currently open folder in the active panel.
- Ctrl+\ is an escape hatch to kill the terminal session.
- The status bar shows terminal-specific shortcuts when the terminal is focused.

## Implementation

`TerminalModel` holds:
- A PTY file handle (`ptyFile`) and a shell process (`cmd`).
- A virtual terminal emulator (`vt.SafeEmulator`) that maintains the rendered screen state.
- Width/height dimensions.
- Focus and closed state flags.
- Two mode flags tracked via emulator callbacks:
  - `appCursorKeys` (DECCKM): whether arrow keys should send SS3 (`\x1bOA`) vs CSI (`\x1b[A`) sequences.
  - `appKeypad` (DECNKM): whether the keypad is in application mode.

### Startup

`NewTerminal(width, height, workDir)` launches the shell (`$SHELL`, falling back to `/bin/sh`) in a PTY with `TERM=xterm-256color`, at the given working directory and size. If PTY creation fails, a closed (inert) model is returned.

A background goroutine continuously drains the emulator's internal response pipe and forwards responses back to the PTY. This is required because apps such as `vim` or `claude` send terminal queries (DA1, DA2, etc.) and the emulator generates responses; if no one reads them the pipe fills up and `emu.Write()` blocks, freezing the event loop.

Output from the PTY is read asynchronously via `tea.Cmd` (one read at a time); each chunk is delivered as a `TermOutputMsg`. On EOF or error, a `TermClosedMsg` is delivered.

### Resize

`Resize(width, height)` updates both the virtual emulator and the PTY's reported window size. Dimensions smaller than 1 are ignored.

### Rendering

`Render()` delegates to the virtual emulator, which produces the full terminal screen as a string.

### Key Input

`WriteKey(msg tea.KeyMsg)` converts a Bubble Tea key message to the correct raw byte sequence and writes it directly to the PTY (non-blocking). The conversion is mode-aware:

- Arrow keys respect DECCKM: SS3 sequences in application cursor mode, CSI sequences otherwise.
- Home/End similarly respect DECCKM.
- Modified arrows (Ctrl, Shift, Ctrl+Shift combinations) always use CSI sequences with modifier parameters.
- Function keys F1–F4 use SS3; F5–F12 use CSI tilde sequences.
- Ctrl+letter keys map to ASCII control codes 0x01–0x1a, plus Ctrl+\ → 0x1c.
- Alt combinations prepend an ESC byte.
- Printable characters and common keys (Enter → `\r`, Backspace → `0x7f`, Tab, Space, Escape) are passed through directly.

### Teardown

`Close()` kills the shell process, waits for it to exit, closes the PTY file, and closes the emulator (which unblocks the drain goroutine). Sets `closed = true`.

## Keyboard passthrough

When the terminal panel is focused, only the following keys are handled by the application itself rather than forwarded to the terminal process:
- Ctrl+T (toggle terminal visibility)
- Ctrl+\ (kill terminal session)
- Ctrl+Up / Ctrl+Down (resize terminal panel)

All other keypresses are forwarded to the shell.
