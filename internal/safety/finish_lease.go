package safety

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/storage"
)

// ReadFinish verifies both the parent journal and any recorded child binding.
func ReadFinish(repo core.RepositoryIdentity, id string) (FinishResult, error) {
	j := storage.New(repo.CommonGitDir.Absolute)
	op, err := j.ReadFinish(id)
	if err != nil {
		return FinishResult{}, err
	}
	facts, err := decodeFinishSnapshot(op.Snapshot)
	if err != nil {
		return FinishResult{}, err
	}
	if !sameFinishRepository(repo, facts.Merge.Analysis.Repository) {
		return FinishResult{}, blocked("REPOSITORY_MISMATCH")
	}
	result := FinishResult{Operation: op, Facts: facts}
	if op.Finish != nil && op.Finish.ChildID != "" {
		child, err := j.ReadBoundCleanup(op.Finish.ChildID, op.Finish.ChildDigest)
		if err != nil {
			return FinishResult{}, err
		}
		s, err := Decode(child)
		if err != nil {
			return FinishResult{}, err
		}
		a := facts.Merge.Analysis
		if !sameFinishRepository(s.Repository, a.Repository) ||
			!sameFinishWorktree(s.Worktree, a.SourceWorktree) ||
			s.Source.CanonicalRef != a.Source.CanonicalRef || s.Source.Commit != a.Source.Commit ||
			s.Target.CanonicalRef != a.Target.CanonicalRef || string(s.Target.Commit) != op.Finish.TargetAfter ||
			op.State == "FINISHED" && !cleanupRemovalRecorded(child.State) {
			return FinishResult{}, blocked("JOURNAL_CHANGED")
		}
		result.ChildID = child.ID
		result.ChildState = child.State
	}
	return result, nil
}

func cleanupRemovalRecorded(state string) bool {
	switch state {
	case "REMOVED", "RESTORING", "RESTORED", "RESTORE_NEEDS_REVIEW":
		return true
	}
	return false
}

const finishPolicy = "finish-f2-v1"
const finishPreviewBudget = 180 * time.Second

type finishSnapshot struct {
	Kind   string      `json:"operation_kind"`
	Policy string      `json:"policy"`
	Facts  FinishFacts `json:"facts"`
}

type finishPreview struct {
	Operation storage.Operation
	Facts     FinishFacts
}

// Only the code that acquired the repository lock can hand it to the next
// stage. A persisted PREVIEWED or EXECUTING record does not own the lock.
type finishLease struct {
	journal    *storage.Journal
	lock       *storage.Lease
	repository core.RepositoryIdentity
	acquiredAt time.Time
}

func (l *finishLease) check(repo core.RepositoryIdentity) error {
	if !sameFinishRepository(l.repository, repo) {
		return blocked("REPOSITORY_MISMATCH")
	}
	return l.lock.Check(l.journal)
}

func sameFinishRepository(left, right core.RepositoryIdentity) bool {
	return filepath.Clean(left.CommonGitDir.Absolute) == filepath.Clean(right.CommonGitDir.Absolute) &&
		core.SameRepository(left, right) == core.IdentityMatchMatch
}

func acquireFinishLease(ctx context.Context, facts FinishFacts) (*finishLease, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := checkFinishJournalPlatform(facts); err != nil {
		return nil, err
	}
	repo := facts.Merge.Analysis.Repository
	journal := storage.New(repo.CommonGitDir.Absolute)
	lock, err := journal.AcquireLease()
	if err != nil {
		return nil, err
	}
	return &finishLease{journal: journal, lock: lock, repository: repo, acquiredAt: time.Now()}, nil
}

func checkFinishJournalPlatform(facts FinishFacts) error {
	a := facts.Merge.Analysis
	return CheckWritePlatform(a.Repository.CommonGitDir.Absolute, a.SourceWorktree.Path.Absolute,
		a.SourceWorktree.GitDir.Absolute, facts.Target.Path.Absolute, facts.Target.GitDir.Absolute)
}

