package sim

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// MemFS is an in-memory FS implementation for simulation testing.
// It stores files in a map and tracks directories implicitly.
type MemFS struct {
	mu    sync.RWMutex
	files map[string][]byte // path → contents
	dirs  map[string]bool   // path → exists

	// Symlinks stores source → target mappings.
	symlinks map[string]string
}

// NewMemFS returns an empty in-memory filesystem.
func NewMemFS() *MemFS {
	return &MemFS{
		files:    make(map[string][]byte),
		dirs:     make(map[string]bool),
		symlinks: make(map[string]string),
	}
}

func (m *MemFS) ReadFile(path string) ([]byte, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	data, ok := m.files[path]
	if !ok {
		return nil, &os.PathError{Op: "open", Path: path, Err: os.ErrNotExist}
	}
	cp := make([]byte, len(data))
	copy(cp, data)
	return cp, nil
}

func (m *MemFS) WriteFile(path string, data []byte, _ os.FileMode) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := make([]byte, len(data))
	copy(cp, data)
	m.files[path] = cp
	return nil
}

func (m *MemFS) AppendFile(path string, data []byte, _ os.FileMode) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	existing := m.files[path]
	combined := make([]byte, len(existing)+len(data))
	copy(combined, existing)
	copy(combined[len(existing):], data)
	m.files[path] = combined
	return nil
}

func (m *MemFS) MkdirAll(path string, _ os.FileMode) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.dirs[path] = true
	// Also mark parent directories as existing
	for p := filepath.Dir(path); p != path && p != "." && p != "/"; p = filepath.Dir(p) {
		m.dirs[p] = true
		path = p
	}
	return nil
}

func (m *MemFS) Stat(path string) (os.FileInfo, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	// Resolve symlinks first
	if target, ok := m.symlinks[path]; ok {
		return m.statLocked(target)
	}
	return m.statLocked(path)
}

func (m *MemFS) statLocked(path string) (os.FileInfo, error) {
	if _, ok := m.files[path]; ok {
		return memFileInfo{name: filepath.Base(path), size: int64(len(m.files[path]))}, nil
	}
	if m.dirs[path] {
		return memFileInfo{name: filepath.Base(path), dir: true}, nil
	}
	return nil, &os.PathError{Op: "stat", Path: path, Err: os.ErrNotExist}
}

func (m *MemFS) Lstat(path string) (os.FileInfo, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	// Lstat does NOT resolve symlinks
	if _, ok := m.symlinks[path]; ok {
		return memFileInfo{name: filepath.Base(path), symlink: true}, nil
	}
	return m.statLocked(path)
}

func (m *MemFS) Readlink(path string) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	target, ok := m.symlinks[path]
	if !ok {
		return "", &os.PathError{Op: "readlink", Path: path, Err: fmt.Errorf("not a symlink")}
	}
	return target, nil
}

// SetSymlink creates a symlink in the in-memory FS (for test setup).
func (m *MemFS) SetSymlink(source, target string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.symlinks[source] = target
}

// AllFiles returns a sorted list of all file paths in the FS (for assertions).
func (m *MemFS) AllFiles() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	paths := make([]string, 0, len(m.files))
	for p := range m.files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	return paths
}

// FilesUnder returns files under a given prefix (for assertions).
func (m *MemFS) FilesUnder(prefix string) []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var result []string
	for p := range m.files {
		if strings.HasPrefix(p, prefix) {
			result = append(result, p)
		}
	}
	sort.Strings(result)
	return result
}

// memFileInfo implements os.FileInfo for the in-memory FS.
type memFileInfo struct {
	name    string
	size    int64
	dir     bool
	symlink bool
}

func (fi memFileInfo) Name() string      { return fi.name }
func (fi memFileInfo) Size() int64       { return fi.size }
func (fi memFileInfo) IsDir() bool       { return fi.dir }
func (fi memFileInfo) ModTime() time.Time { return time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC) }
func (fi memFileInfo) Sys() interface{}  { return nil }

func (fi memFileInfo) Mode() os.FileMode {
	if fi.dir {
		return os.ModeDir | 0755
	}
	if fi.symlink {
		return os.ModeSymlink | 0777
	}
	return 0644
}
