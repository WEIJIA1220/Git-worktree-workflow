package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"
)

type WorktreeManager struct{ port WorktreePort }

func NewWorktreeManager(port WorktreePort) *WorktreeManager { return &WorktreeManager{port: port} }

// List preserves every Git-reported registration, including failed inspections.
// It does not claim to audit administrative entries omitted by Git itself.
func (m *WorktreeManager) List(parent context.Context, entry string) (WorktreeList, error) {
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	if m == nil || m.port == nil {
		return WorktreeList{}, &GitError{Kind: InvalidArgument, Stage: "worktree", Message: "worktree port is required"}
	}
	discovery, err := m.port.Discover(ctx, entry)
	if err != nil {
		return WorktreeList{}, err
	}
	return m.listDiscovered(ctx, discovery)
}

// listDiscovered still brackets two local observation passes with fresh Git
// lists. Its discovery belongs to this observation only, never to the manager.
func (m *WorktreeManager) listDiscovered(ctx context.Context, discovery DiscoveryResult) (WorktreeList, error) {
	records, err := m.port.ListWorktrees(ctx, discovery.Repository)
	if err != nil {
		return WorktreeList{}, err
	}
	observed, err := m.port.ObserveWorktrees(ctx, discovery.Repository, discovery.Current, records)
	if err != nil {
		return WorktreeList{}, err
	}
	if len(observed) != len(records) {
		return WorktreeList{}, &GitError{Kind: OutputParse, Stage: "worktree", Message: "observation did not preserve the registration list"}
	}
	result := WorktreeList{Repository: discovery.Repository, Records: observed, Diagnostics: environmentDiagnostics(discovery.Current)}
	for i := range result.Records {
		r := &result.Records[i]
		r.IsCurrent = sameDirectory(r.DirectoryIdentity, discovery.Current.DirectoryIdentity)
		if r.IsCurrent != nil && !*r.IsCurrent && exactPath(r.Path.Absolute, discovery.Current.Path.Absolute) {
			return WorktreeList{}, &GitError{Kind: StateChanged, Stage: "worktree", Message: "current worktree directory identity changed"}
		}
	}
	// Detect visible registration/HEAD/lock changes, without promising atomicity.
	final, err := m.port.ListWorktrees(ctx, discovery.Repository)
	if err != nil {
		return WorktreeList{}, err
	}
	if !reflect.DeepEqual(records, final) {
		return WorktreeList{}, &GitError{Kind: StateChanged, Stage: "worktree_list", Message: "registrations changed during observation"}
	}
	branches := make(map[string][]string)
	for _, record := range result.Records {
		if record.Head.BranchRef != "" {
			branches[record.Head.BranchRef] = append(branches[record.Head.BranchRef], record.RegisteredPath)
		}
	}
	for i := range result.Records {
		r := &result.Records[i]
		r.BranchWorktrees = append([]string(nil), branches[r.Head.BranchRef]...)
		if len(r.BranchWorktrees) > 1 {
			r.Diagnostics = append(r.Diagnostics, Diagnostic{Kind: "SHARED_BRANCH", Stage: "worktree", Message: "branch is registered in multiple worktrees"})
		}
	}
	if err := ctx.Err(); err != nil {
		kind := Canceled
		if errors.Is(err, context.DeadlineExceeded) {
			kind = Timeout
		}
		return WorktreeList{}, &GitError{Kind: kind, Stage: "worktree", Message: "inspection context ended", Cause: err}
	}
	return result, nil
}

// Inspect selects an exact absolute path, never a basename or another repository.
func (m *WorktreeManager) Inspect(ctx context.Context, entry, path string) (WorktreeList, error) {
	result, _, err := m.inspectWithDiscovery(ctx, entry, path)
	return result, err
}

