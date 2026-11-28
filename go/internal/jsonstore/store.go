package jsonstore

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Migration upgrades a raw document from version n to n+1.
type Migration func(map[string]any) map[string]any

// StoreError carries the file and (when known) the line of a parse failure.
type StoreError struct {
	File    string
	Line    int
	Message string
}

func (e *StoreError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("%s:%d: %s", e.File, e.Line, e.Message)
	}
	return e.File + ": " + e.Message
}

// Options configure a JSONFile. Decode applies defaults + validation (shared.Decode does both).
type Options[T any] struct {
	Decode     func([]byte) (T, error)
	Version    int
	Migrations map[int]Migration
	Defaults   func() T
	Validate   func(T) error
	BackupDir  string
	Codec      Codec
}

// JSONFile is one validated JSON document on disk with atomic writes and self-healing reads.
type JSONFile[T any] struct {
	File  string
	opts  Options[T]
	mu    sync.RWMutex
	cache *T
}

func NewJSONFile[T any](file string, opts Options[T]) *JSONFile[T] {
	abs, _ := filepath.Abs(file)
	return &JSONFile[T]{File: abs, opts: opts}
}

// Get returns the cached value from the last load/save (nil before the first load).
func (j *JSONFile[T]) Get() *T {
	j.mu.RLock()
	defer j.mu.RUnlock()
	return j.cache
}

func (j *JSONFile[T]) set(v T) {
	j.mu.Lock()
	j.cache = &v
	j.mu.Unlock()
}

// Migrate runs migrations from the document's schemaVersion up to version.
func Migrate(data map[string]any, version int, migrations map[int]Migration) (map[string]any, error) {
	v := 1
	if f, ok := data["schemaVersion"].(float64); ok {
		v = int(f)
	}
	if v > version {
		return nil, fmt.Errorf("file schemaVersion %d is newer than supported %d", v, version)
	}
	for v < version {
		m, ok := migrations[v]
		if !ok {
			return nil, fmt.Errorf("missing migration %d -> %d", v, v+1)
		}
		data = m(data)
		data["schemaVersion"] = float64(v + 1)
		v++
	}
	return data, nil
}

func jsonErrorLine(text []byte, err error) int {
	var se *json.SyntaxError
	if errors.As(err, &se) {
		return strings.Count(string(text[:min(int(se.Offset), len(text))]), "\n") + 1
	}
	return 0
}

// Parse validates text without touching disk or cache.
func (j *JSONFile[T]) Parse(text []byte) (T, error) {
	var zero T
	var raw any
	if err := json.Unmarshal(text, &raw); err != nil {
		return zero, &StoreError{File: j.File, Line: jsonErrorLine(text, err), Message: "invalid JSON: " + err.Error()}
	}
	if j.opts.Version > 0 {
		m, ok := raw.(map[string]any)
		if !ok {
			return zero, &StoreError{File: j.File, Message: "validation failed: expected an object"}
		}
		mig, err := Migrate(m, j.opts.Version, j.opts.Migrations)
		if err != nil {
			return zero, &StoreError{File: j.File, Message: "validation failed: " + err.Error()}
		}
		if text, err = json.Marshal(mig); err != nil {
			return zero, err
		}
	}
	v, err := j.opts.Decode(text)
	if err == nil && j.opts.Validate != nil {
		err = j.opts.Validate(v)
	}
	if err != nil {
		return zero, &StoreError{File: j.File, Message: "validation failed: " + err.Error()}
	}
	return v, nil
}

// Load reads and validates the file. Corrupt files are quarantined and restored from backup.
func (j *JSONFile[T]) Load() (T, error) {
	return WithLock(j.File, func() (T, error) {
		var zero T
		raw, err := os.ReadFile(j.File)
		if errors.Is(err, fs.ErrNotExist) {
			if j.opts.Defaults == nil {
				return zero, &StoreError{File: j.File, Message: "file not found"}
			}
			d := j.opts.Defaults()
			return d, j.writeUnlocked(d)
		}
		if err != nil {
			return zero, err
		}
		text := raw
		if j.opts.Codec != nil {
			if text, err = j.opts.Codec.Decode(raw); err != nil {
				return j.recover(raw, err)
			}
		}
		v, err := j.Parse(text)
		if err != nil {
			return j.recover(raw, err)
		}
		j.set(v)
		return v, nil
	})
}

func (j *JSONFile[T]) recover(raw []byte, cause error) (T, error) {
	var zero T
	_ = os.WriteFile(fmt.Sprintf("%s.corrupt-%d", j.File, time.Now().UnixMilli()), raw, 0o644)
	if j.opts.BackupDir != "" {
		if text, ok := RestoreLatest(j.opts.BackupDir, filepath.Base(j.File), j.opts.Codec); ok {
			if v, err := j.Parse(text); err == nil {
				return v, j.writeUnlocked(v)
			}
		}
	}
	if j.opts.Defaults != nil {
		d := j.opts.Defaults()
		return d, j.writeUnlocked(d)
	}
	return zero, cause
}

func (j *JSONFile[T]) encode(v T) ([]byte, error) {
	if j.opts.Version == 0 {
		return StableStringify(v)
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return StableStringify(v)
	}
	m["schemaVersion"] = j.opts.Version
	return StableStringify(m)
}

func (j *JSONFile[T]) writeUnlocked(v T) error {
	// round-trip through Decode so saved data is normalised and validated exactly like loaded data
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if v, err = j.opts.Decode(raw); err != nil {
		return err
	}
	if j.opts.Validate != nil {
		if err := j.opts.Validate(v); err != nil {
			return err
		}
	}
	out, err := j.encode(v)
	if err != nil {
		return err
	}
	if j.opts.BackupDir != "" {
		_ = SnapshotFile(j.File, j.opts.BackupDir, 5)
	}
	if err := AtomicWrite(j.File, out, j.opts.Codec); err != nil {
		return err
	}
	j.set(v)
	return nil
}

// Save validates and persists v.
func (j *JSONFile[T]) Save(v T) error {
	return Lock(j.File, func() error { return j.writeUnlocked(v) })
}

// Update is a read-modify-write under the file lock.
func (j *JSONFile[T]) Update(fn func(*T) error) (T, error) {
	return WithLock(j.File, func() (T, error) {
		var cur T
		raw, err := ReadDecoded(j.File, j.opts.Codec)
		switch {
		case errors.Is(err, fs.ErrNotExist) && j.opts.Defaults != nil:
			cur = j.opts.Defaults()
		case err != nil:
			return cur, err
		default:
			if cur, err = j.Parse(raw); err != nil {
				return cur, err
			}
		}
		if err := fn(&cur); err != nil {
			return cur, err
		}
		return cur, j.writeUnlocked(cur)
	})
}
