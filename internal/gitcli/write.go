package gitcli

import (
	"context"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/localfs"
)

func backupName(id string) (string, error) {
	if len(id) != 32 || strings.ToLower(id) != id {
		return "", baError(core.InvalidArgument, "backup_ref", "invalid operation ID")
	}
	if _, err := hex.DecodeString(id); err != nil {
		return "", baError(core.InvalidArgument, "backup_ref", "invalid operation ID")
	}
	return "refs/wtg/backup/" + id, nil
}

// writeCommand disables hooks and interactive/maintenance helpers. It grants no
// permission itself; callers must go through the Safety lifecycle manager.
func (a *Adapter) writeCommand(ctx context.Context, repo core.RepositoryIdentity, kind string, args ...string) (core.GitCommandResult, error) {
	common, err := a.branchRepository(ctx, repo)
	if err != nil {
		return core.GitCommandResult{}, err
	}
	if err = a.branchSafety(ctx); err != nil {
		return core.GitCommandResult{}, err
	}
	hooks, err := prepareEmptyHooks(common)
	if err != nil {
		return core.GitCommandResult{}, err
	}
	prefix := []string{"--no-lazy-fetch", "--no-replace-objects", "--git-dir=" + common, "-c", "core.hooksPath=" + hooks, "-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false", "-c", "gc.auto=0", "-c", "maintenance.auto=false", "-c", "core.commitGraph=false"}
	return a.command(ctx, common, kind, append(prefix, args...)...)
}

func prepareEmptyHooks(common string) (string, error) {
	hooks := filepath.Join(common, "wtg", "empty-hooks")
	if err := localfs.CheckAncestors(hooks); err != nil {
		return "", scanPathError(err)
	}
	if err := os.MkdirAll(hooks, 0700); err != nil {
		return "", metadataError(err)
	}
	entries, err := os.ReadDir(hooks)
	if err != nil {
		return "", metadataError(err)
	}
	if len(entries) != 0 {
		return "", baError(core.UnsupportedCapability, "write_hooks", "managed hooks directory is not empty")
	}
	return hooks, nil
}

func (a *Adapter) CreateBackup(ctx context.Context, repo core.RepositoryIdentity, id string, commit core.CommitID) error {
	ref, err := backupName(id)
	if err != nil {
		return err
	}
	if _, err = parseOID(string(commit), repo.ObjectFormat); err != nil {
		return parseError("backup_oid")
	}
	zero := strings.Repeat("0", len(commit))
	common, err := a.branchRepository(ctx, repo)
	if err != nil {
		return err
	}
	if err = a.branchSafety(ctx); err != nil {
		return err
	}
	if err = a.backupCommit(ctx, common, commit, repo.ObjectFormat); err != nil {
		return err
	}
	r, checkErr := a.branchCommand(ctx, common, "backup_shape", "symbolic-ref", "--quiet", "--no-recurse", ref)
	if checkErr == nil {
		return baError(core.RefUnresolved, "backup_create", "operation Backup Ref already exists as a symbolic Ref")
	}
	if !completedExit(checkErr, r, 1) {
		return a.branchCommandError(checkErr, r, "backup_shape", core.RefUnresolved)
	}
	r, checkErr = a.branchCommand(ctx, common, "backup_exists", "show-ref", "--exists", ref)
	if !completedExit(checkErr, r, 2) || len(r.Stdout) != 0 {
		return baError(core.RefUnresolved, "backup_create", "operation Backup Ref already exists or cannot be proven absent")
	}
	_, err = a.writeCommand(ctx, repo, "backup_create", "update-ref", "--no-deref", "-m", "Worktree Guardian "+id, ref, string(commit), zero)
	return err
}

func (a *Adapter) ReadBackup(ctx context.Context, repo core.RepositoryIdentity, id string) (core.CommitID, error) {
	ref, err := backupName(id)
	if err != nil {
		return "", err
	}
	common, err := a.branchRepository(ctx, repo)
	if err != nil {
		return "", err
	}
	if err = a.branchSafety(ctx); err != nil {
		return "", err
	}
	shape, shapeErr := a.branchCommand(ctx, common, "backup_shape", "symbolic-ref", "--quiet", "--no-recurse", ref)
	if shapeErr == nil {
		return "", baError(core.RefUnresolved, "backup_read", "Backup Ref must be direct")
	}
	if !completedExit(shapeErr, shape, 1) {
		return "", a.branchCommandError(shapeErr, shape, "backup_shape", core.RefUnresolved)
	}
	r, err := a.branchCommand(ctx, common, "backup_read", "rev-parse", "--verify", "--end-of-options", ref)
	if err != nil {
		return "", a.branchCommandError(err, r, "backup_read", core.RefUnresolved)
	}
	value, err := singleValue(r.Stdout)
	if err != nil {
		return "", err
	}
	oid, err := parseOID(value, repo.ObjectFormat)
	if err != nil {
		return "", err
	}
	if err = a.backupCommit(ctx, common, oid, repo.ObjectFormat); err != nil {
		return "", err
	}
	return oid, nil
}

