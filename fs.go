package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"
)

type FileEntry struct {
	Name      string
	Path      string
	IsDir     bool
	IsExec    bool
	IsSymlink bool
	Size      int64
	ModTime   time.Time
}

func listDir(path string) ([]FileEntry, error) {
	dirEntries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}

	entries := make([]FileEntry, 0, len(dirEntries)+1)

	// Add parent directory entry unless we're at root
	if filepath.Dir(path) != path {
		entries = append(entries, FileEntry{
			Name:  "..",
			Path:  filepath.Dir(path),
			IsDir: true,
		})
	}

	for _, de := range dirEntries {
		info, err := de.Info()
		if err != nil {
			continue // skip entries we can't stat
		}
		isSymlink := de.Type()&os.ModeSymlink != 0
		entries = append(entries, FileEntry{
			Name:      de.Name(),
			Path:      filepath.Join(path, de.Name()),
			IsDir:     de.IsDir(),
			IsExec:    !de.IsDir() && !isSymlink && info.Mode()&0o111 != 0,
			IsSymlink: isSymlink,
			Size:      info.Size(),
			ModTime:   info.ModTime(),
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

// findClashes returns source paths whose base names already exist in destDir.
func findClashes(sources []string, destDir string) []string {
	var clashes []string
	for _, src := range sources {
		destPath := filepath.Join(destDir, filepath.Base(src))
		if _, err := os.Stat(destPath); err == nil {
			clashes = append(clashes, src)
		}
	}
	return clashes
}

func copyEntries(sources []string, destDir string, skip map[string]bool) error {
	for _, src := range sources {
		if skip[src] {
			continue
		}
		info, err := os.Stat(src)
		if err != nil {
			return fmt.Errorf("stat %s: %w", src, err)
		}
		destPath := filepath.Join(destDir, filepath.Base(src))
		// Remove existing destination if overwriting
		if _, err := os.Stat(destPath); err == nil {
			if err := os.RemoveAll(destPath); err != nil {
				return fmt.Errorf("remove existing %s: %w", destPath, err)
			}
		}
		if info.IsDir() {
			if err := copyDirRecursive(src, destPath); err != nil {
				return err
			}
		} else {
			if err := copyFile(src, destPath); err != nil {
				return err
			}
		}
	}
	return nil
}

func moveEntries(sources []string, destDir string, skip map[string]bool) error {
	for _, src := range sources {
		if skip[src] {
			continue
		}
		destPath := filepath.Join(destDir, filepath.Base(src))
		// Remove existing destination if overwriting
		if _, err := os.Stat(destPath); err == nil {
			if err := os.RemoveAll(destPath); err != nil {
				return fmt.Errorf("remove existing %s: %w", destPath, err)
			}
		}
		// Try rename first (fast, same filesystem)
		if err := os.Rename(src, destPath); err != nil {
			// Fallback: copy + delete (cross-device)
			info, statErr := os.Stat(src)
			if statErr != nil {
				return fmt.Errorf("stat %s: %w", src, statErr)
			}
			if info.IsDir() {
				if err := copyDirRecursive(src, destPath); err != nil {
					return err
				}
				if err := os.RemoveAll(src); err != nil {
					return fmt.Errorf("remove %s after copy: %w", src, err)
				}
			} else {
				if err := copyFile(src, destPath); err != nil {
					return err
				}
				if err := os.Remove(src); err != nil {
					return fmt.Errorf("remove %s after copy: %w", src, err)
				}
			}
		}
	}
	return nil
}

func deleteEntries(paths []string) error {
	for _, p := range paths {
		if err := os.RemoveAll(p); err != nil {
			return fmt.Errorf("delete %s: %w", p, err)
		}
	}
	return nil
}

func createFolder(path string) error {
	if err := os.Mkdir(path, 0o755); err != nil {
		return fmt.Errorf("create folder %s: %w", path, err)
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open %s: %w", src, err)
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return fmt.Errorf("create %s: %w", dst, err)
	}
	defer out.Close()

	if _, err := io.Copy(out, in); err != nil {
		return fmt.Errorf("copy %s -> %s: %w", src, dst, err)
	}
	return out.Close()
}

func copyDirRecursive(src, dst string) error {
	srcInfo, err := os.Stat(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, srcInfo.Mode()); err != nil {
		return err
	}

	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		srcPath := filepath.Join(src, entry.Name())
		dstPath := filepath.Join(dst, entry.Name())
		if entry.IsDir() {
			if err := copyDirRecursive(srcPath, dstPath); err != nil {
				return err
			}
		} else {
			if err := copyFile(srcPath, dstPath); err != nil {
				return err
			}
		}
	}
	return nil
}
