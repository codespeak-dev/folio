# Folio Specification

## Overview

Folio is a terminal-based dual-panel file manager written in Go, designed around good user experience with consistent visual design. It provides independent dual-panel filesystem navigation, essential file operations (copy, move, delete) with flexible confirmation prompts, incremental filename search, color-coded file listings, hidden file toggling, virtual read-only browsing of archive files, a context-aware actions menu, an integrated toggleable terminal panel with PTY emulation, and multiple selectable visual themes accessible through a settings menu.

## Foundation

**Stack:** Go, Bubble Tea v1.3.10, Lipgloss v1.1.0, charmbracelet/x/vt (pinned at pseudo-version v0.0.0-20260330094520-2dce04b6f8a4) for VT100 terminal emulation.

**Architecture:**
- *Deployment:* single compiled binary named `folio`, listed in `.gitignore` as `/folio`.
- *UI model:* Bubble Tea event-loop model; all UI state is driven by message passing through the Elm-style update cycle.
- *Terminal integration:* PTY-backed shell subprocess with a VT100 emulator rendering output into a panel; a background drain goroutine continuously reads emulator response bytes and forwards them to the PTY to prevent pipe starvation.

**Cross-cutting constraints:**
- Theme system is implemented as a struct-based abstraction; new themes are added by defining a new theme entry in code. No external theme files are loaded at runtime.
- Archive contents are cached after first access to avoid redundant decompression; decompression is lazy and architecture is extensible to additional formats beyond `.tar.gz` and `.zip`.
- Existing third-party libraries are used for archive parsing rather than custom implementations.

---

## Features

### Dual-Panel Layout

Two file panels are displayed side by side simultaneously. Navigation within each panel is independent. A Tab key switches active focus between panels.

Every panel always shows a `..` parent directory entry as its first navigable entry. The cursor must always rest on a visible, displayed entry after any focus transition, navigation action, or visibility filter change — it never rests on a filtered-out entry.

When navigating up to a parent directory, the cursor is positioned on the subdirectory entry just exited.

**Visual styling (Night Owl theme):** background `#011627`, primary text `#D6DEEB`, active borders `#82AAFF`, inactive borders `#5F7E97`, cursor/selection row `#1D3B53`, selected items `#FFEB95`, directory names `#82AAFF` bold, path title `#21C7A8` bold, status bar background `#0B2942`, shortcut key labels `#C5E478`.

**Retro theme:** visually callbacks to FAR Manager's color scheme — blue panel backgrounds, cyan/white text, yellow highlights, and a classic two-panel aesthetic. Includes a small humorous nostalgic tagline that wordplays on "FAR" (as in FAR Manager), refined from the seed concept "My youth is FAR away."

---

### File Navigation

- **Arrow keys:** Up/Down move the cursor one entry. Left jumps to the first entry; Right jumps to the last entry.
- **Enter on a directory or `..`:** navigates into that directory, with the cursor placed on the previously exited subdirectory when going up.
- **Enter on an archive:** enters the archive as a virtual read-only folder.
- **Enter on any other file:** no action.
- **Tab:** switches active panel.

---

### Incremental Filename Search

Any typed letter character initiates and populates a filename prefix search — no letter keys are reserved for other shortcuts. The search overlay appears at the bottom of the active panel in the format `search: prefix_`.

- The cursor updates in real time to the first case-insensitive prefix match.
- Arrow keys remain functional during search for manual cursor movement.
- Backspace removes the last character from the typed prefix; it has no other effect (it does not navigate to the parent directory).
- When a search jump moves the cursor to a match, the scroll offset is recalculated to center the matching entry vertically in the visible panel area.
- Arrow-key navigation uses minimal incremental scrolling that only ensures cursor visibility at viewport boundaries.
- Escape dismisses the search overlay and clears the prefix without navigating.
- Enter while the search overlay is open dismisses it and immediately processes the navigation command in a single action (navigates into the focused entry if it is a directory or archive, or does nothing for other files).

---

### File Operations

**Keyboard shortcuts:** F5 copies, F6 moves, Delete deletes. Space toggles file selection on the focused entry; Ctrl+A selects all.

**Delete:** prompts for confirmation before any deletion. Confirming yes executes; pressing n, Escape, or selecting No cancels.

