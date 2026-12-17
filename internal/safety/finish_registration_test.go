package safety

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/WEIJIA1220/Git-worktree-workflow/internal/core"
)

// An unexpected scan fails immediately, before touching an unavailable path.
type finishMetadataOnlyPort struct{ FinishFactsPort }

func (finishMetadataOnlyPort) InspectFiles(context.Context, core.RepositoryIdentity, core.WorktreeRecord) (core.FileState, error) {
	panic("file scan during metadata refusal")
}

func (finishMetadataOnlyPort) InspectTargetTransformations(context.Context, core.RepositoryIdentity, core.WorktreeRecord, core.CheckoutObjects) ([]string, error) {
	panic("conversion scan during metadata refusal")
}

func moveFinishFixturePath(t *testing.T, from, to string) {
	t.Helper()
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
}

func TestFinishFactsUnavailableTarget(t *testing.T) {
	for _, tc := range []struct {
		name, code string
		lock       bool
		markerOnly bool
	}{
		{"prunable", targetPrunable, false, false},
		{"locked-path-unavailable", targetPathUnavailable, true, false},
		{"broken-registration", targetRegistrationIncomplete, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, port, source := finishFixture(t)
			target := r.AddLinkedWorktree(t, "target", "target")
			if tc.lock {
				r.Run(t, "worktree", "lock", target)
			}
			from := target
			if tc.markerOnly {
				from = filepath.Join(target, ".git")
			}
			to := filepath.Join(r.Base, "preserved")
			r.AssertOwned(t, from)
			r.AssertOwned(t, to)
			moveFinishFixturePath(t, from, to)
			facts, err := ObserveFinish(t.Context(), finishMetadataOnlyPort{port}, r.Root, source, "refs/heads/target", finishFFOnly)
			if Code(err) != tc.code || facts.Mode != "" {
				t.Fatalf("code=%q want %q, facts=%+v, error=%v", Code(err), tc.code, facts, err)
			}
			if _, err := os.Lstat(to); err != nil {
				t.Fatal("moved fixture content was lost", err)
			}
		})
	}
}

func TestFinishFactsPrunableSource(t *testing.T) {
	r, port, source := finishFixture(t)
	moved := filepath.Join(r.Base, "preserved-source")
	r.AssertOwned(t, source)
	r.AssertOwned(t, moved)
	moveFinishFixturePath(t, source, moved)
	wm := core.NewWorktreeManager(port)
	list, err := wm.List(t.Context(), r.Root)
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(list.Records, func(w core.WorktreeRecord) bool {
		return w.Head.BranchRef == "refs/heads/source" && w.Registration == core.RegistrationPrunable
	})
	if index < 0 {
		t.Fatal("fixture Source is not prunable")
	}
	registeredPath := list.Records[index].RegisteredPath
	_, inspectionErr := wm.Inspect(t.Context(), r.Root, registeredPath)
	facts, err := ObserveFinish(t.Context(), finishMetadataOnlyPort{port}, r.Root, registeredPath, "main", finishFFOnly)
	if Code(inspectionErr) != core.PathUnavailable || Code(err) != Code(inspectionErr) || facts.Mode != "" {
		t.Fatalf("WM error=%v, finish error=%v, facts=%+v", inspectionErr, err, facts)
	}
}

type finishTransformPort struct {
	FinishFactsPort
	after func(core.CommitID)
}

func (p finishTransformPort) InspectTargetTransformations(ctx context.Context, repo core.RepositoryIdentity, w core.WorktreeRecord, objects core.CheckoutObjects) ([]string, error) {
	limits, err := p.FinishFactsPort.InspectTargetTransformations(ctx, repo, w, objects)
	if err == nil {
		p.after(objects.Commit)
	}
	return limits, err
}

func TestFinishFactsTargetRegistrationChanges(t *testing.T) {
	r, base, source := finishFixture(t)
	target := r.AddLinkedWorktree(t, "target", "target")
	moved := filepath.Join(r.Base, "preserved")
	r.AssertOwned(t, target)
	r.AssertOwned(t, moved)
	port := finishTransformPort{base, func(core.CommitID) {
		moveFinishFixturePath(t, target, moved)
	}}
	if _, err := ObserveFinish(t.Context(), port, r.Root, source, "target", finishFFOnly); Code(err) != "PREVIEW_CHANGED" {
		t.Fatalf("wanted drift, got %v", err)
	}
}

