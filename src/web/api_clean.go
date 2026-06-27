package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"

	"fncleaner/src/cleaner"
	"fncleaner/src/scanner"
)

// handleClean handles POST /api/clean (start clean operation).
func (s *Server) handleClean(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		jsonError(w, http.StatusMethodNotAllowed, "仅支持 POST 请求")
		return
	}

	var req struct {
		ScanID  string   `json:"scan_id"`
		ItemIDs []string `json:"item_ids"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "无效的请求体: "+err.Error())
		return
	}

	if req.ScanID == "" {
		jsonError(w, http.StatusBadRequest, "缺少 scan_id，请先完成扫描")
		return
	}

	if len(req.ItemIDs) == 0 {
		jsonError(w, http.StatusBadRequest, "清理列表不能为空")
		return
	}

	items, err := s.scanner.GetItemsByID(req.ScanID, req.ItemIDs)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, scanner.ErrScanNotFound) {
			status = http.StatusNotFound
		}
		jsonError(w, status, err.Error())
		return
	}

	cleanItems := make([]cleaner.CleanItem, 0, len(items))
	for _, item := range items {
		cleanItems = append(cleanItems, cleaner.CleanItem{
			Path:  item.Path,
			Name:  item.Name,
			Size:  item.Size,
			IsDir: item.IsDir,
			Risk:  item.Risk,
		})
	}

	cleanID := s.cleaner.StartClean(cleanItems)
	jsonResponse(w, http.StatusAccepted, map[string]string{"clean_id": cleanID})
}

// handleCleanByID handles GET /api/clean/{id} (get clean status).
func (s *Server) handleCleanByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		jsonError(w, http.StatusMethodNotAllowed, "仅支持 GET 请求")
		return
	}

	id := extractID(r.URL.Path, "/api/clean/")
	if id == "" {
		jsonError(w, http.StatusBadRequest, "缺少 clean_id")
		return
	}

	clean := s.cleaner.GetClean(id)
	if clean == nil {
		jsonError(w, http.StatusNotFound, "清理操作不存在")
		return
	}

	jsonResponse(w, http.StatusOK, clean)
}

// handleHistory returns past clean operation history.
func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		jsonError(w, http.StatusMethodNotAllowed, "仅支持 GET 请求")
		return
	}

	backupDir := os.Getenv("FNCLEANER_DATA_DIR")
	if backupDir == "" {
		backupDir = "/var/lib/fncleaner"
	}
	backupDir = filepath.Join(backupDir, "backups")

	manifests, err := cleaner.ListBackupManifests(backupDir)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "读取历史记录失败: "+err.Error())
		return
	}

	if manifests == nil {
		manifests = []cleaner.BackupManifest{}
	}

	jsonResponse(w, http.StatusOK, manifests)
}
