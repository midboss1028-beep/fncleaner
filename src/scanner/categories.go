package scanner

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ScanAptCache scans APT package cache directory.
func ScanAptCache(ctx context.Context) ([]*FileItem, error) {
	paths := []string{
		"/var/cache/apt/archives",
	}

	var items []*FileItem
	for _, p := range paths {
		found, err := scanDir(p, "*.deb", false)
		if err != nil {
			continue // path doesn't exist on this system
		}
		for _, f := range found {
			items = append(items, &FileItem{
				Path:        f.Path,
				Name:        f.Name,
				Size:        f.Size,
				SizeHuman:   FormatSize(f.Size),
				IsDir:       f.IsDir,
				ModTime:     f.ModTime,
				Description: "APT 缓存包",
			})
		}
	}
	return items, nil
}

// ScanTempFiles scans temporary directories for old files.
func ScanTempFiles(ctx context.Context) ([]*FileItem, error) {
	paths := []string{"/tmp", "/var/tmp"}
	cutoff := time.Now().Add(-24 * time.Hour)

	var items []*FileItem
	for _, p := range paths {
		entries, err := os.ReadDir(p)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			info, err := entry.Info()
			if err != nil {
				continue
			}
			// Skip files accessed within last 24 hours
			atime := getAtime(info)
			if atime.After(cutoff) {
				continue
			}

			fullPath := filepath.Join(p, entry.Name())
			// Skip system sockets and special files
			if !info.Mode().IsRegular() && !info.Mode().IsDir() {
				continue
			}
			// Skip important system directories
			if shouldSkipPath(fullPath) {
				continue
			}

			size := info.Size()
			if entry.IsDir() {
				size = dirSize(fullPath)
			}

			if size > 0 || entry.IsDir() {
				typeName := "目录"
				if !entry.IsDir() {
					typeName = "文件"
				}
				items = append(items, &FileItem{
					Path:        fullPath,
					Name:        entry.Name(),
					Size:        size,
					SizeHuman:   FormatSize(size),
					IsDir:       entry.IsDir(),
					ModTime:     info.ModTime(),
					Description: fmt.Sprintf("超过24小时未访问的临时%s", typeName),
				})
			}
		}
	}
	return items, nil
}

// ScanSystemLogs scans for old system log files.
func ScanSystemLogs(ctx context.Context) ([]*FileItem, error) {
	paths := []string{"/var/log"}

	var items []*FileItem
	for _, p := range paths {
		entries, err := os.ReadDir(p)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			name := entry.Name()
			// Match rotated/compressed log files
			if !strings.HasSuffix(name, ".gz") &&
				!strings.HasSuffix(name, ".old") &&
				!strings.Contains(name, ".log.") &&
				!strings.HasPrefix(name, "syslog.") &&
				!strings.HasPrefix(name, "kern.log.") &&
				!strings.HasPrefix(name, "auth.log.") {
				continue
			}

			info, err := entry.Info()
			if err != nil {
				continue
			}

			fullPath := filepath.Join(p, name)
			size := info.Size()

			items = append(items, &FileItem{
				Path:        fullPath,
				Name:        name,
				Size:        size,
				SizeHuman:   FormatSize(size),
				IsDir:       false,
				ModTime:     info.ModTime(),
				Description: "过期日志文件",
			})
		}
	}

	// Also check journal size
	items = append(items, scanJournalSize()...)

	return items, nil
}

func scanJournalSize() []*FileItem {
	out, err := exec.Command("journalctl", "--disk-usage").Output()
	if err != nil {
		return nil
	}
	line := strings.TrimSpace(string(out))
	if strings.Contains(line, "take up") {
		parts := strings.Fields(line)
		for _, p := range parts {
			if strings.HasSuffix(p, "M") || strings.HasSuffix(p, "G") || strings.HasSuffix(p, "K") {
				size := parseJournalSize(p)
				return []*FileItem{{
					Path:        "/var/log/journal",
					Name:        "systemd journal",
					Size:        size,
					SizeHuman:   p,
					IsDir:       true,
					Description: "systemd 日志（可通过 journalctl --vacuum-size 清理）",
				}}
			}
		}
	}
	return nil
}

