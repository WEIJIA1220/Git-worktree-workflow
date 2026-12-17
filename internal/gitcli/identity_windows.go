//go:build windows

package gitcli

import (
	"fmt"
	"syscall"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
)

func directoryIdentity(path string) core.DirectoryIdentity {
	result := core.DirectoryIdentity{State: "UNREADABLE", Scheme: "WINDOWS_VOLUME_FILE_INDEX_64"}
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return result
	}
	handle, err := syscall.CreateFile(name, 0x80, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
		nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return result
	}
	defer syscall.CloseHandle(handle)
	var info syscall.ByHandleFileInformation
	if err = syscall.GetFileInformationByHandle(handle, &info); err != nil {
		// Win32 ERROR_NOT_SUPPORTED=50, ERROR_INVALID_FUNCTION=1.
		if err == syscall.Errno(50) || err == syscall.Errno(1) {
			result.State = "UNSUPPORTED"
		}
		return result
	}
	id := uint64(info.FileIndexHigh)<<32 | uint64(info.FileIndexLow)
	if id == 0 {
		result.State = "UNAVAILABLE"
		return result
	}
	result.State = "AVAILABLE"
	result.Volume = fmt.Sprintf("%08x", info.VolumeSerialNumber)
	result.FileID = fmt.Sprintf("%016x", id)
	return result
}
