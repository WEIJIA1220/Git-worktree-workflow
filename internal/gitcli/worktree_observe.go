package gitcli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
)

// These are observation materials, not a cleanup Snapshot or a persisted identity.
type worktreeObservation struct {
	Record                      core.WorktreeRecord
	Head, Common                []byte
	GitIdentity, CommonIdentity core.DirectoryIdentity
}

// ObserveWorktrees avoids one full RD and two whole-list queries per entry.
// It never interprets loose/packed/reftable refs or claims object availability.
// Core brackets these local observations with two complete Git registrations.
func (a *Adapter) ObserveWorktrees(ctx context.Context, repo core.RepositoryIdentity, current core.WorktreeRecord, records []core.WorktreeRecord) ([]core.WorktreeRecord, error) {
	return observeWorktrees(ctx, repo, current, records, a.observeWorktree)
}

func observeWorktrees(ctx context.Context, repo core.RepositoryIdentity, current core.WorktreeRecord, records []core.WorktreeRecord, observe func(context.Context, core.RepositoryIdentity, core.WorktreeRecord, core.WorktreeRecord) (worktreeObservation, error)) ([]core.WorktreeRecord, error) {
	result := make([]core.WorktreeRecord, len(records))
	first := make([]worktreeObservation, len(records))
	complete := make([]bool, len(records))
	for i, registration := range records {
		if err := ctx.Err(); err != nil {
			return nil, contextError(err)
		}
		observation, err := observe(ctx, repo, current, registration)
		result[i] = observation.Record
		if err != nil {
			var ge *core.GitError
			if errors.As(err, &ge) && (ge.Kind == core.OutputLimit || ge.Kind == core.Timeout || ge.Kind == core.Canceled || ge.Kind == core.StateChanged) {
				return nil, err
			}
			result[i].Diagnostics = append(result[i].Diagnostics, core.Diagnostic{Kind: "OBSERVATION_FAILED", Stage: "worktree", Message: err.Error()})
			continue
		}
		first[i], complete[i] = observation, true
	}
	// Re-read all initially readable entries after the first pass. A later
	// unreadable/replaced entry is a visible change, not a silently partial list.
	for i, registration := range records {
		if !complete[i] {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, contextError(err)
		}
		last, err := observe(ctx, repo, current, registration)
		if err != nil {
			var ge *core.GitError
			if errors.As(err, &ge) && (ge.Kind == core.OutputLimit || ge.Kind == core.Timeout || ge.Kind == core.Canceled) {
				return nil, err
			}
			return nil, &core.GitError{Kind: core.StateChanged, Stage: "worktree_observe", Message: "local metadata became unavailable during observation", Cause: err}
		}
		if !reflect.DeepEqual(first[i], last) {
			return nil, &core.GitError{Kind: core.StateChanged, Stage: "worktree_observe", Message: "local association or HEAD changed during observation"}
		}
	}
	return result, nil
}