// ScanTrash scans common trash/recycle locations.
func ScanTrash(ctx context.Context) ([]*FileItem, error) {
	trashPaths := []string{
		"/vol1/@ recycle",
		"/vol2/@ recycle",
		"/vol3/@ recycle",
		"/vol4/@ recycle",
		filepath.Join(os.Getenv("HOME"), ".local/share/Trash"),
	}

	var items []*FileItem
	for _, p := range trashPaths {
		found, err := scanDirRecursive(p, 3)
		if err != nil {
			continue
		}
		for _, f := range found {
			items = append(items, &FileItem{
				Path:        f.Path,
				Name:        f.Name,
				Size:        f.Size,
				SizeHuman:   FormatSize(f.Size),
				IsDir:       f.IsDir,
				ModTime:     f.ModTime,
				Description: "回收站文件",
			})
		}
	}

	return items, nil
}

// ScanThumbnails scans thumbnail cache directories.
func ScanThumbnails(ctx context.Context) ([]*FileItem, error) {
	home := os.Getenv("HOME")
	if home == "" {
		home = "/root"
	}
	paths := []string{
		filepath.Join(home, ".cache/thumbnails"),
		filepath.Join(home, ".thumbnails"),
	}

	var items []*FileItem
	for _, p := range paths {
		found, err := scanDirRecursive(p, 3)
		if err != nil {
			continue
		}
		for _, f := range found {
			items = append(items, &FileItem{
				Path:        f.Path,
				Name:        f.Name,
				Size:        f.Size,
				SizeHuman:   FormatSize(f.Size),
				IsDir:       f.IsDir,
				ModTime:     f.ModTime,
				Description: "缩略图缓存",
			})
		}
	}
	return items, nil
}

// ScanPipNpmCache scans pip and npm cache directories.
func ScanPipNpmCache(ctx context.Context) ([]*FileItem, error) {
	home := os.Getenv("HOME")
	if home == "" {
		home = "/root"
	}
	cachePaths := map[string]string{
		filepath.Join(home, ".cache/pip"):    "pip 缓存",
		filepath.Join(home, ".npm/_cacache"): "npm 缓存",
		filepath.Join(home, ".cache/yarn"):   "yarn 缓存",
	}

	var items []*FileItem
	for p, desc := range cachePaths {
		if _, err := os.Stat(p); os.IsNotExist(err) {
			continue
		}
		size := dirSize(p)
		if size > 0 {
			items = append(items, &FileItem{
				Path:        p,
				Name:        filepath.Base(p),
				Size:        size,
				SizeHuman:   FormatSize(size),
				IsDir:       true,
				Description: desc,
			})
		}
	}
	return items, nil
}

// ScanEmptyDirs scans for empty directories in common locations.
func ScanEmptyDirs(ctx context.Context) ([]*FileItem, error) {
	scanRoots := []string{"/home", "/vol1", "/vol2", "/vol3", "/vol4"}
	skipPrefixes := []string{"@app", "@eaDir", ".@__thumb", "#recycle", "@ recycle"}

	var items []*FileItem
	for _, root := range scanRoots {
		if _, err := os.Stat(root); os.IsNotExist(err) {
			continue
		}

		filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if !d.IsDir() {
				return nil
			}
			if path == root {
				return nil
			}
			base := filepath.Base(path)
			for _, prefix := range skipPrefixes {
				if strings.HasPrefix(base, prefix) {
					return filepath.SkipDir
				}
			}

			entries, err := os.ReadDir(path)
			if err != nil {
				return nil
			}
			if len(entries) == 0 {
				info, _ := d.Info()
				modTime := time.Now()
				if info != nil {
					modTime = info.ModTime()
				}
				items = append(items, &FileItem{
					Path:        path,
					Name:        base,
					Size:        0,
					SizeHuman:   "0 B",
					IsDir:       true,
					ModTime:     modTime,
					Description: "空目录",
				})
				return nil
			}

			depth := strings.Count(path[len(root):], string(os.PathSeparator))
			if depth > 4 {
				return filepath.SkipDir
			}
			return nil
		})
	}
	return items, nil
}