**Copy and Move:** perform a clash-detection step before executing. If filename collisions are detected at the destination, a clash-resolution prompt offers Skip, Overwrite, and Cancel options:
- Skip: clashing files are left untouched at the destination; non-clashing files proceed. For move, skipped files remain in their original location.
- Overwrite: destination files are replaced.
- Cancel: the entire operation is aborted.

**Prompt interaction:** prompts support two simultaneous interaction modes — letter shortcuts (y/n/s/o/c) trigger the corresponding action immediately; arrow keys move a selection cursor between choices and Enter confirms. All other keypresses are ignored while a prompt is active. Prompts render each option exactly once as distinct buttons with no duplicate text; separator backgrounds match the container; destructive prompts use a red background (`#EF5350`).

---

### Hidden Files Toggle

Files whose names begin with a dot can be toggled visible or hidden. When hidden:
- Dot-prefixed entries are filtered out of the displayed listing.
- A status badge is displayed at the top of the panel (above the file entries, not overwriting the `..` entry) showing the count of currently hidden dot-prefixed files.

When shown, dot-prefixed entries appear alongside normal files and the badge is removed.

---

### File Category Color Coding

File entries in the directory listing are rendered with category-based coloring and styling. Priority order (highest first):

1. **Symlinks** — bright yellow (`#FFEB95` Night Owl, `#C0C000` Retro). Symlink type is checked directly on the link itself, not by following it. Rendered with higher visual priority than all other categories regardless of other attributes (e.g. execute bit on macOS).
2. **Executables** — distinct highlight color per theme.
3. **Archives** — distinct highlight color per theme.
4. **Images** (`.jpg`, `.png`, `.gif`, and similar) — distinct highlight color per theme.
5. **Source/data files** (`.json`, `.yaml`, and popular programming language source extensions) — italic styling as a font-based differentiator; no distinct color (default text color).
6. **Default** — unstyled.

Files that are both source and executable receive executable highlight color plus bold and italic styling. The color chosen for source files is visually neutral, suitable for high-frequency appearance in large listings.

Symlink entries append a `@` suffix to the name. When the panel has sufficient horizontal space, a `-> <target>` expansion is also appended in a dimmer font style. The expansion is omitted when panel width is insufficient to accommodate it without truncation.

---

### Archive Virtual Filesystem

Archive files (`.tar.gz`, `.zip`) can be entered and browsed as virtual read-only folders using normal navigation controls. Files inside archives can be opened and viewed, and can be copied out to other locations. Archive contents are enumerated lazily (not fully extracted on entry) and cached after first access. The virtual filesystem is read-only — write operations inside archives are not supported.

---

### Integrated Terminal Panel

A terminal panel is embedded at the bottom of the UI, backed by a PTY shell subprocess and a VT100 emulator (charmbracelet/x/vt).

**Toggle and focus:**
- Ctrl+T toggles visibility. Pressing Ctrl+T while hidden shows the panel and focuses it immediately, ready for input. Pressing Ctrl+T while visible hides it.
- When opened, the terminal shell starts in the directory of the currently active file panel.
- The panel is user-resizable: Ctrl+Up increases height, Ctrl+Down decreases height.

