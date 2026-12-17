//go:build windows

package safety

import (
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

// Initial write certification is deliberately limited to the actually tested
// Windows build / architecture / fixed-local-NTFS profile. No version inference.
func CheckWritePlatform(paths ...string) error {
	if runtime.GOARCH != "amd64" {
		return blocked("PLATFORM_NOT_CERTIFIED")
	}
	var version struct {
		Size, Major, Minor, Build, Platform uint32
		Description                         [128]uint16
	}
	version.Size = uint32(unsafe.Sizeof(version))
	status, _, _ := syscall.NewLazyDLL("ntdll.dll").NewProc("RtlGetVersion").Call(uintptr(unsafe.Pointer(&version)))
	if status != 0 || version.Major != 10 || version.Build != 22631 {
		return blocked("PLATFORM_NOT_CERTIFIED")
	}
	kernel := syscall.NewLazyDLL("kernel32.dll")
	for _, path := range paths {
		volume := filepath.VolumeName(path)
		if len(volume) != 2 || volume[1] != ':' || strings.HasPrefix(path, `\\`) {
			return blocked("PLATFORM_NOT_CERTIFIED")
		}
		root, err := syscall.UTF16PtrFromString(volume + `\`)
		if err != nil {
			return blocked("PLATFORM_NOT_CERTIFIED")
		}
		kind, _, _ := kernel.NewProc("GetDriveTypeW").Call(uintptr(unsafe.Pointer(root)))
		var fs [32]uint16
		ok, _, _ := kernel.NewProc("GetVolumeInformationW").Call(uintptr(unsafe.Pointer(root)), 0, 0, 0, 0, 0, uintptr(unsafe.Pointer(&fs[0])), uintptr(len(fs)))
		if kind != 3 || ok == 0 || syscall.UTF16ToString(fs[:]) != "NTFS" {
			return blocked("PLATFORM_NOT_CERTIFIED")
		}
	}
	return nil
}
