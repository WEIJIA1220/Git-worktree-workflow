package core

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

type worktreeFake struct {
	discovery      DiscoveryResult
	records        []WorktreeRecord
	inspectError   error
	observeError   error
	inspections    int
	observations   int
	lists          int
	change         bool
	replaceCurrent bool
}

func (f *worktreeFake) Capabilities(context.Context) (GitCapabilities, error) {
	return GitCapabilities{}, nil
}
func (f *worktreeFake) Discover(context.Context, string) (DiscoveryResult, error) {
	return f.discovery, nil
}
func (f *worktreeFake) ListWorktrees(context.Context, RepositoryIdentity) ([]WorktreeRecord, error) {
	f.lists++
	copy := append([]WorktreeRecord(nil), f.records...)
	if f.change && f.lists > 1 {
		copy[0].LockReason = "changed"
	}
	return copy, nil
}
func (f *worktreeFake) ObserveWorktrees(_ context.Context, _ RepositoryIdentity, _ WorktreeRecord, records []WorktreeRecord) ([]WorktreeRecord, error) {
	f.observations++
	var observed []WorktreeRecord
	for _, record := range records {
		r, err := record, f.observeError
		r.MetadataState = "PARTIAL"
		r.DirectoryIdentity = f.discovery.Current.DirectoryIdentity
		if f.replaceCurrent {
			r.DirectoryIdentity.FileID = "replaced"
		}
		if err != nil {
			var ge *GitError
			if !errors.As(err, &ge) || (ge.Kind != ObjectUnavailable && ge.Kind != RefUnresolved && ge.Kind != PermissionDenied && ge.Kind != WorktreeRegistration) {
				return nil, err
			}
			r.MetadataState = "PARTIAL"
			r.Diagnostics = append(r.Diagnostics, Diagnostic{Kind: "OBSERVATION_FAILED", Message: err.Error()})
		}
		observed = append(observed, r)
	}
	return observed, nil
}
func (f *worktreeFake) InspectWorktree(_ context.Context, _ RepositoryIdentity, r WorktreeRecord) (WorktreeRecord, error) {
	f.inspections++
	if f.inspectError != nil {
		return r, f.inspectError
	}
	r.MetadataState = "COMPLETE"
	r.DirectoryIdentity = f.discovery.Current.DirectoryIdentity
	if f.replaceCurrent {
		r.DirectoryIdentity.FileID = "replaced"
	}
	return r, nil
}

func wmFake(t *testing.T) *worktreeFake {
	t.Helper()
	path := filepath.Join(t.TempDir(), "one")
	return &worktreeFake{discovery: DiscoveryResult{Current: WorktreeRecord{DirectoryIdentity: DirectoryIdentity{State: "AVAILABLE", Scheme: "test", Volume: "1", FileID: "2"}}}, records: []WorktreeRecord{{RegisteredPath: path, Path: PathEvidence{Absolute: path}, Head: HeadState{Kind: "COMMIT", BranchRef: "refs/heads/main"}}}}
}

func TestWorktreeCoreInspectionErrors(t *testing.T) {
	for _, kind := range []string{ObjectUnavailable, RefUnresolved, PermissionDenied, WorktreeRegistration} {
		f := wmFake(t)
		f.inspectError = &GitError{Kind: kind, Stage: "test"}
		f.observeError = f.inspectError
		m := NewWorktreeManager(f)
		list, err := m.List(context.Background(), ".")
		if err != nil || len(list.Records) != 1 || list.Records[0].MetadataState != "PARTIAL" || len(list.Records[0].Diagnostics) == 0 {
			t.Fatal("local failure hidden", list, err)
		}
		_, err = m.Inspect(context.Background(), ".", f.records[0].RegisteredPath)
		if !errors.Is(err, f.inspectError) {
			t.Fatalf("specific failure lost: %v", err)
		}
	}
	for _, kind := range []string{Timeout, Canceled, OutputLimit, StateChanged, UnsupportedCapability} {
		f := wmFake(t)
		f.inspectError = &GitError{Kind: kind}
		f.observeError = f.inspectError
		if list, err := NewWorktreeManager(f).List(context.Background(), "."); err == nil || len(list.Records) != 0 {
			t.Fatal("global failure returned success", kind)
		}
	}
}

func TestWorktreeCoreSharedAndChanged(t *testing.T) {
	f := wmFake(t)
	other := f.records[0]
	other.RegisteredPath = filepath.Join(t.TempDir(), "two")
	other.Path.Absolute = other.RegisteredPath
	f.records = append(f.records, other)
	list, err := NewWorktreeManager(f).List(context.Background(), ".")
	if err != nil || len(list.Records[0].BranchWorktrees) != 2 || len(list.Records[1].BranchWorktrees) != 2 {
		t.Fatal("shared branch lost", list, err)
	}
	if f.inspections != 0 || f.observations != 1 || list.Records[0].MetadataState != "PARTIAL" {
		t.Fatal("list performed full per-tree inspect", f.inspections, f.observations)
	}
	f.change = true
	f.lists = 0
	_, err = NewWorktreeManager(f).List(context.Background(), ".")
	var ge *GitError
	if !errors.As(err, &ge) || ge.Kind != StateChanged {
		t.Fatal("change not detected", err)
	}
}

func TestWorktreeCoreSelection(t *testing.T) {
	f := wmFake(t)
	m := NewWorktreeManager(f)
	if _, err := m.Inspect(context.Background(), ".", filepath.Dir(f.records[0].RegisteredPath)); err == nil || f.inspections != 0 {
		t.Fatal("unregistered parent selected")
	}
	if _, err := m.Inspect(context.Background(), ".", f.records[0].RegisteredPath); err != nil || f.inspections != 1 {
		t.Fatal(err)
	}
	if sameDirectory(DirectoryIdentity{State: "UNAVAILABLE"}, DirectoryIdentity{State: "UNAVAILABLE"}) != nil {
		t.Fatal("unknown is false")
	}
}

func TestWorktreeCurrentReplacement(t *testing.T) {
	f := wmFake(t)
	f.discovery.Current.Path = f.records[0].Path
	f.replaceCurrent = true
	_, err := NewWorktreeManager(f).List(context.Background(), ".")
	var ge *GitError
	if !errors.As(err, &ge) || ge.Kind != StateChanged {
		t.Fatal("current replacement hidden", err)
	}
	_, err = NewWorktreeManager(f).Inspect(context.Background(), ".", f.records[0].RegisteredPath)
	if !errors.As(err, &ge) || ge.Kind != StateChanged {
		t.Fatal("inspect current replacement hidden", err)
	}
}

func TestWorktreeEnvironmentDiagnostics(t *testing.T) {
	f := wmFake(t)
	f.discovery.Current.Diagnostics = []Diagnostic{
		{Kind: "ENV_STRIPPED", Stage: "environment", Message: "GIT_WTG_TEST"},
		{Kind: "NOT_EVALUATED", Stage: "discovery", Message: "registration was not evaluated"},
	}
	m := NewWorktreeManager(f)
	for _, inspect := range []bool{false, true} {
		var result WorktreeList
		var err error
		if inspect {
			result, err = m.Inspect(context.Background(), ".", f.records[0].RegisteredPath)
		} else {
			result, err = m.List(context.Background(), ".")
		}
		if err != nil || len(result.Diagnostics) != 1 || result.Diagnostics[0].Kind != "ENV_STRIPPED" {
			t.Fatal("environment diagnostic lost or RD-only diagnostic copied", result, err)
		}
	}
}
