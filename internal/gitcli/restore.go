package gitcli

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/localfs"
)

func (a *Adapter) InspectRestorePath(ctx context.Context, path string) (core.RestorePathFacts, error) {
	if err := ctx.Err(); err != nil {
		return core.RestorePathFacts{}, contextError(err)
	}
	if !filepath.IsAbs(path) || strings.IndexByte(path, 0) >= 0 {
		return core.RestorePathFacts{}, baError(core.InvalidArgument, "restore_path", "an absolute path is required")
	}
	if err := localfs.CheckAncestors(path); err != nil {
		return core.RestorePathFacts{}, scanPathError(err)
	}
	facts := core.RestorePathFacts{ParentIdentity: directoryIdentity(filepath.Dir(path))}
	_, err := os.Lstat(path)
	if err == nil {
		facts.Exists = true
	} else if !os.IsNotExist(err) {
		return facts, metadataError(err)
	}
	return facts, nil
}

func (a *Adapter) AddWorktree(ctx context.Context, repo core.RepositoryIdentity, path, ref string, commit core.CommitID, rebuild bool) error {
	if !validBranchRef(ref) {
		return baError(core.InvalidArgument, "worktree_add", "a full local branch Ref is required")
	}
	short := strings.TrimPrefix(ref, "refs/heads/")
	if short == "" || strings.HasPrefix(short, "-") {
		return baError(core.InvalidArgument, "worktree_add", "invalid branch name")
	}
	facts, err := a.InspectRestorePath(ctx, path)
	if err != nil {
		return err
	}
	if facts.Exists || facts.ParentIdentity.State != "AVAILABLE" {
		return baError(core.PathUnavailable, "worktree_add", "original path is occupied or parent is unavailable")
	}
	if _, err = parseOID(string(commit), repo.ObjectFormat); err != nil {
		return parseError("restore_commit")
	}
	current, exists, err := a.LookupBranch(ctx, repo, ref)
	if err != nil {
		return err
	}
	if rebuild && exists || !rebuild && (!exists || current != commit) {
		return baError(core.StateChanged, "worktree_add", "branch state changed")
	}
	last, err := a.InspectRestorePath(ctx, path)
	if err != nil {
		return err
	}
	if last.Exists || last.ParentIdentity != facts.ParentIdentity {
		return baError(core.StateChanged, "worktree_add", "path or parent changed before add")
	}
	args := []string{"-c", "submodule.recurse=false", "-c", "protocol.allow=never", "worktree", "add", "--no-guess-remote"}
	if rebuild {
		args = append(args, "--no-track", "-b", short, "--", path, string(commit))
	} else {
		args = append(args, "--", path, short)
	}
	_, err = a.writeCommand(ctx, repo, "worktree_add", args...)
	return err
}