func TestFinishFactsModeValidation(t *testing.T) {
	for _, tc := range []struct{ mode, code string }{
		{"squash", core.InvalidArgument},
		{"merge-commit", "MERGE_MODE_UNSUPPORTED"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			// The embedded nil port detects any dependency access before refusal.
			if _, err := ObserveFinish(t.Context(), finishMetadataOnlyPort{}, "", "", "main", tc.mode); Code(err) != tc.code {
				t.Fatalf("code=%q want %q, error=%v", Code(err), tc.code, err)
			}
		})
	}
}

func TestFinishFactsTargetCheckoutCount(t *testing.T) {
	t.Run("branch exists without registration", func(t *testing.T) {
		r, port, source := finishFixture(t)
		r.Run(t, "branch", "unoccupied")
		facts, err := ObserveFinish(t.Context(), finishMetadataOnlyPort{port}, r.Root, source, "unoccupied", finishFFOnly)
		if err != nil || !slices.Equal(facts.Reasons, []string{"TARGET_NOT_CHECKED_OUT"}) || facts.Plan != undetermined {
			t.Fatalf("plan=%q reasons=%v err=%v", facts.Plan, facts.Reasons, err)
		}
	})
	t.Run("shared target branch", func(t *testing.T) {
		r, port, source := finishFixture(t)
		other := r.AddLinkedWorktree(t, "other", "other")
		r.Run(t, "-C", other, "symbolic-ref", "HEAD", "refs/heads/main")
		facts, err := ObserveFinish(t.Context(), finishMetadataOnlyPort{port}, r.Root, source, "main", finishFFOnly)
		if err != nil || !slices.Equal(facts.Reasons, []string{"TARGET_SHARED_BRANCH"}) ||
			len(facts.Merge.Analysis.TargetCheckouts) != 2 || facts.Plan != undetermined {
			t.Fatalf("plan=%q checkouts=%v reasons=%v err=%v", facts.Plan, facts.Merge.Analysis.TargetCheckouts, facts.Reasons, err)
		}
	})
}

func TestFinishFactsTargetCheckoutTransformation(t *testing.T) {
	for _, plan := range []string{alreadyContained, fastForward} {
		t.Run(plan, func(t *testing.T) {
			r, base, source := finishFixture(t)
			target := r.AddLinkedWorktree(t, "target", "target")
			if plan == fastForward {
				finishCommit(t, r, source, "source.txt")
			} else {
				finishCommit(t, r, target, "target.txt")
			}
			cfg := filepath.Join(r.Base, "target.config")
			finishFile(t, r, r.Base, "target.config", "[core]\n\tautocrlf = true\n")
			r.Run(t, "config", "includeIf.onbranch:target.path", cfg)
			var checked []core.CommitID
			port := finishTransformPort{base, func(commit core.CommitID) {
				checked = append(checked, commit)
			}}
			facts, err := ObserveFinish(t.Context(), port, r.Root, source, "target", finishFFOnly)
			if err != nil || facts.Plan != plan ||
				!slices.Contains(facts.Reasons, "TARGET_CHECKOUT_TRANSFORMATION") ||
				!slices.Contains(facts.TargetTransformations, "CHECKOUT_EOL_CONFIGURATION") {
				t.Fatalf("plan=%q reasons=%v transformations=%v err=%v", facts.Plan, facts.Reasons, facts.TargetTransformations, err)
			}
			want := []core.CommitID{core.CommitID(r.OID(t, "target"))}
			if plan == fastForward {
				want = append(want, core.CommitID(r.OID(t, "source")))
			}
			if !slices.Equal(checked, want) || !facts.SourceFiles.Checkout.Checked ||
				facts.SourceFiles.Checkout.Commit != core.CommitID(r.OID(t, "source")) {
				t.Fatalf("Target context checked %v, want %v; Source checkout checked=%v", checked, want, facts.SourceFiles.Checkout.Checked)
			}
		})
	}
}
