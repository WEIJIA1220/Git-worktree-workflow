//go:build linux || darwin

package gitcli

import (
	"fmt"
	"os"
	"syscall"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
)

func directoryIdentity(path string) core.DirectoryIdentity {
	result := core.DirectoryIdentity{State: "UNREADABLE", Scheme: "POSIX_DEV_INO"}
	info, err := os.Stat(path)
	if err != nil {
		return result
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		result.State = "UNSUPPORTED"
		return result
	}
	result.State = "AVAILABLE"
	result.Volume = fmt.Sprint(stat.Dev)
	result.FileID = fmt.Sprint(stat.Ino)
	return result
}