func (a *Adapter) observeWorktree(ctx context.Context, repo core.RepositoryIdentity, current core.WorktreeRecord, record core.WorktreeRecord) (worktreeObservation, error) {
	o := worktreeObservation{Record: record}
	r := &o.Record
	// A successful light observation remains PARTIAL: Ref/object resolution is
	// reserved for InspectWorktree, even when roles and associations are known.
	r.MetadataState = "PARTIAL"
	root := r.Path.Absolute
	if sameEntity(root, repo.CommonGitDir.Absolute) {
		if !sameEntity(current.GitDir.Absolute, repo.CommonGitDir.Absolute) {
			return o, &core.GitError{Kind: core.UnsupportedLayout, Stage: "worktree_observe", Message: "separate main root is not known from this repository entry"}
		}
		root = current.Path.Absolute
	}
	r.Path = pathEvidence(root, a.directory)
	info, err := os.Stat(root)
	if err != nil {
		kind := core.PathUnavailable
		if errors.Is(err, os.ErrPermission) {
			kind = core.PermissionDenied
		}
		return o, &core.GitError{Kind: kind, Stage: "worktree_observe", Message: "registered worktree path is unavailable", Cause: err}
	}
	if !info.IsDir() {
		return o, registrationMismatch(r, "registered worktree path is not a directory")
	}
	r.DirectoryIdentity = directoryIdentity(root)
	r.GitEntry = entryEvidence(filepath.Join(root, ".git"), a.outputLimit)
	if r.GitEntry.ReadState == "OUTPUT_LIMIT" {
		return o, &core.GitError{Kind: core.OutputLimit, Stage: "git_entry", Message: "Git entry exceeds resource limit"}
	}
	switch r.GitEntry.Kind {
	case "DIRECTORY":
		r.GitDir = pathEvidence(filepath.Join(root, ".git"), a.directory)
	case "REGULAR_FILE":
		if r.GitEntry.ReadState != "READABLE" || r.GitEntry.Target.AbsoluteState != "AVAILABLE" {
			return o, registrationError("Git entry target could not be read")
		}
		r.GitDir = r.GitEntry.Target
	default:
		return o, registrationError("unsupported or unreadable Git entry type")
	}
	r.CommonGitDir = repo.CommonGitDir
	o.GitIdentity = directoryIdentity(r.GitDir.Absolute)
	o.CommonIdentity = directoryIdentity(repo.CommonGitDir.Absolute)
	if o.GitIdentity.State != "AVAILABLE" || o.CommonIdentity.State != "AVAILABLE" {
		return o, &core.GitError{Kind: core.PathUnavailable, Stage: "worktree_observe", Message: "administrative directory identity is unavailable"}
	}
	observedRepo := repo
	observedRepo.CommonDirIdentity = o.CommonIdentity
	if core.SameRepository(repo, observedRepo) == core.IdentityMatchMismatch {
		return o, &core.GitError{Kind: core.StateChanged, Stage: "worktree_observe", Message: "common directory identity changed"}
	}
	main := sameEntity(r.GitDir.Absolute, repo.CommonGitDir.Absolute)
	linked := !main
	if err := a.checkAssociation(ctx, repo, r, main); err != nil {
		return o, err
	}
	r.IsMain, r.IsLinked = &main, &linked
	if linked {
		o.Common, err = readLimited(filepath.Join(r.GitDir.Absolute, "commondir"), a.outputLimit)
		if err != nil {
			return o, metadataError(err)
		}
	}
	o.Head, err = readLimited(filepath.Join(r.GitDir.Absolute, "HEAD"), a.outputLimit)
	if err != nil {
		return o, metadataError(err)
	}
	head := strings.TrimSuffix(string(o.Head), "\n")
	if strings.HasPrefix(head, "ref: ") {
		branch := strings.TrimPrefix(head, "ref: ")
		if !validBranchRef(branch) {
			return o, parseError("head_ref")
		}
		if r.Head.Detached || branch != r.Head.BranchRef {
			return o, registrationMismatch(r, "local HEAD branch differs from the registration")
		}
		if r.Head.Kind == "UNREADABLE" && current.Head.Kind == "UNBORN" && current.Head.BranchRef == branch && sameEntity(root, current.Path.Absolute) {
			r.Head = current.Head
			var diagnostics []core.Diagnostic
			for _, d := range r.Diagnostics {
				if d.Kind != "HEAD_UNVERIFIED" {
					diagnostics = append(diagnostics, d)
				}
			}
			r.Diagnostics = diagnostics
		}
	} else {
		oid, err := parseOID(head, repo.ObjectFormat)
		if err != nil {
			return o, parseError("head_oid")
		}
		if !r.Head.Detached || r.Head.Commit != oid {
			return o, registrationMismatch(r, "local detached HEAD differs from the registration")
		}
	}
	// First reject a corrupt neighbor claiming the current path as a local
	// association conflict. Only a locally consistent current HEAD can establish
	// a change since RD, including a newly created commit or an unborn switch.
	if sameEntity(root, current.Path.Absolute) && r.Head != current.Head {
		return o, &core.GitError{Kind: core.StateChanged, Stage: "worktree_observe", Message: "current HEAD changed after discovery"}
	}
	return o, nil
}
