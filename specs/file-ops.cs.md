# Filesystem & Archive Subsystem

Covers real filesystem operations (`fs.go`) and archive browsing/extraction (`archive.go`).

---

## FileEntry

Unified entry type used for both real filesystem and archive contents:

- `Name` — display name
- `Path` — real disk path (for real FS entries) or inner archive path (for archive entries)
- `IsDir`, `IsExec`, `IsSymlink` flags
- `Size`, `ModTime`
- Symlinks are never marked as executable, even if they point to an executable

---

## Real Filesystem (`fs.go`)

### Directory listing (`listDir`)

- Always prepends a `..` entry pointing to the parent directory, except at filesystem root
- Entries inaccessible via `stat` are silently skipped
- Sort order: `..` first, then directories alphabetically, then files alphabetically

### Copy (`copyEntries`)

- Accepts a `skip` set; skipped sources are left untouched
- If the destination path already exists, it is removed before writing (overwrite semantics)
- Directories are copied recursively, preserving the source directory's permission mode

### Move (`moveEntries`)

- Accepts a `skip` set; skipped sources are left untouched
- If the destination path already exists, it is removed before writing (overwrite semantics)
- Tries `os.Rename` first (fast, same-filesystem path); falls back to copy-then-delete for cross-device moves

### Delete (`deleteEntries`)

- Uses `os.RemoveAll` — removes files and directories recursively

### Create folder

- Creates a new folder 

### Clash detection (`findClashes`)

- Returns the subset of source paths whose base names already exist in the destination directory

---

## Archive Support (`archive.go`)

### Design goals

- Archives are treated as read-only virtual folders — they can be entered, navigated, and copied from, but not written to
- Backed by `mholt/archives` library, which provides a virtual `fs.FS` over the archive; the library handles decompression lazily without requiring full extraction to a temp directory upfront
- Extensible: supported formats are determined by the `mholt/archives` library; the known-extensions list in the code is used only for recognition and is checked with compound extensions first (e.g. `.tar.gz` before `.tar`)

### Supported extensions (recognised by `isArchive`)

`.tar.gz`, `.tgz`, `.tar.bz2`, `.tbz2`, `.tar.xz`, `.txz`, `.tar.zst`, `.tar.lz`, `.tar`, `.zip`, `.rar`, `.7z`

### ArchiveState

Held per panel while browsing inside an archive:
- `FS` — virtual filesystem handle from `mholt/archives`
- `FilePath` — real on-disk path to the archive file
- `InnerPath` — current directory within the archive; `"."` means the archive root

### Archive directory listing (`listArchiveDir`)

- Always synthesises a `..` entry:
  - At archive root: `..` points to the real directory containing the archive file
  - Inside a subdirectory: `..` points to the parent inner path
- Sort order matches real FS: `..` first, then directories alphabetically, then files alphabetically
- Entries expose the same `FileEntry` shape; `IsExec` and `IsSymlink` are always false for archive entries

### Extract (`extractEntries`)

- Mirrors `copyEntries` semantics: accepts a `skip` set; overwrites by removing the destination first
- Directories are extracted recursively
- Files are streamed out of the virtual `fs.FS` directly to disk (no intermediate full extraction)

### Clash detection (`findArchiveClashes`)

- Same logic as real-FS `findClashes`: returns inner paths whose base names already exist in the destination directory
