package cli

import (
	"fmt"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"io"
	"strconv"
)

// Quote preserves Unicode and escapes terminal control/non-UTF8 bytes.
func display(s string) string { return strconv.Quote(s) }
func boolean(value *bool) string {
	if value == nil {
		return "UNKNOWN"
	}
	return strconv.FormatBool(*value)
}

func printWorktree(out io.Writer, r core.WorktreeRecord, detail bool) {
	fmt.Fprintf(out, "\nWorktree: %s\n  Registration: %s; metadata: %s\n  Main: %s; Linked: %s; Current: %s\n  HEAD: %s %s; branch: %s; detached: %t\n  Locked: %s %s; Prunable: %s %s\n",
		display(r.Path.Absolute), r.Registration, r.MetadataState, boolean(r.IsMain), boolean(r.IsLinked), boolean(r.IsCurrent),
		r.Head.Kind, display(string(r.Head.Commit)), display(r.Head.BranchRef), r.Head.Detached,
		boolean(r.Locked), display(r.LockReason), boolean(r.Prunable), display(r.PrunableReason))
	if r.RegisteredPath != r.Path.Absolute {
		fmt.Fprintf(out, "  Git-reported registration: %s\n", display(r.RegisteredPath))
	}
	if len(r.BranchWorktrees) > 1 {
		fmt.Fprintln(out, "  Shared branch registrations:")
		for _, path := range r.BranchWorktrees {
			fmt.Fprintln(out, "   ", display(path))
		}
	}
	if detail {
		fmt.Fprintf(out, "  Gitdir: %s\n  Common Git directory: %s\n  Git entry: %s (%s); target: %s\n  Admin backlink: %s (%s); target: %s\n  Directory identity: %s (%s)\n",
			display(r.GitDir.Absolute), display(r.CommonGitDir.Absolute), r.GitEntry.Kind, r.GitEntry.ReadState, display(r.GitEntry.Target.Absolute),
			r.AdminBacklink.Kind, r.AdminBacklink.ReadState, display(r.AdminBacklink.Target.Absolute), r.DirectoryIdentity.State, r.DirectoryIdentity.Scheme)
	}
}
