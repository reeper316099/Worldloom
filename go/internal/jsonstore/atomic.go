// Package jsonstore is Worldloom's storage engine (Go port of packages/jsonstore): atomic writes,
// per-key locks, stable JSON, validated documents with migrations, encryption codec, backups,
// a recursive file watcher and a single-instance lock.
package jsonstore

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"
)

var locks sync.Map // key -> *sync.Mutex

// WithLock serialises work on the same key (usually an absolute file path).
func WithLock[T any](key string, fn func() (T, error)) (T, error) {
	m, _ := locks.LoadOrStore(key, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()
	return fn()
}

// Lock runs fn while holding the key's lock.
func Lock(key string, fn func() error) error {
	_, err := WithLock(key, func() (struct{}, error) { return struct{}{}, fn() })
	return err
}

var counter atomic.Int64

// AtomicWrite writes via a temp file in the same directory: write -> fsync -> rename.
// With a codec the bytes are encoded (encrypted) first.
func AtomicWrite(file string, data []byte, codec Codec) error {
	if codec != nil {
		var err error
		if data, err = codec.Encode(data); err != nil {
			return err
		}
	}
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(dir, fmt.Sprintf(".%s.%d.%d.tmp", filepath.Base(file), os.Getpid(), counter.Add(1)))
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = renameRetry(tmp, file)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

// StableStringify renders JSON with sorted keys, 2-space indent and a trailing newline, without
// HTML escaping and without nil members (byte-compatible with the TypeScript stableStringify).
func StableStringify(v any) ([]byte, error) {
	var generic any
	switch v.(type) {
	case map[string]any, []any, string, float64, bool, nil, json.Number:
		generic = v
	default:
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&generic); err != nil {
			return nil, err
		}
	}
	var buf bytes.Buffer
	buf.Grow(256)
	if err := writeStable(&buf, generic, 0); err != nil {
		return nil, err
	}
	buf.WriteByte('\n')
	return buf.Bytes(), nil
}

func writeString(buf *bytes.Buffer, s string) {
	// json.Marshal escapes <, > and &; the TypeScript output keeps them, so unescape those three.
	b, _ := json.Marshal(s)
	if bytes.IndexByte(b, '\\') >= 0 {
		b = bytes.ReplaceAll(b, []byte(`\u003c`), []byte("<"))
		b = bytes.ReplaceAll(b, []byte(`\u003e`), []byte(">"))
		b = bytes.ReplaceAll(b, []byte(`\u0026`), []byte("&"))
	}
	buf.Write(b)
}

func indent(buf *bytes.Buffer, depth int) {
	buf.WriteByte('\n')
	for i := 0; i < depth; i++ {
		buf.WriteString("  ")
	}
}

func writeStable(buf *bytes.Buffer, v any, depth int) error {
	switch x := v.(type) {
	case nil:
		buf.WriteString("null")
	case bool:
		if x {
			buf.WriteString("true")
		} else {
			buf.WriteString("false")
		}
	case string:
		writeString(buf, x)
	case json.Number:
		buf.WriteString(string(x))
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k, val := range x {
			if val != nil {
				keys = append(keys, k)
			}
		}
		if len(keys) == 0 {
			buf.WriteString("{}")
			return nil
		}
		sort.Strings(keys)
		buf.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				buf.WriteByte(',')
			}
			indent(buf, depth+1)
			writeString(buf, k)
			buf.WriteString(": ")
			if err := writeStable(buf, x[k], depth+1); err != nil {
				return err
			}
		}
		indent(buf, depth)
		buf.WriteByte('}')
	case []any:
		if len(x) == 0 {
			buf.WriteString("[]")
			return nil
		}
		buf.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				buf.WriteByte(',')
			}
			indent(buf, depth+1)
			if err := writeStable(buf, e, depth+1); err != nil {
				return err
			}
		}
		indent(buf, depth)
		buf.WriteByte(']')
	default: // float64 and other scalars from generic maps
		b, err := json.Marshal(x)
		if err != nil {
			return err
		}
		buf.Write(b)
	}
	return nil
}

// ReadDecoded reads a file and decodes it with the codec (plain files pass through).
func ReadDecoded(file string, codec Codec) ([]byte, error) {
	raw, err := os.ReadFile(file)
	if err != nil || codec == nil {
		return raw, err
	}
	return codec.Decode(raw)
}
