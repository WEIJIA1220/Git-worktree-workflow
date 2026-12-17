// Package localfs contains shared filesystem checks, not product permission.
package localfs

import (
	"errors"
	"os"
	"path/filepath"
)

var ErrUnsupported = errors.New("unsupported filesystem path or entry")

// CheckAncestors refuses links/reparse points. It is an observation, not an
// atomic reservation; callers must repeat it at their own write boundaries.
func CheckAncestors(path string) error {
	if !filepath.IsAbs(path) {
		return ErrUnsupported
	}
	for current := filepath.Clean(path); ; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if err == nil && Unsupported(info) {
			return ErrUnsupported
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
	}
	return nil
}
