package scanner

import (
	"context"
	"crypto/sha1"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"
)

// RiskLevel represents the risk of cleaning an item.
type RiskLevel string

const (
	RiskSafe    RiskLevel = "safe"
	RiskCaution RiskLevel = "caution"
	RiskDanger  RiskLevel = "danger"
)

// FileItem represents a single file or directory found during scanning.
type FileItem struct {
	ID          string    `json:"id"`
	Path        string    `json:"path"`
	Name        string    `json:"name"`
	Size        int64     `json:"size"`
	SizeHuman   string    `json:"size_human"`
	Category    string    `json:"category"`
	Risk        RiskLevel `json:"risk"`
	Description string    `json:"description"`
	ModTime     time.Time `json:"mod_time"`
	IsDir       bool      `json:"is_dir"`
}

// ScanStatus represents the current state of a scan.
type ScanStatus string

const (
	StatusPending   ScanStatus = "pending"
	StatusRunning   ScanStatus = "running"
	StatusCompleted ScanStatus = "completed"
	StatusError     ScanStatus = "error"
)

// ScanResult holds the results of a scan operation.
type ScanResult struct {
	ID        string      `json:"id"`
	Status    ScanStatus  `json:"status"`
	Progress  int         `json:"progress"` // 0-100
	Items     []*FileItem `json:"items"`
	TotalSize int64       `json:"total_size"`
	StartedAt time.Time   `json:"started_at"`
	EndedAt   *time.Time  `json:"ended_at,omitempty"`
	Error     string      `json:"error,omitempty"`
	mu        sync.RWMutex
}

// Category defines a scanning category.
type Category struct {
	Name        string                                         `json:"name"`
	Risk        RiskLevel                                      `json:"risk"`
	Description string                                         `json:"description"`
	Scan        func(ctx context.Context) ([]*FileItem, error) `json:"-"`
}

// Scanner manages the scanning process.
type Scanner struct {
	categories []Category
	mu         sync.RWMutex
	scans      map[string]*ScanResult
}

var (
	ErrScanNotFound     = errors.New("扫描不存在")
	ErrScanNotCompleted = errors.New("扫描尚未完成")
	ErrItemNotFound     = errors.New("清理项不存在")
)

// New creates a new Scanner with all categories registered.
func New() *Scanner {
	s := &Scanner{
		scans: make(map[string]*ScanResult),
	}
	s.registerCategories()
	return s
}

// registerCategories registers all scan categories.
func (s *Scanner) registerCategories() {
	s.categories = []Category{
		{
			Name:        "apt_cache",
			Risk:        RiskSafe,
			Description: "APT 软件包缓存",
			Scan:        ScanAptCache,
		},
		{
			Name:        "temp_files",
			Risk:        RiskSafe,
			Description: "临时文件",
			Scan:        ScanTempFiles,
		},
		{
			Name:        "system_logs",
			Risk:        RiskCaution,
			Description: "过期系统日志",
			Scan:        ScanSystemLogs,
		},
		{
			Name:        "trash",
			Risk:        RiskSafe,
			Description: "回收站",
			Scan:        ScanTrash,
		},
		{
			Name:        "thumbnails",
			Risk:        RiskSafe,
			Description: "缩略图缓存",
			Scan:        ScanThumbnails,
		},
		{
			Name:        "pip_npm_cache",
			Risk:        RiskSafe,
			Description: "pip/npm 缓存",
			Scan:        ScanPipNpmCache,
		},
	}
}

// GetCategories returns all registered scan categories.
func (s *Scanner) GetCategories() []Category {
	return s.categories
}

// StartScan begins a new scan and returns the scan ID.
func (s *Scanner) StartScan() string {
	id := fmt.Sprintf("scan_%d", time.Now().UnixNano())

	result := &ScanResult{
		ID:        id,
		Status:    StatusPending,
		StartedAt: time.Now(),
	}

	s.mu.Lock()
	s.scans[id] = result
	s.mu.Unlock()

	go s.runScan(result)

	return id
}

// runScan executes all categories sequentially to stay gentle on low-power NAS devices.
func (s *Scanner) runScan(result *ScanResult) {
	result.mu.Lock()
	result.Status = StatusRunning
	result.mu.Unlock()

	ctx := context.Background()
	totalCats := len(s.categories)
	var allItems []*FileItem
	var totalSize int64
	var mu sync.Mutex

	for i, cat := range s.categories {
		items, err := cat.Scan(ctx)
		if err != nil {
			log.Printf("Scan category %s error: %v", cat.Name, err)
		}

		if items != nil {
			mu.Lock()
			for _, item := range items {
				item.ID = makeItemID(cat.Name, item.Path)
				item.Category = cat.Name
				item.Risk = cat.Risk
				if item.Description == "" {
					item.Description = cat.Description
				}
			}
			allItems = append(allItems, items...)
			for _, item := range items {
				totalSize += item.Size
			}
			mu.Unlock()
		}

		// Update progress
		result.mu.Lock()
		result.Progress = (i + 1) * 100 / totalCats
		result.mu.Unlock()
	}

	endTime := time.Now()
	result.mu.Lock()
	result.Status = StatusCompleted
	result.Items = allItems
	result.TotalSize = totalSize
	result.EndedAt = &endTime
	result.Progress = 100
	result.mu.Unlock()
}

// GetScan retrieves a scan by ID.
func (s *Scanner) GetScan(id string) *ScanResult {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.scans[id]
}

// GetItemsByID returns a validated copy of scan items selected by the user.
func (s *Scanner) GetItemsByID(scanID string, itemIDs []string) ([]FileItem, error) {
	result := s.GetScan(scanID)
	if result == nil {
		return nil, ErrScanNotFound
	}

	result.mu.RLock()
	defer result.mu.RUnlock()

	if result.Status != StatusCompleted {
		return nil, ErrScanNotCompleted
	}

	byID := make(map[string]*FileItem, len(result.Items))
	for _, item := range result.Items {
		byID[item.ID] = item
	}

	selected := make([]FileItem, 0, len(itemIDs))
	seen := make(map[string]bool, len(itemIDs))
	for _, id := range itemIDs {
		if id == "" || seen[id] {
			continue
		}
		item := byID[id]
		if item == nil {
			return nil, fmt.Errorf("%w: %s", ErrItemNotFound, id)
		}
		copy := *item
		selected = append(selected, copy)
		seen[id] = true
	}

	if len(selected) == 0 {
		return nil, ErrItemNotFound
	}

	return selected, nil
}

func makeItemID(category, path string) string {
	sum := sha1.Sum([]byte(category + "\x00" + path))
	return fmt.Sprintf("%s_%x", category, sum[:8])
}
