//go:build windows

package jsonstore

import (
	"os"
	"time"
)

// renameRetry retries briefly: on Windows a reader or antivirus scan can hold the target open.
func renameRetry(from, to string) error {
	var err error
	for i := 0; i < 8; i++ {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(time.Duration(10*(i+1)) * time.Millisecond)
	}
	return err
}
