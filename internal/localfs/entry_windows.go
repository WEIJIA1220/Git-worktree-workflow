//go:build windows

package localfs

import (
	"errors"
	"os"
	"syscall"
)

// AccessDenied includes Windows sharing/lock violations as unavailable reads,
// rather than pretending an OS file-lock failure was a Git process failure.
func AccessDenied(err error) bool {
	return os.IsPermission(err) || errors.Is(err, syscall.Errno(32)) || errors.Is(err, syscall.Errno(33))
}

func Unsupported(info os.FileInfo) bool {
	if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return true
	}
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return !ok || data.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
}
