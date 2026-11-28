package jsonstore

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// AcquireInstanceLock takes a pid-file lock in dir. It fails if another live process holds it.
func AcquireInstanceLock(dir string) (release func() error, err error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	file := filepath.Join(dir, ".lock")
	if b, err := os.ReadFile(file); err == nil {
		if pid, _ := strconv.Atoi(strings.TrimSpace(string(b))); pid > 0 && pid != os.Getpid() && processAlive(pid) {
			return nil, fmt.Errorf("another instance is running (pid %d)", pid)
		}
	}
	if err := os.WriteFile(file, []byte(strconv.Itoa(os.Getpid())), 0o644); err != nil {
		return nil, err
	}
	return func() error { return os.Remove(file) }, nil
}
