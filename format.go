package main

import (
	"fmt"
	"strings"
	"time"
)

func formatSize(bytes int64) string {
	const (
		KB = 1024
		MB = 1024 * KB
		GB = 1024 * MB
	)
	switch {
	case bytes >= GB:
		return fmt.Sprintf("%.1f GB", float64(bytes)/float64(GB))
	case bytes >= MB:
		return fmt.Sprintf("%.1f MB", float64(bytes)/float64(MB))
	case bytes >= KB:
		return fmt.Sprintf("%.1f KB", float64(bytes)/float64(KB))
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}

type FileCategory int

const (
	CatNone    FileCategory = iota
	CatExec                         // executable files
	CatArchive                      // archives
	CatImage                        // images
	CatSource                       // source code / config
)

var imageExts = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".bmp": true,
	".svg": true, ".webp": true, ".ico": true, ".tiff": true, ".tif": true,
	".heic": true, ".heif": true, ".avif": true,
}

var sourceExts = map[string]bool{
	// Config / data
	".json": true, ".yaml": true, ".yml": true, ".toml": true, ".xml": true,
	".csv": true, ".ini": true, ".env": true, ".properties": true,
	// Go
	".go": true, ".mod": true, ".sum": true,
	// Web
	".js": true, ".ts": true, ".jsx": true, ".tsx": true, ".css": true,
	".html": true, ".htm": true, ".vue": true, ".svelte": true,
	// Systems
	".c": true, ".h": true, ".cpp": true, ".hpp": true, ".cc": true,
	".rs": true, ".zig": true,
	// JVM
	".java": true, ".kt": true, ".kts": true, ".scala": true, ".gradle": true,
	// Scripting
	".py": true, ".rb": true, ".pl": true, ".lua": true, ".sh": true,
	".bash": true, ".zsh": true, ".fish": true,
	// Other
	".swift": true, ".m": true, ".cs": true, ".fs": true, ".hs": true,
	".ex": true, ".exs": true, ".erl": true, ".clj": true, ".lisp": true,
	".sql": true, ".graphql": true, ".proto": true,
	".md": true, ".txt": true, ".rst": true, ".tex": true,
	".dockerfile": true,
}

func fileCategory(entry FileEntry) FileCategory {
	if entry.IsExec {
		return CatExec
	}
	lower := strings.ToLower(entry.Name)

	if isArchive(entry.Path) || isArchive(lower) {
		return CatArchive
	}

	dot := strings.LastIndex(lower, ".")
	if dot >= 0 {
		ext := lower[dot:]
		if imageExts[ext] {
			return CatImage
		}
	}

	return CatNone
}

// isSourceFile checks by extension and special filenames.
// Separate from fileCategory because source is styled with italic
// and can combine with other categories (e.g., executable .sh).
func isSourceFile(name string) bool {
	lower := strings.ToLower(name)

	dot := strings.LastIndex(lower, ".")
	if dot >= 0 {
		if sourceExts[lower[dot:]] {
			return true
		}
	}

	switch lower {
	case "makefile", "rakefile", "gemfile", "dockerfile", "vagrantfile", "justfile":
		return true
	}
	return false
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02 15:04")
}
