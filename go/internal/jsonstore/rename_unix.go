//go:build !windows

package jsonstore

import "os"

func renameRetry(from, to string) error { return os.Rename(from, to) }
