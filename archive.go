package main

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mholt/archives"
)

// ArchiveState tracks the state when a panel is browsing inside an archive.
type ArchiveState struct {
	FS        fs.FS  // virtual filesystem from mholt/archives
	FilePath  string // real path to the archive file on disk
	InnerPath string // current directory within archive ("." = root)
}

// Known archive extensions, checked in order (compound first).
var archiveExtensions = []string{
	".tar.gz", ".tgz",
	".tar.bz2", ".tbz2",
	".tar.xz", ".txz",
	".tar.zst", ".tar.lz",
	".tar",
	".zip",
	".rar",
	".7z",
}

func isArchive(path string) bool {
	lower := strings.ToLower(path)
	for _, ext := range archiveExtensions {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

func openArchive(path string) (*ArchiveState, error) {
	fsys, err := archives.FileSystem(context.Background(), path, nil)
	if err != nil {
		return nil, fmt.Errorf("open archive %s: %w", filepath.Base(path), err)
	}
	return &ArchiveState{
		FS:        fsys,
		FilePath:  path,
		InnerPath: ".",
	}, nil
}

func listArchiveDir(state *ArchiveState) ([]FileEntry, error) {
	dirEntries, err := fs.ReadDir(state.FS, state.InnerPath)
	if err != nil {
		return nil, fmt.Errorf("read archive dir: %w", err)
	}

	entries := make([]FileEntry, 0, len(dirEntries)+1)

	// Synthesize ".." entry
	if state.InnerPath == "." {
		// At archive root: ".." exits to the directory containing the archive
		entries = append(entries, FileEntry{
			Name:  "..",
			Path:  filepath.Dir(state.FilePath),
			IsDir: true,
		})
	} else {
		// Inside a subdir: ".." goes up within the archive
		parent := filepath.Dir(state.InnerPath)
		if parent == "" {
			parent = "."
		}
		entries = append(entries, FileEntry{
			Name:  "..",
			Path:  parent,
			IsDir: true,
		})
	}

	for _, de := range dirEntries {
		info, err := de.Info()
		if err != nil {
			continue
		}
		innerPath := de.Name()
		if state.InnerPath != "." {
			innerPath = state.InnerPath + "/" + de.Name()
		}
		entries = append(entries, FileEntry{
			Name:    de.Name(),
			Path:    innerPath,
			IsDir:   de.IsDir(),
			Size:    info.Size(),
			ModTime: info.ModTime(),
		})
	}

	// Sort: ".." first, then directories, then files, alphabetically
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.Name == ".." {
			return true
		}
		if b.Name == ".." {
			return false
		}
		if a.IsDir != b.IsDir {
			return a.IsDir
		}
		return a.Name < b.Name
	})

	return entries, nil
}

func extractEntries(archiveFS fs.FS, innerPaths []string, destDir string, skip map[string]bool) error {
	for _, innerPath := range innerPaths {
		if skip[innerPath] {
			continue
		}
		destPath := filepath.Join(destDir, filepath.Base(innerPath))

		// Remove existing destination if overwriting
		if _, err := os.Stat(destPath); err == nil {
			if err := os.RemoveAll(destPath); err != nil {
				return fmt.Errorf("remove existing %s: %w", destPath, err)
			}
		}

		// Check if it's a directory
		info, err := fs.Stat(archiveFS, innerPath)
		if err != nil {
			return fmt.Errorf("stat %s in archive: %w", innerPath, err)
		}

		if info.IsDir() {
			if err := extractDir(archiveFS, innerPath, destPath); err != nil {
				return err
			}
		} else {
			if err := extractFile(archiveFS, innerPath, destPath); err != nil {
				return err
			}
		}
	}
	return nil
}

func extractFile(archiveFS fs.FS, innerPath string, destPath string) error {
	src, err := archiveFS.Open(innerPath)
	if err != nil {
		return fmt.Errorf("open %s in archive: %w", innerPath, err)
	}
	defer src.Close()

	dst, err := os.Create(destPath)
	if err != nil {
		return fmt.Errorf("create %s: %w", destPath, err)
	}
	defer dst.Close()

	if _, err := io.Copy(dst, src); err != nil {
		return fmt.Errorf("extract %s: %w", innerPath, err)
	}
	return dst.Close()
}

func extractDir(archiveFS fs.FS, innerPath string, destPath string) error {
	if err := os.MkdirAll(destPath, 0o755); err != nil {
		return err
	}

	entries, err := fs.ReadDir(archiveFS, innerPath)
	if err != nil {
		return fmt.Errorf("read dir %s in archive: %w", innerPath, err)
	}

	for _, entry := range entries {
		srcPath := innerPath + "/" + entry.Name()
		dstPath := filepath.Join(destPath, entry.Name())
		if entry.IsDir() {
			if err := extractDir(archiveFS, srcPath, dstPath); err != nil {
				return err
			}
		} else {
			if err := extractFile(archiveFS, srcPath, dstPath); err != nil {
				return err
			}
		}
	}
	return nil
}

func findArchiveClashes(innerPaths []string, destDir string) []string {
	var clashes []string
	for _, innerPath := range innerPaths {
		destPath := filepath.Join(destDir, filepath.Base(innerPath))
		if _, err := os.Stat(destPath); err == nil {
			clashes = append(clashes, innerPath)
		}
	}
	return clashes
}
