//go:build windows

package localfs

import (
	"errors"
	"syscall"
	"unsafe"
)

// NamedStreams enumerates native NTFS streams, including directory streams.
// Inability to enumerate is not evidence that uncommitted streams are absent.
func NamedStreams(path string) (bool, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return false, err
	}
	var data struct {
		Size int64
		Name [296]uint16
	}
	kernel := syscall.NewLazyDLL("kernel32.dll")
	handle, _, callErr := kernel.NewProc("FindFirstStreamW").Call(uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&data)), 0)
	if handle == ^uintptr(0) {
		if errors.Is(callErr, syscall.Errno(38)) {
			return false, nil
		}
		return false, callErr
	}
	defer kernel.NewProc("FindClose").Call(handle)
	for count := 0; count < 100000; count++ {
		if syscall.UTF16ToString(data.Name[:]) != "::$DATA" {
			return true, nil
		}
		ok, _, nextErr := kernel.NewProc("FindNextStreamW").Call(handle, uintptr(unsafe.Pointer(&data)))
		if ok == 0 {
			if errors.Is(nextErr, syscall.Errno(38)) {
				return false, nil
			}
			return false, nextErr
		}
	}
	return false, ErrUnsupported
}
