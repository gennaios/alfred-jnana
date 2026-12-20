package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"time"

	aw "github.com/deanishe/awgo"
)

type Store struct {
	wf         *aw.Workflow
	dbPath     string
	coversDir  string
	defaultTTL time.Duration
}

func New(wf *aw.Workflow, dbPath string, coversDir string, defaultTTL time.Duration) *Store {
	if defaultTTL <= 0 {
		defaultTTL = 45 * time.Second
	}
	return &Store{
		wf:         wf,
		dbPath:     dbPath,
		coversDir:  coversDir,
		defaultTTL: defaultTTL,
	}
}

func (s *Store) dbFingerprint() string {
	info, err := os.Stat(s.dbPath)
	if err != nil {
		return "missing"
	}
	return fmt.Sprintf("%d:%d", info.Size(), info.ModTime().UTC().UnixNano())
}

func (s *Store) queryCacheKey(namespace string, query string) string {
	raw := fmt.Sprintf("%s|%s|%s", namespace, query, s.dbFingerprint())
	sum := sha256.Sum256([]byte(raw))
	return "jnana_q_" + hex.EncodeToString(sum[:12])
}

// LoadQuery loads cached items if fresh and matching the current jnana.db state.
func LoadQuery[T any](s *Store, namespace string, query string, dest *T) bool {
	if s == nil || s.wf == nil || s.wf.Cache == nil || s.defaultTTL <= 0 {
		return false
	}
	key := s.queryCacheKey(namespace, query)
	if !s.wf.Cache.Exists(key) {
		return false
	}
	if s.wf.Cache.Expired(key, s.defaultTTL) {
		return false
	}
	return s.wf.Cache.LoadJSON(key, dest) == nil
}

// SaveQuery stores query results in wf.Cache.
func SaveQuery[T any](s *Store, namespace string, query string, val T) {
	if s == nil || s.wf == nil || s.wf.Cache == nil || s.defaultTTL <= 0 {
		return
	}
	key := s.queryCacheKey(namespace, query)
	_ = s.wf.Cache.StoreJSON(key, val)
}

// CoverIcon returns a cached cover PNG icon if present, falling back to the file icon.
func (s *Store) CoverIcon(fileID string, filePath string) *aw.Icon {
	iconKey := "jnana_cover_" + fileID
	var cachedPath string
	if s != nil && s.wf != nil && s.wf.Cache != nil && !s.wf.Cache.Expired(iconKey, 10*time.Minute) {
		if s.wf.Cache.LoadJSON(iconKey, &cachedPath) == nil && cachedPath != "" {
			return &aw.Icon{
				Value: cachedPath,
				Type:  aw.IconTypeImage,
			}
		}
	}

	iconFile := filepath.Join(s.coversDir, fileID+".png")
	if info, err := os.Stat(iconFile); err == nil && !info.IsDir() {
		if s != nil && s.wf != nil && s.wf.Cache != nil {
			_ = s.wf.Cache.StoreJSON(iconKey, iconFile)
		}
		return &aw.Icon{
			Value: iconFile,
			Type:  aw.IconTypeImage,
		}
	}

	return &aw.Icon{
		Value: filePath,
		Type:  aw.IconTypeFileIcon,
	}
}
