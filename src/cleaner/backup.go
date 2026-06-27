package cleaner

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// BackupManifest records what was cleaned for potential recovery.
type BackupManifest struct {
	CleanID   string      `json:"clean_id"`
	CreatedAt time.Time   `json:"created_at"`
	Items     []CleanItem `json:"items"`
	TotalSize int64       `json:"total_size"`
}

// createBackupManifest writes a backup manifest to disk before cleaning.
func createBackupManifest(backupDir, cleanID string, items []CleanItem) (string, error) {
	var totalSize int64
	for _, item := range items {
		totalSize += item.Size
	}

	manifest := BackupManifest{
		CleanID:   cleanID,
		CreatedAt: time.Now(),
		Items:     items,
		TotalSize: totalSize,
	}

	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return "", fmt.Errorf("序列化备份清单失败: %w", err)
	}

	filename := fmt.Sprintf("backup_%s_%s.json", cleanID, time.Now().Format("20060102_150405"))
	path := filepath.Join(backupDir, filename)

	if err := os.WriteFile(path, data, 0644); err != nil {
		return "", fmt.Errorf("写入备份清单失败: %w", err)
	}

	return path, nil
}

// LoadBackupManifest reads a backup manifest from disk.
func LoadBackupManifest(path string) (*BackupManifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取备份清单失败: %w", err)
	}

	var manifest BackupManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("解析备份清单失败: %w", err)
	}

	return &manifest, nil
}

// ListBackupManifests lists all backup manifests in the backup directory.
func ListBackupManifests(backupDir string) ([]BackupManifest, error) {
	entries, err := os.ReadDir(backupDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	var manifests []BackupManifest
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		manifest, err := LoadBackupManifest(filepath.Join(backupDir, entry.Name()))
		if err != nil {
			continue
		}
		manifests = append(manifests, *manifest)
	}

	return manifests, nil
}
