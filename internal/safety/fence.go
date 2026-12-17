package safety

import (
	"context"
	"reflect"
	"slices"
	"sort"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
)

// MetadataFence closes the final file observation with fresh association, Ref,
// checkouts and relevant history evidence. It does not reserve external writers.
func (e *Engine) MetadataFence(ctx context.Context, s Snapshot) error {
	manager := core.NewWorktreeManager(e.Port)
	checked, err := manager.Inspect(ctx, s.Worktree.Path.Absolute, s.Worktree.Path.Absolute)
	if err != nil {
		return err
	}
	if len(checked.Records) != 1 || core.SameRepository(checked.Repository, s.Repository) != core.IdentityMatchMatch {
		return blocked("PREVIEW_CHANGED")
	}
	w := checked.Records[0]
	w.IsCurrent = nil
	w.Path.Raw = w.Path.Absolute
	w.CommonGitDir.Raw = w.CommonGitDir.Absolute
	w.GitDir.Raw = w.GitDir.Absolute
	if !reflect.DeepEqual(w, s.Worktree) {
		return blocked("PREVIEW_CHANGED")
	}
	target, err := e.Port.ResolveCommit(ctx, s.Repository, checked.Records[0], core.RefInput{Kind: core.LocalBranch, Value: s.Target.CanonicalRef})
	if err != nil {
		return err
	}
	if target.Commit != s.Target.Commit || target.CanonicalRef != s.Target.CanonicalRef {
		return blocked("PREVIEW_CHANGED")
	}
	if s.History.Checked {
		history, err := e.Port.InspectHistory(ctx, s.Repository, s.Source.Commit, s.Target.Commit)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(history, s.History) {
			return blocked("PREVIEW_CHANGED")
		}
	}
	listed, err := manager.List(ctx, s.Worktree.Path.Absolute)
	if err != nil {
		return err
	}
	sourcePaths, targetPaths := []string{}, []string{}
	for _, record := range listed.Records {
		if record.Registration != core.RegistrationRegistered || len(record.Diagnostics) > 0 || record.Head.Kind != "COMMIT" {
			return blocked("PREVIEW_CHANGED")
		}
		if record.Head.BranchRef == s.Source.CanonicalRef {
			sourcePaths = append(sourcePaths, record.RegisteredPath)
		}
		if record.Head.BranchRef == s.Target.CanonicalRef {
			targetPaths = append(targetPaths, record.RegisteredPath)
		}
	}
	sort.Strings(sourcePaths)
	sort.Strings(targetPaths)
	if !slices.Equal(sourcePaths, s.SourceCheckouts) || !slices.Equal(targetPaths, s.TargetCheckouts) {
		return blocked("PREVIEW_CHANGED")
	}
	return nil
}