// previewFinish persists only evidence re-observed under the same lock that
// cleanup and restore use. It has no Git write dependency.
func previewFinish(ctx context.Context, port FinishFactsPort, entry, source, target, mode string) (out finishPreview, err error) {
	ctx, cancel := context.WithTimeout(ctx, finishPreviewBudget)
	defer cancel()
	first, err := ObserveFinish(ctx, port, entry, source, target, mode)
	if err != nil {
		return out, err
	}
	out.Facts = first
	if first.Target.RegisteredPath == "" {
		// This plan cannot write a preview. Check the repository gate only
		// when conflict history already exists.
		return out, checkExistingFinishConflict(ctx, first.Merge.Analysis.Repository, port)
	}
	initial, err := encodeFinishSnapshot(first)
	if err != nil {
		return out, err
	}
	lease, err := acquireFinishLease(ctx, first)
	if err != nil {
		return out, err
	}
	defer func() {
		if releaseErr := lease.lock.Release(); releaseErr != nil && err == nil {
			out.Operation = storage.Operation{}
			err = releaseErr
		}
	}()
	if err := requireNoFinishConflict(ctx, lease.journal, lease.lock, lease.repository, port); err != nil {
		return out, err
	}
	fresh, err := reobserveFinish(ctx, port, entry, lease, first, initial)
	if err != nil {
		return out, err
	}
	out.Facts = fresh
	state := "INELIGIBLE"
	if finishPlanEligible(fresh) {
		state = "PREVIEWED"
	}
	out.Operation, err = lease.journal.CreateFinish(lease.lock, initial, state)
	return out, err
}

func finishPlanEligible(facts FinishFacts) bool {
	if len(facts.Reasons) != 0 {
		return false
	}
	switch facts.Mode {
	case finishFFOnly:
		return facts.Plan == fastForward || facts.Plan == alreadyContained
	case finishMergeCommit:
		return facts.Plan == mergeRequired && facts.CommitPolicy != nil && facts.CommitPolicy.Evidence != "" &&
			validFinishBase(facts.Merge.Analysis.Repository.ObjectFormat, facts.CommitPolicy.Base)
	}
	return false
}

// The returned lease remains held. Its owner must release it on every exit.
// This stage consumes only the parent record. Git writes are separate.
func beginFinish(ctx context.Context, port FinishFactsPort, entry, id, confirm string) (op storage.Operation, held *finishLease, err error) {
	return beginFinishWithClock(ctx, port, entry, id, confirm, time.Now)
}

func beginFinishWithClock(ctx context.Context, port FinishFactsPort, entry, id, confirm string, clock func() time.Time) (op storage.Operation, held *finishLease, err error) {
	if port == nil || !storage.ValidateID(id) {
		return op, nil, blocked("INVALID_OPERATION_ID")
	}
	if confirm != id {
		return op, nil, blocked("NOT_AUTHORIZED")
	}
	if err = ctx.Err(); err != nil {
		return op, nil, err
	}
	discovery, err := port.Discover(ctx, entry)
	if err != nil {
		return op, nil, err
	}
	j := storage.New(discovery.Repository.CommonGitDir.Absolute)
	op, err = j.ReadFinish(id)
	if err != nil {
		return op, nil, err
	}
	initial, err := decodeFinishSnapshot(op.Snapshot)
	if err != nil {
		return op, nil, err
	}
	if !sameFinishRepository(discovery.Repository, initial.Merge.Analysis.Repository) {
		return op, nil, blocked("REPOSITORY_MISMATCH")
	}
	if op.State != "PREVIEWED" || !finishPlanEligible(initial) {
		return op, nil, blocked("PREVIEW_CONSUMED")
	}
	lease, err := acquireFinishLease(ctx, initial)
	if err != nil {
		return op, nil, err
	}
	defer func() {
		if held == nil {
			if releaseErr := lease.lock.Release(); releaseErr != nil && err == nil {
				err = releaseErr
			}
		}
	}()
	current, err := lease.journal.ReadFinish(id)
	if err != nil {
		return op, nil, err
	}
	if current.State != "PREVIEWED" || current.Digest != op.Digest || current.Sequence != op.Sequence {
		return current, nil, blocked("PREVIEW_CONSUMED")
	}
	if err := requireNoFinishConflict(ctx, lease.journal, lease.lock, lease.repository, port); err != nil {
		return current, nil, err
	}
	now := clock()
	if now.Before(current.CreatedAt) || now.Sub(current.CreatedAt) > PreviewTTL {
		saved, err := invalidateFinishPreview(ctx, lease, current, blocked("PREVIEW_EXPIRED"))
		return saved, nil, err
	}
	_, err = reobserveFinish(ctx, port, entry, lease, initial, current.Snapshot)
	if err != nil {
		if ctx.Err() != nil || Code(err) == "LOCK_OWNER_CHANGED" {
			return current, nil, err
		}
		saved, err := invalidateFinishPreview(ctx, lease, current, err)
		return saved, nil, err
	}
	now = clock()
	if now.Before(current.CreatedAt) || now.Sub(current.CreatedAt) > PreviewTTL {
		saved, err := invalidateFinishPreview(ctx, lease, current, blocked("PREVIEW_EXPIRED"))
		return saved, nil, err
	}
	if err = ctx.Err(); err != nil {
		return current, nil, err
	}
	op, err = lease.journal.ConsumeFinish(lease.lock, current)
	if err != nil {
		return current, nil, err
	}
	return op, lease, nil
}

