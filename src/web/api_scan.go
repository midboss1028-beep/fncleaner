package web

import (
	"fmt"
	"net/http"
	"strings"
	"syscall"

	"fncleaner/src/scanner"
)

// handleOverview returns system disk usage overview.
func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		jsonError(w, http.StatusMethodNotAllowed, "仅支持 GET 请求")
		return
	}

	type DiskInfo struct {
		Path        string  `json:"path"`
		Total       uint64  `json:"total"`
		Used        uint64  `json:"used"`
		Free        uint64  `json:"free"`
		UsedPercent float64 `json:"used_percent"`
		TotalHuman  string  `json:"total_human"`
		UsedHuman   string  `json:"used_human"`
		FreeHuman   string  `json:"free_human"`
	}

	type Overview struct {
		Disks      []DiskInfo         `json:"disks"`
		Categories []scanner.Category `json:"categories"`
	}

	overview := Overview{
		Categories: s.scanner.GetCategories(),
	}

	// Get disk usage for root filesystem
	paths := []string{"/", "/vol1", "/vol2", "/vol3", "/vol4"}
	for _, path := range paths {
		var stat syscall.Statfs_t
		if err := syscall.Statfs(path, &stat); err != nil {
			continue
		}

		total := stat.Blocks * uint64(stat.Bsize)
		free := stat.Bfree * uint64(stat.Bsize)
		used := total - free
		usedPercent := 0.0
		if total > 0 {
			usedPercent = float64(used) / float64(total) * 100
		}

		// Skip 0-byte filesystems
		if total == 0 {
			continue
		}

		overview.Disks = append(overview.Disks, DiskInfo{
			Path:        path,
			Total:       total,
			Used:        used,
			Free:        free,
			UsedPercent: usedPercent,
			TotalHuman:  formatBytes(total),
			UsedHuman:   formatBytes(used),
			FreeHuman:   formatBytes(free),
		})
	}

	jsonResponse(w, http.StatusOK, overview)
}

// handleCategories returns available scan categories.
func (s *Server) handleCategories(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		jsonError(w, http.StatusMethodNotAllowed, "仅支持 GET 请求")
		return
	}
	jsonResponse(w, http.StatusOK, s.scanner.GetCategories())
}

// handleScan handles POST /api/scan (start scan) and GET /api/scan (list scans).
func (s *Server) handleScan(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "POST":
		scanID := s.scanner.StartScan()
		jsonResponse(w, http.StatusAccepted, map[string]string{"scan_id": scanID})
	default:
		jsonError(w, http.StatusMethodNotAllowed, "仅支持 POST（启动扫描）请求")
	}
}

// handleScanByID handles GET /api/scan/{id} and GET /api/scan/{id}/results.
func (s *Server) handleScanByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		jsonError(w, http.StatusMethodNotAllowed, "仅支持 GET 请求")
		return
	}

	id := extractID(r.URL.Path, "/api/scan/")
	if id == "" {
		jsonError(w, http.StatusBadRequest, "缺少 scan_id")
		return
	}

	scan := s.scanner.GetScan(id)
	if scan == nil {
		jsonError(w, http.StatusNotFound, "扫描不存在")
		return
	}

	// /api/scan/{id}/results -> return full results
	if strings.HasSuffix(r.URL.Path, "/results") {
		jsonResponse(w, http.StatusOK, scan)
		return
	}

	// /api/scan/{id} -> return status only
	jsonResponse(w, http.StatusOK, map[string]interface{}{
		"id":         scan.ID,
		"status":     scan.Status,
		"progress":   scan.Progress,
		"total_size": scan.TotalSize,
		"item_count": len(scan.Items),
		"started_at": scan.StartedAt,
	})
}

func formatBytes(bytes uint64) string {
	const unit = 1024.0
	if bytes < 1024 {
		return fmt.Sprintf("%d B", bytes)
	}
	div := unit
	exp := 0
	for n := bytes / 1024; n >= 1024; n /= 1024 {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/div, "KMGTPE"[exp])
}
