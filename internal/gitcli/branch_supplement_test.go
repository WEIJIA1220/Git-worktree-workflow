package gitcli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
	"github.com/WEIJIA1220/Git-worktree-workflow/tests/fixtures"
)

func TestBranchPrunableSourceAndNeighbor(t *testing.T) {
	r := fixtures.NewRepo(t, fixtures.Options{})
	stale := r.AddLinkedWorktree(t, "stale", "stale")
	moved := stale + "-moved"
	r.AssertOwned(t, stale)
	r.AssertOwned(t, moved)
	marker := filepath.Join(stale, "retained-untracked")
	r.AssertOwned(t, marker)
	if err := os.WriteFile(marker, []byte("must remain available\n"), 0600); err != nil {
		t.Fatal(err)
	}
	// Preserve the entire directory; leave the original Git registration stale.
	if err := os.Rename(stale, moved); err != nil {
		t.Fatal(err)
	}
	a := wmAdapter(t, r)
	manager := core.NewWorktreeManager(a)
	list, err := manager.List(context.Background(), r.Root)
	if err != nil {
		t.Fatal(err)
	}
	registeredPath := ""
	for _, record := range list.Records {
		if record.Head.BranchRef != "refs/heads/stale" {
			continue
		}
		if record.Prunable == nil || !*record.Prunable || record.Registration != core.RegistrationPrunable || record.PrunableReason == "" {
			t.Fatalf("fixture is not a real Prunable registration: %+v", record)
		}
		registeredPath = record.RegisteredPath
	}
	if registeredPath == "" {
		t.Fatal("stale registration was omitted")
	}
	t.Logf("Git version=%q; executable=%q; actual Prunable registration=%q", strings.TrimSpace(string(r.Run(t, "--version"))), r.Git, registeredPath)
	beforeRefs := r.Run(t, "show-ref")
	beforeRegistrations := r.Run(t, "worktree", "list", "--porcelain", "-z")
	analyzer := core.NewBranchAnalyzer(manager, a)
	t.Run("source", func(t *testing.T) {
		_, original := manager.Inspect(context.Background(), r.Root, registeredPath)
		assertKind(t, original, core.PathUnavailable)
		result, actual := analyzer.Analyze(context.Background(), r.Root, registeredPath, core.RefInput{Kind: core.LocalBranch, Value: "main"}, core.BranchQuery{})
		assertKind(t, actual, core.PathUnavailable)
		var originalGit, actualGit *core.GitError
		if !errors.As(original, &originalGit) || !errors.As(actual, &actualGit) || actualGit.Kind != originalGit.Kind || actualGit.Stage != originalGit.Stage {
			t.Fatalf("WM failure not preserved: original=%v actual=%v", original, actual)
		}
		if !reflect.DeepEqual(result, core.BranchAnalysis{}) {
			t.Fatal("Prunable source published a successful analysis", result)
		}
	})
	for _, target := range []string{"stale", "main"} {
		t.Run("neighbor-target-"+target, func(t *testing.T) {
			// A branch Source/Target requires the checkout set; an unrelated
			// branch cannot silently exclude a Prunable registration either.
			result, err := analyzer.Analyze(context.Background(), r.Root, r.Root, core.RefInput{Kind: core.LocalBranch, Value: target}, core.BranchQuery{})
			assertKind(t, err, core.WorktreeRegistration)
			if !reflect.DeepEqual(result, core.BranchAnalysis{}) {
				t.Fatal("Prunable neighbor published a partial checkout set", result)
			}
		})
	}
	if !bytes.Equal(beforeRefs, r.Run(t, "show-ref")) || !bytes.Equal(beforeRegistrations, r.Run(t, "worktree", "list", "--porcelain", "-z")) {
		t.Fatal("Prunable analysis changed refs or registrations")
	}
	data, err := os.ReadFile(filepath.Join(moved, "retained-untracked"))
	if err != nil || string(data) != "must remain available\n" {
		t.Fatal("moved fixture content was lost", err)
	}
}

func TestBranchAnalyzeBudgetMeasurements(t *testing.T) {
	if testing.Short() {
		t.Skip("repeated real Git measurements")
	}
	r := fixtures.NewRepo(t, fixtures.Options{})
	base := r.OID(t, "HEAD")
	r.Run(t, "branch", "target", base)
	r.CommitEmpty(t, "main-only")
	selected := r.AddLinkedWorktree(t, "selected", "selected")
	r.Run(t, "-C", selected, "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "selected-only")
	selectedOID := strings.TrimSpace(string(r.Run(t, "-C", selected, "rev-parse", "HEAD")))
	third := r.AddLinkedWorktree(t, "third", "third-entry")
	r.Run(t, "-C", third, "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "third-only")
	mainOID := r.OID(t, "HEAD")
	t.Logf("Git version=%q; executable=%q; 3 worktrees, 4 commits; fixture preparation excluded", strings.TrimSpace(string(r.Run(t, "--version"))), r.Git)
	for _, scenario := range []struct {
		name, entry, source, expectedSource string
		query                               core.BranchQuery
	}{
		{"default", r.Root, r.Root, mainOID, core.BranchQuery{}},
		{"counts", r.Root, r.Root, mainOID, core.BranchQuery{IncludeCounts: true}},
		{"third-linked-counts", third, selected, selectedOID, core.BranchQuery{IncludeCounts: true}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			var maximum time.Duration
			for attempt := 1; attempt <= 3; attempt++ {
				// Each measured call starts with a fresh adapter, including its
				// first capability probes; no claim is made about cold OS caches.
				a := wmAdapter(t, r)
				analyzer := core.NewBranchAnalyzer(core.NewWorktreeManager(a), a)
				start := time.Now()
				result, err := analyzer.Analyze(context.Background(), scenario.entry, scenario.source, core.RefInput{Kind: core.LocalBranch, Value: "target"}, scenario.query)
				elapsed := time.Since(start)
				if elapsed > maximum {
					maximum = elapsed
				}
				t.Logf("attempt=%d adapter=fresh Analyze=%s budget=30s error=%v", attempt, elapsed, err)
				if err != nil {
					t.Fatal(err)
				}
				if elapsed >= 30*time.Second {
					t.Fatal("successful Analyze exceeded its 30-second budget")
				}
				if string(result.Source.Commit) != scenario.expectedSource || string(result.Target.Commit) != base || result.Counts.Known != scenario.query.IncludeCounts {
					t.Fatal("timed analysis returned incorrect endpoints or count state", result)
				}
				if scenario.query.IncludeCounts {
					wantAhead := uint64(1)
					if scenario.source == selected {
						wantAhead = 2
					}
					if result.Counts.Ahead != wantAhead || result.Counts.Behind != 0 {
						t.Fatal("timed count is incorrect", result.Counts)
					}
				}
			}
			t.Logf("3 sequential Analyze calls: max=%s; no P95 or large-history claim", maximum)
		})
	}
}