**Key forwarding:** when the terminal panel is focused, only Ctrl+T (toggle), Ctrl+`\` (kill session), and Ctrl+Arrow (resize) are intercepted by the file manager. All other key events including function keys (e.g. F10) are forwarded directly to the running terminal application.

**Directory sync:** Ctrl+R while terminal is focused syncs the terminal working directory to the directory currently open in the active file panel. Syncing is manual — it does not occur automatically as the active panel changes.

**Escape hatch:** Ctrl+`\` kills the active terminal session, terminating the shell process and cleaning up the PTY.

**PTY and emulator behavior:**
- PTY output is read continuously and rendered into the terminal panel.
- Arrow key escape sequences are generated in SS3 format (`\x1bOA`) when application cursor mode (DECCKM) is active and in CSI format (`\x1b[A`) when inactive. Home and End follow the same mode-based switching.
- Application cursor mode is tracked via emulator callbacks (EnableMode/DisableMode) that toggle an internal flag when the shell enables (`\x1b[?1h`) or disables (`\x1b[?1l`) the mode. This tracking is synchronous within the emulator write path.
- Modifier flags (Shift, Ctrl, Alt, Meta) are preserved when forwarding key events to the PTY.
- A background drain goroutine continuously reads from the emulator's Read() method and forwards response bytes to the PTY to prevent internal pipe starvation.
- The emulator is accessed in a thread-safe manner when the drain goroutine reads concurrently with event-loop writes and renders.
- On shutdown: the emulator pipe is closed first (unblocking the drain goroutine), then the shell process is killed, then the PTY file descriptor is closed. This order prevents deadlock.

---

### Status Bar

The status bar is context-sensitive, displaying shortcuts relevant to the currently focused widget:
- **File panel focused:** file panel shortcuts including `F10:Opt`.
- **Terminal panel focused:** terminal shortcuts including resize controls (Ctrl+Up/Ctrl+Down) and directory sync (Ctrl+R).

---

### Settings Menu

Pressing F10 opens the settings menu as a modal overlay with a centered bordered box. Pressing Esc or F10 again closes it.

Navigation: Up/Down move between settings; Left/Right or Enter cycle the value of the focused setting. The settings framework is designed so new settings can be added by appending to the settings slice without additional structural changes.

**Theme setting:** selects between Night Owl (dark) and Retro (FAR Manager-inspired) themes. The selection highlight is contained within a single line with no overflow to the next line. Trailing whitespace after the selection indicator fills to the full row width using display-width-aware padding, ensuring no unstyled gap appears during theme switches.

**Rendering constraints:**
- Legend text (change/navigate/close labels) must have sufficient contrast to be readable on all theme backgrounds including Retro.
- Help text uses `theme.File` color rather than `theme.Dim` for legibility across themes.
- The panel background renders with the correct theme color immediately on open with no transient flash of a different background.
- All whitespace regions render with correct theme styling and remain stable across theme switches.
- Styled content fits within the panel width without overflow; line width calculations are consistent and correct.
- Settings panel styling reuses the same styling mechanisms and code paths as the rest of the application UI.

---

## Design Decisions

- **Desktop GUI (Tauri/React/TypeScript) rejected** — user preferred a simpler terminal UI approach over a full desktop GUI stack.
- **Rust rejected as implementation language** — user unfamiliarity with Rust; Go chosen instead.
- **Python (textual/urwid) rejected** — Go chosen for single-binary deployment and performance.
- **hinshun/vt10x and ActiveState/vt10x rejected for VT100 emulation** — both require manual iteration over screen cells with no built-in Render method to produce ANSI output. charmbracelet/x/vt was selected because its Write/Render API avoids manual cell iteration, despite being an unstable pseudo-version.
- **Routing only non-reserved letters to search while keeping q/j/k/h/l/c/m/d as shortcuts** — rejected because filenames starting with those characters would not be searchable as prefixes. All letter keys were reassigned to search.
- **Three-state terminal toggle (spawn / unfocus / refocus)** — rejected in favor of a simpler two-state visible/hidden toggle.
- **Static status bar showing all shortcuts regardless of active widget** — replaced with context-sensitive status bar showing shortcuts for the focused widget.
- **Hardcoded escape sequence table (keyToBytes) for PTY input** — rejected because applications such as htop switch to application cursor mode requiring different sequences (SS3 vs CSI), which hardcoded sequences cannot handle. The vt emulator's mode-tracking callback mechanism was adopted instead.
- **Backspace key bound to parent directory navigation** — rejected because it conflicts with backspace in the incremental search modal, making it easy to accidentally navigate out of the current directory while erasing search characters.
- **Direct Ctrl+P keybinding to cycle themes** — rejected as an inappropriate mechanism; replaced by the F10 settings menu.
- **Broad shortcut interception when terminal panel is focused** — rejected because keys such as F10 were consumed by the file manager rather than forwarded to the terminal application. Interception was narrowed to only Ctrl+T, Ctrl+`\`, and Ctrl+Arrow.
- **Synchronous SendKey → emulator Read() pipeline for PTY input** — rejected because emulator Read() blocks the entire Bubble Tea event loop when waiting for data, freezing the UI. Replaced with direct PTY writes and a separate drain goroutine for emulator output.

---

## Known Issues

- The hidden-files badge, when repositioned to the top of the file panel, overwrites the `..` parent directory entry's content and cursor highlight, making the cursor appear lost and `..` invisible. The badge placement relative to the `..` entry requires a solution that does not overwrite that row.