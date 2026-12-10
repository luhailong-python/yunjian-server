package store

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"

	"city_node/internal/domain"
)

const CurrentCitySchemaVersion = 1

// CityStore 城池持久化接口（默认原子 JSON 文件实现，后续可无感替换为上游 MySQL/TiDB 实现）
type CityStore interface {
	LoadAll() ([]domain.CitySnapshot, error)
	Save(snap domain.CitySnapshot) error
}

type FileStore struct {
	dir string
}

func NewFileStore(dir string) (*FileStore, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &FileStore{dir: dir}, nil
}

func (s *FileStore) Dir() string {
	return s.dir
}

func (s *FileStore) LoadAll() ([]domain.CitySnapshot, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	out := make([]domain.CitySnapshot, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		var basePath string
		switch {
		case strings.HasSuffix(name, ".json"):
			basePath = filepath.Join(s.dir, name)
		case strings.HasSuffix(name, ".json.bak"):
			basePath = filepath.Join(s.dir, strings.TrimSuffix(name, ".bak"))
		default:
			continue
		}
		if seen[basePath] {
			continue
		}
		seen[basePath] = true

		var snap domain.CitySnapshot
		recovered, err := ReadFileWithBackup(basePath, func(raw []byte) error {
			return json.Unmarshal(raw, &snap)
		})
		if err != nil {
			log.Printf("city_store event=corrupt_city_skipped path=%s err=%v", basePath, err)
			continue
		}
		if recovered {
			log.Printf("city_store event=recovered_from_backup path=%s", basePath)
		}
		if snap.SchemaVersion <= 0 {
			snap.SchemaVersion = CurrentCitySchemaVersion
		}
		if snap.CityID != "" {
			out = append(out, snap)
		}
	}
	return out, nil
}

// Save 采用 Sync + .bak 轮转 + Rename 原子落盘，避免进程异常退出导致存档半写损坏
func (s *FileStore) Save(snap domain.CitySnapshot) error {
	if snap.SchemaVersion <= 0 {
		snap.SchemaVersion = CurrentCitySchemaVersion
	}
	raw, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	target := filepath.Join(s.dir, sanitizeFileName(snap.CityID)+".json")
	return WriteFileAtomic(target, raw)
}

func writeSyncedTemp(tmpPath string, data []byte) error {
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

// WriteFileAtomic 统一执行临时文件 Sync + 既有有效 JSON 备份为 .bak + 原子 Rename 覆盖
func WriteFileAtomic(target string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	if prev, err := os.ReadFile(target); err == nil && len(prev) > 0 && json.Valid(prev) {
		bak := target + ".bak"
		bakTmp := bak + ".tmp"
		if err := writeSyncedTemp(bakTmp, prev); err == nil {
			_ = os.Rename(bakTmp, bak)
		}
	}
	tmp := target + ".tmp"
	if err := writeSyncedTemp(tmp, data); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}

// ReadFileWithBackup 读取主 JSON 并在主文件损坏/缺失时自动回退读取 .bak 备份
func ReadFileWithBackup(target string, decode func([]byte) error) (bool, error) {
	raw, primaryErr := os.ReadFile(target)
	if primaryErr == nil {
		if err := decode(raw); err == nil {
			return false, nil
		} else {
			primaryErr = err
		}
	}
	bakRaw, bakErr := os.ReadFile(target + ".bak")
	if bakErr == nil {
		if err := decode(bakRaw); err == nil {
			return true, nil
		}
	}
	if errors.Is(primaryErr, os.ErrNotExist) && !errors.Is(bakErr, os.ErrNotExist) && bakErr != nil {
		return false, bakErr
	}
	return false, primaryErr
}

func sanitizeFileName(id string) string {
	var b strings.Builder
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "city"
	}
	return b.String()
}
