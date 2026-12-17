// Package safety applies cleanup policy to Core facts. Core never depends on it.
package safety

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/localfs"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/storage"
)

const Policy = "raw-bytes-v1"
const PreviewTTL = 15 * time.Minute

type Error struct{ Code string }

func (e *Error) Error() string  { return e.Code }
func blocked(code string) error { return &Error{Code: code} }

type Port interface {
	core.WorktreePort
	core.BranchPort
	core.MergePort
	core.FileStatePort
}
type Snapshot struct {
	Policy           string                  `json:"policy"`
	Repository       core.RepositoryIdentity `json:"repository"`
	Worktree         core.WorktreeRecord     `json:"worktree"`
	Source           core.ResolvedCommit     `json:"source"`
	Target           core.ResolvedCommit     `json:"target"`
	MergeStatus      string                  `json:"merge_status"`
	MergeEvidence    string                  `json:"merge_evidence"`
	ContentRetention string                  `json:"content_retention"`
	History          core.HistoryFacts       `json:"history"`
	SourceCheckouts  []string                `json:"source_checkouts"`
	TargetCheckouts  []string                `json:"target_checkouts"`
	Files            core.FileState          `json:"files"`
	Reasons          []string                `json:"reason_codes"`
}
type Preview struct {
	Operation storage.Operation `json:"operation"`
	Eligible  bool              `json:"eligible"`
	Reasons   []string          `json:"reason_codes"`
}
type Engine struct{ Port Port }

func New(port Port) *Engine { return &Engine{Port: port} }

func (e *Engine) Observe(ctx context.Context, entry, path, target string) (Snapshot, error) {
	if e == nil || e.Port == nil || target == "" {
		return Snapshot{}, blocked("INVALID_ARGUMENT")
	}
	wm := core.NewWorktreeManager(e.Port)
	mv := core.NewMergeVerifier(core.NewBranchAnalyzer(wm, e.Port), e.Port)
	m, err := mv.Verify(ctx, entry, path, core.RefInput{Kind: core.LocalBranch, Value: target})
	if err != nil {
		return Snapshot{}, err
	}
	a := m.Analysis
	for _, path := range []string{a.SourceWorktree.GitDir.Absolute, filepath.Join(a.SourceWorktree.Path.Absolute, ".git"), a.Repository.CommonGitDir.Absolute} {
		if err := localfs.CheckAncestors(path); err != nil {
			return Snapshot{}, blocked("PROTECTED_PATH")
		}
	}
	f, err := e.Port.InspectFiles(ctx, a.Repository, a.SourceWorktree)
	if err != nil {
		return Snapshot{}, err
	}
	final, err := mv.Verify(ctx, entry, path, core.RefInput{Kind: core.LocalBranch, Value: target})
	if err != nil {
		return Snapshot{}, err
	}
	if !reflect.DeepEqual(mergeEvidence(m), mergeEvidence(final)) {
		return Snapshot{}, blocked("PREVIEW_CHANGED")
	}
	repo := a.Repository
	repo.EntryPath = core.PathEvidence{}
	repo.ObservedAt = time.Time{}
	w := a.SourceWorktree
	w.IsCurrent = nil
	w.Path.Raw = w.Path.Absolute
	w.CommonGitDir.Raw = w.CommonGitDir.Absolute
	w.GitDir.Raw = w.GitDir.Absolute
	a.Source.Input = core.RefInput{}
	a.Target.Input = core.RefInput{}
	snapshot := Snapshot{Policy: Policy, Repository: repo, Worktree: w, Source: a.Source, Target: a.Target, MergeStatus: m.Status, MergeEvidence: m.Evidence, ContentRetention: m.ContentRetention, Files: f, History: a.History, SourceCheckouts: a.SourceCheckouts, TargetCheckouts: a.TargetCheckouts}
	snapshot.Reasons = Reasons(snapshot)
	return snapshot, nil
}

func mergeEvidence(m core.MergeResult) core.MergeResult {
	m.Analysis.Repository.ObservedAt = time.Time{}
	return m
}
func Reasons(s Snapshot) []string {
	reasons := []string{}
	add := func(condition bool, code string) {
		if condition {
			reasons = append(reasons, code)
		}
	}
	w := s.Worktree
	yes := func(v *bool) bool { return v != nil && *v }
	no := func(v *bool) bool { return v != nil && !*v }
	add(s.Policy != Policy, "POLICY_UNSUPPORTED")
	add(!yes(w.IsLinked) || !no(w.IsMain), "LINKED_WORKTREE_REQUIRED")
	add(w.MetadataState != "COMPLETE" || w.Registration != core.RegistrationRegistered, "INCOMPLETE_REGISTRATION")
	add(!no(w.Locked), "WORKTREE_LOCKED")
	add(!no(w.Prunable), "WORKTREE_PRUNABLE")
	add(w.Head.Detached || w.Head.BranchRef == "" || w.Head.Commit == "" || w.Head.Commit != s.Source.Commit, "SOURCE_BRANCH_REQUIRED")
	add(!strings.HasPrefix(s.Target.CanonicalRef, "refs/heads/") || s.Source.CanonicalRef == s.Target.CanonicalRef, "DISTINCT_TARGET_BRANCH_REQUIRED")
	add(len(w.BranchWorktrees) != 1, "SHARED_BRANCH")
	add(s.MergeStatus != core.Verified, "MERGE_NOT_VERIFIED")
	reasons = appendFileReasons(reasons, s.Files, s.Source.Commit, "")
	sort.Strings(reasons)
	return reasons
}