// A Ref's OID does not establish that its original commit body is readable.
func (a *Adapter) backupCommit(ctx context.Context, common string, oid core.CommitID, format string) error {
	if err := a.commitObject(ctx, common, oid); err != nil {
		return err
	}
	r, err := a.branchCommand(ctx, common, "backup_commit", "cat-file", "commit", string(oid))
	if err != nil {
		return a.branchCommandError(err, r, "backup_commit", core.ObjectUnavailable)
	}
	if objectID("commit", r.Stdout, format) != oid {
		return baError(core.ObjectUnavailable, "backup_commit", "backup commit content hash mismatch")
	}
	_, err = canonicalCommitParents(r.Stdout, format)
	return err
}

// LookupBranch distinguishes an absent branch from a broken or symbolic Ref.
func (a *Adapter) LookupBranch(ctx context.Context, repo core.RepositoryIdentity, ref string) (core.CommitID, bool, error) {
	if !validBranchRef(ref) {
		return "", false, baError(core.InvalidArgument, "branch_lookup", "a full local branch Ref is required")
	}
	common, err := a.branchRepository(ctx, repo)
	if err != nil {
		return "", false, err
	}
	if err = a.branchSafety(ctx); err != nil {
		return "", false, err
	}
	r, err := a.branchCommand(ctx, common, "ref_exists", "show-ref", "--exists", ref)
	if completedExit(err, r, 2) && len(r.Stdout) == 0 {
		return "", false, nil
	}
	if err != nil {
		return "", false, a.branchCommandError(err, r, "ref_exists", core.RefUnresolved)
	}
	if len(r.Stdout) != 0 {
		return "", false, parseError("ref_exists")
	}
	if err = a.branchRef(ctx, common, ref); err != nil {
		return "", false, err
	}
	r, err = a.branchCommand(ctx, common, "branch_lookup", "rev-parse", "--verify", "--end-of-options", ref)
	if err != nil {
		return "", false, a.branchCommandError(err, r, "branch_lookup", core.RefUnresolved)
	}
	value, err := singleValue(r.Stdout)
	if err != nil {
		return "", false, err
	}
	oid, err := parseOID(value, repo.ObjectFormat)
	if err != nil {
		return "", false, err
	}
	if err = a.commitObject(ctx, common, oid); err != nil {
		return "", false, err
	}
	return oid, true, nil
}

func (a *Adapter) RemoveWorktree(ctx context.Context, repo core.RepositoryIdentity, w core.WorktreeRecord) error {
	if !filepath.IsAbs(w.Path.Absolute) || strings.IndexByte(w.Path.Absolute, 0) >= 0 {
		return baError(core.InvalidArgument, "worktree_remove", "an absolute worktree path is required")
	}
	_, err := a.writeCommand(ctx, repo, "worktree_remove", "worktree", "remove", "--", w.Path.Absolute)
	return err
}

func (a *Adapter) ObserveRemoval(ctx context.Context, repo core.RepositoryIdentity, w core.WorktreeRecord) (core.RemovalFacts, error) {
	facts := core.RemovalFacts{}
	_, err := os.Lstat(w.Path.Absolute)
	if os.IsNotExist(err) {
		facts.PathAbsent = true
	} else if err != nil {
		return facts, metadataError(err)
	}
	records, err := a.ListWorktrees(ctx, repo)
	if err != nil {
		return facts, err
	}
	for _, record := range records {
		a, b := filepath.Clean(record.RegisteredPath), filepath.Clean(w.Path.Absolute)
		if a == b || runtime.GOOS == "windows" && strings.EqualFold(a, b) {
			facts.Registered = true
		}
	}
	facts.BranchCommit, facts.BranchExists, err = a.LookupBranch(ctx, repo, w.Head.BranchRef)
	return facts, err
}
