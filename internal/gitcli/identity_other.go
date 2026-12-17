//go:build !windows && !linux && !darwin

package gitcli

import "github.com/WEIJIA1220/Git-worktree-workflow/internal/core"

func directoryIdentity(string) core.DirectoryIdentity {
	return core.DirectoryIdentity{State: "UNSUPPORTED"}
}
