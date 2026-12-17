package gitcli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/localfs"
)

func (a *Adapter) FinishMergeBases(ctx context.Context, repo core.RepositoryIdentity, source, target core.CommitID) ([]core.CommitID, error) {
	const stage = "finish_merge_bases"
	common, err := a.mergeScope(ctx, repo, source, target)
	if err != nil {
		return nil, err
	}
	r, err := a.branchCommand(ctx, common, stage, "-c", "core.commitGraph=false", "merge-base", "--all", string(source), string(target))
	if err != nil {
		if completedExit(err, r, 1) && len(r.Stdout) == 0 && len(r.Stderr) == 0 {
			return nil, ctx.Err()
		}
		return nil, a.branchCommandError(err, r, stage, core.ObjectUnavailable)
	}
	if len(r.Stderr) != 0 {
		return nil, baError(core.GitExecution, stage, "merge base query reported diagnostics")
	}
	body, err := singleValue(r.Stdout)
	if err != nil {
		return nil, parseError(stage)
	}
	var bases []core.CommitID
	seen := map[core.CommitID]bool{}
	for _, value := range strings.Split(body, "\n") {
		oid, err := parseOID(value, repo.ObjectFormat)
		if err != nil || seen[oid] {
			return nil, parseError(stage)
		}
		seen[oid] = true
		bases = append(bases, oid)
	}
	return bases, ctx.Err()
}

func (a *Adapter) ReadFinishCommitParents(ctx context.Context, repo core.RepositoryIdentity, oid core.CommitID) ([]core.CommitID, error) {
	common, err := a.mergeScope(ctx, repo, oid, oid)
	if err != nil {
		return nil, err
	}
	id := string(oid)
	r, err := a.rawCommitBatch(ctx, common, "finish_commit_parents", []string{id})
	if err != nil {
		return nil, err
	}
	parents, err := parentsFromBatch(r.Stdout, []string{id}, repo.ObjectFormat)
	if err != nil {
		return nil, err
	}
	result := make([]core.CommitID, 0, len(parents[id]))
	for _, parent := range parents[id] {
		result = append(result, core.CommitID(parent))
	}
	return result, ctx.Err()
}

