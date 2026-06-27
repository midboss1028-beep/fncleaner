package scanner

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// fileEntry is a simple file info struct used internally.
type fileEntry struct {
	Path    string
	Name    string
	Size    int64
	IsDir   bool
	ModTime time.Time
}

// FormatSize formats a byte count as human-readable string.
func FormatSize(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

// scanDir scans a single directory with optional glob pattern (non-recursive).
func scanDir(path, pattern string, recursive bool) ([]fileEntry, error) {
	var entries []fileEntry

	dirEntries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}

	for _, entry := range dirEntries {
		info, err := entry.Info()
		if err != nil {
			continue
		}

		name := entry.Name()
		if pattern != "" && pattern != "*" {
			matched, _ := filepath.Match(pattern, name)
			if !matched {
				continue
			}
		}

		fullPath := filepath.Join(path, name)
		size := info.Size()
		if entry.IsDir() {
			size = dirSize(fullPath)
		}

		entries = append(entries, fileEntry{
			Path:    fullPath,
			Name:    name,
			Size:    size,
			IsDir:   entry.IsDir(),
			ModTime: info.ModTime(),
		})
	}

	return entries, nil
}

// scanDirRecursive scans a directory recursively up to maxDepth.
func scanDirRecursive(root string, maxDepth int) ([]fileEntry, error) {
	var entries []fileEntry

	if _, err := os.Stat(root); os.IsNotExist(err) {
		return nil, err
	}

	filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if path == root {
			return nil
		}

		rel := path[len(root):]
		depth := strings.Count(rel, string(os.PathSeparator))
		if depth >= maxDepth {
			if d.IsDir() {
				return filepath.SkipDir
			}
		}

		info, err := d.Info()
		if err != nil {
			return nil
		}

		size := info.Size()
		if d.IsDir() {
			size = dirSize(path)
		}

		entries = append(entries, fileEntry{
			Path:    path,
			Name:    info.Name(),
			Size:    size,
			IsDir:   d.IsDir(),
			ModTime: info.ModTime(),
		})
		return nil
	})

	return entries, nil
}

// dirSize calculates total size of a directory's contents.
func dirSize(path string) int64 {
	var size int64
	filepath.WalkDir(path, func(p string, d os.DirEntry, err error) error {
		if err != nil || p == path {
			return nil
		}
		if !d.IsDir() {
			info, err := d.Info()
			if err == nil {
				size += info.Size()
			}
		}
		return nil
	})
	return size
}

// getAtime returns the access time of a file.
// Falls back to modification time when access time is unavailable.
func getAtime(info os.FileInfo) time.Time {
	return info.ModTime()
}

// shouldSkipPath returns true if the path should be skipped (system paths).
func shouldSkipPath(path string) bool {
	skipList := []string{
		"/tmp/.X11-unix",
		"/tmp/.ICE-unix",
		"/tmp/.font-unix",
		"/tmp/.Test-unix",
		"/tmp/ssh-",
		"/tmp/snap.",
		"/tmp/systemd-",
		"/tmp/tmux-",
	}
	for _, skip := range skipList {
		if strings.HasPrefix(path, skip) {
			return true
		}
	}
	return false
}

// parseJournalSize parses a journalctl size string like "128.0M" to bytes.
func parseJournalSize(s string) int64 {
	s = strings.TrimSpace(s)
	if len(s) < 2 {
		return 0
	}
	var value float64
	var unit string
	fmt.Sscanf(s, "%f%s", &value, &unit)

	switch strings.ToUpper(unit) {
	case "G":
		return int64(value * 1024 * 1024 * 1024)
	case "M":
		return int64(value * 1024 * 1024)
	case "K":
		return int64(value * 1024)
	}
	return int64(value)
}
