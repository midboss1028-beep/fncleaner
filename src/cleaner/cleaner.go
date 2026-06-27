package cleaner

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"fncleaner/src/scanner"
)

// CleanStatus represents the state of a clean operation.
type CleanStatus string

const (
	CleanPending   CleanStatus = "pending"
	CleanRunning   CleanStatus = "running"
	CleanCompleted CleanStatus = "completed"
	CleanError     CleanStatus = "error"
)

// CleanItem represents a single item to be cleaned.
type CleanItem struct {
	Path  string            `json:"path"`
	Name  string            `json:"name"`
	Size  int64             `json:"size"`
	IsDir bool              `json:"is_dir"`
	Risk  scanner.RiskLevel `json:"risk"`
}

// CleanResult holds the result of a clean operation.
type CleanResult struct {
	ID           string         `json:"id"`
	Status       CleanStatus    `json:"status"`
	TotalItems   int            `json:"total_items"`
	CleanedItems int            `json:"cleaned_items"`
	FailedItems  int            `json:"failed_items"`
	FreedSpace   int64          `json:"freed_space"`
	Error        string         `json:"error,omitempty"`
	Failures     []CleanFailure `json:"failures,omitempty"`
	StartedAt    time.Time      `json:"started_at"`
	EndedAt      *time.Time     `json:"ended_at,omitempty"`
	BackupPath   string         `json:"backup_path,omitempty"`
	mu           sync.RWMutex
}

// CleanFailure records a failed clean attempt.
type CleanFailure struct {
	Path  string `json:"path"`
	Error string `json:"error"`
}

// Cleaner manages clean operations.
type Cleaner struct {
	backupDir string
	mu        sync.RWMutex
	cleans    map[string]*CleanResult
}

// New creates a new Cleaner.
func New(backupDir string) *Cleaner {
	os.MkdirAll(backupDir, 0755)
	return &Cleaner{
		backupDir: backupDir,
		cleans:    make(map[string]*CleanResult),
	}
}

// StartClean begins a clean operation for the given items.
func (c *Cleaner) StartClean(items []CleanItem) string {
	id := fmt.Sprintf("clean_%d", time.Now().UnixNano())

	result := &CleanResult{
		ID:         id,
		Status:     CleanPending,
		TotalItems: len(items),
		StartedAt:  time.Now(),
	}

	c.mu.Lock()
	c.cleans[id] = result
	c.mu.Unlock()

	go c.runClean(result, items)

	return id
}

// runClean executes the actual cleaning.
func (c *Cleaner) runClean(result *CleanResult, items []CleanItem) {
	result.mu.Lock()
	result.Status = CleanRunning
	result.mu.Unlock()

	if os.Geteuid() != 0 {
		failures := make([]CleanFailure, 0, len(items))
		for _, item := range items {
			failures = append(failures, CleanFailure{
				Path:  item.Path,
				Error: "应用未以 root 权限运行，无法清理系统目录。请升级到修正权限配置的版本后重新启用应用。",
			})
		}
		endTime := time.Now()
		result.mu.Lock()
		result.Status = CleanError
		result.FailedItems = len(items)
		result.Failures = failures
		result.Error = "应用未以 root 权限运行"
		result.EndedAt = &endTime
		result.mu.Unlock()
		return
	}

	// Create backup manifest before cleaning
	backupPath, err := createBackupManifest(c.backupDir, result.ID, items)
	if err != nil {
		log.Printf("Failed to create backup manifest: %v", err)
	}
	result.mu.Lock()
	result.BackupPath = backupPath
	result.mu.Unlock()

	var cleaned, failed int
	var freedSpace int64
	var failures []CleanFailure

	for _, item := range items {
		log.Printf("Cleaning: %s (%s)", item.Path, item.Name)

		var err error
		if filepath.Clean(item.Path) == "/var/log/journal" {
			err = vacuumJournal()
		} else if item.IsDir {
			err = removeDir(item.Path)
		} else {
			err = removeFile(item.Path)
		}

		if err != nil {
			failed++
			failures = append(failures, CleanFailure{
				Path:  item.Path,
				Error: err.Error(),
			})
			log.Printf("Failed to clean %s: %v", item.Path, err)
		} else {
			cleaned++
			freedSpace += item.Size
		}

		result.mu.Lock()
		result.CleanedItems = cleaned
		result.FailedItems = failed
		result.FreedSpace = freedSpace
		result.Failures = failures
		result.mu.Unlock()
	}

	endTime := time.Now()
	result.mu.Lock()
	if failed > 0 && cleaned > 0 {
		result.Status = CleanCompleted
	} else if failed == result.TotalItems {
		result.Status = CleanError
		result.Error = "所有清理操作失败"
	} else {
		result.Status = CleanCompleted
	}
	result.EndedAt = &endTime
	result.mu.Unlock()

	log.Printf("Clean %s completed: %d cleaned, %d failed, %s freed",
		result.ID, cleaned, failed, FormatSize(freedSpace))
}

