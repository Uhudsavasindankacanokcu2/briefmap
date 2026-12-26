package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/Uhudsavasindankacanokcu2/briefmap/internal/model"
)

const SchemaVersion = "1.1"

// Entry holds cached structural parse output for one source file.
type Entry struct {
	ModTimeNano int64          `json:"mtime_nano"`
	Bytes       int            `json:"bytes"`
	Lang        string         `json:"lang"`
	IsTest      bool           `json:"is_test"`
	Tokens      int            `json:"tokens"`
	Imports     []string       `json:"imports,omitempty"`
	Symbols     []model.Symbol `json:"symbols,omitempty"`
}

// Store is a per-repository incremental symbol cache persisted outside the worktree.
type Store struct {
	Version string           `json:"version"`
	Root    string           `json:"root"`
	Entries map[string]Entry `json:"entries"`
}

// Stats summarizes the on-disk cache state for a repository.
type Stats struct {
	Path      string `json:"path"`
	Exists    bool   `json:"exists"`
	Entries   int    `json:"entries"`
	SizeBytes int64  `json:"size_bytes"`
}

// FilePath returns the deterministic cache path for a repository root.
func FilePath(root string) (string, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	base := os.Getenv("BRIEFMAP_CACHE_DIR")
	if base == "" {
		if d, err := os.UserCacheDir(); err == nil && d != "" {
			base = filepath.Join(d, "briefmap")
		} else {
			base = filepath.Join(os.TempDir(), "briefmap-cache")
		}
	}
	sum := sha256.Sum256([]byte(filepath.Clean(absRoot)))
	return filepath.Join(base, hex.EncodeToString(sum[:16])+".json"), nil
}

// Load reads an existing cache store for root, returning an empty store on miss.
func Load(root string) (*Store, string) {
	absRoot, _ := filepath.Abs(root)
	p, err := FilePath(absRoot)
	if err != nil {
		return &Store{Version: SchemaVersion, Root: absRoot, Entries: map[string]Entry{}}, ""
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return &Store{Version: SchemaVersion, Root: absRoot, Entries: map[string]Entry{}}, p
	}
	var st Store
	if err := json.Unmarshal(raw, &st); err != nil || st.Version != SchemaVersion || st.Entries == nil {
		return &Store{Version: SchemaVersion, Root: absRoot, Entries: map[string]Entry{}}, p
	}
	return &st, p
}

// Save writes the cache store atomically via a temp file + rename.
func Save(path string, st *Store) error {
	if path == "" || st == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	st.Version = SchemaVersion
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Clear removes the cache file for root if present.
func Clear(root string) (string, bool, error) {
	p, err := FilePath(root)
	if err != nil {
		return "", false, err
	}
	if err := os.Remove(p); err != nil {
		if os.IsNotExist(err) {
			return p, false, nil
		}
		return p, false, err
	}
	return p, true, nil
}

// Inspect returns size and entry count for root's cache file.
func Inspect(root string) (Stats, error) {
	p, err := FilePath(root)
	if err != nil {
		return Stats{}, err
	}
	info, err := os.Stat(p)
	if err != nil {
		if os.IsNotExist(err) {
			return Stats{Path: p, Exists: false}, nil
		}
		return Stats{}, err
	}
	st, _ := Load(root)
	return Stats{
		Path:      p,
		Exists:    true,
		Entries:   len(st.Entries),
		SizeBytes: info.Size(),
	}, nil
}