func appendFileReasons(reasons []string, f core.FileState, commit core.CommitID, prefix string) []string {
	add := func(condition bool, code string) {
		if condition {
			reasons = append(reasons, prefix+code)
		}
	}
	add(!f.Complete || !f.Checkout.Checked || f.Head != commit, "FILE_SCAN_INCOMPLETE")
	add(f.Checkout.StorageKind != "LOCAL", "EXTERNAL_OBJECT_STORAGE")
	add(len(f.Staged) > 0, "STAGED_FILES")
	add(len(f.ContentMismatch) > 0, "TRACKED_CONTENT_MISMATCH")
	add(len(f.Untracked) > 0, "UNTRACKED_FILES")
	add(len(f.Ignored) > 0, "IGNORED_FILES")
	add(len(f.HiddenIndex) > 0, "HIDDEN_INDEX")
	add(len(f.Submodules) > 0, "SUBMODULES")
	add(len(f.ActiveOperations) > 0, "ACTIVE_GIT_OPERATION")
	add(len(f.Unsupported) > 0, "UNSUPPORTED_FILE_STATE")
	return reasons
}
func (e *Engine) Preview(ctx context.Context, entry, path, target string) (Preview, error) {
	snapshot, err := e.Observe(ctx, entry, path, target)
	if err != nil {
		return Preview{}, err
	}
	return persistPreview(ctx, e.Port, snapshot)
}

func persistPreview(ctx context.Context, port Port, snapshot Snapshot) (Preview, error) {
	if err := CheckWritePlatform(snapshot.Worktree.Path.Absolute, snapshot.Repository.CommonGitDir.Absolute); err != nil {
		return Preview{}, err
	}
	journal := storage.New(snapshot.Repository.CommonGitDir.Absolute)
	lease, err := journal.AcquireLease()
	if err != nil {
		return Preview{}, err
	}
	var preview Preview
	writeErr := requireNoFinishConflict(ctx, journal, lease, snapshot.Repository, port)
	if writeErr == nil {
		preview, writeErr = persistPreviewLocked(lease, snapshot)
	}
	unlockErr := lease.Release()
	if writeErr != nil {
		return Preview{}, writeErr
	}
	if unlockErr != nil {
		return Preview{}, unlockErr
	}
	return preview, nil
}

func persistPreviewLocked(lease *storage.Lease, snapshot Snapshot) (Preview, error) {
	journal := storage.New(snapshot.Repository.CommonGitDir.Absolute)
	if err := lease.Check(journal); err != nil {
		return Preview{}, err
	}
	if err := CheckWritePlatform(snapshot.Worktree.Path.Absolute, snapshot.Repository.CommonGitDir.Absolute); err != nil {
		return Preview{}, err
	}
	if err := ProtectPaths(snapshot.Worktree.Path.Absolute, snapshot.Repository.CommonGitDir.Absolute); err != nil {
		snapshot.Reasons = append(snapshot.Reasons, "PROTECTED_PATH")
		sort.Strings(snapshot.Reasons)
	}
	raw, err := json.Marshal(snapshot)
	if err != nil {
		return Preview{}, blocked("SNAPSHOT_ENCODING")
	}
	state := "PREVIEWED"
	if len(snapshot.Reasons) > 0 {
		state = "INELIGIBLE"
	}
	op, err := journal.CreateCleanupLocked(lease, raw, state)
	if err != nil {
		return Preview{}, err
	}
	return Preview{Operation: op, Eligible: state == "PREVIEWED", Reasons: snapshot.Reasons}, nil
}
func Decode(op storage.Operation) (Snapshot, error) {
	var s Snapshot
	dec := json.NewDecoder(bytes.NewReader(op.Snapshot))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return s, blocked("JOURNAL_CORRUPT")
	}
	var more any
	if dec.Decode(&more) != io.EOF || s.Policy != Policy || s.Repository.CommonDirIdentity.State != "AVAILABLE" || s.Worktree.DirectoryIdentity.State != "AVAILABLE" || !filepath.IsAbs(s.Repository.CommonGitDir.Absolute) || !filepath.IsAbs(s.Worktree.Path.Absolute) {
		return s, blocked("JOURNAL_CORRUPT")
	}
	return s, nil
}
func Equal(a, b Snapshot) bool { return reflect.DeepEqual(a, b) }

// ProtectPaths checks aliases and actual cwd ancestry independently of --repo.
func ProtectPaths(source, common string) error {
	if err := localfs.CheckAncestors(source); err != nil {
		return blocked("PROTECTED_PATH")
	}
	if err := localfs.CheckAncestors(common); err != nil {
		return blocked("PROTECTED_PATH")
	}
	root, err := os.Stat(source)
	if err != nil {
		return blocked("PROTECTED_PATH")
	}
	cwd, err := os.Getwd()
	if err != nil {
		return blocked("PROTECTED_PATH")
	}
	for _, path := range []string{cwd, common} {
		for current := path; ; current = filepath.Dir(current) {
			info, err := os.Stat(current)
			if err != nil {
				return blocked("PROTECTED_PATH")
			}
			if os.SameFile(root, info) {
				return blocked("PROTECTED_PATH")
			}
			parent := filepath.Dir(current)
			if parent == current {
				break
			}
		}
	}
	return nil
}
func Code(err error) string {
	var s *Error
	if errors.As(err, &s) {
		return s.Code
	}
	var st *storage.Error
	if errors.As(err, &st) {
		return st.Code
	}
	var g *core.GitError
	if errors.As(err, &g) {
		return string(g.Kind)
	}
	if errors.Is(err, context.Canceled) {
		return "CANCELLED"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "TIMEOUT"
	}
	return "INTERNAL_ERROR"
}