func (m *WorktreeManager) inspectWithDiscovery(ctx context.Context, entry, path string) (WorktreeList, DiscoveryResult, error) {
	if path == "" || strings.IndexByte(path, 0) >= 0 {
		return WorktreeList{}, DiscoveryResult{}, &GitError{Kind: InvalidArgument, Stage: "inspect", Message: "an exact worktree path is required"}
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return WorktreeList{}, DiscoveryResult{}, &GitError{Kind: InvalidArgument, Stage: "inspect", Message: "invalid worktree path", Cause: err}
	}
	if m == nil || m.port == nil {
		return WorktreeList{}, DiscoveryResult{}, &GitError{Kind: InvalidArgument, Stage: "inspect", Message: "worktree port is required"}
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	discovery, err := m.port.Discover(ctx, entry)
	if err != nil {
		return WorktreeList{}, DiscoveryResult{}, err
	}
	result, err := m.inspectDiscovered(ctx, discovery, absolute)
	return result, discovery, err
}

func (m *WorktreeManager) inspectDiscovered(ctx context.Context, discovery DiscoveryResult, absolute string) (WorktreeList, error) {
	records, err := m.port.ListWorktrees(ctx, discovery.Repository)
	if err != nil {
		return WorktreeList{}, err
	}
	for _, record := range records {
		// A separate main's Git-reported path may be the common directory.
		// This only selects a candidate; the adapter must verify its association.
		separateMain := exactPath(record.RegisteredPath, discovery.Repository.CommonGitDir.Absolute) &&
			exactPath(discovery.Current.GitDir.Absolute, discovery.Repository.CommonGitDir.Absolute) && exactPath(discovery.Current.Path.Absolute, absolute)
		if exactPath(record.RegisteredPath, absolute) || separateMain {
			inspected, inspectErr := m.port.InspectWorktree(ctx, discovery.Repository, record)
			result := WorktreeList{Repository: discovery.Repository, Records: []WorktreeRecord{inspected}, Diagnostics: environmentDiagnostics(discovery.Current)}
			if inspectErr != nil {
				return result, inspectErr
			}
			if inspected.MetadataState != "COMPLETE" {
				return result, &GitError{Kind: WorktreeRegistration, Stage: "inspect", Message: "selected worktree metadata could not be fully verified"}
			}
			inspected.IsCurrent = sameDirectory(inspected.DirectoryIdentity, discovery.Current.DirectoryIdentity)
			if inspected.IsCurrent != nil && !*inspected.IsCurrent && exactPath(inspected.Path.Absolute, discovery.Current.Path.Absolute) {
				return WorktreeList{}, &GitError{Kind: StateChanged, Stage: "inspect", Message: "current worktree directory identity changed"}
			}
			for _, other := range records {
				if inspected.Head.BranchRef != "" && other.Head.BranchRef == inspected.Head.BranchRef {
					inspected.BranchWorktrees = append(inspected.BranchWorktrees, other.RegisteredPath)
				}
			}
			result.Records[0] = inspected
			return result, nil
		}
	}
	return WorktreeList{}, &GitError{Kind: WorktreeRegistration, Stage: "inspect", Message: "path is not an exact registration in the selected repository"}
}

// Reuse is deliberately restricted to the source root itself: full source
// inspection has just re-read this same entry. A subdirectory or another
// worktree remains an independent entry and needs its own fresh discovery.
// Resolved paths and a fresh entity check handle Windows path casing without
// lowercasing paths; an entry redirected since discovery falls back to List.
// No registration, Ref, object or neighbor observation is reused here.
func (m *WorktreeManager) listAfterInspection(ctx context.Context, entry string, discovery DiscoveryResult, source WorktreeRecord) (WorktreeList, error) {
	entryPath, currentPath, sourcePath := discovery.Repository.EntryPath, discovery.Current.Path, source.Path
	if entryPath.AbsoluteState == "AVAILABLE" && currentPath.AbsoluteState == "AVAILABLE" && sourcePath.AbsoluteState == "AVAILABLE" &&
		filepath.IsAbs(entryPath.Absolute) && filepath.IsAbs(currentPath.Absolute) && filepath.IsAbs(sourcePath.Absolute) &&
		entryPath.ResolveState == "RESOLVED" && currentPath.ResolveState == "RESOLVED" && sourcePath.ResolveState == "RESOLVED" &&
		filepath.IsAbs(entryPath.Resolved) && filepath.Clean(entryPath.Resolved) == filepath.Clean(currentPath.Resolved) && filepath.Clean(currentPath.Resolved) == filepath.Clean(sourcePath.Resolved) &&
		discovery.Current.Head == source.Head && discovery.Current.DirectoryIdentity.State == "AVAILABLE" &&
		discovery.Current.DirectoryIdentity == source.DirectoryIdentity && discovery.Current.GitDir.Absolute == source.GitDir.Absolute {
		resolved, err := filepath.EvalSymlinks(entryPath.Absolute)
		entryInfo, entryErr := os.Stat(entryPath.Absolute)
		sourceInfo, sourceErr := os.Stat(sourcePath.Absolute)
		if err == nil && filepath.Clean(resolved) == filepath.Clean(sourcePath.Resolved) && entryErr == nil && sourceErr == nil && os.SameFile(entryInfo, sourceInfo) {
			return m.listDiscovered(ctx, discovery)
		}
	}
	return m.List(ctx, entry)
}

// Discovery's NOT_EVALUATED diagnostic describes RD, not the completed WM query.
func environmentDiagnostics(record WorktreeRecord) []Diagnostic {
	var result []Diagnostic
	for _, d := range record.Diagnostics {
		if d.Stage == "environment" {
			result = append(result, d)
		}
	}
	return result
}

func sameDirectory(a, b DirectoryIdentity) *bool {
	if a.State != "AVAILABLE" || b.State != "AVAILABLE" || a.Scheme == "" || a.Scheme != b.Scheme || a.Volume == "" || b.Volume == "" || a.FileID == "" || b.FileID == "" {
		return nil
	}
	same := a.Volume == b.Volume && a.FileID == b.FileID
	return &same
}

// Do not lowercase Windows paths: case-sensitive directories exist. An alias
// or different drive/path casing is accepted only with an actual entity match.
func exactPath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	left, le := os.Stat(a)
	right, re := os.Stat(b)
	return le == nil && re == nil && os.SameFile(left, right)
}