// removeFile removes a single file.
func removeFile(path string) error {
	path = filepath.Clean(path)
	if err := validateCleanTarget(path, false); err != nil {
		return err
	}

	// Verify the file exists and is a regular file
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // already gone, not an error
		}
		return fmt.Errorf("无法访问 %s: %w", path, err)
	}

	// Safety check: don't remove symlinks to unknown targets
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("跳过符号链接: %s", path)
	}

	if err := os.Remove(path); err != nil {
		return fmt.Errorf("删除失败: %w", err)
	}
	return nil
}

// removeDir removes a directory and all its contents.
func removeDir(path string) error {
	path = filepath.Clean(path)
	if err := validateCleanTarget(path, true); err != nil {
		return err
	}

	// Safety checks
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("无法访问 %s: %w", path, err)
	}

	if !info.IsDir() {
		return fmt.Errorf("不是目录: %s", path)
	}

	// Never delete these critical paths
	forbidden := []string{"/", "/bin", "/boot", "/dev", "/etc", "/lib", "/proc", "/root", "/sbin", "/sys", "/usr", "/var"}
	for _, f := range forbidden {
		if path == f {
			return fmt.Errorf("拒绝删除系统关键目录: %s", path)
		}
	}

	// Verify directory is not a mount point
	if isMountPoint(path) {
		return fmt.Errorf("拒绝删除挂载点: %s", path)
	}

	if err := os.RemoveAll(path); err != nil {
		return fmt.Errorf("删除目录失败: %w", err)
	}
	return nil
}

// isMountPoint checks if a path is a mount point.
func isMountPoint(path string) bool {
	// Simple check using /proc/mounts
	data, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return false
	}
	return contains(string(data), path+" ")
}

func validateCleanTarget(path string, isDir bool) error {
	if path == "" || !filepath.IsAbs(path) {
		return fmt.Errorf("拒绝清理非绝对路径: %s", path)
	}

	forbidden := []string{"/", "/bin", "/boot", "/dev", "/etc", "/lib", "/lib64", "/proc", "/root", "/run", "/sbin", "/sys", "/usr", "/var", "/vol1", "/vol2", "/vol3", "/vol4"}
	for _, f := range forbidden {
		if path == f {
			return fmt.Errorf("拒绝清理关键目录: %s", path)
		}
	}

	if path == "/var/log/journal" {
		return nil
	}

	allowedPrefixes := []string{
		"/var/cache/apt/archives/",
		"/tmp/",
		"/var/tmp/",
		"/var/log/",
		"/vol1/@ recycle/",
		"/vol2/@ recycle/",
		"/vol3/@ recycle/",
		"/vol4/@ recycle/",
		"/root/.cache/thumbnails/",
		"/root/.thumbnails/",
		"/root/.cache/pip/",
		"/root/.npm/_cacache/",
		"/root/.cache/yarn/",
	}

	for _, prefix := range allowedPrefixes {
		if strings.HasPrefix(path, prefix) {
			if isDir && strings.HasPrefix(path, "/var/log/") {
				return fmt.Errorf("拒绝直接删除日志目录: %s", path)
			}
			return nil
		}
	}

	return fmt.Errorf("路径不在清理白名单内: %s", path)
}

func vacuumJournal() error {
	out, err := exec.Command("journalctl", "--vacuum-size=100M").CombinedOutput()
	if err != nil {
		return fmt.Errorf("清理 systemd journal 失败: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && searchString(s, substr)
}

func searchString(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// GetClean retrieves a clean operation by ID.
func (c *Cleaner) GetClean(id string) *CleanResult {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.cleans[id]
}

// FormatSize formats bytes as human-readable string.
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
