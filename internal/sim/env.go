// Package sim provides environment abstractions for deterministic simulation testing.
//
// All external I/O in the War Room application is routed through the Env struct,
// enabling TigerBeetle-style simulation testing with fault injection.
package sim

import (
	"math/rand"
	"os"
	"time"

	"github.com/iota-uz/warroom/debate"
	"github.com/iota-uz/warroom/internal/openrouter"
)

// Clock abstracts time for deterministic simulation.
type Clock interface {
	Now() time.Time
}

// FS abstracts filesystem operations. Method signatures mirror the os package 1:1.
type FS interface {
	ReadFile(path string) ([]byte, error)
	WriteFile(path string, data []byte, perm os.FileMode) error
	AppendFile(path string, data []byte, perm os.FileMode) error
	MkdirAll(path string, perm os.FileMode) error
	Stat(path string) (os.FileInfo, error)
	Lstat(path string) (os.FileInfo, error)
	Readlink(path string) (string, error)
}

// Env aggregates all injectable I/O dependencies.
// Every field must be non-nil for the application to function.
type Env struct {
	API      openrouter.OpenRouterAPI
	Provider debate.Provider
	FS       FS
	Clock    Clock
	Getenv   func(string) string
	Getwd    func() (string, error)
	Rand     *rand.Rand
}

// --- Live (production) implementations ---

// WallClock returns the real system time.
type WallClock struct{}

func (WallClock) Now() time.Time { return time.Now() }

// FixedClock returns a fixed time, advancing slightly on each call for uniqueness.
type FixedClock struct {
	T     time.Time
	calls int
}

func (c *FixedClock) Now() time.Time {
	c.calls++
	return c.T.Add(time.Duration(c.calls) * time.Second)
}

// NewFixedClock returns a FixedClock set to 2025-01-01T00:00:00Z.
func NewFixedClock() *FixedClock {
	return &FixedClock{T: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)}
}

// OSFS delegates to the real os package.
type OSFS struct{}

func (OSFS) ReadFile(path string) ([]byte, error)                 { return os.ReadFile(path) }
func (OSFS) WriteFile(path string, data []byte, perm os.FileMode) error { return os.WriteFile(path, data, perm) }
func (OSFS) MkdirAll(path string, perm os.FileMode) error         { return os.MkdirAll(path, perm) }
func (OSFS) Stat(path string) (os.FileInfo, error)                { return os.Stat(path) }
func (OSFS) Lstat(path string) (os.FileInfo, error)               { return os.Lstat(path) }
func (OSFS) Readlink(path string) (string, error)                 { return os.Readlink(path) }

func (OSFS) AppendFile(path string, data []byte, perm os.FileMode) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	_, err = f.Write(data)
	return err
}

// NewLiveEnv returns an Env wired to real I/O for production use.
func NewLiveEnv(api openrouter.OpenRouterAPI, provider debate.Provider) *Env {
	return &Env{
		API:      api,
		Provider: provider,
		FS:       OSFS{},
		Clock:    WallClock{},
		Getenv:   os.Getenv,
		Getwd:    os.Getwd,
		Rand:     nil, // nil → use global rand in Anonymizer
	}
}
