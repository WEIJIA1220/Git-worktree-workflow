package safety

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/internal/storage"
)

func cleanSnapshot() Snapshot {
	yes, no := true, false
	return Snapshot{Policy: Policy, Repository: core.RepositoryIdentity{CommonDirIdentity: core.DirectoryIdentity{State: "AVAILABLE"}},
		Worktree: core.WorktreeRecord{IsLinked: &yes, IsMain: &no, Locked: &no, Prunable: &no, MetadataState: "COMPLETE", Registration: core.RegistrationRegistered, DirectoryIdentity: core.DirectoryIdentity{State: "AVAILABLE"}, Head: core.HeadState{Commit: "a", BranchRef: "refs/heads/source"}, BranchWorktrees: []string{"source"}},
		Source:   core.ResolvedCommit{CanonicalRef: "refs/heads/source", Commit: "a"}, Target: core.ResolvedCommit{CanonicalRef: "refs/heads/main", Commit: "a"}, MergeStatus: core.Verified, Files: core.FileState{Complete: true, Head: "a", Checkout: core.CheckoutObjects{Checked: true, StorageKind: "LOCAL"}}}
}
func TestPolicyRejectsEveryProtectedState(t *testing.T) {
	if got := Reasons(cleanSnapshot()); len(got) != 0 {
		t.Fatal(got)
	}
	tests := []struct {
		code   string
		change func(*Snapshot)
	}{
		{"WORKTREE_LOCKED", func(s *Snapshot) { s.Worktree.Locked = nil }},
		{"LINKED_WORKTREE_REQUIRED", func(s *Snapshot) { s.Worktree.IsLinked = nil }},
		{"STAGED_FILES", func(s *Snapshot) { s.Files.Staged = []string{"x"} }},
		{"TRACKED_CONTENT_MISMATCH", func(s *Snapshot) { s.Files.ContentMismatch = []string{"x"} }},
		{"UNTRACKED_FILES", func(s *Snapshot) { s.Files.Untracked = []string{"x"} }},
		{"IGNORED_FILES", func(s *Snapshot) { s.Files.Ignored = []string{"x"} }},
		{"HIDDEN_INDEX", func(s *Snapshot) { s.Files.HiddenIndex = []string{"x"} }},
		{"SUBMODULES", func(s *Snapshot) { s.Files.Submodules = []string{"x"} }},
		{"ACTIVE_GIT_OPERATION", func(s *Snapshot) { s.Files.ActiveOperations = []string{"x"} }},
		{"FILE_SCAN_INCOMPLETE", func(s *Snapshot) { s.Files.Complete = false }},
		{"EXTERNAL_OBJECT_STORAGE", func(s *Snapshot) { s.Files.Checkout.StorageKind = "EXTERNAL" }},
		{"MERGE_NOT_VERIFIED", func(s *Snapshot) { s.MergeStatus = core.Inconclusive }},
		{"MERGE_NOT_VERIFIED", func(s *Snapshot) { s.MergeStatus = core.NotMerged }},
		{"SHARED_BRANCH", func(s *Snapshot) { s.Worktree.BranchWorktrees = append(s.Worktree.BranchWorktrees, "other") }},
		{"DISTINCT_TARGET_BRANCH_REQUIRED", func(s *Snapshot) { s.Target.CanonicalRef = s.Source.CanonicalRef }},
	}
	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			s := cleanSnapshot()
			tt.change(&s)
			if !slices.Contains(Reasons(s), tt.code) {
				t.Fatal(Reasons(s))
			}
		})
	}
}
func TestSnapshotRoundTripAndChanges(t *testing.T) {
	s := cleanSnapshot()
	s.Repository.CommonGitDir.Absolute = t.TempDir()
	s.Worktree.Path.Absolute = t.TempDir()
	raw, _ := json.Marshal(s)
	parsed, err := Decode(storage.Operation{Snapshot: raw})
	if err != nil || !Equal(s, parsed) {
		t.Fatal(parsed, err)
	}
	changed := parsed
	changed.Files.IndexDigest = "changed"
	if Equal(s, changed) {
		t.Fatal("index change ignored")
	}
	changed = parsed
	changed.Target.Commit = "different"
	if Equal(s, changed) {
		t.Fatal("target change ignored")
	}
	if !reflect.DeepEqual(Reasons(s), Reasons(parsed)) {
		t.Fatal("policy changed after persist")
	}
}
func TestProtectPathsActualCwdAndMetadata(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err = ProtectPaths(cwd, t.TempDir()); err == nil {
		t.Fatal("cwd not protected")
	}
	root := t.TempDir()
	common := filepath.Join(root, "metadata")
	if err = os.Mkdir(common, 0700); err != nil {
		t.Fatal(err)
	}
	if err = ProtectPaths(root, common); err == nil {
		t.Fatal("metadata descendant not protected")
	}
	if err = ProtectPaths(t.TempDir(), t.TempDir()); err != nil {
		t.Fatal(err)
	}
}
