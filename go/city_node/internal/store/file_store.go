package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"city_node/internal/domain"
)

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
	out := make([]domain.CitySnapshot, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(s.dir, e.Name()))
		if err != nil {
			return nil, err
		}
		var snap domain.CitySnapshot
		if err := json.Unmarshal(raw, &snap); err != nil {
			return nil, err
		}
		if snap.CityID != "" {
			out = append(out, snap)
		}
	}
	return out, nil
}

// Save 采用临时文件 + Rename 原子落盘，避免进程异常退出导致存档半写损坏
func (s *FileStore) Save(snap domain.CitySnapshot) error {
	raw, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return err
	}
	target := filepath.Join(s.dir, sanitizeFileName(snap.CityID)+".json")
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, target)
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
