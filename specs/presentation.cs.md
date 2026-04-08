# Theming and File Formatting

## Themes

All rendering code references a single global `theme` variable. The active theme can be cycled through the available themes via `CycleTheme()`, which advances to the next theme by name and wraps around.

Two built-in themes are provided:

### Night Owl
Based on the Night Owl dark terminal theme. Dark navy background (`#011627`), with:
- Active panel border: blue (`#82AAFF`), rounded
- Inactive panel border: muted blue-grey (`#5F7E97`), rounded
- Cursor row: light navy background, white bold text
- Selected files: bright yellow (`#FFEB95`), bold
- Directories: blue, bold
- Regular files: light foreground
- Executable files: green (`#22DA6E`), bold
- Archive files: magenta (`#C792EA`)
- Image files: cyan (`#21C7A8`)
- Symlinks: bright yellow (`#FFEB95`)
- Status bar: slightly lighter navy background (`#0B2942`), keys highlighted in yellow (`#C5E478`)
- Search box: white on light navy background
- Confirmation prompts: white/red, active option inverted (dark on white)
- Terminal active border: green, rounded; inactive: muted, rounded
- Hidden files badge: muted background, dark text
- Archive browse border: magenta, rounded

### FAR Away Youth
A callback to the classic FAR Manager aesthetic. Navy blue background (`#000080`), cyan/white/yellow palette:
- Active panel border: white, normal (square) style
- Inactive panel border: cyan, normal style
- Cursor row: dark blue background, yellow bold text
- Selected files: yellow, bold
- Directories: white, bold
- Regular files: cyan
- Executable files: bright green, bold
- Archive files: magenta
- Image files: soft red-pink (`#FF8080`)
- Symlinks: dark yellow (`#C0C000`) — distinct from green executables and cyan regular files
- Status bar: cyan background (`#00FFFF`), black text (inverted from panels)
- Search box: yellow on black
- Confirmation prompts: white/red, active option inverted (red on white)
- Terminal borders: normal (square) style
- Hidden files badge: yellow on medium blue
- Archive browse border: magenta, normal style

### Theme structure
Each theme covers styles for:
- Panel borders (active/inactive)
- File rows: cursor, selected, cursor+selected, dir, regular file, executable, archive, image, symlink, empty row
- Status bar and status key highlight
- Path title and dim/muted text
- Quick-search overlay box
- Confirmation prompt (base, inactive option, active/highlighted option)
- Terminal panel borders (active/inactive) and title
- Hidden files badge
- Archive browsing border and path

The raw background color (`BgColor`) is stored separately for use in full-width fills.

---

## File Categorization

Files are assigned a `FileCategory` used to select the appropriate theme style:

- **Exec** — file has the executable bit set (takes priority over other categories)
- **Archive** — detected by extension via `isArchive()` (checked on both the full path and lowercased filename)
- **Image** — matched by extension: `.jpg`, `.jpeg`, `.png`, `.gif`, `.bmp`, `.svg`, `.webp`, `.ico`, `.tiff`, `.tif`, `.heic`, `.heif`, `.avif`
- **None** — everything else (regular files)

**Source files** (`isSourceFile`) are handled separately from the category system because source styling uses italic and can stack with other categories (e.g., an executable `.sh` is both exec and source). Detection is by extension (covering config/data, Go, web, systems languages, JVM, scripting, and others) plus exact filename matches: `Makefile`, `Rakefile`, `Gemfile`, `Dockerfile`, `Vagrantfile`, `Justfile` (case-insensitive).

---

## Formatting Utilities

- **`formatSize(bytes)`** — human-readable file size with one decimal place: B, KB, MB, GB (1024-based)
- **`formatTime(t)`** — formats a timestamp as `YYYY-MM-DD HH:MM`; returns empty string for zero time