func invalidateFinishPreview(ctx context.Context, lease *finishLease, op storage.Operation, cause error) (storage.Operation, error) {
	if err := ctx.Err(); err != nil {
		return op, err
	}
	saved, err := lease.journal.InvalidateFinish(lease.lock, op, Code(cause))
	if err != nil {
		return op, err
	}
	return saved, cause
}

func reobserveFinish(ctx context.Context, port FinishFactsPort, entry string, lease *finishLease, first FinishFacts, expected []byte) (FinishFacts, error) {
	a := first.Merge.Analysis
	if err := lease.check(a.Repository); err != nil {
		return FinishFacts{}, err
	}
	fresh, err := ObserveFinish(ctx, port, entry, a.SourceWorktree.RegisteredPath, a.Target.CanonicalRef, first.Mode)
	if err != nil {
		return FinishFacts{}, err
	}
	if err := lease.check(fresh.Merge.Analysis.Repository); err != nil {
		return FinishFacts{}, err
	}
	raw, err := encodeFinishSnapshot(fresh)
	if err != nil {
		return FinishFacts{}, err
	}
	if !bytes.Equal(raw, expected) {
		return FinishFacts{}, blocked("PREVIEW_CHANGED")
	}
	if err := checkFinishJournalPlatform(fresh); err != nil {
		return FinishFacts{}, err
	}
	if err := ctx.Err(); err != nil {
		return FinishFacts{}, err
	}
	return fresh, nil
}

func encodeFinishSnapshot(facts FinishFacts) ([]byte, error) {
	a := &facts.Merge.Analysis
	// Invocation spelling and which worktree was the entry are not part of
	// the selected Ref, worktree identity or safety evidence.
	a.Repository.EntryPath = core.PathEvidence{}
	a.SourceWorktree.IsCurrent = nil
	a.Source.Input = core.RefInput{}
	a.Target.Input = core.RefInput{}
	raw, err := json.Marshal(finishSnapshot{Kind: storage.FinishKind, Policy: finishPolicy, Facts: facts})
	if err != nil {
		return nil, blocked("SNAPSHOT_ENCODING")
	}
	return raw, nil
}

func decodeFinishSnapshot(raw []byte) (FinishFacts, error) {
	var snapshot finishSnapshot
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&snapshot); err != nil || dec.Decode(new(any)) != io.EOF {
		return FinishFacts{}, blocked("JOURNAL_CORRUPT")
	}
	facts := snapshot.Facts
	a := facts.Merge.Analysis
	if snapshot.Kind != storage.FinishKind || snapshot.Policy != finishPolicy ||
		(facts.Mode != finishFFOnly && facts.Mode != finishMergeCommit) ||
		!filepath.IsAbs(a.Repository.CommonGitDir.Absolute) || !filepath.IsAbs(a.SourceWorktree.RegisteredPath) ||
		!filepath.IsAbs(facts.Target.RegisteredPath) || a.Source.CanonicalRef == "" || a.Target.CanonicalRef == "" ||
		a.Source.Commit == "" || a.Target.Commit == "" ||
		core.SameRepository(a.Repository, a.Repository) != core.IdentityMatchMatch {
		return FinishFacts{}, blocked("JOURNAL_CORRUPT")
	}
	return facts, nil
}

func validFinishBase(format string, oid core.CommitID) bool {
	switch format {
	case "sha1":
		if len(oid) != 40 {
			return false
		}
	case "sha256":
		if len(oid) != 64 {
			return false
		}
	default:
		return false
	}
	if string(oid) != strings.ToLower(string(oid)) {
		return false
	}
	_, err := hex.DecodeString(string(oid))
	return err == nil
}
