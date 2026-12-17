package gitcli

import (
	"context"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/localfs"
)

// HasCommonAncestor is called only after the planner has a complete graph
// observation with neither endpoint an ancestor of the other.
func (a *Adapter) HasCommonAncestor(ctx context.Context, repo core.RepositoryIdentity, source, target core.CommitID) (bool, error) {
	common, err := a.mergeScope(ctx, repo, source, target)
	if err != nil {
		return false, err
	}
	const kind = "finish_common_ancestor"
	r, err := a.branchCommand(ctx, common, kind, "-c", "core.commitGraph=false", "merge-base", string(source), string(target))
	if err != nil && !completedExit(err, r, 1) {
		return false, a.branchCommandError(err, r, kind, core.ObjectUnavailable)
	}
	if len(r.Stderr) != 0 {
		return false, baError(core.GitExecution, kind, "merge base query reported diagnostics")
	}
	if err != nil {
		if len(r.Stdout) != 0 {
			return false, parseError(kind)
		}
		return false, ctx.Err()
	}
	result, err := singleValue(r.Stdout)
	if err != nil {
		return false, parseError(kind)
	}
	_, err = parseOID(result, repo.ObjectFormat)
	if err != nil {
		return false, parseError(kind)
	}
	return true, ctx.Err()
}

// InspectTargetTransformations observes attributes in the actual target
// worktree context without invoking filters or checking out the tree.
func (a *Adapter) InspectTargetTransformations(ctx context.Context, repo core.RepositoryIdentity, target core.WorktreeRecord, objects core.CheckoutObjects) ([]string, error) {
	if err := validatePair(repo, objects.Commit, objects.Commit); err != nil {
		return nil, err
	}
	for _, path := range []string{target.Path.Absolute, target.GitDir.Absolute} {
		if err := localfs.CheckAncestors(path); err != nil {
			return nil, scanPathError(err)
		}
	}
	if !objects.Checked || directoryIdentity(target.Path.Absolute) != target.DirectoryIdentity ||
		target.DirectoryIdentity.State != "AVAILABLE" {
		return nil, baError(core.StateChanged, "finish_target_checkout", "target identity or tree is unavailable")
	}
	prefix := []string{"--no-lazy-fetch", "--no-replace-objects", "--git-dir=" + target.GitDir.Absolute, "--work-tree=" + target.Path.Absolute, "-c", "core.fsmonitor=false"}
	config, err := a.stateCommand(ctx, target, "finish_target_config", "config", "--null", "--list", "--includes")
	if err != nil {
		return nil, err
	}
	return a.checkoutTransformationsAt(ctx, target.Path.Absolute, prefix, config.Stdout, objects.Commit, objects.Entries)
}
