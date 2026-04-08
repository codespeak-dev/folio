---
import specs/file-ops.cs.md
import specs/terminal.cs.md
import specs/presentation.cs.md
---
# Core Model, Panels, Context Menu, and Settings

This subsystem is the central TUI application state and the main interactive components of Folio, a two-panel terminal file manager.

---

## Application Model (`Model`)

The root application state. Holds:
- Two file panels (`Left`, `Right`), one of which is active at a time
- Active panel index (0 = left, 1 = right)
- Terminal dimensions (width, height)
- A transient status message string
- A `Prompt` for destructive-operation confirmations
- A `SettingsMenu` modal
- A `ContextMenu` for per-file actions
- An optional `TerminalModel` (nil until first Ctrl+T), with visibility flag and a configurable height in rows

Both panels start at the same initial path (home directory).

### Input routing

Key events are dispatched in strict priority order:
1. **Prompt open** — all keys go to the prompt handler
2. **Context menu open** — all keys go to the context menu handler
3. **Settings menu open** — all keys go to the settings handler
4. **Terminal focused** — only `Ctrl+T`, `Ctrl+\`, `Ctrl+R`, `Ctrl+↑`, `Ctrl+↓` are intercepted; everything else is forwarded raw to the PTY
5. **Normal panel mode** — full panel key handling, with a sub-mode for active prefix search

### Panel key bindings (normal mode)

| Key             | Action                                                |
|-----------------|-------------------------------------------------------|
| Tab             | Switch active panel                                   |
| ↑ / ↓           | Move cursor                                           |
| ←               | Jump to first entry                                   |
| →               | Jump to last entry                                    |
| Enter           | Enter directory / enter archive / go to parent (`..`) |
| Space           | Toggle selection of current item, advance cursor      |
| Ctrl+A          | Select all (except `..`)                              |
| Ctrl+H          | Toggle hidden files (both panels simultaneously)      |
| Delete          | Initiate delete (with confirmation prompt)            |
| F5              | Copy to opposite panel                                |
| F6              | Move to opposite panel                                |
| F7              | Create a new folder                                   |
| F2              | Open context menu for focused entry                   |
| F10             | Toggle settings modal                                 |
| Ctrl+T          | Toggle terminal panel                                 |
| Ctrl+↑ / Ctrl+↓ | Resize terminal (when visible)                        |
| Ctrl+C          | Quit (closes terminal if open)                        |
| Esc             | Cancel active prefix search                           |
| Any character   | Start / extend prefix search                          |

### Prefix search sub-mode

When a search query is active:
- Characters append to the query
- Backspace removes the last character
- ↑ / ↓ move the cursor while keeping the search active
- Esc cancels the search
- Enter dismisses the search and passes the Enter key through to the normal handler (so it acts on the now-focused entry without requiring a second press)

### Destructive operations

All destructive operations are blocked when the relevant panel is inside an archive (read-only).

**Delete**: always requires confirmation (Yes / No prompt).

**Copy / Move**: if destination clashes exist, a clash prompt is shown with Skip / Overwrite / Cancel options. Skip leaves clashing files in place; Overwrite replaces them. When copying from an archive, the archive's virtual filesystem is used for extraction.

### Prompts

The `Prompt` struct captures the pending operation state. While a prompt is active it replaces the status bar at the bottom of the screen.

- Navigation: ← / → move the highlighted option
- Confirmation: Enter executes the highlighted option
- Escape selects the last option (Cancel / No)
- Single-key shortcuts also work: `y`/`n` for delete; `s`/`o`/`c` for clash resolution (case-insensitive)

### Terminal integration

- Toggled with `Ctrl+T`; first open spawns a new shell in the active panel's current directory
- Subsequent `Ctrl+T` hides (if visible) or shows (if hidden) the existing session
- Height defaults to 1/3 of the screen on first open, minimum 5 rows; resizable with `Ctrl+↑` (grow) / `Ctrl+↓` (shrink) in steps of 2
- `Ctrl+R` syncs the shell's working directory to the active panel's path (sends a `cd` command to the PTY); if inside an archive, syncs to the archive's parent directory
- `Ctrl+\` kills the terminal session immediately
- When terminal is focused, only the four terminal-specific shortcuts are intercepted; all other keys pass through to the PTY

### Layout

The view is composed top-to-bottom:
1. Two file panels side by side (equal width halves)
2. Terminal panel (when visible)
3. Context menu bar (when open)
4. Status bar or prompt

The settings modal is a centered overlay rendered on top of everything. Panel heights are recomputed whenever the window resizes, the terminal visibility changes, or the context menu opens/closes.

### Status bar

The status bar is context-sensitive:
- **Terminal focused**: shows terminal-specific shortcuts (hide, sync dir, kill, resize)
- **Inside archive**: shows archive-relevant shortcuts (act, extract, hidden toggle, options, terminal, quit)
- **Normal mode**: shows full shortcut legend (act, copy, move, delete, hidden toggle, options, quit)

The left side of the status bar shows a transient message, or when no message is present: selection count + size (if items are selected), or the focused entry's name and size.

---

## File Panel (`PanelModel`)

Each panel holds:
- Current filesystem path
- List of `FileEntry` items (directories and files)
- Cursor position and scroll offset
- A set of selected entry indices
- Dimensions (width, height in rows)
- An optional `ArchiveState` (non-nil when browsing inside an archive)
- Prefix search query string
- Hidden-file visibility flag and count of currently filtered hidden entries

### Navigation

- `NavigateTo(path)`: if inside an archive, an absolute path exits the archive; a relative path navigates within it. Resets cursor, offset, and selection.
- `EnterArchive(path)`: opens an archive file and switches the panel into archive-browsing mode.
- `GoToParent()`: navigates to the `..` entry's path. After navigating up, the cursor is positioned on the entry the panel came from (the directory or archive file just left).
- Hidden files (dot-prefixed) are filtered out unless `ShowHidden` is true. The `..` entry is never filtered. The count of filtered entries is stored as `HiddenCount`.

### Selection

- `ToggleSelect()`: marks/unmarks the current entry and advances the cursor
- `SelectAll()`: selects all entries except `..`
- `SelectedPaths()`: returns paths of selected entries; if nothing is explicitly selected, falls back to the cursor entry (excluding `..`)

### Prefix search

- `SearchAppend(ch)` / `SearchBackspace()` maintain a running query
- On every change, `searchJump()` finds the first entry whose name (case-insensitive) starts with the query and centers the cursor on it
- After a search jump the cursor is centered in the viewport (not just scrolled into view)

### Rendering

Each row shows: a selection marker (`█ ` or two spaces), the entry name (truncated with `…` if needed), and a right-aligned size column (10 chars, blank for directories). Directories get a trailing `/`; symlinks get `@`.

File coloring and style:
- Directories: directory style
- Symlinks: symlink style
- Executable files: exec style
- Archive files: archive style
- Image files: image style
- Source code files (regardless of other category): italic rendering on top of their base style
- Cursor row gets the cursor style; selected rows get the selection style; cursor + selected gets a combined style

The panel border reflects state: active border, inactive border, or a distinct archive border when browsing an archive.

Overlays:
- When hidden files exist and are filtered, a badge `" N hidden "` is rendered on the top-right of the first visible row.
- When prefix search is active, the search box `" search: <query>_ "` is overlaid on the last visible row.

The title bar shows the current path (or archive path in the form `archive.zip://inner/path`), truncated with a leading `…` if too long.