// InspectFinishMergeState observes the actual Target's per-worktree merge state.
func (a *Adapter) InspectFinishMergeState(ctx context.Context, repo core.RepositoryIdentity, w core.WorktreeRecord) (core.FinishMergeState, error) {
	const stage = "finish_merge_state"
	state := core.FinishMergeState{}
	for _, path := range []string{w.Path.Absolute, w.GitDir.Absolute} {
		if err := localfs.CheckAncestors(path); err != nil {
			return state, scanPathError(err)
		}
	}
	if w.DirectoryIdentity.State != "AVAILABLE" || directoryIdentity(w.Path.Absolute) != w.DirectoryIdentity {
		return state, baError(core.StateChanged, stage, "Target directory identity changed")
	}
	before := directoryIdentity(w.GitDir.Absolute)
	if before.State != "AVAILABLE" {
		return state, baError(core.PathUnavailable, stage, "Target Git directory identity unavailable")
	}
	path := filepath.Join(w.GitDir.Absolute, "MERGE_HEAD")
	info, err := os.Lstat(path)
	if err == nil {
		if !info.Mode().IsRegular() || localfs.Unsupported(info) {
			return state, parseError(stage)
		}
		raw, err := readLimited(path, a.outputLimit)
		if err != nil {
			return state, metadataError(err)
		}
		value, err := singleValue(raw)
		if err != nil {
			return state, parseError(stage)
		}
		state.MergeHead, err = parseOID(value, repo.ObjectFormat)
		if err != nil {
			return state, parseError(stage)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return state, metadataError(err)
	}
	r, err := a.stateCommand(ctx, w, stage, "ls-files", "--unmerged", "-z")
	if err != nil {
		return state, err
	}
	entries, unmerged, err := parseIndexEntries(r.Stdout, repo.ObjectFormat)
	if err != nil {
		return state, err
	}
	if len(entries) > 0 {
		return state, parseError(stage)
	}
	state.Unmerged = len(unmerged) != 0
	for _, name := range []string{"MERGE_MODE", "MERGE_MSG", "MERGE_RR", "MERGE_AUTOSTASH"} {
		info, err := os.Lstat(filepath.Join(w.GitDir.Absolute, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return state, metadataError(err)
		}
		if !info.Mode().IsRegular() || localfs.Unsupported(info) {
			return state, parseError(stage)
		}
		state.Active = true
	}
	if directoryIdentity(w.GitDir.Absolute) != before || directoryIdentity(w.Path.Absolute) != w.DirectoryIdentity {
		return state, baError(core.StateChanged, stage, "Target directory identity changed during inspection")
	}
	state.GitDirIdentity = before
	return state, ctx.Err()
}

// MergeCommitFinish runs Git once with the fixed source and message. The caller
// owns the locked authorization and classifies the result from observed state.
func (a *Adapter) MergeCommitFinish(ctx context.Context, repo core.RepositoryIdentity, w core.WorktreeRecord, source core.CommitID, expected core.FinishCommitPolicy) (core.GitCommandResult, error) {
	none := core.GitCommandResult{}
	const stage = "finish_merge_commit"
	if err := validatePair(repo, source, w.Head.Commit); err != nil {
		return none, err
	}
	if err := a.verifyFinishMergeOptions(ctx, w, "--[no-]strategy", "--[no-]ff", "--[no-]commit", "--[no-]cleanup",
		"--[no-]gpg-sign", "--[no-]verify-signatures", "--[no-]message"); err != nil {
		return none, err
	}
	facts, err := a.InspectFinishCommitPolicy(ctx, repo, w, source, expected.Base)
	if err != nil {
		return none, err
	}
	if len(facts.Reasons) != 0 || facts.Evidence == "" || !reflect.DeepEqual(facts, expected) {
		return none, baError(core.StateChanged, stage, "Target merge policy changed")
	}
	head, err := a.ResolveCommit(ctx, repo, w, core.RefInput{Kind: core.WorktreeHead, Value: "HEAD"})
	if err != nil {
		return none, err
	}
	if head.Commit != w.Head.Commit || head.CanonicalRef != w.Head.BranchRef {
		return none, baError(core.StateChanged, stage, "Target HEAD moved")
	}
	hooks, err := prepareEmptyHooks(repo.CommonGitDir.Absolute)
	if err != nil {
		return none, err
	}
	if err := ctx.Err(); err != nil {
		return none, contextError(err)
	}
	args := []string{"--no-pager", "--no-lazy-fetch", "--no-replace-objects",
		"--git-dir=" + w.GitDir.Absolute, "--work-tree=" + w.Path.Absolute,
		"-c", "core.hooksPath=" + hooks, "-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false",
		"-c", "gc.auto=0", "-c", "maintenance.auto=false", "-c", "core.commitGraph=false",
		"-c", "submodule.recurse=false", "-c", "protocol.allow=never", "-c", "rerere.enabled=false",
		"-c", "rerere.autoupdate=false", "-c", "merge.autoStash=false", "-c", "merge.renormalize=false",
		"-c", "user.useConfigOnly=true",
		"merge", "-s", "ort", "--no-ff", "--commit", "--no-squash", "--no-stat", "--no-autostash",
		"--no-rerere-autoupdate", "--no-overwrite-ignore", "--no-edit", "--no-log", "--no-progress",
		"--no-gpg-sign", "--no-verify-signatures", "--cleanup=verbatim", "-m", "Merge " + string(source), "--", string(source)}
	return a.run(ctx, invocation{executable: a.executable, directory: w.Path.Absolute, kind: stage, args: args,
		env: a.finishCommitEnv(), timeout: a.commandTimeout, outputLimit: a.outputLimit})
}