---

## Context Menu (`ContextMenu`)

A per-file action picker opened with **F2**. It appears as a bordered bar directly below the file panels, reducing panel height accordingly; the panel re-centers its cursor when the context menu opens or closes.

Available actions are built dynamically by `BuildContextActions` based on the focused entry:

| Condition | Action |
|---|---|
| Entry is a symlink | **Follow symlink** — resolves the target; navigates into the target directory (or its parent if the target is a file) |
| Entry is executable (follows symlinks to check) | **Run in terminal** — ensures the terminal is open and sends the file path as a command to the PTY |
| Entry is an archive (not already inside one) | **Unpack here** — extracts archive contents to a new folder named after the archive (stripping archive extensions) in the same directory; if the destination name already exists, appends `-1`, `-2`, etc. |

If no actions are available for an entry, a status message is shown instead.

Navigation within the menu: ↑ / ↓ move the cursor; Enter executes the selected action; Esc or F2 closes without acting.

---

## Settings Menu (`SettingsMenu`)

A centered modal overlay opened with **F10**, closed with Esc or F10 again.

Each `Setting` has a label, a list of string options, a current value index, and an `Apply` callback that is called immediately on value change.

Currently the only setting is **Theme**: cycles through all available themes by name. Changing the value calls `Apply` immediately, switching the active theme live. When the menu is opened, the current theme is synced to the displayed selection.

Navigation: ↑ / ↓ move between settings rows; ← / → (or Enter) cycle the value of the focused setting.

Rendering: displayed as a centered box (half screen width, minimum 50 columns). Every row is rendered at full inner width with an explicit background to prevent flicker or unstyled gaps. The currently focused row uses the cursor style. A legend line at the bottom shows: `←/→ change  ↑/↓ navigate  Esc close`.
